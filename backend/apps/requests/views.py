from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.db.models import Count, Prefetch
from django.core.exceptions import ValidationError as DjangoValidationError
from rest_framework import serializers, status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.accounts.models import UserType
from apps.profile.models import Profile
from apps.organisation.models import OrganisationUnit
from apps.workflow.models import WorkflowInstance, WorkflowTask
from apps.workflow.services.queries import visible_instances
from apps.workflow.services.runtime import can_withdraw as runtime_can_withdraw

from . import services, types
from .models import AdministrativeRequest, RequestType
from .workflow_subject import REQUEST


def _calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages}) from error
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused)) from refused


def _named(row):
    return {"id": row.pk, "code": getattr(row, "code", ""), "name_en": row.name_en, "name_ar": row.name_ar}


LIVE = ["OPEN", "BLOCKED"]


def _live_tasks():
    return WorkflowTask.objects.filter(status__in=LIVE).select_related("step").order_by("pk")


def _instances(rows):
    """آخر معاملة لكل طلب، بمهامها الحية، في استعلامين مهما كثرت الطلبات."""
    found = {}
    instances = WorkflowInstance.objects.filter(subject_type=REQUEST.key, subject_id__in=[row.pk for row in rows]).order_by(
        "subject_id", "-started_at", "-pk",
    ).prefetch_related(Prefetch("tasks", queryset=_live_tasks(), to_attr="live"))
    for instance in instances:
        found.setdefault(instance.subject_id, instance)
    return found


def _actor_name(user):
    if user is None:
        return None
    profile = getattr(user, "profile", None)
    return profile.name if profile is not None else user.username


def _payload(row, instance, *, user=None, with_history=False):
    live = getattr(instance, "live", None)
    if instance is not None and live is None:
        live = list(_live_tasks().filter(instance=instance))
    data = {
        "id": row.pk, "title": row.title, "body": row.body, "items": row.items, "created_at": row.created_at,
        "request_type": _named(row.request_type), "organisation_unit": _named(row.organisation_unit),
        "previous": row.previous_id, "is_active": row.is_active,
        # الحالة من المعاملة نفسها، لا من الطلب.
        "status": instance.status if instance else None,
        "instance": instance.pk if instance else None,
        "live_steps": [
            {"task": task.pk, "step": task.step.code, "step_type": task.step.step_type, "name_en": task.step.name_en,
             "name_ar": task.step.name_ar, "status": task.status, "unit": task.assigned_unit_name,
             "position": task.assigned_position_name, "due_at": task.due_at}
            for task in live or []
        ],
    }
    if with_history:
        data["history"] = [
            {"event": event.event_type, "action": event.action, "actor": _actor_name(event.actor),
             "comment": event.comment, "at": event.created_at,
             "to_step": event.to_step.code if event.to_step else None,
             "to_step_name": {"en": event.to_step.name_en, "ar": event.to_step.name_ar} if event.to_step else None}
            for event in instance.events.select_related("actor__profile", "to_step").order_by("created_at", "pk")
        ] if instance is not None else []
        # تسهيل للواجهة فقط؛ الخدمات تعيد الفحص كاملاً تحت القفل.
        data["can_resubmit"] = services.can_resubmit(row, instance, user)
        data["can_withdraw"] = runtime_can_withdraw(instance, user)
    return data


def _stats(rows):
    """أعداد طلبات المستخدم حسب المرحلة، على كل طلباته لا على الصفحة فقط (لدوائر الإحصاء)."""
    runs = WorkflowInstance.objects.filter(subject_type=REQUEST.key, subject_id__in=rows.values("pk"))
    counts = dict(runs.values_list("status").annotate(total=Count("pk")))
    returned = runs.filter(status="ACTIVE", tasks__status="OPEN", tasks__step__step_type="START").distinct().count()
    return {
        "total": rows.count(),
        "in_progress": counts.get("ACTIVE", 0) - returned,
        "returned": returned,
        "approved": counts.get("COMPLETED", 0),
        "rejected": counts.get("REJECTED", 0),
        "withdrawn": counts.get("CANCELLED", 0),
    }


def _detail(row, user):
    return _payload(row, services.instance_of(row), user=user, with_history=True)


class RequestPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


def _visible(user, pk):
    """صاحب الطلب، أو من يرى معاملته وفق قواعد workflow (المعالج الحالي). غير ذلك: 404 دون كشف وجوده."""
    row = AdministrativeRequest.objects.select_related("request_type", "organisation_unit").filter(pk=pk).first()
    if row is None:
        raise NotFound()
    profile = Profile.objects.filter(user_id=user.pk).first()
    if profile is not None and row.requester_id == profile.pk:
        return row
    instance = services.instance_of(row)
    if instance is not None and visible_instances(user).filter(pk=instance.pk).exists():
        return row
    raise NotFound()


class SubmitSerializer(serializers.Serializer):
    organisation_unit = serializers.IntegerField(min_value=1)
    request_type = serializers.IntegerField(min_value=1)
    title = serializers.CharField(max_length=200)
    body = serializers.CharField()
    previous = serializers.IntegerField(min_value=1, required=False, allow_null=True, default=None)
    items = serializers.ListField(child=serializers.DictField(), required=False, default=list, max_length=50)


class ResubmitSerializer(serializers.Serializer):
    title = serializers.CharField(max_length=200, required=False)
    body = serializers.CharField(required=False)


class WithdrawSerializer(serializers.Serializer):
    reason = serializers.CharField(max_length=500, required=False, allow_blank=True, default="")


class MyRequestsView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        profile = Profile.objects.filter(user_id=request.user.pk).first()
        rows = AdministrativeRequest.objects.filter(requester=profile).select_related("request_type", "organisation_unit").order_by(
            "-created_at", "-pk",
        )
        paginator = RequestPagination()
        page = paginator.paginate_queryset(rows, request, view=self)
        instances = _instances(page)
        response = paginator.get_paginated_response([_payload(row, instances.get(row.pk)) for row in page])
        response.data["stats"] = _stats(rows)
        return response

    def post(self, request):
        data = SubmitSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = data.validated_data
        unit = services.allowed_units(request.user).filter(pk=values["organisation_unit"]).first()
        kind = RequestType.objects.filter(pk=values["request_type"]).first()
        previous = AdministrativeRequest.objects.filter(pk=values["previous"]).first() if values["previous"] else None
        if values["previous"] and previous is None:
            raise ValidationError({"previous": "لا يوجد طلب بهذا المعرّف."})
        row, _instance = _calling(
            services.submit_request, actor=request.user, organisation_unit=unit, request_type=kind,
            title=values["title"], body=values["body"], previous=previous, items=values["items"], request=request._request,
        )
        return Response(_detail(row, request.user), status=status.HTTP_201_CREATED)


class AllowedUnitsView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        # ?type=<id>: وحداته التي يقبلها جمهور ذلك النوع فقط.
        wanted = request.query_params.get("type", "")
        kind = RequestType.objects.filter(pk=int(wanted)).first() if wanted.isdigit() else None
        return Response([_named(unit) for unit in services.allowed_units(request.user, kind)])


class RequestTypesView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        return Response([{**_named(kind), "asks_for_items": kind.asks_for_items} for kind in services.submittable_types(request.user)])


class RequestView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, pk):
        return Response(_detail(_visible(request.user, pk), request.user))


class ResubmitView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        row = _visible(request.user, pk)
        data = ResubmitSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.resubmit_request, actor=request.user, request_row=row, request=request._request, **data.validated_data)
        return Response(_detail(AdministrativeRequest.objects.get(pk=row.pk), request.user))


class WithdrawView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        row = _visible(request.user, pk)
        data = WithdrawSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        _calling(services.withdraw_request, actor=request.user, request_row=row, reason=data.validated_data["reason"],
                 request=request._request)
        return Response(_detail(row, request.user))


# --- إدارة أنواع الطلبات: كل قرار في types (المدير العام أو requests.manage_requesttype بنطاق عام) ---


def _type_row(kind):
    return {"id": kind.pk, "code": kind.code, "name_en": kind.name_en, "name_ar": kind.name_ar,
            "workflow_code": kind.workflow_code, "workflow_state": types.workflow_state(kind.workflow_code),
            "is_active": kind.is_active, "include_descendants": kind.include_descendants,
            "asks_for_items": kind.asks_for_items, "created_at": kind.created_at,
            "allowed_user_types": sorted(kind.allowed_user_types.values_list("pk", flat=True)),
            "allowed_units": sorted(kind.allowed_units.values_list("pk", flat=True))}


class TypeValuesSerializer(serializers.Serializer):
    code = serializers.CharField(max_length=100, required=False, allow_blank=True)
    name_en = serializers.CharField(max_length=300, required=False, allow_blank=True)
    name_ar = serializers.CharField(max_length=300, required=False, allow_blank=True, allow_null=True)
    workflow_code = serializers.CharField(max_length=100, required=False, allow_blank=True)
    is_active = serializers.BooleanField(required=False)
    include_descendants = serializers.BooleanField(required=False)
    asks_for_items = serializers.BooleanField(required=False)
    allowed_user_types = serializers.ListField(child=serializers.IntegerField(min_value=1), required=False, max_length=50)
    allowed_units = serializers.ListField(child=serializers.IntegerField(min_value=1), required=False, max_length=500)


class ManageTypesView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        _calling(types.require_manager, actor=request.user, request=request._request)
        return Response([_type_row(kind) for kind in RequestType.objects.order_by("name_en", "pk")])

    def post(self, request):
        data = TypeValuesSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        kind = _calling(types.create_request_type, actor=request.user, values=data.validated_data, request=request._request)
        return Response(_type_row(kind), status=status.HTTP_201_CREATED)


class ManageTypeView(APIView):
    """تعديل نوع وتفعيله وتعطيله. لا DELETE: الطلبات مربوطة بالنوع، والتعطيل بديل الحذف."""

    permission_classes = [IsAuthenticated]

    def patch(self, request, pk):
        _calling(types.require_manager, actor=request.user, request=request._request)
        kind = RequestType.objects.filter(pk=pk).first()
        if kind is None:
            raise NotFound()
        data = TypeValuesSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        kind = _calling(types.update_request_type, actor=request.user, request_type=kind, values=data.validated_data,
                        request=request._request)
        return Response(_type_row(kind))


class ManageWorkflowsView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        _calling(types.require_manager, actor=request.user, request=request._request)
        return Response(types.workflow_choices())


class ManageAudienceView(APIView):
    """خيارات جمهور النوع: أنواع الحسابات، ووحدات النسخة الفعّالة."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _calling(types.require_manager, actor=request.user, request=request._request)
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
        return Response({
            "user_types": [{"id": row.pk, "code": row.code, "name": row.name} for row in UserType.objects.filter(is_active=True).order_by("pk")],
            "units": [{**_named(row), "parent": row.parent_id} for row in units],
        })
