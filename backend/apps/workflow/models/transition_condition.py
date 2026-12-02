from django.core.exceptions import ValidationError
from django.db import models
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .definition import WorkflowDefinition, require_draft
from .transition import WorkflowTransition


class WorkflowTransitionCondition(TimeStampedModel):

    definition = models.ForeignKey(WorkflowDefinition, on_delete=models.PROTECT, related_name="+", editable=False)
    transition = models.ForeignKey(WorkflowTransition, on_delete=models.PROTECT, related_name="conditions")
    condition = models.ForeignKey("authorization.Condition", on_delete=models.PROTECT, related_name="workflow_transitions")

    class Meta:
        ordering = ["transition", "pk"]
        constraints = [
            models.UniqueConstraint(fields=["transition", "condition"], name="unique_workflow_transition_condition"),
        ]

    def __str__(self):
        return f"{self.transition} :: {self.condition}"

    def clean(self):
        super().clean()
        if self.transition_id is None:
            return
        definition_id = WorkflowTransition.objects.filter(pk=self.transition_id).values_list("definition_id", flat=True).first()
        if self.pk is not None:
            stored = WorkflowTransitionCondition.objects.filter(pk=self.pk).values_list("definition_id", flat=True).first()
            if stored is not None and stored != definition_id:
                raise ValidationError(_("A transition's condition stays with its definition."))
        require_draft(definition_id)
        self.definition_id = definition_id
        if self.condition_id is not None and not type(self.condition).objects.filter(pk=self.condition_id, is_active=True).exists():
            raise ValidationError({"condition": _("An inactive condition cannot be attached.")})
