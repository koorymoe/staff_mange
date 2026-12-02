from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import F, Q
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .choices import TransitionAction
from .definition import WorkflowDefinition, require_draft
from .step import WorkflowStep


class WorkflowTransition(TimeStampedModel):

    definition = models.ForeignKey(
        WorkflowDefinition, on_delete=models.PROTECT, related_name="transitions", editable=False
    )
    from_step = models.ForeignKey(WorkflowStep, on_delete=models.PROTECT, related_name="outgoing_transitions")
    to_step = models.ForeignKey(WorkflowStep, on_delete=models.PROTECT, related_name="incoming_transitions")
    action = models.CharField(max_length=16, choices=TransitionAction.choices)
    requires_comment = models.BooleanField(default=False)

    class Meta:
        ordering = ["definition", "from_step", "action"]
        constraints = [
            models.UniqueConstraint(fields=["from_step", "action"], name="unique_workflow_transition_action"),
            models.CheckConstraint(
                condition=Q(action__in=TransitionAction.values), name="workflow_transition_action_valid"
            ),
            models.CheckConstraint(condition=~Q(from_step=F("to_step")), name="workflow_transition_not_to_itself"),
            models.UniqueConstraint(fields=["id", "definition"], name="unique_workflow_transition_in_definition"),
        ]

    def __str__(self):
        return f"{self.from_step.name} —{self.get_action_display()}→ {self.to_step.name}"

    def clean(self):
        super().clean()
        if self.from_step_id is None or self.to_step_id is None:
            return
        if self.from_step_id == self.to_step_id:
            raise ValidationError({"to_step": _("A transition leads to another step.")})
        definition_id = self.from_step.definition_id
        if self.to_step.definition_id != definition_id:
            raise ValidationError({"to_step": _("Both steps belong to the same workflow definition.")})
        if self.pk is not None:
            stored = WorkflowTransition.objects.filter(pk=self.pk).values_list("definition_id", flat=True).first()
            if stored is not None and stored != definition_id:
                raise ValidationError(_("A transition stays in its definition."))
        require_draft(definition_id)
        self.definition_id = definition_id
