import re

from django.contrib.auth import get_user_model
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.utils import timezone
from django.utils.translation import gettext_lazy as _

from apps.profile.models import Profile
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from apps.organisation.models import Organisation, OrganisationUnit
from apps.organisation.models.unit import first_inactive_in_chain
from core.system_actor import SystemActor

from . import notify
from .codes import BUSINESS_CODES
from .models import (
    Condition,
    Permission,
    PositionRole,
    Role,
    RoleAssignment,
    RolePermission,
    RolePermissionCondition,
    Scope,
)


MANAGER_MESSAGE = _("Only an active superuser can manage roles and permissions.")
SELF_ROLE_MESSAGE = _("Nobody can give a role to themselves, or change a role they hold.")
_KEEP = object()


def _lock_manager(actor):
    if actor is None:
        raise ImproperlyConfigured("Authorization changes need an explicit actor (a user, or a SystemActor).")
    if isinstance(actor, SystemActor):
        return
    allowed = get_user_model().objects.select_for_update().filter(pk=actor.pk, is_active=True, is_superuser=True)
    if not list(allowed.values_list("pk", flat=True)):
        raise PermissionDenied(MANAGER_MESSAGE)


def _audit(action, actor, target, request, changes=None):
    record_event(action, actor=actor, target=target, request=request, changes=changes)


def _save(instance, **kwargs):
    try:
        with transaction.atomic():
            instance.save(**kwargs)
    except IntegrityError as error:
        raise ValidationError(_("This conflicts with an existing record.")) from error


def _create_definition(model, *, actor, request, code, name_en, name_ar, description):
    with transaction.atomic():
        _lock_manager(actor)
        instance = model(code=code, name_en=name_en, name_ar=name_ar, description=description)
        instance.full_clean()
        _save(instance)
        _audit(AuditLog.Action.CREATE, actor, instance, request, {"code": code, "name_en": name_en, "name_ar": name_ar})
        return instance


def _update_definition(instance, *, actor, request, fields):
    unknown = set(fields) - {"name_en", "name_ar", "description"}
    if unknown:
        raise ValidationError(_("Only the names and description change; a code is fixed once created."))
    with transaction.atomic():
        _lock_manager(actor)
        locked = type(instance).objects.select_for_update().get(pk=instance.pk)
        changes = {name: {"old": getattr(locked, name), "new": value} for name, value in fields.items() if getattr(locked, name) != value}
        if not changes:
            return locked
        for name, change in changes.items():
            setattr(locked, name, change["new"])
        locked.full_clean()
        _save(locked, update_fields=[*changes, "updated_at"])
        _audit(AuditLog.Action.UPDATE, actor, locked, request, changes)
        return locked


def _set_active(instance, *, actor, request, is_active, check=None):
    with transaction.atomic():
        _lock_manager(actor)
        locked = type(instance).objects.select_for_update().get(pk=instance.pk)
        if locked.is_active == is_active:
            return locked
        if check is not None:
            check(locked)
        locked.is_active = is_active
        _save(locked, update_fields=["is_active", "updated_at"])
        _audit(
            AuditLog.Action.UPDATE if is_active else AuditLog.Action.SOFT_DELETE, actor, locked, request,
            {"is_active": {"old": not is_active, "new": is_active}},
        )
        return locked


def create_permission(*, actor, code, name_en, name_ar="", description="", request=None):
    return _create_definition(Permission, actor=actor, request=request, code=code, name_en=name_en, name_ar=name_ar, description=description)


def update_permission(*, actor, permission, request=None, **fields):
    return _update_definition(permission, actor=actor, request=request, fields=fields)


def set_permission_active(*, actor, permission, is_active, request=None):
    return _set_active(permission, actor=actor, request=request, is_active=is_active)


def create_role(*, actor, code, name_en, name_ar="", description="", request=None):
    return _create_definition(Role, actor=actor, request=request, code=code, name_en=name_en, name_ar=name_ar, description=description)


def update_role(*, actor, role, request=None, **fields):
    return _update_definition(role, actor=actor, request=request, fields=fields)


def set_role_active(*, actor, role, is_active, request=None):
    return _set_active(role, actor=actor, request=request, is_active=is_active)


SECTION_PATTERN = re.compile(r"^[a-z][a-z0-9_]*$")


def set_role_template(*, actor, role, is_template, section="", request=None):
    """يعلّم الدور نموذجًا جاهزًا (أو يرجعه دورًا عاديًا) ويحدد قسمه: أول جزء من رموز صلاحياته، مثل inventory."""
    section = (section or "").strip()
    if section and not SECTION_PATTERN.match(section):
        raise ValidationError({"section": _("A section is the first part of a permission code, e.g. inventory.")})
    with transaction.atomic():
        _lock_manager(actor)
        locked = Role.objects.select_for_update().get(pk=role.pk)
        wanted = {"is_template": is_template, "section": section}
        changes = {name: {"old": getattr(locked, name), "new": value} for name, value in wanted.items() if getattr(locked, name) != value}
        if not changes:
            return locked
        for name, change in changes.items():
            setattr(locked, name, change["new"])
        locked.full_clean()
        _save(locked, update_fields=[*changes, "updated_at"])
        _audit(AuditLog.Action.UPDATE, actor, locked, request, changes)
        return locked


def sync_catalog(*, actor, request=None):
    created = []
    for entry in BUSINESS_CODES:
        if not Permission.objects.filter(code=entry.code).exists():
            created.append(create_permission(
                actor=actor, code=entry.code, name_en=entry.name_en, name_ar=entry.name_ar,
                description=entry.description, request=request,
            ))
    return created


def _refuse_inactive(instance, message):
    if not instance.is_active:
        raise ValidationError(message)


def grant_role_permission(*, actor, role, permission, request=None):
    with transaction.atomic():
        _lock_manager(actor)
        Role.objects.select_for_update().get(pk=role.pk)
        permission = Permission.objects.get(pk=permission.pk)
        _refuse_inactive(permission, _("An inactive permission cannot be granted."))
        link = RolePermission.objects.select_for_update().filter(role_id=role.pk, permission_id=permission.pk).first()
        if link is not None:
            if link.is_active:
                raise ValidationError(_("This role already grants this permission."))
            link.is_active = True
            _save(link, update_fields=["is_active", "updated_at"])
            _audit(AuditLog.Action.UPDATE, actor, link, request,
                   {"role": role.code, "permission": permission.code, "is_active": {"old": False, "new": True}})
            return link
        link = RolePermission(role_id=role.pk, permission=permission)
        _save(link)
        _audit(AuditLog.Action.CREATE, actor, link, request, {"role": role.code, "permission": permission.code})
        return link


def withdraw_role_permission(*, actor, role_permission, request=None):
    with transaction.atomic():
        _lock_manager(actor)
        Role.objects.select_for_update().get(pk=role_permission.role_id)
        locked = RolePermission.objects.select_for_update().select_related("role", "permission").get(pk=role_permission.pk)
        if not locked.is_active:
            return locked
        locked.is_active = False
        _save(locked, update_fields=["is_active", "updated_at"])
        _audit(AuditLog.Action.SOFT_DELETE, actor, locked, request,
               {"role": locked.role.code, "permission": locked.permission.code, "is_active": {"old": True, "new": False}})
        return locked


def _refuse_dead_anchor(scope):
    if scope.scope_type in Scope.UNIT_ANCHORED:
        unit = scope.organisation_unit
        if unit.structure_version.effective_to is not None:
            raise ValidationError({"organisation_unit": _("This unit belongs to an archived structure version.")})
        blocker = first_inactive_in_chain(unit)
        if blocker is not None:
            raise ValidationError({"organisation_unit": _("Unit '%(unit)s' in this unit's chain is inactive.") % {"unit": blocker}})
    elif scope.scope_type == Scope.Type.ORGANISATION and not scope.organisation.is_active:
        raise ValidationError({"organisation": _("This organisation is inactive.")})


def get_or_create_scope(*, actor, scope_type, organisation=None, organisation_unit=None, request=None):
    with transaction.atomic():
        _lock_manager(actor)
        if organisation is not None:
            organisation = Organisation.objects.get(pk=organisation.pk)
        if organisation_unit is not None:
            organisation_unit = OrganisationUnit.objects.select_related("structure_version").get(pk=organisation_unit.pk)
        lookup = {"scope_type": scope_type, "organisation": organisation, "organisation_unit": organisation_unit}
        existing = Scope.objects.filter(**lookup).first()
        if existing is not None:
            return existing, False
        scope = Scope(**lookup)
        scope.full_clean(validate_constraints=False)
        _refuse_dead_anchor(scope)
        try:
            with transaction.atomic():
                scope.save()
        except IntegrityError:
            return Scope.objects.get(**lookup), False
        _audit(AuditLog.Action.CREATE, actor, scope, request, {"scope": scope.label()})
        return scope, True


def _refuse_own_role(actor, profile_id):
    if not isinstance(actor, SystemActor) and Profile.objects.filter(pk=profile_id, user_id=actor.pk).exists():
        raise PermissionDenied(SELF_ROLE_MESSAGE)


def _iso(value):
    return value.isoformat() if value else None


def assign_role(*, actor, profile, role, scope, valid_from=None, valid_until=None, request=None):
    valid_from = valid_from or timezone.localdate()
    with transaction.atomic():
        _lock_manager(actor)
        _refuse_own_role(actor, profile.pk)
        Profile.objects.select_for_update().get(pk=profile.pk)
        role = Role.objects.get(pk=role.pk)
        _refuse_inactive(role, _("An inactive role cannot be given."))
        scope = Scope.objects.select_related("organisation", "organisation_unit__structure_version").get(pk=scope.pk)
        _refuse_dead_anchor(scope)
        current = RoleAssignment.objects.select_for_update().filter(
            profile_id=profile.pk, role_id=role.pk, scope_id=scope.pk, is_active=True
        ).first()
        if current is not None:
            if current.valid_until is None or current.valid_until >= timezone.localdate():
                raise ValidationError(_("This person already holds this role in this scope."))
            _close(current, actor=actor, request=request, reason="expired", action=AuditLog.Action.UPDATE)
        assignment = RoleAssignment(profile_id=profile.pk, role=role, scope=scope, valid_from=valid_from, valid_until=valid_until)
        assignment.full_clean()
        _save(assignment)
        _audit(AuditLog.Action.CREATE, actor, assignment, request, {
            "profile": profile.pk, "role": role.code, "scope": scope.label(),
            "valid_from": _iso(valid_from), "valid_until": _iso(valid_until),
        })
        notify.role_opened(assignment, actor)
        return assignment


def _close(assignment, *, actor, request, reason, action):
    assignment.is_active = False
    assignment.revoked_at = timezone.now()
    assignment.revoke_reason = reason
    _save(assignment, update_fields=["is_active", "revoked_at", "revoke_reason", "updated_at"])
    _audit(action, actor, assignment, request, {"is_active": {"old": True, "new": False}, "revoke_reason": reason})


def _locked_role_assignment(actor, assignment):
    _lock_manager(actor)
    Profile.objects.select_for_update().get(pk=assignment.profile_id)
    locked = RoleAssignment.objects.select_for_update().get(pk=assignment.pk)
    if not locked.is_active:
        raise ValidationError(_("A revoked role assignment cannot be changed."))
    return locked


def update_role_assignment(*, actor, assignment, valid_from=_KEEP, valid_until=_KEEP, request=None):
    with transaction.atomic():
        locked = _locked_role_assignment(actor, assignment)
        _refuse_own_role(actor, locked.profile_id)
        changes = {}
        for name, value in (("valid_from", valid_from), ("valid_until", valid_until)):
            if value is not _KEEP and getattr(locked, name) != value:
                changes[name] = {"old": _iso(getattr(locked, name)), "new": _iso(value)}
                setattr(locked, name, value)
        if not changes:
            return locked
        locked.full_clean()
        _save(locked, update_fields=[*changes, "updated_at"])
        _audit(AuditLog.Action.UPDATE, actor, locked, request, changes)
        return locked


def revoke_role(*, actor, assignment, reason, request=None):
    reason = (reason or "").strip()
    if not reason:
        raise ValidationError({"revoke_reason": _("A revocation needs its reason.")})
    with transaction.atomic():
        locked = _locked_role_assignment(actor, assignment)
        _close(locked, actor=actor, request=request, reason=reason, action=AuditLog.Action.SOFT_DELETE)
        notify.role_closed(locked, actor)
        return locked


def create_position_role(*, actor, role, scope_type, position=None, position_kind=None, request=None):
    with transaction.atomic():
        _lock_manager(actor)
        role = Role.objects.select_for_update().get(pk=role.pk)
        _refuse_inactive(role, _("An inactive role cannot be conferred."))
        position_role = PositionRole(role=role, scope_type=scope_type, position=position, position_kind=position_kind)
        position_role.full_clean()
        _save(position_role)
        _audit(AuditLog.Action.CREATE, actor, position_role, request, {
            "role": role.code, "scope_type": scope_type,
            "position": position.pk if position else None, "position_kind": position_kind.pk if position_kind else None,
        })
        return position_role


def set_position_role_active(*, actor, position_role, is_active, request=None):
    def check(locked):
        locked.is_active = True
        locked.full_clean()
        _refuse_inactive(locked.role, _("An inactive role cannot be conferred."))

    with transaction.atomic():
        _lock_manager(actor)
        Role.objects.select_for_update().get(pk=position_role.role_id)
        return _set_active(position_role, actor=actor, request=request, is_active=is_active, check=check if is_active else None)


def create_condition(*, actor, condition_type, params, name="", request=None):
    with transaction.atomic():
        _lock_manager(actor)
        condition = Condition(condition_type=condition_type, params=params, name=name)
        condition.full_clean()
        _save(condition)
        _audit(AuditLog.Action.CREATE, actor, condition, request, {"condition_type": condition_type, "params": params, "name": name})
        return condition


def set_condition_active(*, actor, condition, is_active, request=None):
    return _set_active(condition, actor=actor, request=request, is_active=is_active)


def attach_condition(*, actor, role_permission, condition, request=None):
    with transaction.atomic():
        _lock_manager(actor)
        Role.objects.select_for_update().get(pk=role_permission.role_id)
        condition = Condition.objects.get(pk=condition.pk)
        _refuse_inactive(condition, _("An inactive condition cannot be attached."))
        link = RolePermissionCondition.objects.select_for_update().filter(
            role_permission_id=role_permission.pk, condition_id=condition.pk
        ).first()
        if link is not None:
            if link.is_active:
                raise ValidationError(_("This condition already applies to this role permission."))
            link.is_active = True
            _save(link, update_fields=["is_active", "updated_at"])
            _audit(AuditLog.Action.UPDATE, actor, link, request, {"is_active": {"old": False, "new": True}})
            return link
        link = RolePermissionCondition(role_permission_id=role_permission.pk, condition=condition)
        _save(link)
        _audit(AuditLog.Action.CREATE, actor, link, request, {"role_permission": role_permission.pk, "condition": condition.pk})
        return link


def detach_condition(*, actor, link, request=None):
    return _set_active(link, actor=actor, request=request, is_active=False)
