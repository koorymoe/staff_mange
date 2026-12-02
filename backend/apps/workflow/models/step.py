from django.core.exceptions import ValidationError
from django.db import models
from django.db.models import Q
from django.utils.translation import get_language
from django.utils.translation import gettext_lazy as _

from core.models import TimeStampedModel

from .choices import AssignmentStrategy, StepType
from .definition import WorkflowDefinition, require_draft


class WorkflowStep(TimeStampedModel):

    definition = models.ForeignKey(WorkflowDefinition, on_delete=models.PROTECT, related_name="steps")
    code = models.SlugField(max_length=50)
    name_en = models.CharField(max_length=255)
    name_ar = models.CharField(max_length=255, null=True, blank=True)
    step_type = models.CharField(max_length=16, choices=StepType.choices, default=StepType.NORMAL)
    order = models.PositiveIntegerField(default=0, help_text="Display order only.")
    assignment_strategy = models.CharField(
        max_length=16, choices=AssignmentStrategy.choices, default=AssignmentStrategy.NONE
    )
    unit = models.ForeignKey(
        "organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True,
        related_name="workflow_steps",
    )
    position = models.ForeignKey(
        "organisation.Position", on_delete=models.PROTECT, null=True, blank=True, related_name="workflow_steps",
    )
    # لخطوة «منصب من نوع معيّن في وحدة صاحب المعاملة» فقط.
    position_kind = models.ForeignKey(
        "organisation.PositionKind", on_delete=models.PROTECT, null=True, blank=True, related_name="workflow_steps",
    )
    escalate_own = models.BooleanField(
        default=False,
        help_text="For the head of the subject's unit: if the person who started the run holds that seat, go up to the head of the nearest unit above.",
    )
    due_days = models.PositiveSmallIntegerField(
        null=True, blank=True, help_text="Calendar days to act. Empty: no due date."
    )

    class Meta:
        ordering = ["definition", "order", "pk"]
        constraints = [
            models.UniqueConstraint(fields=["definition", "code"], name="unique_workflow_step_code"),
            models.UniqueConstraint(
                fields=["definition"], condition=Q(step_type=StepType.START), name="unique_workflow_start_step",
            ),
            models.UniqueConstraint(fields=["id", "definition"], name="unique_workflow_step_in_definition"),
            models.CheckConstraint(condition=Q(step_type__in=StepType.values), name="workflow_step_type_valid"),
            models.CheckConstraint(
                condition=(
                    Q(assignment_strategy__in=[AssignmentStrategy.NONE, AssignmentStrategy.SUBJECT_UNIT,
                                               AssignmentStrategy.SUBJECT_UNIT_HEAD, AssignmentStrategy.SUBJECT_POSITION],
                      unit__isnull=True, position__isnull=True, position_kind__isnull=True)
                    | Q(assignment_strategy=AssignmentStrategy.UNIT, unit__isnull=False, position__isnull=True,
                        position_kind__isnull=True)
                    | Q(assignment_strategy=AssignmentStrategy.POSITION, position__isnull=False, position_kind__isnull=True)
                    | Q(assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_KIND, unit__isnull=True, position__isnull=True,
                        position_kind__isnull=False)
                ),
                name="workflow_step_assignment_matches_strategy",
            ),
            models.CheckConstraint(
                condition=Q(escalate_own=False) | Q(assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_HEAD),
                name="workflow_step_escalation_only_for_unit_head",
            ),
        ]

    @property
    def name(self):
        return (self.name_ar if get_language() == "ar" else "") or self.name_en

    def __str__(self):
        return f"{self.definition} — {self.name}"

    def clean(self):
        super().clean()
        if self.pk is not None:
            stored = WorkflowStep.objects.filter(pk=self.pk).values_list("definition_id", flat=True).first()
            if stored is not None and stored != self.definition_id:
                raise ValidationError({"definition": _("A step stays in its definition.")})
        if self.definition_id is not None:
            require_draft(self.definition_id)
        self._check_assignment()

    def _check_assignment(self):
        strategy = self.assignment_strategy
        if self.escalate_own and strategy != AssignmentStrategy.SUBJECT_UNIT_HEAD:
            raise ValidationError({"escalate_own": _("Only a step for the head of the subject's unit can go up.")})
        if strategy in (AssignmentStrategy.NONE, AssignmentStrategy.SUBJECT_UNIT, AssignmentStrategy.SUBJECT_POSITION) and (
                self.unit_id or self.position_id):
            raise ValidationError(_("This assignment names neither a unit nor a position."))
        if strategy == AssignmentStrategy.SUBJECT_UNIT_KIND:
            if self.unit_id or self.position_id:
                raise ValidationError(_("This assignment names neither a unit nor a position."))
            if not self.position_kind_id:
                raise ValidationError({"position_kind": _("Name the position kind.")})
            if not self.position_kind.is_active:
                raise ValidationError({"position_kind": _("This position kind is inactive.")})
        elif self.position_kind_id:
            raise ValidationError({"position_kind": _("Only a step for a position kind in the subject's unit names a kind.")})
        if strategy == AssignmentStrategy.UNIT and (not self.unit_id or self.position_id):
            raise ValidationError({"unit": _("Name the unit, and no position.")})
        if strategy == AssignmentStrategy.POSITION and not self.position_id:
            raise ValidationError({"position": _("Name the position.")})
        if self.position_id:
            position = self.position
            if not position.is_active:
                raise ValidationError({"position": _("This position is inactive.")})
            if position.unit_id and self.unit_id and position.unit_id != self.unit_id:
                raise ValidationError({"unit": _("The position sits in another unit.")})
            if not position.unit_id and not self.unit_id:
                raise ValidationError({"unit": _("This position sits in no unit: name the unit it is held at.")})
        if self.unit_id:
            unit = self.unit
            if not unit.is_active:
                raise ValidationError({"unit": _("This unit is inactive.")})
            if unit.structure_version.effective_to is not None:
                raise ValidationError({"unit": _("This unit belongs to an archived structure version.")})
