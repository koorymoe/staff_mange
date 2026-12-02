from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import Q
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view, inline_serializer
from rest_framework import mixins, status, viewsets
from rest_framework import serializers as drf_serializers
from rest_framework.decorators import action
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.audit.models import AuditLog
from core.query_params import query_bool

from .models import User, UserType
from .serializers import ManagedUserSerializer, ManagedUserTypeSerializer, UserCreateSerializer, UserPasswordSerializer
from .services.management import (
    ACTIVITY_BUCKETS, DEVICE_BUCKETS, create_user, filter_by_activity, set_user_password, user_history, user_overview,
    user_statistics, visible_users, with_activity,
)
from .services.privileges import set_account_flags

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such account, or not one this account may view.")
REFUSED = OpenApiResponse(description="Refused by the authorization engine or the account rules.")
INVALID = OpenApiResponse(description="The input does not satisfy the account's rules.")


def _invalid(error):
    if hasattr(error, "error_dict"):
        return ValidationError(error.message_dict)
    return ValidationError({"detail": error.messages})


class UserPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


@extend_schema_view(list=extend_schema(summary="Active user types, for choosing an account's types",
                                       responses={200: ManagedUserTypeSerializer(many=True), 401: UNAUTHENTICATED}))
class ManagedUserTypeViewSet(mixins.ListModelMixin, viewsets.GenericViewSet):
    queryset = UserType.objects.filter(is_active=True).order_by("name")
    serializer_class = ManagedUserTypeSerializer
    pagination_class = None


@extend_schema_view(
    list=extend_schema(
        summary="Accounts this account may view (accounts.view_user)",
        parameters=[
            OpenApiParameter("search", str, description="Part of the username, name, email or a number."),
            OpenApiParameter("is_active", bool, description="Active or inactive only; omitted returns both."),
        ],
        responses={200: ManagedUserSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED},
    ),
    retrieve=extend_schema(summary="One account", responses={200: ManagedUserSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}),
)
class ManagedUserViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    serializer_class = ManagedUserSerializer
    pagination_class = UserPagination

    def get_queryset(self):
        queryset = with_activity(visible_users(
            self.request.user, User.objects.select_related("profile").prefetch_related("user_types")
        )).order_by("username")
        if self.action != "list":
            return queryset
        search = self.request.query_params.get("search", "").strip()
        if search:
            queryset = queryset.filter(
                Q(username__icontains=search) | Q(email__icontains=search) | Q(student_number__icontains=search)
                | Q(employee_number__icontains=search) | Q(profile__display_name__icontains=search)
                | Q(profile__first_name__icontains=search) | Q(profile__last_name__icontains=search)
            )
        is_active = query_bool(self.request, "is_active")
        if is_active is not None:
            queryset = queryset.filter(is_active=is_active)
        activity, device = self.request.query_params.get("activity"), self.request.query_params.get("device")
        errors = {}
        if activity and activity not in ACTIVITY_BUCKETS:
            errors["activity"] = f"قيمة غير مدعومة. المسموح: {', '.join(ACTIVITY_BUCKETS)}."
        if device and device not in DEVICE_BUCKETS:
            errors["device"] = f"قيمة غير مدعومة. المسموح: {', '.join(DEVICE_BUCKETS)}."
        if errors:
            raise ValidationError(errors)
        return filter_by_activity(queryset, activity, device)

    # --- ملخص الحسابات للمخططات ---
    @extend_schema(summary="Accounts by activity, last device and status (accounts.view_user)")
    @action(detail=False, methods=["get"], pagination_class=None)
    def overview(self, request):
        data = user_overview(request.user)
        if data is None:
            raise PermissionDenied("ليس لديك صلاحية لعرض إحصائيات الحسابات.")
        return Response(data)

    # --- آخر نشاطات حساب: لمدير النظام فقط مثل سجل التدقيق ---
    @extend_schema(summary="An account's latest audited actions (superuser only)")
    @action(detail=True, methods=["get"], pagination_class=None)
    def history(self, request, pk=None):
        if not request.user.is_superuser:
            raise PermissionDenied("سجل نشاط الحساب مقصور على مدير النظام.")
        user = self.get_object()
        try:
            limit = min(max(int(request.query_params.get("limit", 100)), 1), 300)
        except ValueError:
            raise ValidationError({"limit": "عدد غير صالح."})
        action_code = request.query_params.get("action") or None
        if action_code and action_code not in AuditLog.Action.values:
            raise ValidationError({"action": "إجراء غير معروف."})
        return Response([_history_row(entry, user) for entry in user_history(user, limit=limit, action=action_code)])

    def _account(self, user):
        return Response(ManagedUserSerializer(with_activity(User.objects.select_related("profile").prefetch_related("user_types")).get(pk=user.pk)).data)

    @extend_schema(summary="Create an ordinary account (accounts.add_user, GLOBAL)", request=UserCreateSerializer,
                   responses={201: ManagedUserSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = UserCreateSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = dict(data.validated_data)
        codes = list(dict.fromkeys(values.pop("user_types")))
        if len(codes) > 1:  # توجيه الكلية: نوع واحد لكل حساب، والصلاحيات تُعطى من النظام
            raise ValidationError({"user_types": ["اختر نوعاً واحداً للحساب."]})
        country_id = values.pop("phone_country", None)
        if country_id is not None:
            from .models import PhoneCountry

            values["phone_country"] = PhoneCountry.objects.filter(pk=country_id, is_active=True).first()
            if values["phone_country"] is None:
                raise ValidationError({"phone_country": ["دولة غير معروفة."]})
        try:
            from .services.phone import validate_new_phone_number

            validate_new_phone_number(values["phone"], values.get("phone_country"))
        except DjangoValidationError as error:
            raise ValidationError({"phone": error.messages}) from error
        types = list(UserType.objects.filter(code__in=codes))
        missing = sorted(set(codes) - {user_type.code for user_type in types})
        if missing:
            raise ValidationError({"user_types": [f"لا يوجد نوع مستخدم بالرمز: {code}" for code in missing]})
        try:
            user = create_user(actor=request.user, request=request._request, user_types=types, **values)
        except DjangoValidationError as error:
            raise _invalid(error) from error
        return Response(ManagedUserSerializer(user).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Set an account's password", request=UserPasswordSerializer,
                   responses={204: None, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"], url_path="set-password", url_name="set-password")
    def set_password(self, request, pk=None):
        user = self.get_object()
        data = UserPasswordSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        try:
            set_user_password(actor=request.user, user=user, password=data.validated_data["password"], request=request._request)
        except DjangoValidationError as error:
            raise ValidationError({"password": error.messages}) from error
        except DjangoPermissionDenied as refused:
            raise PermissionDenied(str(refused)) from refused
        return Response(status=status.HTTP_204_NO_CONTENT)

    def _set_active(self, request, active):
        user = self.get_object()
        try:
            set_account_flags(actor=request.user, user=user, request=request._request, is_active=active)
        except DjangoPermissionDenied as refused:
            raise PermissionDenied(str(refused)) from refused
        return self._account(user)

    @extend_schema(summary="Activate an account (an active superuser only)", request=None,
                   responses={200: ManagedUserSerializer, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def activate(self, request, pk=None):
        return self._set_active(request, True)

    @extend_schema(summary="Delete an account permanently (the active superuser only)", request=None,
                   responses={200: None, 204: None, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"], url_path="delete", url_name="delete")
    def delete_account(self, request, pk=None):
        """حذف نهائي لحساب، للمدير العام وحده: الحساب معطّل أولاً، ولا مدير، ولا نفسه، ولا مرتبط بسجلات حقيقية.
        check=true يعرض ما سيُحذف وما يمنع دون حذف؛ والتنفيذ يحتاج username مطابقاً للتأكيد."""
        from django.db import transaction

        from apps.audit.models import AuditLog
        from apps.audit.services import record_event

        from .management.commands.purge_test_accounts import _plan
        from .models.user import allow_test_account_purge

        actor = request.user
        if not (actor.is_active and actor.is_superuser):
            raise PermissionDenied("حذف الحسابات لمدير النظام فقط.")
        user = User.objects.filter(pk=pk).first()
        if user is None:
            raise NotFound()
        if user.pk == actor.pk:
            raise ValidationError({"detail": ["لا يمكنك حذف حسابك."]})
        if user.is_superuser or user.is_staff:
            raise ValidationError({"detail": ["حساب مدير لا يُحذف."]})
        if user.is_active:
            raise ValidationError({"detail": ["عطّل الحساب أولاً، ثم احذفه."]})
        roots, counts, blockers = _plan(user)
        summary = {"deletes": {label: n for label, n in sorted(counts.items())},
                   "blockers": {label: n for label, n in sorted(blockers.items())}}
        if str(request.data.get("check", "")).lower() in ("1", "true"):
            return Response(summary)
        if blockers:
            raise ValidationError({"detail": ["الحساب مرتبط بسجلات حقيقية فلا يُحذف (يبقى معطّلاً): "
                                              + "، ".join(f"{label} ×{n}" for label, n in summary["blockers"].items())]})
        if str(request.data.get("username", "")) != user.username:
            raise ValidationError({"username": ["اكتب اسم المستخدم كما هو للتأكيد."]})
        username = user.username
        with transaction.atomic(), allow_test_account_purge([user.pk]):
            for item in reversed(roots):
                item.delete()
            record_event(AuditLog.Action.DELETE, actor=actor, target=actor, request=request._request,
                         changes={"event": "account_deleted", "username": username, "deleted": summary["deletes"]})
        return Response(status=status.HTTP_204_NO_CONTENT)

    @extend_schema(summary="Deactivate an account (an active superuser only, never one's own)", request=None,
                   responses={200: ManagedUserSerializer, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND})
    @action(detail=True, methods=["post"])
    def deactivate(self, request, pk=None):
        return self._set_active(request, False)


def _target_label(entry):
    if not entry.target_content_type_id or entry.target_object_id is None:
        return ""
    try:
        target = entry.target
    except Exception:
        target = None
    return str(target)[:120] if target is not None else ""


# --- صف واحد من سجل حركة الحساب بأدق تفاصيله ---

def _actor_name(actor):
    if actor is None:
        return ""
    profile = getattr(actor, "profile", None)
    return (profile.name if profile is not None else "") or actor.get_username()


def _history_row(entry, user):
    changes = entry.changes if isinstance(entry.changes, dict) else {}
    return {
        "id": entry.pk,
        "direction": "by" if entry.actor_id == user.pk else "on",
        "actor": _actor_name(entry.actor),
        "action": entry.action,
        "action_label": entry.get_action_display(),
        "created_at": entry.created_at,
        "target_type": entry.target_content_type.model if entry.target_content_type else "",
        "target_app": entry.target_content_type.app_label if entry.target_content_type else "",
        "target_id": entry.target_object_id,
        "target_label": _target_label(entry),
        "ip_address": entry.ip_address,
        "device": entry.device_type,
        "os": entry.device_name,
        "browser": entry.browser,
        "user_agent": entry.user_agent[:300],
        "changes": {key: value for key, value in changes.items() if key != "_system"},
    }


class UserStatisticsView(APIView):
    @extend_schema(
        summary="Active accounts this account may view, by user type (accounts.view_user)",
        responses={
            200: inline_serializer("UserStatistics", {
                "users": drf_serializers.IntegerField(), "students": drf_serializers.IntegerField(),
                "teaching_staff": drf_serializers.IntegerField(), "employees": drf_serializers.IntegerField(),
            }),
            401: UNAUTHENTICATED, 403: REFUSED,
        },
    )
    def get(self, request):
        counts = user_statistics(request.user)
        if counts is None:
            raise PermissionDenied("ليس لديك صلاحية لعرض إحصائيات الحسابات.")
        return Response(counts)
