from django.core.exceptions import ValidationError as DjangoValidationError
from django.db.models import F
from django.utils import timezone
from drf_spectacular.utils import OpenApiParameter, OpenApiResponse, extend_schema, extend_schema_view
from rest_framework import mixins, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import ValidationError
from rest_framework.pagination import PageNumberPagination
from rest_framework.response import Response

from apps.authorization import engine
from core.query_params import query_bool
from apps.organisation.models import OrganisationUnit, Position

from .codes import CANCEL_INSTANCE, REASSIGN_TASK
from .models import StepType, WorkflowDefinition
from .serializers import (
    ActInputSerializer,
    DefinitionSerializer,
    EventSerializer,
    ReasonInputSerializer,
    ReassignInputSerializer,
    RunSerializer,
    RunStateSerializer,
    StartInputSerializer,
    TaskDetailSerializer,
    TaskSerializer,
)
from .services import queries, runtime
from .subjects import is_registered

UNAUTHENTICATED = OpenApiResponse(description="Missing or invalid token.")
NOT_FOUND = OpenApiResponse(description="No such task or run, or not one this account may read.")
REFUSED = OpenApiResponse(description="The authorization engine (or the task's seat) refused the operation; recorded.")
INVALID = OpenApiResponse(description="The input, or the task's or run's state, does not allow it.")


def invalid(error):
    if hasattr(error, "error_dict"):
        return ValidationError(error.message_dict)
    body = {"detail": error.messages}
    codes = [item.code for item in error.error_list if getattr(item, "code", None)]
    if codes:
        body["code"] = codes[0]
    return ValidationError(body)


def calling(service, **kwargs):
    try:
        return service(**kwargs)
    except DjangoValidationError as error:
        raise invalid(error) from error


class WorkflowPagination(PageNumberPagination):
    page_size = 20
    page_size_query_param = "page_size"
    max_page_size = 100


TASK_RESPONSES = {200: TaskDetailSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}
RUN_RESPONSES = {200: RunSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED, 404: NOT_FOUND}


@extend_schema_view(
    list=extend_schema(summary="The tasks this account may act on now", responses={200: TaskSerializer(many=True), 401: UNAUTHENTICATED}),
    retrieve=extend_schema(summary="A task of a run this account may read, with the actions offered to it",
                           responses={200: TaskDetailSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}),
)
class TaskViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    pagination_class = WorkflowPagination

    def get_queryset(self):
        if self.action == "list":
            tasks = queries.actionable_tasks(self.request.user)
            subject_type = self.request.query_params.get("subject_type")
            if subject_type:  # مثل halls.hallbooking: مهام قسم واحد فقط
                if not is_registered(subject_type):
                    raise ValidationError({"subject_type": "نوع الكيان غير مسجّل لسير العمل."})
                tasks = tasks.filter(instance__subject_type=subject_type)
            if query_bool(self.request, "inbox"):
                # صندوق المعالج: بلا مهام البداية (مكانها «طلباتي»)، الأقرب موعداً (فالمتأخر) أولاً.
                return tasks.exclude(step__step_type=StepType.START).order_by(F("due_at").asc(nulls_last=True), "opened_at", "pk")
            return tasks.order_by("opened_at", "pk")
        return queries.visible_tasks(self.request.user)

    def list(self, request, *args, **kwargs):
        tasks = self.get_queryset()
        page = self.paginate_queryset(tasks)
        rows = TaskSerializer(page, many=True).data
        subjects = queries.describe_tasks(page)
        for row, task in zip(rows, page):
            row["subject"] = subjects.get(task.pk, {})
        response = self.get_paginated_response(rows)
        if query_bool(request, "inbox"):
            # لدوائر الإحصاء في الصندوق: على كل المهام لا على الصفحة فقط.
            response.data["stats"] = {
                "total": tasks.count(),
                "overdue": tasks.filter(due_at__lt=timezone.now()).count(),
                "blocked": tasks.filter(status="BLOCKED").count(),
            }
        return response

    def get_serializer_class(self):
        return TaskSerializer if self.action == "list" else TaskDetailSerializer

    def retrieve(self, request, pk=None):
        task = self.get_object()
        actions = queries.available_actions(request.user, task)
        # تسهيل للواجهة فقط؛ الخدمات تعيد القرار تحت القفل.
        context = {"actions": actions, "can_reassign": bool(engine.authorize(request.user, REASSIGN_TASK, task)),
                   "can_cancel": bool(engine.authorize(request.user, CANCEL_INSTANCE, task.instance))}
        return Response(TaskDetailSerializer(task, context=context).data)

    @extend_schema(summary="Take an action on a task", request=ActInputSerializer, responses=RUN_RESPONSES)
    @action(detail=True, methods=["post"])
    def act(self, request, pk=None):
        task = self.get_object()
        data = ActInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        instance = calling(runtime.take_action, task=task, actor=request.user, request=request._request, **data.validated_data)
        return Response(RunSerializer(instance).data)

    @extend_schema(summary="Try a blocked task again on its own seat", request=None,
                   responses={**TASK_RESPONSES, 200: OpenApiResponse(description="{task, outcome}: OPENED or STILL_BLOCKED")})
    @action(detail=True, methods=["post"])
    def retry(self, request, pk=None):
        task, outcome = calling(runtime.retry_task, task=self.get_object(), actor=request.user, request=request._request)
        return Response({"task": TaskSerializer(task).data, "outcome": outcome})

    @extend_schema(summary="Move a live task to another seat, with a reason", request=ReassignInputSerializer,
                   responses={**TASK_RESPONSES, 200: TaskSerializer})
    @action(detail=True, methods=["post"])
    def reassign(self, request, pk=None):
        task = self.get_object()
        data = ReassignInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        unit = position = None
        if data.validated_data["unit"] is not None:
            unit = OrganisationUnit.objects.filter(pk=data.validated_data["unit"]).first()
            if unit is None:
                raise ValidationError({"unit": "لا توجد وحدة بهذا المعرّف."})
        if data.validated_data["position"] is not None:
            position = Position.objects.filter(pk=data.validated_data["position"]).first()
            if position is None:
                raise ValidationError({"position": "لا يوجد منصب بهذا المعرّف."})
        new_task = calling(runtime.reassign_task, task=task, actor=request.user, reason=data.validated_data["reason"],
                           unit=unit, position=position, request=request._request)
        return Response(TaskSerializer(new_task).data)


@extend_schema_view(
    list=extend_schema(
        summary="The runs this account may read",
        parameters=[OpenApiParameter("active", bool, description="Only running ones.")],
        responses={200: RunSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED},
    ),
    retrieve=extend_schema(summary="A run's state and its live tasks", responses={200: RunStateSerializer, 401: UNAUTHENTICATED, 404: NOT_FOUND}),
)
class RunViewSet(mixins.ListModelMixin, mixins.RetrieveModelMixin, viewsets.GenericViewSet):
    pagination_class = WorkflowPagination
    serializer_class = RunSerializer

    def get_queryset(self):
        active = query_bool(self.request, "active") if self.action == "list" else None
        return queries.visible_instances(self.request.user, active_only=bool(active)).select_related("final_step").order_by("-started_at", "-pk")

    def retrieve(self, request, pk=None):
        run = self.get_object()
        state = queries.instance_state(request.user, run)
        run.live_tasks = state["live_tasks"]
        return Response(RunStateSerializer(run, context={"subject": queries.subject_summary(request.user, run)}).data)

    @extend_schema(summary="A run's history, oldest first", responses={200: EventSerializer(many=True), 401: UNAUTHENTICATED, 404: NOT_FOUND})
    @action(detail=True, methods=["get"])
    def history(self, request, pk=None):
        events = queries.instance_history(request.user, self.get_object()).select_related("actor__profile")
        return Response(EventSerializer(events, many=True).data)

    @extend_schema(summary="Start a workflow on a subject", request=StartInputSerializer,
                   responses={201: RunSerializer, 400: INVALID, 401: UNAUTHENTICATED, 403: REFUSED})
    def create(self, request):
        data = StartInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        definition = WorkflowDefinition.objects.filter(pk=data.validated_data["definition"]).first()
        if definition is None:
            raise ValidationError({"definition": "لا يوجد تعريف سير عمل بهذا المعرّف."})
        run = calling(runtime.start_workflow, definition=definition, subject_id=data.validated_data["subject_id"],
                      actor=request.user, request=request._request)
        return Response(RunSerializer(run).data, status=status.HTTP_201_CREATED)

    @extend_schema(summary="Cancel a running workflow administratively, with a reason", request=ReasonInputSerializer, responses=RUN_RESPONSES)
    @action(detail=True, methods=["post"])
    def cancel(self, request, pk=None):
        data = ReasonInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        run = calling(runtime.cancel_instance, instance=self.get_object(), actor=request.user,
                      reason=data.validated_data["reason"], request=request._request)
        return Response(RunSerializer(run).data)


@extend_schema_view(
    list=extend_schema(
        summary="The published workflows this account may be offered to start (display: starting is decided on the subject)",
        parameters=[OpenApiParameter("subject_type", str, description="A registered subject type: <app_label>.<model_name>.")],
        responses={200: DefinitionSerializer(many=True), 400: INVALID, 401: UNAUTHENTICATED},
    ),
)
class StartableDefinitionViewSet(mixins.ListModelMixin, viewsets.GenericViewSet):
    serializer_class = DefinitionSerializer
    pagination_class = None

    def get_queryset(self):
        subject_type = self.request.query_params.get("subject_type")
        if subject_type is not None and not is_registered(subject_type):
            raise ValidationError({"subject_type": "نوع الكيان غير مسجّل لسير العمل."})
        return queries.startable_definitions(self.request.user, subject_type).order_by("code", "subject_type")

