import datetime
import logging
from dataclasses import dataclass, field

from django.contrib.auth import get_user_model
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import connection, transaction
from django.db.models import Model, Q
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.organisation.models import Position, PositionAssignment, PositionKind
from apps.organisation.services import effective_assignments
from core.system_actor import SystemActor

from . import conditions, targets
from .models import (
    POSITION_SCOPE_TYPES,
    Condition,
    Permission,
    PositionRole,
    Role,
    RoleAssignment,
    RolePermission,
    RolePermissionCondition,
    Scope,
)


logger = logging.getLogger(__name__)

SUPERUSER, ROLE_ASSIGNMENT, POSITION, POSITION_KIND = "SUPERUSER", "ROLE_ASSIGNMENT", "POSITION", "POSITION_KIND"
GLOBAL, ORGANISATION, UNIT, SUBTREE, SELF = (choice.value for choice in Scope.Type)

ASSIGN_POSITION = "organisation.assign_position"

DRAFT_CODES = frozenset({
    "organisation.view_organisationstructureversion",
    "organisation.change_organisationstructureversion",
    "organisation.activate_structureversion",
    "organisation.view_organisationunit",
    "organisation.add_organisationunit",
    "organisation.change_organisationunit",
    "organisation.move_unit",
    "organisation.deactivate_unit",
    "organisation.reactivate_unit",
    "organisation.view_position",
    "organisation.add_position",
    "organisation.change_position",
    "organisation.move_position",
})


class Reason:
    ALLOWED_SUPERUSER = "ALLOWED_SUPERUSER"
    ALLOWED_GRANT = "ALLOWED_GRANT"
    NOT_AUTHENTICATED = "NOT_AUTHENTICATED"
    INACTIVE_ACCOUNT = "INACTIVE_ACCOUNT"
    UNKNOWN_PERMISSION = "UNKNOWN_PERMISSION"
    INACTIVE_PERMISSION = "INACTIVE_PERMISSION"
    UNSUPPORTED_RESOURCE = "UNSUPPORTED_RESOURCE"
    UNRESOLVABLE_RESOURCE = "UNRESOLVABLE_RESOURCE"
    MISSING_STATE = "MISSING_STATE"
    NO_GRANT = "NO_GRANT"
    NOT_COVERED = "NOT_COVERED"
    EVALUATION_ERROR = "EVALUATION_ERROR"
    UNSTABLE_GRANT = "UNSTABLE_GRANT"
    SELF_GRANT = "SELF_GRANT"
    GRANTING_RESERVED = "GRANTING_RESERVED"
    UNKNOWN_ROLE = "UNKNOWN_ROLE"
    INACTIVE_ROLE = "INACTIVE_ROLE"
    UNKNOWN_SCOPE = "UNKNOWN_SCOPE"
    GLOBAL_NOT_CONFERRABLE = "GLOBAL_NOT_CONFERRABLE"
    INVALID_REQUEST = "INVALID_REQUEST"
    INVALID_ASSIGNMENT = "INVALID_ASSIGNMENT"
    INACTIVE_POSITION = "INACTIVE_POSITION"
    SEAT_MISMATCH = "SEAT_MISMATCH"
    PASSED = "PASSED"
    INACTIVE_ORGANISATION = "INACTIVE_ORGANISATION"
    INACTIVE_UNIT = "INACTIVE_UNIT"
    INACTIVE_STRUCTURE_VERSION = "INACTIVE_STRUCTURE_VERSION"
    INACTIVE_POSITION_KIND = "INACTIVE_POSITION_KIND"
    OUT_OF_SCOPE = "OUT_OF_SCOPE"
    VERSION_NOT_COVERED = "VERSION_NOT_COVERED"
    CONDITION_INACTIVE = "CONDITION_INACTIVE"
    CONDITION_FAILED = "CONDITION_FAILED"
    CONDITION_UNAVAILABLE = "CONDITION_UNAVAILABLE"
    RANK_TOO_LOW = "RANK_TOO_LOW"
    CONFERRED_SCOPE_NOT_COVERED = "CONFERRED_SCOPE_NOT_COVERED"


DENIED_MESSAGE = _("You do not have permission to perform this operation.")


@dataclass(frozen=True)
class Decision:

    allowed: bool
    code: str
    reason: str
    grant: dict | None = None
    attempts: tuple = ()

    def __bool__(self):
        return self.allowed


@dataclass(frozen=True)
class Grant:
    source: str
    origin_id: int | None
    role: str
    role_permission_id: int
    code: str
    scope_type: str
    organisation_id: int | None = None
    unit_id: int | None = None
    conditions: tuple = ()
    source_unit_id: int | None = None
    rank: int | None = None
    dead: str | None = None
    role_id: int | None = None
    permission_id: int | None = None
    position_role_id: int | None = None
    condition_link_ids: tuple = ()

    def scope_label(self):
        anchor = self.unit_id or self.organisation_id
        return f"{self.scope_type}:{anchor}" if anchor else self.scope_type

    def describe(self, result=None):
        described = {"source": self.source, "origin_id": self.origin_id, "role": self.role, "scope": self.scope_label()}
        if result is not None:
            described["result"] = result
        return described


@dataclass(frozen=True)
class ConditionContext:
    now: object
    user_id: int
    profile_id: int | None
    resource: object
    location: targets.Location | None
    source_unit_id: int | None
    descendants: object = field(default=None, repr=False)


@dataclass(frozen=True)
class _Requester:
    user_id: int
    profile_id: int | None
    is_superuser: bool


def _now():
    return timezone.localtime(timezone.now())


def _deny(code, reason, attempts=()):
    return Decision(False, code, reason, attempts=tuple(attempts))


def _requester(user, lock):
    if user is None or isinstance(user, SystemActor) or not getattr(user, "is_authenticated", False):
        return None, Reason.NOT_AUTHENTICATED
    if getattr(user, "pk", None) is None:
        return None, Reason.NOT_AUTHENTICATED
    users = get_user_model().objects.filter(pk=user.pk)
    profiles = Profile.objects.filter(user_id=user.pk)
    if lock:
        users, profiles = users.select_for_update(), profiles.select_for_update()
    row = users.values("is_active", "is_superuser").first()
    if row is None or not row["is_active"]:
        return None, Reason.INACTIVE_ACCOUNT
    profile_id = profiles.values_list("pk", flat=True).first()
    return _Requester(user.pk, profile_id, bool(row["is_superuser"])), None


def _permission(code):
    if not isinstance(code, str):
        return None, Reason.UNKNOWN_PERMISSION
    row = Permission.objects.filter(code=code).values("pk", "is_active").first()
    if row is None:
        return None, Reason.UNKNOWN_PERMISSION
    if not row["is_active"]:
        return None, Reason.INACTIVE_PERMISSION
    return row["pk"], None


class _Versions:
    def __init__(self):
        self._states = {}

    def state(self, version_id):
        if version_id not in self._states:
            version = targets._version(version_id)
            self._states[version_id] = (targets.version_state(version), version.organisation_id)
        return self._states[version_id]


def _unit_dead(tree, versions, unit_id, *, need_active_version):
    try:
        state = versions.state(tree.node(unit_id)[0])[0]
        if state == targets.ARCHIVED or (need_active_version and state != targets.ACTIVE):
            return Reason.INACTIVE_STRUCTURE_VERSION
        if not tree.chain_is_active(unit_id):
            return Reason.INACTIVE_UNIT
    except targets.UnresolvableResource:
        return Reason.UNRESOLVABLE_RESOURCE
    return None


def _grants(requester, permission_ids, today, tree, versions):
    if requester.profile_id is None:
        return []
    by_role = {}
    links = RolePermission.objects.filter(
        is_active=True, role__is_active=True, permission__is_active=True, permission_id__in=permission_ids
    ).values_list("pk", "role_id", "role__code", "permission__code", "permission_id")
    for link_id, role_id, role_code, code, permission_id in links:
        by_role.setdefault(role_id, []).append((link_id, role_code, code, permission_id))
    if not by_role:
        return []
    attached, attached_links = {}, {}
    for link in RolePermissionCondition.objects.filter(
        is_active=True, role_permission_id__in=[link[0] for links in by_role.values() for link in links]
    ).select_related("condition").order_by("pk"):
        condition = link.condition
        attached.setdefault(link.role_permission_id, []).append(
            (condition.pk, condition.condition_type, condition.params, condition.is_active)
        )
        attached_links.setdefault(link.role_permission_id, []).append(link.pk)

    grants = []
    direct = RoleAssignment.objects.filter(
        Q(valid_until__isnull=True) | Q(valid_until__gte=today),
        profile_id=requester.profile_id, is_active=True, role_id__in=list(by_role), valid_from__lte=today,
    ).select_related("scope__organisation").order_by("pk")
    for assignment in direct:
        scope = assignment.scope
        dead = None
        if scope.scope_type == ORGANISATION and not scope.organisation.is_active:
            dead = Reason.INACTIVE_ORGANISATION
        elif scope.scope_type in Scope.UNIT_ANCHORED:
            dead = _unit_dead(tree, versions, scope.organisation_unit_id, need_active_version=False)
        for link_id, role_code, code, permission_id in by_role[assignment.role_id]:
            grants.append(Grant(
                ROLE_ASSIGNMENT, assignment.pk, role_code, link_id, code, scope.scope_type, scope.organisation_id,
                scope.organisation_unit_id, tuple(attached.get(link_id, ())), dead=dead,
                role_id=assignment.role_id, permission_id=permission_id,
                condition_link_ids=tuple(attached_links.get(link_id, ())),
            ))

    held = effective_assignments(Profile(pk=requester.profile_id), today)
    if not held:
        return grants
    kinds = {kind.pk: kind for kind in PositionKind.objects.filter(pk__in={a.position.kind_id for a in held} - {None})}
    conferring = list(PositionRole.objects.filter(
        Q(position_id__in={a.position_id for a in held}) | Q(position_kind_id__in=list(kinds)),
        is_active=True, role_id__in=list(by_role),
    ).order_by("pk"))
    for assignment in sorted(held, key=lambda a: a.pk):
        position, unit_id = assignment.position, assignment.organisation_unit_id
        for position_role in conferring:
            if position_role.position_id is not None:
                if position_role.position_id != position.pk:
                    continue
                source = POSITION
            else:
                if position_role.position_kind_id != position.kind_id:
                    continue
                source = POSITION_KIND
            dead = None
            if not position.is_active:
                dead = Reason.INACTIVE_POSITION
            elif source == POSITION_KIND and not kinds[position.kind_id].is_active:
                dead = Reason.INACTIVE_POSITION_KIND
            else:
                dead = _unit_dead(tree, versions, unit_id, need_active_version=True)
            organisation_id = anchor_unit = None
            if position_role.scope_type == ORGANISATION:
                organisation_id = None if dead else versions.state(tree.node(unit_id)[0])[1]
            elif position_role.scope_type in Scope.UNIT_ANCHORED:
                anchor_unit = unit_id
            for link_id, role_code, code, permission_id in by_role[position_role.role_id]:
                grants.append(Grant(
                    source, assignment.pk, role_code, link_id, code, position_role.scope_type, organisation_id,
                    anchor_unit, tuple(attached.get(link_id, ())), source_unit_id=unit_id,
                    rank=position.authority_rank, dead=dead, role_id=position_role.role_id, permission_id=permission_id,
                    position_role_id=position_role.pk, condition_link_ids=tuple(attached_links.get(link_id, ())),
                ))
    return grants


def _is_view(code):
    return code.split(".", 1)[-1].startswith("view_")


def _version_admits(grant, location, code):
    if location is None or location.version_state is None or location.version_state == targets.ACTIVE:
        return True
    if location.version_state == targets.DRAFT:
        return code in DRAFT_CODES
    return grant.scope_type == GLOBAL and _is_view(code)


def _covers(grant, target, requester):
    location = target.location
    if grant.scope_type == GLOBAL:
        return True
    if grant.scope_type == SELF:
        return requester.profile_id is not None and target.owner_profile_id == requester.profile_id
    if location is None:
        return False
    if grant.scope_type == ORGANISATION:
        return grant.organisation_id is not None and location.organisation_id == grant.organisation_id
    if grant.scope_type == UNIT:
        return location.unit_id is not None and location.unit_id == grant.unit_id
    if grant.scope_type == SUBTREE:
        return grant.unit_id is not None and grant.unit_id in location.chain
    return False


def _check(grant, target, code, requester, tree, now):
    if grant.dead:
        return grant.dead
    if not _covers(grant, target, requester):
        return Reason.OUT_OF_SCOPE
    if not _version_admits(grant, target.location, code):
        return Reason.VERSION_NOT_COVERED
    context = ConditionContext(
        now=now, user_id=requester.user_id, profile_id=requester.profile_id, resource=target.resource,
        location=target.location, source_unit_id=grant.source_unit_id, descendants=tree.descendants,
    )
    for _condition_id, condition_type, params, is_active in grant.conditions:
        if not is_active:
            return Reason.CONDITION_INACTIVE
        try:
            held = conditions.evaluate(condition_type, params, context)
        except (ValidationError, conditions.Unavailable):
            return f"{Reason.CONDITION_UNAVAILABLE}:{condition_type}"
        if held is not True:
            return f"{Reason.CONDITION_FAILED}:{condition_type}"
    return Reason.PASSED


def _guarded(code, decide, lock=False):
    if lock and not transaction.get_connection().in_atomic_block:
        raise ImproperlyConfigured("authorize(lock=True) needs the caller's transaction.")
    try:
        with transaction.atomic():
            return decide()
    except Exception:
        logger.exception("Authorization failed closed for %s", code)
        return _deny(code, Reason.EVALUATION_ERROR)


MAX_LOCK_ROUNDS = 5


def _share_lock(model, ids):
    ids = sorted(set(ids) - {None})
    if not ids:
        return
    table = connection.ops.quote_name(model._meta.db_table)
    with connection.cursor() as cursor:
        cursor.execute(f"SELECT id FROM {table} WHERE id = ANY(%s) ORDER BY id FOR SHARE", [ids])


def _grant_rows(grant):
    return (
        grant.role_id, grant.role_permission_id, grant.position_role_id,
        tuple(sorted(grant.condition_link_ids)), tuple(sorted(condition[0] for condition in grant.conditions)),
    )


def _lock_grant_rows(grant):
    _share_lock(Role, [grant.role_id])
    _share_lock(RolePermission, [grant.role_permission_id])
    _share_lock(PositionRole, [grant.position_role_id])
    _share_lock(RolePermissionCondition, grant.condition_link_ids)
    _share_lock(Condition, [condition[0] for condition in grant.conditions])


def _evaluate(requester, code, permission_id, states, extra, explain):
    tree, versions = targets.UnitTree(), _Versions()
    try:
        resolved = [targets.resolve(state, tree) for state in states]
    except targets.UnsupportedResource:
        return None, [], Reason.UNSUPPORTED_RESOURCE
    except targets.UnresolvableResource:
        return None, [], Reason.UNRESOLVABLE_RESOURCE
    now = _now()
    grants = _grants(requester, [permission_id], timezone.localdate(now), tree, versions)
    if not grants:
        return None, [], Reason.NO_GRANT
    attempts, winner = [], None
    for grant in grants:
        result = Reason.PASSED
        for target in resolved:
            result = _check(grant, target, code, requester, tree, now)
            if result != Reason.PASSED:
                break
        if result == Reason.PASSED and extra is not None:
            result = extra(grant, resolved)
        attempts.append(grant.describe(result))
        if result == Reason.PASSED and winner is None:
            winner = grant
            if not explain:
                break
    return winner, attempts, None if winner is not None else Reason.NOT_COVERED


def _decide(user, code, *, lock, explain, prepare):
    requester, reason = _requester(user, lock)
    if requester is None:
        return _deny(code, reason)
    if lock and isinstance(code, str):
        _share_lock(Permission, Permission.objects.filter(code=code).values_list("pk", flat=True))
    permission_id, reason = _permission(code)
    if permission_id is None:
        return _deny(code, reason)
    tree, versions = targets.UnitTree(), _Versions()
    reason, states, extra = prepare(requester, tree, versions)
    if reason is not None:
        return _deny(code, reason)
    if requester.is_superuser:
        return Decision(True, code, Reason.ALLOWED_SUPERUSER, grant={"source": SUPERUSER})
    locked, attempts = set(), []
    for _round in range(MAX_LOCK_ROUNDS if lock else 1):
        winner, attempts, reason = _evaluate(requester, code, permission_id, states, extra, explain)
        if winner is None:
            return _deny(code, reason, attempts)
        rows = _grant_rows(winner)
        if not lock or rows in locked:
            return Decision(True, code, Reason.ALLOWED_GRANT, grant=winner.describe(), attempts=tuple(attempts))
        _lock_grant_rows(winner)
        locked.add(rows)
    return _deny(code, Reason.UNSTABLE_GRANT, attempts)


def _states(*states):
    def prepare(_requester, _tree, _versions):
        return None, list(states), None

    return prepare


_NO_AFTER = object()


def authorize(user, code, resource=None, *, lock=False):
    return _guarded(code, lambda: _decide(user, code, lock=lock, explain=False, prepare=_states(resource)), lock)


def authorize_transition(user, code, before, after, *, lock=False):
    if before is None or after is None:
        return _deny(code, Reason.MISSING_STATE)
    return _guarded(code, lambda: _decide(user, code, lock=lock, explain=False, prepare=_states(before, after)), lock)


def explain(user, code, resource=None, *, after=_NO_AFTER):
    if after is not _NO_AFTER:
        if resource is None or after is None:
            return _deny(code, Reason.MISSING_STATE)
        prepare = _states(resource, after)
    else:
        prepare = _states(resource)
    return _guarded(code, lambda: _decide(user, code, lock=False, explain=True, prepare=prepare))


def evaluate_conditions(user, code, resource, condition_ids, *, lock=False):
    def decide():
        requester, reason = _requester(user, lock=False)
        if requester is None:
            return _deny(code, reason)
        ids = sorted(set(condition_ids))
        if lock:
            _share_lock(Condition, ids)
        rows = {row.pk: row for row in Condition.objects.filter(pk__in=ids)}
        tree = targets.UnitTree()
        try:
            target = targets.resolve(resource, tree)
        except targets.UnsupportedResource:
            return _deny(code, Reason.UNSUPPORTED_RESOURCE)
        except targets.UnresolvableResource:
            return _deny(code, Reason.UNRESOLVABLE_RESOURCE)
        context = ConditionContext(
            now=_now(), user_id=requester.user_id, profile_id=requester.profile_id, resource=target.resource,
            location=target.location, source_unit_id=None, descendants=tree.descendants,
        )
        for condition_id in ids:
            condition = rows.get(condition_id)
            if condition is None:
                return _deny(code, Reason.CONDITION_UNAVAILABLE)
            if not condition.is_active:
                return _deny(code, Reason.CONDITION_INACTIVE)
            try:
                held = conditions.evaluate(condition.condition_type, condition.params, context)
            except (ValidationError, conditions.Unavailable):
                return _deny(code, f"{Reason.CONDITION_UNAVAILABLE}:{condition.condition_type}")
            if held is not True:
                return _deny(code, f"{Reason.CONDITION_FAILED}:{condition.condition_type}")
        return Decision(True, code, Reason.PASSED)

    return _guarded(code, decide, lock)


def _record_denial(user, decision, resource, request):
    actor = user if isinstance(user, get_user_model()) and user.pk is not None else None
    target = resource if isinstance(resource, Model) and resource.pk is not None else None
    try:
        with transaction.atomic():
            record_event(
                AuditLog.Action.AUTHZ_DECISION, actor=actor, target=target, request=request,
                changes={"code": decision.code, "outcome": "DENY", "reason": decision.reason},
            )
    except Exception:
        logger.exception("Could not record an authorization refusal for %s", decision.code)


def deny(user, decision, *, resource=None, request=None):
    _record_denial(user, decision, resource, request)
    raise PermissionDenied(DENIED_MESSAGE)


def require(user, code, resource=None, *, after=_NO_AFTER, request=None, lock=False):
    if after is _NO_AFTER:
        decision = authorize(user, code, resource, lock=lock)
    else:
        decision = authorize_transition(user, code, resource, after, lock=lock)
    if not decision:
        deny(user, decision, resource=resource, request=request)
    return decision


def _version_q(paths, grant, code):
    if paths.version is None:
        return Q()
    admitted = Q(**{paths.version_field("is_active"): True})
    if code in DRAFT_CODES:
        admitted |= Q(**{paths.version_field("is_active"): False, paths.version_field("effective_to__isnull"): True})
    if grant.scope_type == GLOBAL:
        if _is_view(code):
            admitted |= Q(**{paths.version_field("effective_to__isnull"): False})
        no_place = paths.has_no_place()
        if no_place is not None:
            admitted |= no_place
    return admitted


def _grant_q(grant, paths, code, requester, tree, now):
    if grant.dead:
        return None
    if grant.scope_type == GLOBAL:
        scope = Q()
    elif grant.scope_type == SELF:
        scope = Q(**{paths.owner: requester.profile_id}) if paths.owner and requester.profile_id else None
    elif grant.scope_type == ORGANISATION:
        scope = Q(**{paths.organisation: grant.organisation_id}) if paths.organisation and grant.organisation_id else None
    elif grant.scope_type == UNIT:
        scope = paths.unit_in([grant.unit_id])
    elif grant.scope_type == SUBTREE:
        scope = paths.unit_in(tree.descendants(grant.unit_id)) if paths.unit is not None else None
    else:
        scope = None
    if scope is None:
        return None
    combined = scope & _version_q(paths, grant, code)
    context = ConditionContext(
        now=now, user_id=requester.user_id, profile_id=requester.profile_id, resource=None, location=None,
        source_unit_id=grant.source_unit_id, descendants=tree.descendants,
    )
    for _condition_id, condition_type, params, is_active in grant.conditions:
        if not is_active:
            return None
        try:
            admitted = conditions.as_q(condition_type, params, context, paths.model, paths.unit_in if paths.unit is not None else None)
        except (ValidationError, conditions.Unavailable):
            return None
        if admitted is None:
            return None
        combined &= admitted
    return combined


def scope_queryset(user, code, queryset):
    def decide():
        requester, _reason = _requester(user, lock=False)
        if requester is None:
            return queryset.none()
        permission_id, _reason = _permission(code)
        if permission_id is None:
            return queryset.none()
        if requester.is_superuser:
            return queryset
        try:
            paths = targets.Paths(queryset.model)
        except targets.UnsupportedResource:
            return queryset.none()
        now, tree, versions = _now(), targets.UnitTree(), _Versions()
        covered = None
        for grant in _grants(requester, [permission_id], timezone.localdate(now), tree, versions):
            admitted = _grant_q(grant, paths, code, requester, tree, now)
            if admitted is not None:
                covered = admitted if covered is None else covered | admitted
        return queryset.none() if covered is None else queryset.filter(covered)

    result = _guarded(code, decide)
    return queryset.none() if isinstance(result, Decision) else result


def held_codes(user):
    def decide():
        requester, _reason = _requester(user, lock=False)
        if requester is None:
            return []
        active = Permission.objects.filter(is_active=True)
        if requester.is_superuser:
            return list(active.values_list("code", flat=True).order_by("code"))
        now = _now()
        grants = _grants(requester, list(active.values_list("pk", flat=True)), timezone.localdate(now), targets.UnitTree(), _Versions())
        return sorted({grant.code for grant in grants if not grant.dead})

    result = _guarded("held_codes", decide)
    return [] if isinstance(result, Decision) else result


def _granting(user, code, checks, lock):
    def decide():
        requester, reason = _requester(user, lock)
        if requester is None:
            return _deny(code, reason)
        reason = checks(requester)
        if reason is not None:
            return _deny(code, reason)
        if not requester.is_superuser:
            return _deny(code, Reason.GRANTING_RESERVED)
        return Decision(True, code, Reason.ALLOWED_SUPERUSER, grant={"source": SUPERUSER})

    return _guarded(code, decide, lock)


def _role_reason(role):
    row = Role.objects.filter(pk=getattr(role, "pk", None)).values("is_active").first()
    if row is None:
        return Reason.UNKNOWN_ROLE
    return None if row["is_active"] else Reason.INACTIVE_ROLE


def can_grant_role(user, profile, role, scope, *, lock=False):
    def checks(requester):
        if profile is None or Profile.objects.filter(pk=profile.pk, user_id=requester.user_id).exists():
            return Reason.SELF_GRANT if profile is not None else Reason.INVALID_REQUEST
        reason = _role_reason(role)
        if reason is not None:
            return reason
        row = Scope.objects.filter(pk=getattr(scope, "pk", None)).select_related("organisation").first()
        if row is None:
            return Reason.UNKNOWN_SCOPE
        if row.scope_type == ORGANISATION and not row.organisation.is_active:
            return Reason.INACTIVE_ORGANISATION
        if row.scope_type in Scope.UNIT_ANCHORED:
            return _unit_dead(targets.UnitTree(), _Versions(), row.organisation_unit_id, need_active_version=False)
        return None

    return _granting(user, "authorization.grant_role", checks, lock)


def can_grant_permission(user, role, permission, *, lock=False):
    def checks(_requester):
        reason = _role_reason(role)
        if reason is not None:
            return reason
        row = Permission.objects.filter(pk=getattr(permission, "pk", None)).values("is_active").first()
        if row is None:
            return Reason.UNKNOWN_PERMISSION
        return None if row["is_active"] else Reason.INACTIVE_PERMISSION

    return _granting(user, "authorization.grant_permission", checks, lock)


def can_confer_position_role(user, role, scope_type, *, position=None, position_kind=None, lock=False):
    def checks(_requester):
        if (position is None) == (position_kind is None):
            return Reason.INVALID_REQUEST
        if scope_type not in POSITION_SCOPE_TYPES:
            return Reason.GLOBAL_NOT_CONFERRABLE
        reason = _role_reason(role)
        if reason is not None:
            return reason
        model, instance = (Position, position) if position is not None else (PositionKind, position_kind)
        if not model.objects.filter(pk=instance.pk, is_active=True).exists():
            return Reason.INACTIVE_POSITION if position is not None else Reason.INACTIVE_POSITION_KIND
        return None

    return _granting(user, "authorization.confer_position_role", checks, lock)


def _reaches(grant, conferred, seat):
    if conferred in (UNIT, SELF):
        return True
    relations = [params.get("relation") for _id, kind, params, _active in grant.conditions if kind == "ORG_RELATION"]
    if conferred == SUBTREE:
        reaches = (
            grant.scope_type == GLOBAL
            or (grant.scope_type == ORGANISATION and grant.organisation_id == seat.organisation_id)
            or (grant.scope_type == SUBTREE and grant.unit_id in seat.chain)
        )
        if "same_unit" in relations:
            return False
        if "subtree" in relations:
            reaches = reaches and grant.source_unit_id in seat.chain
        return reaches
    if conferred == ORGANISATION:
        return not relations and (
            grant.scope_type == GLOBAL
            or (grant.scope_type == ORGANISATION and grant.organisation_id == seat.organisation_id)
        )
    return False


_NOT_GIVEN = object()


def _assignment_inputs(assignment_type, start_date, end_date):
    given = {}
    if assignment_type is not _NOT_GIVEN:
        raw = assignment_type.value if isinstance(assignment_type, PositionAssignment.Type) else assignment_type
        if raw not in PositionAssignment.Type.values:
            return None
        given["assignment_type"] = PositionAssignment.Type(raw)
    for name, value, may_be_empty in (("start_date", start_date, False), ("end_date", end_date, True)):
        if value is _NOT_GIVEN:
            continue
        if value is None and may_be_empty:
            given[name] = None
        elif isinstance(value, datetime.date) and not isinstance(value, datetime.datetime):
            given[name] = value
        else:
            return None
    if given.get("start_date") and given.get("end_date") and given["end_date"] < given["start_date"]:
        return None
    return given


def can_assign_position(user, profile, position, organisation_unit=None, *, assignment_type=_NOT_GIVEN,
                        start_date=_NOT_GIVEN, end_date=_NOT_GIVEN, lock=False):
    code = ASSIGN_POSITION
    inputs = _assignment_inputs(assignment_type, start_date, end_date)

    def prepare(requester, tree, versions):
        if profile is None or position is None:
            return Reason.INVALID_REQUEST, [], None
        if inputs is None:
            return Reason.INVALID_ASSIGNMENT, [], None
        if Profile.objects.filter(pk=profile.pk, user_id=requester.user_id).exists():
            return Reason.SELF_GRANT, [], None
        seat_position = Position.objects.filter(pk=position.pk).first()
        if seat_position is None:
            return Reason.INVALID_REQUEST, [], None
        if not seat_position.is_active:
            return Reason.INACTIVE_POSITION, [], None
        unit_id = organisation_unit.pk if organisation_unit is not None else seat_position.unit_id
        if unit_id is None:
            return Reason.UNRESOLVABLE_RESOURCE, [], None
        if seat_position.unit_id is not None and seat_position.unit_id != unit_id:
            return Reason.SEAT_MISMATCH, [], None
        dead = _unit_dead(tree, versions, unit_id, need_active_version=False)
        if dead is not None:
            return dead, [], None
        seat = PositionAssignment(profile_id=profile.pk, position=seat_position, organisation_unit_id=unit_id, **inputs)
        setattr(seat, conditions.UNKNOWN_FIELDS, frozenset(
            field.name for field in PositionAssignment._meta.concrete_fields
        ) - {"profile", "position", "organisation_unit", *inputs})
        conferred_by = Q(position_id=seat_position.pk)
        if seat_position.kind_id is not None and PositionKind.objects.filter(pk=seat_position.kind_id, is_active=True).exists():
            conferred_by |= Q(position_kind_id=seat_position.kind_id)
        conferred = set(
            PositionRole.objects.filter(conferred_by, is_active=True, role__is_active=True).values_list("scope_type", flat=True)
        )

        def extra(grant, resolved):
            if grant.source in (POSITION, POSITION_KIND) and (grant.rank is None or grant.rank < seat_position.authority_rank):
                return Reason.RANK_TOO_LOW
            location = resolved[0].location
            if not all(_reaches(grant, scope_type, location) for scope_type in conferred):
                return Reason.CONFERRED_SCOPE_NOT_COVERED
            return Reason.PASSED

        return None, [seat], extra

    return _guarded(code, lambda: _decide(user, code, lock=lock, explain=False, prepare=prepare), lock)
