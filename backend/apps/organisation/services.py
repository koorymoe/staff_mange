# Every sensitive organisation mutation goes through one of these functions (never a bare .save() from a view/Admin): validates inside transaction.atomic() with select_for_update() where concurrent edits could race past validation, then records via apps.audit.services.record_event().
# SECURITY: this module is the ONLY sanctioned way to write OrganisationUnit.parent/structure_version/predecessor/is_active, OrganisationStructureVersion.is_active/effective_to, Position.unit/parent, and PositionAssignment's fields — QuerySet.update()/bulk_create()/bulk_update()/raw SQL bypass Model.clean() entirely and MUST NOT be used. Locked/fresh rows are always what gets validated and saved, never a possibly-stale caller-supplied object.
from contextlib import contextmanager
from contextvars import ContextVar
from functools import reduce
from operator import or_

from django.contrib.auth import get_user_model
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import IntegrityError, connection, transaction
from django.db.models import ProtectedError, Q
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from core.system_actor import SystemActor

from .models import Organisation, OrganisationStructureVersion, OrganisationUnit, Position, PositionAssignment
from .models.unit import _first_inactive_in_chain


# Tree locks. A parent change is only safe if no other request changes the same tree between its validation (which
# reads the whole ancestor chain) and its commit: row locks cannot promise that, since two moves can lock disjoint rows
# and still close a cycle together. Every write that validates a tree therefore takes that tree's transaction-scoped
# advisory lock FIRST, before reading anything of the tree, and holds it until commit.
# Lock order: the tree lock first, then any row locks — never the other way round, or two requests can deadlock.
# The two keys are fixed constants (never Python's hash(), which changes per process); PostgreSQL keeps the
# two-integer advisory keys apart from single bigint ones.
TREE_LOCK_NAMESPACE = 20306  # "OR" — organisation
POSITION_TREE = 1
UNIT_TREE = 2


def lock_tree(tree):
    """Takes the advisory lock of one tree (POSITION_TREE or UNIT_TREE) for the rest of the current transaction.

    Only meaningful inside transaction.atomic() — outside it the lock would be released at once. And only under READ
    COMMITTED: each statement after the lock then sees what the previous holder committed; under REPEATABLE READ or
    SERIALIZABLE the transaction keeps reading a snapshot taken before the lock, which defeats it."""
    if not connection.in_atomic_block:
        raise RuntimeError("lock_tree() must run inside transaction.atomic(); outside it the lock is released at once.")
    with connection.cursor() as cursor:
        cursor.execute("SELECT current_setting('transaction_isolation')")
        isolation = cursor.fetchone()[0]
        if isolation != "read committed":
            raise ImproperlyConfigured(
                f"Organisation tree locks need READ COMMITTED isolation; this transaction runs {isolation!r}."
            )
        cursor.execute("SELECT pg_advisory_xact_lock(%s, %s)", [TREE_LOCK_NAMESPACE, tree])


def save_position(*, position, actor=None, request=None):
    """The one validated save for a Position, new or existing (Admin's form instance or a service-built one): takes
    the position tree lock, re-reads the parent and unit under it (a cached copy may predate a change committed by the
    request that held the lock before), validates, saves once and records one CREATE or UPDATE event."""
    with transaction.atomic():
        lock_tree(POSITION_TREE)
        is_create = position.pk is None
        stored = None
        if not is_create:
            # Locks the row — the one assign_position() locks too — and keeps what it held before this save
            stored = Position.objects.select_for_update().get(pk=position.pk)
        # Validate against locked/fresh rows, not stale caller-supplied ones (e.g. a unit deactivated or archived, or a
        # parent moved, since it was loaded)
        if position.unit_id is not None:
            position.unit = OrganisationUnit.objects.select_for_update().get(pk=position.unit_id)
        if position.parent_id is not None:
            position.parent = Position.objects.select_for_update().get(pk=position.parent_id)
        position.full_clean()
        changes = None
        if stored is not None:
            _check_position_against_assignments(stored, position)
            if stored.allows_multiple_holders != position.allows_multiple_holders:
                changes = {
                    "allows_multiple_holders": {"old": stored.allows_multiple_holders, "new": position.allows_multiple_holders}
                }
        position.save()
        if changes:
            _realign_single_holder(position)
        record_event(
            AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE,
            actor=actor, target=position, request=request, changes=changes,
        )
        return position


def _live_assignments(position):
    """The position's assignments that still matter — active, current or future — locked (after the position's row)."""
    today = timezone.localdate()
    return list(
        PositionAssignment.objects.select_for_update()
        .filter(position_id=position.pk, is_active=True)
        .filter(Q(end_date__isnull=True) | Q(end_date__gte=today))
    )


def _check_position_against_assignments(stored, position):
    """A change to a position may not leave a current or future assignment of it at odds with it. Ended and cancelled
    assignments are history and keep what they recorded."""
    moving = position.unit_id is not None and position.unit_id != stored.unit_id
    to_multi = position.allows_multiple_holders and not stored.allows_multiple_holders
    to_single = stored.allows_multiple_holders and not position.allows_multiple_holders
    if not (moving or to_multi or to_single):
        return
    live = _live_assignments(stored)
    if moving and any(assignment.organisation_unit_id != position.unit_id for assignment in live):
        raise ValidationError(
            {"unit": _("This position has current or future assignments in another unit; end or cancel them first.")}
        )
    if to_multi and any(assignment.assignment_type == PositionAssignment.Type.ACTING for assignment in live):
        raise ValidationError(
            {"allows_multiple_holders": _("This position has current or future acting holders; end or cancel them first.")}
        )
    if to_single:
        regular = [assignment for assignment in live if assignment.assignment_type == PositionAssignment.Type.REGULAR]
        for index, first in enumerate(regular):
            for second in regular[index + 1:]:
                if first.organisation_unit_id == second.organisation_unit_id and _overlaps(
                    first.start_date, first.end_date, second.start_date, second.end_date
                ):
                    raise ValidationError(
                        {"allows_multiple_holders": _(
                            "This position has overlapping current or future holders in one unit; end or cancel all but one first."
                        )}
                    )


def _realign_single_holder(position):
    # Current and future assignments follow the position; ended ones keep the rule they were made under
    for assignment in _live_assignments(position):
        assignment.single_holder = not position.allows_multiple_holders
        assignment.save(update_fields=["single_holder", "updated_at"])


def create_position(
    *,
    code,
    name_en=None,
    name_ar=None,
    kind=None,
    unit=None,
    parent=None,
    authority_rank=0,
    sort_order=0,
    is_leadership=False,
    is_active=True,
    actor=None,
    request=None,
):
    """kind/unit stay optional here, like the model fields — a general position with no place in the tree is still valid in this phase."""
    position = Position(
        kind=kind,
        unit=unit,
        parent=parent,
        name_en=name_en,
        name_ar=name_ar,
        code=code,
        authority_rank=authority_rank,
        sort_order=sort_order,
        is_leadership=is_leadership,
        is_active=is_active,
    )
    return save_position(position=position, actor=actor, request=request)


def update_position(*, position, actor=None, request=None):
    """Validated save for any Position edit, including unit/parent changes."""
    return save_position(position=position, actor=actor, request=request)


def create_unit(
    *,
    structure_version,
    unit_type,
    name_en,
    name_ar,
    code,
    parent=None,
    predecessor=None,
    actor=None,
    request=None,
):
    with transaction.atomic():
        # The unit tree lock first: clean() reads the new parent's ancestor chain (active units only)
        lock_tree(UNIT_TREE)
        if parent is not None:
            # Re-bind to the freshly locked row so clean() validates against current state, not a stale caller-supplied instance.
            parent = OrganisationUnit.objects.select_for_update().get(pk=parent.pk)
        unit = OrganisationUnit(
            structure_version=structure_version,
            unit_type=unit_type,
            parent=parent,
            predecessor=predecessor,
            name_en=name_en,
            name_ar=name_ar,
            code=code,
        )
        unit.full_clean()
        unit.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=unit, request=request)
        return unit


def update_unit(*, unit, actor=None, request=None):
    """Generic validated save for non-structural field edits (name, code, unit_type, predecessor, re-activation),
    validated against the tree under the unit tree lock. It never moves a unit: a parent different from the stored one
    is refused — moving is move_unit()'s alone, where the move is authorized."""
    with transaction.atomic():
        # The unit tree lock first: clean() follows the parent's ancestor chain (cycles, inactive ancestors)
        lock_tree(UNIT_TREE)
        if unit.pk is not None:
            stored_parent = OrganisationUnit.objects.filter(pk=unit.pk).values_list("parent_id", flat=True).first()
            if stored_parent != unit.parent_id:
                raise ValidationError({"parent": _("A unit is moved through move_unit() only, never by an edit.")})
        if unit.parent_id is not None:
            # Re-read under the lock: a parent loaded before it may carry an ancestor chain cached before a move the
            # previous lock holder committed
            unit.parent = OrganisationUnit.objects.select_for_update().get(pk=unit.parent_id)
        unit.full_clean()
        unit.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=unit, request=request)
        return unit


MOVE_UNIT = "organisation.move_unit"


def move_unit(*, unit, new_parent, actor, request=None):
    """Moves `unit` under `new_parent`. A person needs 'organisation.move_unit' from one grant covering both places:
    the old parent and the new one — the structure version itself where there is no parent, which only an
    organisation-wide grant covers (apps.authorization.engine; an active superuser passes once the code exists and is
    active). Covering the moved unit is not enough: a grant on a college must not carry the college elsewhere. A
    SystemActor is an explicit system operation and is not checked. No actor is a programming error."""
    from apps.authorization import engine  # the engine imports this module (effective_assignments)

    if actor is None:
        raise ImproperlyConfigured("move_unit() needs an explicit actor (a user, or a SystemActor).")
    with transaction.atomic():
        # The unit tree lock before any row lock: locking just this unit and its new parent would let two moves on
        # disjoint rows close a cycle together
        lock_tree(UNIT_TREE)
        locked = OrganisationUnit.objects.select_for_update().get(pk=unit.pk)
        if new_parent is not None:
            # Same reasoning as create_unit(): use the locked/fresh copy, not the caller's possibly-stale object.
            new_parent = OrganisationUnit.objects.select_for_update().get(pk=new_parent.pk)
        if not isinstance(actor, SystemActor):
            # Decided on the rows as locked — the old parent and the new one (the version for a root) — then on the
            # actor's own rows (lock=True): a demotion or revocation committing meanwhile is waited for and seen. A
            # refusal raises PermissionDenied and the transaction saves nothing; its AUTHZ_DECISION record is written
            # in this transaction and goes with its rollback
            old_place = locked.parent or locked.structure_version
            new_place = new_parent or locked.structure_version
            engine.require(actor, MOVE_UNIT, old_place, after=new_place, request=request, lock=True)
        locked.parent = new_parent
        locked.full_clean()
        locked.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request)
        return locked


def deactivate_unit(*, unit, actor=None, request=None):
    with transaction.atomic():
        locked = OrganisationUnit.objects.select_for_update().get(pk=unit.pk)
        locked.is_active = False
        locked.full_clean()
        locked.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request)
        return locked


# Structure versions -------------------------------------------------------------------------------------------------
#
# Activating a version archives the organisation's active one: every grant anchored in the old structure stops reaching
# live resources. Until it is delegated, it is an active superuser's (or a SystemActor's), decided in the service on the
# account as the database holds it now, under its lock — never only by what the Admin page offers. A refusal is
# recorded (AUTHZ_DECISION, organisation.activate_structureversion) once the transaction that was activating has rolled
# back: inside it, the record would be rolled back with the activation.

ACTIVATE_STRUCTURE_VERSION = "organisation.activate_structureversion"
ACTIVATION_ACTOR_MESSAGE = _("Only an active superuser can activate a structure version.")
SUPERUSER_ONLY = "SUPERUSER_ONLY"  # a refusal's reason: an operation not delegated yet

_deciding = ContextVar("organisation_deciding", default=False)


class OperationRefused(PermissionDenied):
    """A refusal to record once everything the refused operation wrote has rolled back (deciding_block())."""

    def __init__(self, message, code, reason, target=None):
        super().__init__(message)
        self.code, self.reason, self.target = code, reason, target

    def record(self, actor, request=None):
        from apps.authorization import engine  # the engine imports this module

        user = actor if not isinstance(actor, SystemActor) else None
        try:
            engine.deny(user, engine.Decision(False, self.code, self.reason), resource=self.target, request=request)
        except PermissionDenied:
            pass


@contextmanager
def deciding_block(actor, request):
    """transaction.atomic() whose OperationRefused is recorded after the block has rolled back, then raised again.
    Nested in another deciding block, the refusal is left to the outer one: a caller that wraps a service in a
    transaction of its own (an Admin form) opens it with this, not transaction.atomic()."""
    if _deciding.get():
        with transaction.atomic():
            yield
        return
    token = _deciding.set(True)
    try:
        with transaction.atomic():
            yield
    except OperationRefused as refused:
        refused.record(actor, request)
        raise
    finally:
        _deciding.reset(token)


def _lock_superuser_actor(actor, code, message, target):
    """Locks the acting account's row and refuses anyone but an active superuser (as the database holds it now) or a
    SystemActor. No actor is a programming error."""
    if actor is None:
        raise ImproperlyConfigured("This operation needs an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    allowed = get_user_model().objects.select_for_update().filter(pk=actor.pk, is_active=True, is_superuser=True)
    if not list(allowed.values_list("pk", flat=True)):
        raise OperationRefused(message, code, SUPERUSER_ONLY, target)


def activate_structure_version(*, version, effective_from=None, actor, request=None):
    """Archives the organisation's current active version (if any) and activates `version` in its place; never touches
    units — old and new versions each keep their own. An active superuser's or a SystemActor's (see above).

    Activations of one organisation run one after another: its row is locked first, so a second activation waits,
    then archives the version the first one activated instead of missing it (or both activating at once)."""
    with deciding_block(actor, request):
        organisation_id = OrganisationStructureVersion.objects.values_list("organisation_id", flat=True).get(pk=version.pk)
        Organisation.objects.select_for_update().filter(pk=organisation_id).values_list("pk", flat=True).first()
        _lock_superuser_actor(actor, ACTIVATE_STRUCTURE_VERSION, ACTIVATION_ACTOR_MESSAGE, version)
        close_date = effective_from or timezone.now().date()
        currently_active = (
            OrganisationStructureVersion.objects.select_for_update()
            .filter(organisation_id=organisation_id, is_active=True)
            .exclude(pk=version.pk)
            .first()
        )
        if currently_active is not None:
            currently_active.is_active = False
            currently_active.effective_to = close_date
            currently_active.full_clean()
            currently_active.save()
            record_event(AuditLog.Action.UPDATE, actor=actor, target=currently_active, request=request)

        locked_version = OrganisationStructureVersion.objects.select_for_update().get(pk=version.pk)
        locked_version.is_active = True
        if effective_from is not None:
            locked_version.effective_from = effective_from
        locked_version.full_clean()
        locked_version.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked_version, request=request)
        return locked_version


VERSION_FIELDS = ("organisation", "name_en", "name_ar", "effective_from")


def save_structure_version(*, version, actor=None, request=None):
    """The one validated, audited save of a structure version's own fields, new or existing (never its activation or
    archiving: activate_structure_version()). Decided on the stored row, locked: an archived version is immutable
    (OrganisationStructureVersion.clean()) and an existing one never changes organisation. Records CREATE, or UPDATE
    with what changed (nothing changed: nothing recorded)."""
    with transaction.atomic():
        stored = None
        if version.pk is not None:
            stored = OrganisationStructureVersion.objects.select_for_update().get(pk=version.pk)
            if stored.organisation_id != version.organisation_id:
                raise ValidationError({"organisation": _("A structure version stays with its organisation.")})
            # Activation and archiving are never this save's: the stored state is kept whatever the caller holds
            version.is_active, version.effective_to = stored.is_active, stored.effective_to
        version.full_clean()
        if stored is None:
            version.save()
            record_event(AuditLog.Action.CREATE, actor=actor, target=version, request=request,
                         changes={name: _audit_value(getattr(version, _attname(name))) for name in VERSION_FIELDS})
            return version
        changes = {}
        for name in VERSION_FIELDS:
            old, new = getattr(stored, _attname(name)), getattr(version, _attname(name))
            if old != new:
                changes[name] = {"old": _audit_value(old), "new": _audit_value(new)}
        if changes:
            version.save()
            record_event(AuditLog.Action.UPDATE, actor=actor, target=version, request=request, changes=changes)
        return version


def _attname(name):
    return "organisation_id" if name == "organisation" else name


def _audit_value(value):
    return value.isoformat() if hasattr(value, "isoformat") else value


def _require_active_superuser(actor, message):
    if actor is None or not (actor.is_active and actor.is_superuser):
        raise PermissionDenied(message)


def _lock_open_version(version_id, message):
    """Locks the structure version so it cannot be archived mid-deletion, and refuses an archived one: its units and
    positions are the historical record."""
    version = OrganisationStructureVersion.objects.select_for_update().get(pk=version_id)
    if version.effective_to is not None:
        raise ValidationError(message)


def _delete_audited(instance, *, actor, request, changes):
    """The DELETE event is written first, so it keeps the row's id; a row still referenced (children, positions,
    successors — all PROTECT) is refused and the transaction drops the event with it."""
    record_event(AuditLog.Action.DELETE, actor=actor, target=instance, request=request, changes=changes)
    try:
        instance.delete()
    except ProtectedError as error:
        names = ", ".join(sorted({str(obj) for obj in error.protected_objects}))
        raise ValidationError(
            _("'%(name)s' cannot be deleted while other records still refer to it: %(refs)s.")
            % {"name": instance, "refs": names}
        ) from error


def delete_unit(*, unit, actor, request=None):
    """Hard deletion — an active superuser only, never inside an archived structure version, never while children,
    positions or successor units still refer to it. Deactivating (deactivate_unit()) is the normal way to retire a unit."""
    _require_active_superuser(actor, _("Only an active superuser can permanently delete organisation units."))
    with transaction.atomic():
        locked = OrganisationUnit.objects.select_for_update().get(pk=unit.pk)
        _lock_open_version(
            locked.structure_version_id, _("Units of an archived structure version cannot be deleted.")
        )
        _delete_audited(
            locked, actor=actor, request=request,
            changes={
                "structure_version": locked.structure_version_id,
                "parent": locked.parent_id,
                "unit_type": locked.unit_type_id,
                "predecessor": locked.predecessor_id,
                "code": locked.code,
                "name_en": locked.name_en,
                "name_ar": locked.name_ar,
                "is_active": locked.is_active,
            },
        )


def delete_position(*, position, actor, request=None):
    """Hard deletion — an active superuser only, never for a position placed in an archived structure version's unit,
    never while positions still report to it. Deactivating is the normal way to retire a position."""
    _require_active_superuser(actor, _("Only an active superuser can permanently delete positions."))
    with transaction.atomic():
        locked = Position.objects.select_for_update().get(pk=position.pk)
        if locked.unit_id is not None:
            _lock_open_version(
                OrganisationUnit.objects.values_list("structure_version_id", flat=True).get(pk=locked.unit_id),
                _("Positions in an archived structure version cannot be deleted."),
            )
        _delete_audited(
            locked, actor=actor, request=request,
            changes={
                "code": locked.code,
                "name_en": locked.name_en,
                "name_ar": locked.name_ar,
                "kind": locked.kind_id,
                "unit": locked.unit_id,
                "parent": locked.parent_id,
                "is_active": locked.is_active,
            },
        )


def record_lookup_save(*, instance, is_create, actor=None, request=None):
    """Thin audit wrapper for Organisation/OrganisationUnitType/PositionKind — instance is already saved by the time this runs. (Position's Admin save goes through save_position() instead.)"""
    record_event(
        AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE,
        actor=actor,
        target=instance,
        request=request,
    )


# Position assignments ----------------------------------------------------------------------------------------------
# Lock order, as for every organisation write: the unit tree, then the acting account's row, then the position's row,
# then the seat's assignment rows. Every rule that reads other rows — overlaps, liveness, archived versions — is decided
# under them, so two requests can never both take a single-holder seat.
#
# Until the authorization engine exists, giving, changing, ending and cancelling an assignment is for an active
# superuser or a SystemActor (the rule account privileges follow); nobody manages an assignment of their own profile,
# a superuser included.

ASSIGNMENT_ACTOR_MESSAGE = _("Only an active superuser can manage position assignments.")
SELF_ASSIGNMENT_MESSAGE = _("Nobody can give or manage a position assignment of their own.")
_KEEP = object()


def _overlaps(start, end, other_start, other_end):
    # Inclusive dates; an empty end is open-ended
    return (other_end is None or start <= other_end) and (end is None or other_start <= end)


def _lock_assignment_actor(actor):
    if actor is None:
        raise ImproperlyConfigured("Position assignment changes need an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    # Read and locked again: an account demoted by a request that committed just before acts no more
    allowed = get_user_model().objects.select_for_update().filter(pk=actor.pk, is_active=True, is_superuser=True)
    if not list(allowed.values_list("pk", flat=True)):
        raise PermissionDenied(ASSIGNMENT_ACTOR_MESSAGE)


def _lock_acting_account(actor):
    """The acting person's account and profile rows, locked — before the position's row, in the order the engine and
    the authorization services use (account, then profile). A SystemActor has none; no actor is a programming error."""
    if actor is None:
        raise ImproperlyConfigured("Position assignment changes need an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    list(get_user_model().objects.select_for_update().filter(pk=actor.pk).values_list("pk", flat=True))
    list(Profile.objects.select_for_update().filter(user_id=actor.pk).values_list("pk", flat=True))


# The engine's refusals for the seat itself — no unit, an unknown unit, a unit not the position's own, an inactive
# position, unit or chain, an archived version, a requested type or dates no assignment can hold. Only those
# _may_see_seat_errors() allows (an active superuser, or a grant covering the unit asked for) then reach the seat's own
# checks and their precise errors; anyone else gets the bare refusal
SEAT_STATE_REASONS = frozenset({
    "UNRESOLVABLE_RESOURCE", "SEAT_MISMATCH", "INACTIVE_POSITION", "INACTIVE_UNIT", "INACTIVE_STRUCTURE_VERSION",
    "INVALID_ASSIGNMENT",  # an unknown type or wrong dates: the assignment's own validation says which
})


def _may_see_seat_errors(engine, actor, requested_unit):
    """Whether the seat's own errors may be shown to `actor`: an active superuser (the account's row is already locked
    by _lock_acting_account), or a person a grant of the code covers at the unit asked for — no unit, or one that does
    not exist, is covered by nobody but a GLOBAL grant."""
    if get_user_model().objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists():
        return True
    return engine.authorize(actor, engine.ASSIGN_POSITION, requested_unit, lock=True).allowed


def _lock_position(position_id):
    # The row save_position() locks too: an assignment and a change to its position are serialized
    return Position.objects.select_for_update().get(pk=position_id)


def _refuse_own(actor, profile_id):
    if not isinstance(actor, SystemActor) and Profile.objects.filter(pk=profile_id, user_id=actor.pk).exists():
        raise PermissionDenied(SELF_ASSIGNMENT_MESSAGE)


def _refuse_archived(unit):
    if unit.structure_version.effective_to is not None:
        raise ValidationError(_("Assignments in an archived structure version are history and cannot be changed."))


def check_assignment_conflicts(assignment, *, lock=False):
    """The seat's overlap rules for `assignment` as it would be saved: one person never holds one seat twice at once;
    on a single-holder seat, REGULAR periods do not overlap each other, nor ACTING ones. Forms call it to report early;
    the services call it again with lock=True, after the position's row."""
    others = PositionAssignment.objects.filter(
        position_id=assignment.position_id, organisation_unit_id=assignment.organisation_unit_id, is_active=True
    ).exclude(pk=assignment.pk)
    if lock:
        others = others.select_for_update()
    for other in others:
        if not _overlaps(assignment.start_date, assignment.end_date, other.start_date, other.end_date):
            continue
        if other.profile_id == assignment.profile_id:
            raise ValidationError(_("This person already holds this position in this unit during part of that period."))
        if assignment.single_holder and other.assignment_type == assignment.assignment_type:
            raise ValidationError(
                _("This position already has a %(type)s holder in this unit during part of that period.")
                % {"type": other.get_assignment_type_display()}
            )


def _snapshot(assignment):
    return {
        "profile": assignment.profile_id,
        "position": assignment.position_id,
        "organisation_unit": assignment.organisation_unit_id,
        "assignment_type": assignment.assignment_type,
        "start_date": assignment.start_date.isoformat(),
        "end_date": assignment.end_date.isoformat() if assignment.end_date else None,
    }


def _save_assignment(assignment, **kwargs):
    # The partial unique constraints are the backstop for what the lock already decided
    try:
        with transaction.atomic():
            assignment.save(**kwargs)
    except IntegrityError as error:
        raise ValidationError(_("This assignment conflicts with another one on the same seat.")) from error


def assign_position(
    *, actor, profile, position, start_date, organisation_unit=None,
    assignment_type=PositionAssignment.Type.REGULAR, end_date=None, request=None,
):
    """Gives `profile` the position at its seat from start_date (a future date allowed) to end_date (empty: open).

    A person needs apps.authorization.engine.can_assign_position(): never to themselves, a superuser included; the code
    'organisation.assign_position' existing and active (for a superuser too); otherwise one grant covering the seat
    and every scope the position confers there, held through a position ranked at least as high when it comes from
    one. A SystemActor is an explicit system operation and is not checked; no actor is a programming error.

    Locks: the unit tree, the acting account and profile, the position, then the seat's assignments. The decision is
    taken first, on the locked rows, so a person it refuses learns nothing of the seat — not whether the unit exists,
    is inactive or archived, nor anything the seat's own rules would say. Refused for the seat's state alone, an
    active superuser — or a person one of whose grants of the code covers the unit asked for — goes on to the seat's
    checks for their precise ValidationError. A refusal raises PermissionDenied before anything is saved; its
    AUTHZ_DECISION record goes with the rollback."""
    from apps.authorization import engine  # the engine imports this module (effective_assignments)

    with transaction.atomic():
        lock_tree(UNIT_TREE)
        _lock_acting_account(actor)
        locked_position = _lock_position(position.pk)
        if not isinstance(actor, SystemActor):
            # The requested values as they will be saved: the conditions read these, never the model's defaults
            decision = engine.can_assign_position(
                actor, profile, locked_position, organisation_unit, assignment_type=assignment_type,
                start_date=start_date, end_date=end_date, lock=True,
            )
            if not decision and not (
                decision.reason in SEAT_STATE_REASONS
                and _may_see_seat_errors(engine, actor, organisation_unit or locked_position.unit)
            ):
                engine.deny(actor, decision, resource=locked_position, request=request)
        unit_id = organisation_unit.pk if organisation_unit is not None else locked_position.unit_id
        if unit_id is None:
            raise ValidationError({"organisation_unit": _("A position with no unit needs the unit the assignment is in.")})
        unit = OrganisationUnit.objects.select_related("structure_version").filter(pk=unit_id).first()
        if unit is None:
            raise ValidationError({"organisation_unit": _("This unit does not exist.")})
        _refuse_own(actor, profile.pk)
        _refuse_archived(unit)
        if not locked_position.is_active:
            raise ValidationError({"position": _("An inactive position cannot be assigned.")})
        blocker = _first_inactive_in_chain(unit)
        if blocker is not None:
            raise ValidationError(
                {"organisation_unit": _("Unit '%(unit)s' in this unit's chain is inactive.") % {"unit": blocker}}
            )
        assignment = PositionAssignment(
            profile_id=profile.pk, position=locked_position, organisation_unit=unit, assignment_type=assignment_type,
            start_date=start_date, end_date=end_date, single_holder=not locked_position.allows_multiple_holders,
        )
        assignment.full_clean()
        check_assignment_conflicts(assignment, lock=True)
        _save_assignment(assignment)
        record_event(AuditLog.Action.CREATE, actor=actor, target=assignment, request=request, changes=_snapshot(assignment))
        return assignment


def _locked_assignment(actor, assignment):
    lock_tree(UNIT_TREE)
    _lock_assignment_actor(actor)
    _lock_position(assignment.position_id)
    locked = (
        PositionAssignment.objects.select_for_update()
        .select_related("position", "organisation_unit__structure_version")
        .get(pk=assignment.pk)
    )
    _refuse_own(actor, locked.profile_id)
    if not locked.is_active:
        raise ValidationError(_("A cancelled assignment cannot be changed."))
    _refuse_archived(locked.organisation_unit)
    return locked


def _change_dates(*, actor, assignment, request, start_date=_KEEP, end_date=_KEEP, ending=False):
    with transaction.atomic():
        locked = _locked_assignment(actor, assignment)
        # Ending only ever brings the end forward, decided on the locked row
        if ending and locked.end_date is not None and locked.end_date <= end_date:
            raise ValidationError(
                {"end_date": _("This assignment already ends on %(date)s.") % {"date": locked.end_date.isoformat()}}
            )
        changes = {}
        for name, value in (("start_date", start_date), ("end_date", end_date)):
            if value is not _KEEP and getattr(locked, name) != value:
                old = getattr(locked, name)
                changes[name] = {"old": old.isoformat() if old else None, "new": value.isoformat() if value else None}
                setattr(locked, name, value)
        if not changes:
            return locked
        locked.full_clean()
        check_assignment_conflicts(locked, lock=True)
        _save_assignment(locked, update_fields=[*changes, "updated_at"])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes=changes)
        return locked


def update_assignment(*, actor, assignment, start_date=_KEEP, end_date=_KEEP, request=None):
    """Changes an assignment's period (end_date=None reopens it). Who, which position and seat, and the type are fixed:
    to change them, end or cancel the assignment and give a new one."""
    return _change_dates(actor=actor, assignment=assignment, request=request, start_date=start_date, end_date=end_date)


def end_assignment(*, actor, assignment, end_date=None, request=None):
    """Ends an assignment on end_date (today by default; a future date schedules the end). It stays as history."""
    return _change_dates(
        actor=actor, assignment=assignment, request=request, end_date=end_date or timezone.localdate(), ending=True
    )


def cancel_assignment(*, actor, assignment, reason, request=None):
    """Cancels an assignment recorded in error: it never counts from then on, and is kept with its reason."""
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"cancellation_reason": _("A cancellation needs its reason.")})
    with transaction.atomic():
        locked = _locked_assignment(actor, assignment)
        locked.is_active = False
        locked.cancelled_at = timezone.now()
        locked.cancellation_reason = reason
        locked.full_clean()
        locked.save(update_fields=["is_active", "cancelled_at", "cancellation_reason", "updated_at"])
        record_event(
            AuditLog.Action.SOFT_DELETE, actor=actor, target=locked, request=request,
            changes={"is_active": {"old": True, "new": False}, "cancellation_reason": reason},
        )
        return locked


def _in_period(as_of):
    return Q(is_active=True, start_date__lte=as_of) & (Q(end_date__isnull=True) | Q(end_date__gte=as_of))


def effective_assignments(profile, as_of=None):
    """The assignments `profile` holds on `as_of` (today by default): active, in period, and — on a single-holder seat —
    a REGULAR one only while no ACTING one covers that same seat. An ACTING holder elsewhere, or the person's other
    seats, are never affected. Whether a held assignment grants anything (a live unit, an active position) is the
    authorization engine's to decide."""
    as_of = as_of or timezone.localdate()
    held = list(
        PositionAssignment.objects.filter(_in_period(as_of), profile_id=profile.pk)
        .select_related("position", "organisation_unit")
    )
    seats = {
        (assignment.position_id, assignment.organisation_unit_id)
        for assignment in held
        if assignment.assignment_type == PositionAssignment.Type.REGULAR and assignment.single_holder
    }
    if not seats:
        return held
    acting = set(
        PositionAssignment.objects.filter(_in_period(as_of), assignment_type=PositionAssignment.Type.ACTING)
        .filter(reduce(or_, (Q(position_id=position_id, organisation_unit_id=unit_id) for position_id, unit_id in seats)))
        .values_list("position_id", "organisation_unit_id")
    )
    return [
        assignment for assignment in held
        if not (
            assignment.assignment_type == PositionAssignment.Type.REGULAR
            and (assignment.position_id, assignment.organisation_unit_id) in acting
        )
    ]


def seat_holders(position, organisation_unit, as_of=None):
    """Who holds the seat on `as_of`: its ACTING holder if one is in period, otherwise its REGULAR holder(s)."""
    as_of = as_of or timezone.localdate()
    current = list(
        PositionAssignment.objects.filter(_in_period(as_of), position_id=position.pk, organisation_unit_id=organisation_unit.pk)
        .select_related("profile")
    )
    acting = [assignment for assignment in current if assignment.assignment_type == PositionAssignment.Type.ACTING]
    return acting or current
