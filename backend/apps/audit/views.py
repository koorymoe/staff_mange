from django.contrib.contenttypes.models import ContentType
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, serializers, viewsets
from rest_framework.exceptions import ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.permissions import BasePermission
from rest_framework.response import Response
from rest_framework.views import APIView

from core.query_params import query_id

from .models import AuditLog

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
REFUSED = OpenApiResponse(description="Not an active superuser.")


class IsActiveSuperuser(BasePermission):
    message = "سجل التدقيق مقصور على مدير نظام فعّال."

    def has_permission(self, request, view):
        user = request.user
        return bool(user and user.is_authenticated and user.is_active and user.is_superuser)


class AuditEntrySerializer(serializers.ModelSerializer):
    actor = serializers.SerializerMethodField()
    target_type = serializers.SerializerMethodField()

    class Meta:
        model = AuditLog
        fields = [
            "id", "created_at", "actor", "action", "target_type", "target_object_id", "changes", "ip_address",
            "device_type", "device_name", "browser",
        ]
        read_only_fields = fields

    def get_actor(self, entry) -> str:
        return entry.actor_label()

    def get_target_type(self, entry) -> str | None:
        content_type = entry.target_content_type
        return None if content_type is None else f"{content_type.app_label}.{content_type.model}"


class AuditPagination(PageNumberPagination):
    page_size = 50
    page_size_query_param = "page_size"
    max_page_size = 200


def _date(request, name):
    value = request.query_params.get(name)
    if not value:
        return None
    field = serializers.DateField()
    try:
        return field.to_internal_value(value)
    except serializers.ValidationError as error:
        raise ValidationError({name: error.detail}) from error


@extend_schema_view(
    list=extend_schema(
        summary="Audit log entries, newest first",
        parameters=[
            OpenApiParameter("action", str, description="One action, e.g. AUTHZ_DECISION."),
            OpenApiParameter("actor", int, description="Only this account's entries."),
            OpenApiParameter("target_type", str, description="app_label.model, e.g. accounts.user."),
            OpenApiParameter("target_id", int, description="Only entries about this row (with target_type)."),
            OpenApiParameter("from", str, description="From this date (YYYY-MM-DD), inclusive."),
            OpenApiParameter("until", str, description="Until this date (YYYY-MM-DD), inclusive."),
        ],
        responses={200: AuditEntrySerializer(many=True), 400: OpenApiResponse(description="A filter value is invalid."),
                   401: UNAUTHENTICATED, 403: REFUSED},
    ),
)
class AuditEntryViewSet(mixins.ListModelMixin, viewsets.GenericViewSet):
    permission_classes = [IsActiveSuperuser]
    serializer_class = AuditEntrySerializer
    pagination_class = AuditPagination

    def get_queryset(self):
        queryset = AuditLog.objects.select_related("actor__profile", "target_content_type").order_by("-created_at", "-pk")
        action = self.request.query_params.get("action")
        if action:
            if action not in AuditLog.Action.values:
                raise ValidationError({"action": "قيمة غير معروفة."})
            queryset = queryset.filter(action=action)
        actor = query_id(self.request, "actor")
        if actor is not None:
            queryset = queryset.filter(actor_id=actor)
        target_type = self.request.query_params.get("target_type")
        if target_type:
            app_label, _, model = target_type.partition(".")
            content_type = ContentType.objects.filter(app_label=app_label, model=model).first()
            if content_type is None:
                raise ValidationError({"target_type": "نوع غير معروف."})
            queryset = queryset.filter(target_content_type=content_type)
            target_id = query_id(self.request, "target_id")
            if target_id is not None:
                queryset = queryset.filter(target_object_id=target_id)
        start, end = _date(self.request, "from"), _date(self.request, "until")
        if start:
            queryset = queryset.filter(created_at__date__gte=start)
        if end:
            queryset = queryset.filter(created_at__date__lte=end)
        return queryset


class AuditFiltersView(APIView):

    permission_classes = [IsActiveSuperuser]

    @extend_schema(summary="Audit log filter values", responses={200: OpenApiResponse(description="actions and target_types"), 401: UNAUTHENTICATED, 403: REFUSED})
    def get(self, request):
        used = AuditLog.objects.exclude(target_content_type=None).values_list("target_content_type", flat=True).distinct()
        types = ContentType.objects.filter(pk__in=list(used)).order_by("app_label", "model")
        return Response({
            "actions": [{"value": value, "label": label} for value, label in AuditLog.Action.choices],
            "target_types": [f"{row.app_label}.{row.model}" for row in types],
        })
