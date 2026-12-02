"""إدارة تعريفات المسارات من الواجهة. كل كتابة عبر خدمات workflow (save_part / delete_part / publish_definition /
manage)، فلا طريق يتجاوز الصلاحية أو حماية المسودة أو التدقيق. لا DELETE لتعريف غير مسودة."""

from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from rest_framework import serializers, status
from rest_framework.exceptions import NotFound, PermissionDenied
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.organisation.models import OrganisationUnit, Position, PositionKind

from .models import (
    AssignmentStrategy,
    DefinitionStatus,
    StepType,
    TransitionAction,
    WorkflowDefinition,
    WorkflowStep,
    WorkflowTransition,
    WithdrawPolicy,
)
from .services import manage
from .services.definitions import delete_part, save_part
from .services.publishing import publish_definition
from .subjects import registered_subjects
from .validation import definition_problems
from .views import calling

# SYSTEM مرفوضة عند التحقق، فلا تُعرض.
STEP_TYPES = [value for value in StepType.values if value != StepType.SYSTEM]


def _call(service, **kwargs):
    try:
        return calling(service, **kwargs)
    except DjangoPermissionDenied as refused:
        raise PermissionDenied(str(refused)) from refused


def _named(row):
    return None if row is None else {"id": row.pk, "name_en": row.name_en, "name_ar": row.name_ar}


def _summary(definition):
    return {"id": definition.pk, "code": definition.code, "version": definition.version, "subject_type": definition.subject_type,
            "name_en": definition.name_en, "name_ar": definition.name_ar, "status": definition.status,
            "activated_at": definition.activated_at, "predecessor": definition.predecessor_id,
            "withdraw_policy": definition.withdraw_policy, "past_handlers_see": definition.past_handlers_see,
            "created_at": definition.created_at}


def _detail(definition):
    steps = WorkflowStep.objects.filter(definition=definition).select_related("unit", "position", "position_kind").order_by("order", "pk")
    transitions = WorkflowTransition.objects.filter(definition=definition).order_by("from_step_id", "action", "pk")
    return {
        **_summary(definition),
        "steps": [{"id": row.pk, "code": row.code, "name_en": row.name_en, "name_ar": row.name_ar, "step_type": row.step_type,
                   "order": row.order, "assignment_strategy": row.assignment_strategy, "unit": _named(row.unit),
                   "position": _named(row.position), "position_kind": _named(row.position_kind), "due_days": row.due_days,
                   "escalate_own": row.escalate_own}
                  for row in steps],
        "transitions": [{"id": row.pk, "from_step": row.from_step_id, "to_step": row.to_step_id, "action": row.action,
                         "requires_comment": row.requires_comment, "conditions": row.conditions.count()} for row in transitions],
        "problems": [{"code": problem.code, "message": str(problem.message), "ref": problem.ref}
                     for problem in definition_problems(definition)] if definition.status == DefinitionStatus.DRAFT else [],
    }


def _definition(pk):
    row = WorkflowDefinition.objects.filter(pk=pk).first()
    if row is None:
        raise NotFound()
    return row


class DefinitionInput(serializers.Serializer):
    code = serializers.CharField(max_length=100, required=False, allow_blank=True)
    subject_type = serializers.CharField(max_length=100, required=False, allow_blank=True)
    name_en = serializers.CharField(max_length=300, required=False, allow_blank=True)
    name_ar = serializers.CharField(max_length=300, required=False, allow_blank=True, allow_null=True)
    withdraw_policy = serializers.ChoiceField(choices=WithdrawPolicy.values, required=False)
    past_handlers_see = serializers.BooleanField(required=False)


class StepInput(serializers.Serializer):
    code = serializers.CharField(max_length=100, required=False, allow_blank=True)
    name_en = serializers.CharField(max_length=300, required=False, allow_blank=True)
    name_ar = serializers.CharField(max_length=300, required=False, allow_blank=True, allow_null=True)
    step_type = serializers.ChoiceField(choices=STEP_TYPES, required=False)
    order = serializers.IntegerField(min_value=0, required=False)
    assignment_strategy = serializers.ChoiceField(choices=AssignmentStrategy.values, required=False)
    unit = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    position = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    position_kind = serializers.IntegerField(min_value=1, required=False, allow_null=True)
    due_days = serializers.IntegerField(min_value=1, max_value=365, required=False, allow_null=True)
    escalate_own = serializers.BooleanField(required=False)


class TransitionInput(serializers.Serializer):
    from_step = serializers.IntegerField(min_value=1, required=False)
    to_step = serializers.IntegerField(min_value=1, required=False)
    action = serializers.ChoiceField(choices=TransitionAction.values, required=False)
    requires_comment = serializers.BooleanField(required=False)


def _valid(serializer_class, request):
    data = serializer_class(data=request.data)
    data.is_valid(raise_exception=True)
    return data.validated_data


class DefinitionsView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(manage.require_read, actor=request.user, request=request._request)
        rows = WorkflowDefinition.objects.order_by("subject_type", "code", "-version")
        subject = request.query_params.get("subject_type")
        if subject:
            rows = rows.filter(subject_type=subject)
        return Response([_summary(row) for row in rows])

    def post(self, request):
        values = _valid(DefinitionInput, request)
        row = _call(manage.create_definition, actor=request.user, code=values.get("code", ""),
                    subject_type=values.get("subject_type", ""), name_en=values.get("name_en", ""),
                    name_ar=values.get("name_ar") or "", request=request._request)
        return Response(_detail(row), status=status.HTTP_201_CREATED)


class DefinitionView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request, pk):
        _call(manage.require_read, actor=request.user, request=request._request)
        return Response(_detail(_definition(pk)))

    def patch(self, request, pk):
        row = _definition(pk)
        values = _valid(DefinitionInput, request)
        for name in ("name_en", "name_ar"):
            if name in values:
                setattr(row, name, values[name] or (None if name == "name_ar" else ""))
        for name in ("withdraw_policy", "past_handlers_see"):
            if name in values:
                setattr(row, name, values[name])
        _call(save_part, instance=row, actor=request.user, request=request._request)
        return Response(_detail(row))

    def delete(self, request, pk):
        _call(manage.delete_draft, actor=request.user, definition=_definition(pk), request=request._request)
        return Response(status=status.HTTP_204_NO_CONTENT)


class PublishView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        row = _call(publish_definition, definition=_definition(pk), actor=request.user, request=request._request)
        return Response(_detail(row))


class NewVersionView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        row = _call(manage.new_version, actor=request.user, source=_definition(pk), request=request._request)
        return Response(_detail(row), status=status.HTTP_201_CREATED)


def _apply_step(step, values):
    for name in ("code", "name_en", "step_type", "order", "assignment_strategy", "due_days", "escalate_own"):
        if name in values:
            setattr(step, name, values[name])
    if "name_ar" in values:
        step.name_ar = values["name_ar"] or None
    if "unit" in values:
        step.unit_id = values["unit"]
        if values["unit"] is not None and not OrganisationUnit.objects.filter(pk=values["unit"]).exists():
            raise serializers.ValidationError({"unit": ["No such unit."]})
    if "position" in values:
        step.position_id = values["position"]
        if values["position"] is not None and not Position.objects.filter(pk=values["position"]).exists():
            raise serializers.ValidationError({"position": ["No such position."]})
    if "position_kind" in values:
        step.position_kind_id = values["position_kind"]
        if values["position_kind"] is not None and not PositionKind.objects.filter(pk=values["position_kind"]).exists():
            raise serializers.ValidationError({"position_kind": ["No such position kind."]})
    return step


class StepsView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        definition = _definition(pk)
        step = _apply_step(WorkflowStep(definition=definition), _valid(StepInput, request))
        _call(save_part, instance=step, actor=request.user, request=request._request)
        return Response(_detail(definition), status=status.HTTP_201_CREATED)


class StepView(APIView):
    permission_classes = [IsAuthenticated]

    def _step(self, pk, step_pk):
        step = WorkflowStep.objects.filter(pk=step_pk, definition_id=pk).first()
        if step is None:
            raise NotFound()
        return step

    def patch(self, request, pk, step_pk):
        step = _apply_step(self._step(pk, step_pk), _valid(StepInput, request))
        _call(save_part, instance=step, actor=request.user, request=request._request)
        return Response(_detail(_definition(pk)))

    def delete(self, request, pk, step_pk):
        step = self._step(pk, step_pk)
        if WorkflowTransition.objects.filter(from_step=step).exists() or WorkflowTransition.objects.filter(to_step=step).exists():
            raise serializers.ValidationError({"detail": ["Delete this step's transitions first."]})
        _call(delete_part, instance=step, actor=request.user, request=request._request)
        return Response(_detail(_definition(pk)))


class TransitionsView(APIView):
    permission_classes = [IsAuthenticated]

    def post(self, request, pk):
        definition = _definition(pk)
        values = _valid(TransitionInput, request)
        steps = {row.pk: row for row in WorkflowStep.objects.filter(definition=definition,
                                                                     pk__in=[values.get("from_step"), values.get("to_step")])}
        errors = {name: ["Choose a step of this workflow."] for name in ("from_step", "to_step") if values.get(name) not in steps}
        if "action" not in values:
            errors["action"] = ["Choose the action."]
        if errors:
            raise serializers.ValidationError(errors)
        row = WorkflowTransition(from_step=steps[values["from_step"]], to_step=steps[values["to_step"]], action=values["action"],
                                 requires_comment=values.get("requires_comment", False))
        _call(save_part, instance=row, actor=request.user, request=request._request)
        return Response(_detail(definition), status=status.HTTP_201_CREATED)


class TransitionView(APIView):
    permission_classes = [IsAuthenticated]

    def _row(self, pk, transition_pk):
        row = WorkflowTransition.objects.select_related("from_step", "to_step").filter(pk=transition_pk, definition_id=pk).first()
        if row is None:
            raise NotFound()
        return row

    def patch(self, request, pk, transition_pk):
        row = self._row(pk, transition_pk)
        values = _valid(TransitionInput, request)
        if "requires_comment" in values:
            row.requires_comment = values["requires_comment"]
        _call(save_part, instance=row, actor=request.user, request=request._request)
        return Response(_detail(_definition(pk)))

    def delete(self, request, pk, transition_pk):
        row = self._row(pk, transition_pk)
        if row.conditions.exists():
            raise serializers.ValidationError({"detail": ["This transition has conditions; remove them in the admin first."]})
        _call(delete_part, instance=row, actor=request.user, request=request._request)
        return Response(_detail(_definition(pk)))


class ChoicesView(APIView):
    """قوائم الاختيار للنموذج: الموضوعات المسجّلة والقيم المسموحة، ووحدات النسخة الفعّالة ومناصبها."""

    permission_classes = [IsAuthenticated]

    def get(self, request):
        _call(manage.require_read, actor=request.user, request=request._request)
        units = OrganisationUnit.objects.filter(is_active=True, structure_version__is_active=True).order_by("sort_order", "pk")
        positions = Position.objects.filter(is_active=True, unit__is_active=True, unit__structure_version__is_active=True).order_by("pk")
        return Response({
            "subjects": [{"key": key, "label": str(subject.label)} for key, subject in registered_subjects().items()],
            "step_types": [{"value": value, "label": str(StepType(value).label)} for value in STEP_TYPES],
            "strategies": [{"value": value, "label": str(label)} for value, label in AssignmentStrategy.choices],
            "actions": [{"value": value, "label": str(label)} for value, label in TransitionAction.choices],
            "withdraw_policies": [{"value": value, "label": str(label)} for value, label in WithdrawPolicy.choices],
            "units": [_named(row) for row in units],
            "positions": [{**_named(row), "unit": row.unit_id} for row in positions],
            "position_kinds": [_named(row) for row in PositionKind.objects.filter(is_active=True).order_by("name_ar", "pk")],
        })
