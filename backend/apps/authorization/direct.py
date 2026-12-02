"""الصلاحيات المباشرة لشخص: تختار الرموز له مباشرة (كما في لوحة Django) ويحفظها النظام في دور شخصي واحد
باسمه («personal-u<id>») مسند إليه بنطاق واحد. لا طريق جانبي: المحرك يقرأها كأي دور، وكل خطوة عبر الخدمات (أقفال وتدقيق)."""

from django.core.exceptions import ValidationError
from django.db import transaction
from django.utils.translation import gettext_lazy as _

from . import services
from .models import Permission, Role, RoleAssignment, RolePermission, Scope

PREFIX = "personal-u"
REVOKE_REASON = "تعديل الصلاحيات المباشرة"


def role_code(user):
    return f"{PREFIX}{user.pk}"


def current(user):
    """الرموز المباشرة الحالية ونطاقها (أو None إن لم يُسند الدور)."""
    role = Role.objects.filter(code=role_code(user)).first()
    if role is None or not role.is_active:
        return {"codes": [], "scope": None}
    codes = sorted(RolePermission.objects.filter(role=role, is_active=True).values_list("permission__code", flat=True))
    held = RoleAssignment.objects.filter(role=role, profile__user=user, is_active=True).select_related("scope").first()
    scope = None
    if held is not None:
        scope = {"type": held.scope.scope_type, "organisation": held.scope.organisation_id, "unit": held.scope.organisation_unit_id}
    return {"codes": codes, "scope": scope if codes else None}


def save(*, actor, user, codes, scope_type, organisation=None, organisation_unit=None, request=None):
    codes = sorted(set(codes))
    wanted = {row.code: row for row in Permission.objects.filter(code__in=codes)}
    unknown = [code for code in codes if code not in wanted]
    if unknown:
        raise ValidationError({"codes": _("Unknown permission codes: %(codes)s") % {"codes": ", ".join(unknown)}})
    profile = user.profile
    before = current(user)["codes"]
    with transaction.atomic():
        role = Role.objects.select_for_update().filter(code=role_code(user)).first()
        if role is None:
            if not codes:
                return current(user)
            role = services.create_role(actor=actor, request=request, code=role_code(user),
                                        name_en=f"Direct access: {user.username}", name_ar=f"صلاحيات مباشرة: {user.username}",
                                        description="دور شخصي تديره شاشة «الصلاحيات المباشرة». لا يُسند لغيره.")
        elif not role.is_active:
            services.set_role_active(actor=actor, role=role, is_active=True, request=request)

        links = {link.permission.code: link for link in RolePermission.objects.filter(role=role).select_related("permission")}
        for code, link in links.items():
            if link.is_active and code not in wanted:
                services.withdraw_role_permission(actor=actor, role_permission=link, request=request)
        for code, permission in wanted.items():
            if code not in links or not links[code].is_active:
                services.grant_role_permission(actor=actor, role=role, permission=permission, request=request)

        held = list(RoleAssignment.objects.filter(role=role, profile=profile, is_active=True).select_related("scope"))
        if not codes:
            for assignment in held:
                services.revoke_role(actor=actor, assignment=assignment, reason=REVOKE_REASON, request=request)
            _notify(user, before, actor)
            return current(user)
        scope, _created = services.get_or_create_scope(actor=actor, request=request, scope_type=scope_type,
                                                       organisation=organisation, organisation_unit=organisation_unit)
        if any(assignment.scope_id == scope.pk for assignment in held):
            others = [assignment for assignment in held if assignment.scope_id != scope.pk]
        else:
            others = held
            services.assign_role(actor=actor, request=request, profile=profile, role=role, scope=scope)
        for assignment in others:
            services.revoke_role(actor=actor, assignment=assignment, reason=REVOKE_REASON, request=request)
        _notify(user, before, actor)
    return current(user)


def _notify(user, before, actor):
    from django.utils import timezone

    from . import notify

    notify.direct_changed(user, before, current(user)["codes"], actor, stamp=timezone.now().strftime("%Y%m%d%H%M%S%f"))


def scope_types():
    return [choice for choice, _label in Scope.Type.choices]
