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

from .models import Organisation, OrganisationStructureVersion, OrganisationUnit, Position, PositionAssignment, UnitMembership
from .models.unit import first_inactive_in_chain


TREE_LOCK_NAMESPACE = 20306
POSITION_TREE = 1
UNIT_TREE = 2


def lock_tree(tree):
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
    with transaction.atomic():
        lock_tree(POSITION_TREE)
        is_create = position.pk is None
        stored = None
        if not is_create:
            stored = Position.objects.select_for_update().get(pk=position.pk)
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
    today = timezone.localdate()
    return list(
        PositionAssignment.objects.select_for_update()
        .filter(position_id=position.pk, is_active=True)
        .filter(Q(end_date__isnull=True) | Q(end_date__gte=today))
    )


def _check_position_against_assignments(stored, position):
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
        lock_tree(UNIT_TREE)
        if parent is not None:
            parent = OrganisationUnit.objects.select_for_update().get(pk=parent.pk)
        unit = OrganisationUnit(
            structure_version=structure_version,
            unit_type=unit_type,
            parent=parent,
            predecessor=predecessor,
            name_en=name_en,
            name_ar=name_ar,
            code=code,
            sort_order=_next_sort_order(structure_version.pk, parent and parent.pk),
        )
        unit.full_clean()
        unit.save()
        record_event(AuditLog.Action.CREATE, actor=actor, target=unit, request=request)
        return unit


def update_unit(*, unit, actor=None, request=None):
    with transaction.atomic():
        lock_tree(UNIT_TREE)
        if unit.pk is not None:
            stored_parent = OrganisationUnit.objects.filter(pk=unit.pk).values_list("parent_id", flat=True).first()
            if stored_parent != unit.parent_id:
                raise ValidationError({"parent": _("A unit is moved through move_unit() only, never by an edit.")})
        if unit.parent_id is not None:
            unit.parent = OrganisationUnit.objects.select_for_update().get(pk=unit.parent_id)
        unit.full_clean()
        unit.save()
        record_event(AuditLog.Action.UPDATE, actor=actor, target=unit, request=request)
        return unit


MOVE_UNIT = "organisation.move_unit"


def move_unit(*, unit, new_parent, actor, request=None):
    from apps.authorization import engine

    if actor is None:
        raise ImproperlyConfigured("move_unit() needs an explicit actor (a user, or a SystemActor).")
    with transaction.atomic():
        lock_tree(UNIT_TREE)
        locked = OrganisationUnit.objects.select_for_update().get(pk=unit.pk)
        if new_parent is not None:
            new_parent = OrganisationUnit.objects.select_for_update().get(pk=new_parent.pk)
        if not isinstance(actor, SystemActor):
            old_place = locked.parent or locked.structure_version
            new_place = new_parent or locked.structure_version
            engine.require(actor, MOVE_UNIT, old_place, after=new_place, request=request, lock=True)
        if locked.parent_id != (new_parent and new_parent.pk):
            locked.sort_order = _next_sort_order(locked.structure_version_id, new_parent and new_parent.pk)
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


ACTIVATE_STRUCTURE_VERSION = "organisation.activate_structureversion"
ACTIVATION_ACTOR_MESSAGE = _("Only an active superuser can activate a structure version.")
SUPERUSER_ONLY = "SUPERUSER_ONLY"

_deciding = ContextVar("organisation_deciding", default=False)


class OperationRefused(PermissionDenied):

    def __init__(self, message, code, reason, target=None):
        super().__init__(message)
        self.code, self.reason, self.target = code, reason, target

    def record(self, actor, request=None):
        from apps.authorization import engine

        user = actor if not isinstance(actor, SystemActor) else None
        try:
            engine.deny(user, engine.Decision(False, self.code, self.reason), resource=self.target, request=request)
        except PermissionDenied:
            pass


@contextmanager
def deciding_block(actor, request):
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
    if actor is None:
        raise ImproperlyConfigured("This operation needs an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    allowed = get_user_model().objects.select_for_update().filter(pk=actor.pk, is_active=True, is_superuser=True)
    if not list(allowed.values_list("pk", flat=True)):
        raise OperationRefused(message, code, SUPERUSER_ONLY, target)


def activate_structure_version(*, version, effective_from=None, actor, request=None):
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
    with transaction.atomic():
        stored = None
        if version.pk is not None:
            stored = OrganisationStructureVersion.objects.select_for_update().get(pk=version.pk)
            if stored.organisation_id != version.organisation_id:
                raise ValidationError({"organisation": _("A structure version stays with its organisation.")})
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


def _next_sort_order(version_id, parent_id):
    """الوحدة الجديدة أو المنقولة تأتي آخر إخوتها."""
    last = (
        OrganisationUnit.objects.filter(structure_version_id=version_id, parent_id=parent_id)
        .order_by("-sort_order").values_list("sort_order", flat=True).first()
    )
    return (last or 0) + 10


def reorder_unit(*, unit, index, actor, request=None):
    """ينقل الوحدة إلى الموضع index بين إخوتها (من الصفر)، ويعيد ترقيم الإخوة 10، 20، 30…"""
    _require_active_superuser(actor, _("Only an active superuser can reorder organisation units."))
    with transaction.atomic():
        lock_tree(UNIT_TREE)
        locked = OrganisationUnit.objects.select_for_update().get(pk=unit.pk)
        _lock_open_version(locked.structure_version_id, _("Units of an archived structure version cannot be reordered."))
        siblings = list(
            OrganisationUnit.objects.select_for_update()
            .filter(structure_version_id=locked.structure_version_id, parent_id=locked.parent_id)
            .exclude(pk=locked.pk).order_by("sort_order", "pk")
        )
        siblings.insert(max(0, min(index, len(siblings))), locked)
        old = locked.sort_order
        for position, sibling in enumerate(siblings, start=1):
            if sibling.sort_order != position * 10:
                OrganisationUnit.objects.filter(pk=sibling.pk).update(sort_order=position * 10)
        locked.refresh_from_db()
        if locked.sort_order != old:
            record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request,
                         changes={"sort_order": {"old": old, "new": locked.sort_order}})
        return locked


def _require_active_superuser(actor, message):
    if actor is None or not (actor.is_active and actor.is_superuser):
        raise PermissionDenied(message)


def _lock_open_version(version_id, message):
    version = OrganisationStructureVersion.objects.select_for_update().get(pk=version_id)
    if version.effective_to is not None:
        raise ValidationError(message)


def _delete_audited(instance, *, actor, request, changes):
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
    record_event(
        AuditLog.Action.CREATE if is_create else AuditLog.Action.UPDATE,
        actor=actor,
        target=instance,
        request=request,
    )


ASSIGNMENT_ACTOR_MESSAGE = _("Only an active superuser can manage position assignments.")
SELF_ASSIGNMENT_MESSAGE = _("Nobody can give or manage a position assignment of their own.")
_KEEP = object()


def _overlaps(start, end, other_start, other_end):
    return (other_end is None or start <= other_end) and (end is None or other_start <= end)


def _lock_assignment_actor(actor):
    if actor is None:
        raise ImproperlyConfigured("Position assignment changes need an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    allowed = get_user_model().objects.select_for_update().filter(pk=actor.pk, is_active=True, is_superuser=True)
    if not list(allowed.values_list("pk", flat=True)):
        raise PermissionDenied(ASSIGNMENT_ACTOR_MESSAGE)


def _lock_acting_account(actor):
    if actor is None:
        raise ImproperlyConfigured("Position assignment changes need an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    list(get_user_model().objects.select_for_update().filter(pk=actor.pk).values_list("pk", flat=True))
    list(Profile.objects.select_for_update().filter(user_id=actor.pk).values_list("pk", flat=True))


SEAT_STATE_REASONS = frozenset({
    "UNRESOLVABLE_RESOURCE", "SEAT_MISMATCH", "INACTIVE_POSITION", "INACTIVE_UNIT", "INACTIVE_STRUCTURE_VERSION",
    "INVALID_ASSIGNMENT",
})


def _may_see_seat_errors(engine, actor, requested_unit):
    if get_user_model().objects.filter(pk=actor.pk, is_active=True, is_superuser=True).exists():
        return True
    return engine.authorize(actor, engine.ASSIGN_POSITION, requested_unit, lock=True).allowed


def _lock_position(position_id):
    return Position.objects.select_for_update().get(pk=position_id)


def _refuse_own(actor, profile_id):
    if not isinstance(actor, SystemActor) and Profile.objects.filter(pk=profile_id, user_id=actor.pk).exists():
        raise PermissionDenied(SELF_ASSIGNMENT_MESSAGE)


def _refuse_archived(unit):
    if unit.structure_version.effective_to is not None:
        raise ValidationError(_("Assignments in an archived structure version are history and cannot be changed."))


def check_assignment_conflicts(assignment, *, lock=False):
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


def _clean_waiver(waiver):
    waiver = waiver or {}
    return {"reason": (waiver.get("reason") or "").strip(), "reference": (waiver.get("reference") or "").strip()}


def check_membership_cover(assignment, *, waiver=None):
    """قاعدة الانتماء، بعد فحص صلاحية التكليف دائماً (فلا يعرف غير المخوّل شيئاً عن انتماء الشخص).

    - الأصالة: انتماء فعّال (غير ملغى) إلى وحدة التكليف نفسها، من أي نوع، يغطي فترة التكليف كاملة؛ وتُدمج الانتماءات
      المتتالية المتصلة.
    - الوكالة: كذلك، وإلا فهي وكالة من خارج الوحدة تتطلب سبباً ورقم أمر إداري غير فارغين.
    تُطبَّق على كل المسارات، ومنها SystemActor وأوامر الإعداد. تُعيد سجل الاستثناء الموثّق (للتدقيق) أو None."""
    from . import memberships

    if memberships.covers(assignment.profile_id, assignment.organisation_unit_id, assignment.start_date, assignment.end_date):
        return None
    if assignment.assignment_type == PositionAssignment.Type.ACTING:
        waiver = _clean_waiver(waiver)
        if waiver["reason"] and waiver["reference"]:
            return waiver
        raise ValidationError({"waiver_reason": _(
            "التكليف بالوكالة لشخص من خارج «%(unit)s» (أو لا يغطي انتماؤه إليها فترة التكليف) يتطلب سبباً ورقم الأمر الإداري."
        ) % {"unit": assignment.organisation_unit}})
    member = UnitMembership.objects.filter(
        profile_id=assignment.profile_id, organisation_unit_id=assignment.organisation_unit_id, is_active=True
    ).exists()
    if member:
        raise ValidationError({"profile": _(
            "انتماء هذا الشخص إلى «%(unit)s» لا يغطي فترة التكليف كاملة. عدّل تاريخ التكليف أو مدّد الانتماء أولاً."
        ) % {"unit": assignment.organisation_unit}})
    raise ValidationError({"profile": _(
        "لا يمكن التكليف بالأصالة: هذا الشخص ليس منتمياً إلى «%(unit)s». أضِف انتماءه إلى الوحدة أولاً "
        "(أساسياً أو تكليفاً إضافياً)، ثم كلّفه."
    ) % {"unit": assignment.organisation_unit}})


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
    try:
        with transaction.atomic():
            assignment.save(**kwargs)
    except IntegrityError as error:
        raise ValidationError(_("This assignment conflicts with another one on the same seat.")) from error


def assign_position(
    *, actor, profile, position, start_date, organisation_unit=None,
    assignment_type=PositionAssignment.Type.REGULAR, end_date=None, request=None, waiver=None,
):
    from apps.authorization import engine

    with transaction.atomic():
        lock_tree(UNIT_TREE)
        _lock_acting_account(actor)
        locked_position = _lock_position(position.pk)
        if not isinstance(actor, SystemActor):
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
        blocker = first_inactive_in_chain(unit)
        if blocker is not None:
            raise ValidationError(
                {"organisation_unit": _("Unit '%(unit)s' in this unit's chain is inactive.") % {"unit": blocker}}
            )
        assignment = PositionAssignment(
            profile_id=profile.pk, position=locked_position, organisation_unit=unit, assignment_type=assignment_type,
            start_date=start_date, end_date=end_date, single_holder=not locked_position.allows_multiple_holders,
        )
        from . import memberships

        memberships.lock_person(profile.pk)
        assignment.full_clean()
        external = check_membership_cover(assignment, waiver=waiver)
        check_assignment_conflicts(assignment, lock=True)
        _save_assignment(assignment)
        changes = _snapshot(assignment)
        if external:
            changes["external_acting"] = external
        record_event(AuditLog.Action.CREATE, actor=actor, target=assignment, request=request, changes=changes)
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


def _change_dates(*, actor, assignment, request, start_date=_KEEP, end_date=_KEEP, ending=False, waiver=None):
    from . import memberships

    with transaction.atomic():
        locked = _locked_assignment(actor, assignment)
        memberships.lock_person(locked.profile_id)
        before = (locked.start_date, locked.end_date)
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
        # تقصير الفترة لا يحتاج غطاءً جديداً؛ تمديدها أو تقديم بدايتها يُفحص كالتكليف الجديد.
        widened = locked.start_date < before[0] or (before[1] is not None and (locked.end_date is None or locked.end_date > before[1]))
        if widened:
            external = check_membership_cover(locked, waiver=waiver)
            if external:
                changes["external_acting"] = external
        check_assignment_conflicts(locked, lock=True)
        _save_assignment(locked, update_fields=[*(name for name in changes if name != "external_acting"), "updated_at"])
        record_event(AuditLog.Action.UPDATE, actor=actor, target=locked, request=request, changes=changes)
        return locked


def update_assignment(*, actor, assignment, start_date=_KEEP, end_date=_KEEP, request=None, waiver=None):
    return _change_dates(actor=actor, assignment=assignment, request=request, start_date=start_date, end_date=end_date,
                         waiver=waiver)


def end_assignment(*, actor, assignment, end_date=None, request=None):
    return _change_dates(
        actor=actor, assignment=assignment, request=request, end_date=end_date or timezone.localdate(), ending=True
    )


def cancel_assignment(*, actor, assignment, reason, request=None):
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


def in_period(as_of):
    return Q(is_active=True, start_date__lte=as_of) & (Q(end_date__isnull=True) | Q(end_date__gte=as_of))


def effective_assignments(profile, as_of=None):
    as_of = as_of or timezone.localdate()
    held = list(
        PositionAssignment.objects.filter(in_period(as_of), profile_id=profile.pk)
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
        PositionAssignment.objects.filter(in_period(as_of), assignment_type=PositionAssignment.Type.ACTING)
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
    as_of = as_of or timezone.localdate()
    current = list(
        PositionAssignment.objects.filter(in_period(as_of), position_id=position.pk, organisation_unit_id=organisation_unit.pk)
        .select_related("profile")
    )
    acting = [assignment for assignment in current if assignment.assignment_type == PositionAssignment.Type.ACTING]
    return acting or current
