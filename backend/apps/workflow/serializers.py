from drf_spectacular.utils import extend_schema_field
from rest_framework import serializers

from .models import TransitionAction, WorkflowDefinition, WorkflowEvent, WorkflowInstance, WorkflowStep, WorkflowTask, WorkflowTransition


class StepSerializer(serializers.ModelSerializer):
    class Meta:
        model = WorkflowStep
        fields = ["id", "code", "name_en", "name_ar", "step_type"]
        read_only_fields = fields


class DefinitionSerializer(serializers.ModelSerializer):
    class Meta:
        model = WorkflowDefinition
        fields = ["id", "code", "version", "name_en", "name_ar", "subject_type"]
        read_only_fields = fields


class ActionSerializer(serializers.ModelSerializer):

    label = serializers.SerializerMethodField()
    to_step = StepSerializer(read_only=True)

    class Meta:
        model = WorkflowTransition
        fields = ["action", "label", "requires_comment", "to_step"]
        read_only_fields = fields

    def get_label(self, transition) -> str:
        return str(TransitionAction(transition.action).label)


class SeatSerializer(serializers.Serializer):

    strategy = serializers.CharField(source="assignment_strategy")
    unit = serializers.IntegerField(source="assigned_unit_id", allow_null=True)
    unit_name = serializers.CharField(source="assigned_unit_name")
    position = serializers.IntegerField(source="assigned_position_id", allow_null=True)
    position_name = serializers.CharField(source="assigned_position_name")
    assignee = serializers.IntegerField(source="assignee_id", allow_null=True)


class RunReferenceSerializer(serializers.ModelSerializer):
    definition = DefinitionSerializer(read_only=True)

    class Meta:
        model = WorkflowInstance
        fields = ["id", "definition", "subject_type", "subject_id", "status"]
        read_only_fields = fields


class TaskSerializer(serializers.ModelSerializer):
    run = RunReferenceSerializer(source="instance", read_only=True)
    step = StepSerializer(read_only=True)
    seat = SeatSerializer(source="*", read_only=True)

    class Meta:
        model = WorkflowTask
        fields = ["id", "run", "step", "status", "blocked_reason", "seat", "opened_at", "due_at", "closed_at"]
        read_only_fields = fields


class TaskDetailSerializer(TaskSerializer):

    can_act = serializers.SerializerMethodField()
    available_actions = serializers.SerializerMethodField()

    class Meta(TaskSerializer.Meta):
        fields = [*TaskSerializer.Meta.fields, "can_act", "available_actions", "can_reassign", "can_cancel"]
        read_only_fields = fields

    can_reassign = serializers.SerializerMethodField()
    can_cancel = serializers.SerializerMethodField()

    def get_can_reassign(self, task) -> bool:
        return bool(self.context.get("can_reassign"))

    def get_can_cancel(self, task) -> bool:
        return bool(self.context.get("can_cancel"))

    def get_can_act(self, task) -> bool:
        return bool(self.context.get("actions"))

    @extend_schema_field(ActionSerializer(many=True))
    def get_available_actions(self, task):
        return ActionSerializer(self.context.get("actions", []), many=True).data


class EventSerializer(serializers.ModelSerializer):
    from_step = StepSerializer(read_only=True)
    to_step = StepSerializer(read_only=True)
    actor = serializers.SerializerMethodField()

    class Meta:
        model = WorkflowEvent
        fields = ["id", "event_type", "task", "previous_task", "action", "from_step", "to_step", "actor", "comment", "created_at"]
        read_only_fields = fields

    @extend_schema_field(serializers.DictField(allow_null=True))
    def get_actor(self, event):
        user = event.actor
        if user is None:
            return None
        profile = getattr(user, "profile", None)
        return {"id": user.pk, "display_name": profile.name if profile is not None else user.get_username()}


class RunSerializer(serializers.ModelSerializer):
    definition = DefinitionSerializer(read_only=True)
    final_step = StepSerializer(read_only=True)

    class Meta:
        model = WorkflowInstance
        fields = [
            "id", "definition", "subject_type", "subject_id", "status", "started_by", "started_at", "finished_at",
            "final_step", "cancel_reason",
        ]
        read_only_fields = fields


class RunStateSerializer(RunSerializer):
    live_tasks = TaskSerializer(many=True, read_only=True)
    subject = serializers.SerializerMethodField()

    class Meta(RunSerializer.Meta):
        fields = [*RunSerializer.Meta.fields, "live_tasks", "subject"]
        read_only_fields = fields

    @extend_schema_field(serializers.DictField())
    def get_subject(self, run):
        return self.context.get("subject", {})


class ActInputSerializer(serializers.Serializer):
    action = serializers.ChoiceField(choices=TransitionAction.choices)
    comment = serializers.CharField(required=False, allow_blank=True, default="", max_length=2000, trim_whitespace=False)


class ReasonInputSerializer(serializers.Serializer):
    reason = serializers.CharField(max_length=500, trim_whitespace=False)


class ReassignInputSerializer(ReasonInputSerializer):
    unit = serializers.IntegerField(required=False, allow_null=True, min_value=1, default=None)
    position = serializers.IntegerField(required=False, allow_null=True, min_value=1, default=None)


class StartInputSerializer(serializers.Serializer):
    definition = serializers.IntegerField(min_value=1)
    subject_id = serializers.IntegerField(min_value=1)
