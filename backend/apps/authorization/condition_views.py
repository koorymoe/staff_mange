"""شروط الصلاحيات من الواجهة: إنشاء الشرط وتعطيله، وربطه بصلاحية داخل دور وفكّه. للمدير العام فقط،
وكل التغيير يمر بالخدمات نفسها التي تستعملها لوحة Django (تدقيق وأقفال). لا حذف."""

from drf_spectacular.utils import extend_schema
from rest_framework import status
from rest_framework.exceptions import NotFound, ValidationError
from rest_framework.response import Response
from rest_framework.views import APIView

from . import services
from .models import Condition, RolePermission, RolePermissionCondition
from .views import ManagerAPI, _calling


def _condition(row):
    return {"id": row.pk, "name": row.name, "condition_type": row.condition_type, "params": row.params,
            "is_active": row.is_active, "label": str(row)}


def _link(row):
    rp = row.role_permission
    return {"id": row.pk, "is_active": row.is_active, "condition": _condition(row.condition),
            "role": {"id": rp.role_id, "code": rp.role.code, "name_ar": rp.role.name_ar, "name_en": rp.role.name_en},
            "permission": {"code": rp.permission.code, "name_ar": rp.permission.name_ar, "name_en": rp.permission.name_en}}


def _links():
    return RolePermissionCondition.objects.select_related(
        "condition", "role_permission__role", "role_permission__permission").order_by("-is_active", "pk")


@extend_schema(exclude=True)
class ConditionsView(ManagerAPI, APIView):
    def get(self, request):
        return Response([_condition(row) for row in Condition.objects.order_by("-is_active", "condition_type", "pk")])

    def post(self, request):
        data = request.data if isinstance(request.data, dict) else {}
        params = data.get("params", {})
        if not isinstance(params, dict):
            raise ValidationError({"params": "يجب أن تكون المعاملات كائن JSON."})
        row = _calling(services.create_condition, actor=request.user, request=request._request,
                       condition_type=str(data.get("condition_type", "")), params=params, name=str(data.get("name", "")).strip())
        return Response(_condition(row), status=status.HTTP_201_CREATED)


@extend_schema(exclude=True)
class ConditionActiveView(ManagerAPI, APIView):
    def post(self, request, pk, state):
        row = Condition.objects.filter(pk=pk).first()
        if row is None or state not in ("activate", "deactivate"):
            raise NotFound()
        row = _calling(services.set_condition_active, actor=request.user, request=request._request,
                       condition=row, is_active=state == "activate")
        return Response(_condition(row))


@extend_schema(exclude=True)
class ConditionLinksView(ManagerAPI, APIView):
    def get(self, request):
        return Response([_link(row) for row in _links()])

    def post(self, request):
        data = request.data if isinstance(request.data, dict) else {}
        role_permission = RolePermission.objects.filter(
            role_id=data.get("role"), permission__code=data.get("permission"), is_active=True).first()
        if role_permission is None:
            raise ValidationError({"permission": "هذه الصلاحية غير ممنوحة لهذا الدور."})
        condition = Condition.objects.filter(pk=data.get("condition")).first()
        if condition is None:
            raise ValidationError({"condition": "لا يوجد شرط بهذا المعرّف."})
        link = _calling(services.attach_condition, actor=request.user, request=request._request,
                        role_permission=role_permission, condition=condition)
        return Response(_link(_links().get(pk=link.pk)), status=status.HTTP_201_CREATED)


@extend_schema(exclude=True)
class ConditionLinkDetachView(ManagerAPI, APIView):
    def post(self, request, pk):
        link = RolePermissionCondition.objects.filter(pk=pk).first()
        if link is None:
            raise NotFound()
        _calling(services.detach_condition, actor=request.user, request=request._request, link=link)
        return Response(_link(_links().get(pk=pk)))


@extend_schema(exclude=True)
class DirectPermissionsView(ManagerAPI, APIView):
    """الصلاحيات المباشرة لشخص: GET الحالية، PUT {codes, scope_type, organisation?, unit?} تستبدلها كلها."""

    def _user(self, user_id):
        from django.contrib.auth import get_user_model
        user = get_user_model().objects.filter(pk=user_id).select_related("profile").first()
        if user is None or not hasattr(user, "profile"):
            raise NotFound()
        return user

    def get(self, request, user_id):
        from . import direct
        return Response(direct.current(self._user(user_id)))

    def put(self, request, user_id):
        from apps.organisation.models import Organisation, OrganisationUnit

        from . import direct
        user = self._user(user_id)
        data = request.data if isinstance(request.data, dict) else {}
        codes = data.get("codes", [])
        if not isinstance(codes, list) or not all(isinstance(code, str) for code in codes):
            raise ValidationError({"codes": "قائمة رموز الصلاحيات."})
        scope_type = str(data.get("scope_type", ""))
        if codes and scope_type not in direct.scope_types():
            raise ValidationError({"scope_type": "اختر نطاق الصلاحيات."})
        organisation = Organisation.objects.filter(pk=data.get("organisation")).first() if data.get("organisation") else None
        unit = OrganisationUnit.objects.filter(pk=data.get("unit")).first() if data.get("unit") else None
        return Response(_calling(direct.save, actor=request.user, request=request._request, user=user, codes=codes,
                                 scope_type=scope_type, organisation=organisation, organisation_unit=unit))
