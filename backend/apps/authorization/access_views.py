"""مركز الصلاحيات: قراءة فقط، لـ superuser الفعّال (مثل بقية واجهات إدارة الصلاحيات).

- ملف الشخص: انتماءاته ومناصبه وأدواره المباشرة وأدوار مناصبه، وكل رمز يملكه ومن أين جاءه.
  المصدر هو engine._grants نفسه — الدالة التي يحكم بها المحرك — فالشرح يطابق القرار ولا يخمّنه.
- حمَلة رمز: من يملك رمزاً بعينه (بدور مباشر أو بدور منصب)، ونطاقه.
لا كتابة هنا؛ الإضافة والسحب عبر الواجهات القائمة (roles / assignments / position-roles) وخدماتها المدقّقة.
"""

from django.contrib.auth import get_user_model
from django.db.models import Q
from django.utils import timezone
from rest_framework.exceptions import NotFound
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.profile.models import Profile
from apps.organisation.models import Organisation, OrganisationUnit, PositionAssignment, UnitMembership
from apps.organisation.services import in_period

from . import engine, targets
from .models import Permission, PositionRole, RoleAssignment, RolePermission
from .views import ManagerAPI

User = get_user_model()


def _name(row):
    return (getattr(row, "name_ar", None) or getattr(row, "name_en", None) or getattr(row, "code", "")) if row else None


def _scope_label(scope_type, organisation_id=None, unit_id=None, names=None):
    names = names or {}
    anchor = names.get(("u", unit_id)) if unit_id else names.get(("o", organisation_id)) if organisation_id else None
    return {"type": scope_type, "anchor": anchor}


def _grants(user):
    profile_id = Profile.objects.filter(user_id=user.pk).values_list("pk", flat=True).first()
    if profile_id is None:
        return []
    requester = engine._Requester(user.pk, profile_id, False)
    active = list(Permission.objects.filter(is_active=True).values_list("pk", flat=True))
    return engine._grants(requester, active, timezone.localdate(), targets.UnitTree(), engine._Versions())


def _names(grants):
    units = {g.unit_id for g in grants if g.unit_id} | {g.source_unit_id for g in grants if g.source_unit_id}
    orgs = {g.organisation_id for g in grants if g.organisation_id}
    names = {("u", pk): _name(row) for pk, row in OrganisationUnit.objects.in_bulk(units).items()}
    names.update({("o", pk): _name(row) for pk, row in Organisation.objects.in_bulk(orgs).items()})
    return names


class PersonAccessView(ManagerAPI, APIView):
    def get(self, request, user_id):
        user = User.objects.filter(pk=user_id).select_related("profile").first()
        if user is None:
            raise NotFound("لا يوجد حساب بهذا المعرّف.")
        today = timezone.localdate()
        profile = getattr(user, "profile", None)
        memberships = UnitMembership.objects.filter(profile=profile, is_active=True).select_related(
            "organisation_unit", "membership_type").order_by("-start_date") if profile else []
        positions = PositionAssignment.objects.filter(profile=profile, is_active=True).select_related(
            "position", "organisation_unit").order_by("-start_date") if profile else []
        direct = RoleAssignment.objects.filter(profile=profile).select_related(
            "role", "scope__organisation", "scope__organisation_unit").order_by("-is_active", "-valid_from") if profile else []
        grants = _grants(user) if user.is_active else []
        names = _names(grants)
        meta = {row.code: row for row in Permission.objects.filter(code__in={g.code for g in grants})}
        by_code = {}
        for grant in grants:
            entry = by_code.setdefault(grant.code, {
                "code": grant.code, "name_ar": getattr(meta.get(grant.code), "name_ar", ""),
                "name_en": getattr(meta.get(grant.code), "name_en", ""), "sources": []})
            entry["sources"].append({
                "via": "role" if grant.source == engine.ROLE_ASSIGNMENT else "position",
                "role": grant.role, "scope": _scope_label(grant.scope_type, grant.organisation_id, grant.unit_id, names),
                "from_unit": names.get(("u", grant.source_unit_id)) if grant.source_unit_id else None,
                "conditions": len(grant.conditions), "active": grant.dead is None, "inactive_reason": grant.dead,
            })
        return Response({
            "user": {"id": user.pk, "username": user.get_username(), "name": getattr(profile, "name", "") or user.get_username(),
                     "is_active": user.is_active, "is_superuser": user.is_superuser, "has_profile": profile is not None},
            "memberships": [{"id": row.pk, "unit": {"id": row.organisation_unit_id, "name": _name(row.organisation_unit)},
                             "type": _name(row.membership_type), "start_date": row.start_date, "end_date": row.end_date,
                             "current": row.start_date <= today and (row.end_date is None or row.end_date >= today)}
                            for row in memberships],
            "positions": [{"id": row.pk, "position": {"id": row.position_id, "name": _name(row.position)},
                           "unit": {"id": row.organisation_unit_id, "name": _name(row.organisation_unit)},
                           "type": row.assignment_type, "start_date": row.start_date, "end_date": row.end_date,
                           "current": PositionAssignment.objects.filter(in_period(today), pk=row.pk).exists()}
                          for row in positions],
            "direct_roles": [{"id": row.pk, "role": {"id": row.role_id, "code": row.role.code, "name": _name(row.role)},
                              "scope": {"type": row.scope.scope_type, "anchor": _name(row.scope.organisation_unit or row.scope.organisation)},
                              "valid_from": row.valid_from, "valid_until": row.valid_until, "is_active": row.is_active,
                              "current": row.is_active and row.valid_from <= today and (row.valid_until is None or row.valid_until >= today)}
                             for row in direct],
            "permissions": sorted(by_code.values(), key=lambda row: row["code"]),
            "current_memberships": sum(1 for row in memberships if row.start_date <= today and (row.end_date is None or row.end_date >= today)),
        })


class PermissionHoldersView(ManagerAPI, APIView):
    """من يملك رمزاً: بإسناد دور مباشر أو بدور يمنحه منصب يشغله الآن. (superuser يُذكر منفصلاً: يتجاوز إن وُجد الرمز.)"""

    def get(self, request):
        code = (request.query_params.get("code") or "").strip()
        permission = Permission.objects.filter(code=code).first()
        if permission is None:
            raise NotFound("رمز غير موجود في الفهرس.")
        today = timezone.localdate()
        links = RolePermission.objects.filter(permission=permission, is_active=True, role__is_active=True).select_related("role")
        roles = {link.role_id: link.role for link in links}
        holders = []
        for row in RoleAssignment.objects.filter(Q(valid_until__isnull=True) | Q(valid_until__gte=today), is_active=True,
                                                 valid_from__lte=today, role_id__in=roles).select_related(
                "profile__user", "role", "scope__organisation", "scope__organisation_unit"):
            holders.append({"user": {"id": row.profile.user_id, "name": row.profile.name}, "via": "role", "role": row.role.code,
                            "scope": {"type": row.scope.scope_type, "anchor": _name(row.scope.organisation_unit or row.scope.organisation)}})
        conferring = PositionRole.objects.filter(is_active=True, role_id__in=roles).select_related("role", "position", "position_kind")
        for link in conferring:
            seats = PositionAssignment.objects.filter(in_period(today)).select_related("profile", "organisation_unit")
            seats = seats.filter(position_id=link.position_id) if link.position_id else seats.filter(position__kind_id=link.position_kind_id)
            for seat in seats:
                holders.append({"user": {"id": seat.profile.user_id, "name": seat.profile.name}, "via": "position", "role": link.role.code,
                                "scope": {"type": link.scope_type, "anchor": _name(seat.organisation_unit)},
                                "position": _name(link.position or link.position_kind)})
        return Response({
            "permission": {"code": permission.code, "name_ar": permission.name_ar, "name_en": permission.name_en,
                           "is_active": permission.is_active},
            "roles": [{"id": role.pk, "code": role.code, "name": _name(role)} for role in roles.values()],
            "holders": holders,
            "superusers": list(User.objects.filter(is_superuser=True, is_active=True).values("id", "username")),
        })
