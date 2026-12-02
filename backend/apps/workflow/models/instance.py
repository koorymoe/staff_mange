from django.conf import settings
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from ..subjects import check_registered
from .choices import InstanceStatus
from .definition import WorkflowDefinition
from .step import WorkflowStep


class WorkflowInstance(TimeStampedModel):

    definition = models.ForeignKey(WorkflowDefinition, on_delete=models.PROTECT, related_name="instances")
    workflow_code = models.SlugField(max_length=50, editable=False)
    subject_type = models.CharField(max_length=100, editable=False)
    subject_id = models.PositiveBigIntegerField(editable=False)
    subject_owner = models.ForeignKey(
        "profile.Profile", on_delete=models.PROTECT, null=True, blank=True, related_name="+", editable=False,
    )
    status = models.CharField(max_length=16, choices=InstanceStatus.choices, default=InstanceStatus.ACTIVE, editable=False)
    started_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, related_name="+", editable=False)
    started_at = models.DateTimeField(editable=False)
    finished_at = models.DateTimeField(null=True, blank=True, editable=False)
    final_step = models.ForeignKey(
        WorkflowStep, on_delete=models.PROTECT, null=True, blank=True, related_name="+", editable=False,
    )
    cancelled_by = models.ForeignKey(
        settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+", editable=False,
    )
    cancel_reason = models.CharField(max_length=500, blank=True, editable=False)

    class Meta:
        ordering = ["-started_at", "-pk"]
        constraints = [
            models.UniqueConstraint(
                fields=["workflow_code", "subject_type", "subject_id"], condition=Q(status=InstanceStatus.ACTIVE),
                name="unique_active_workflow_run_per_subject",
            ),
            models.UniqueConstraint(fields=["id", "definition"], name="unique_workflow_instance_in_definition"),
            models.CheckConstraint(condition=Q(status__in=InstanceStatus.values), name="workflow_instance_status_valid"),
            models.CheckConstraint(
                condition=Q(status=InstanceStatus.ACTIVE, finished_at__isnull=True, final_step__isnull=True,
                            cancelled_by__isnull=True, cancel_reason="")
                | (~Q(status=InstanceStatus.ACTIVE) & Q(finished_at__isnull=False, final_step__isnull=False,
                                                        cancelled_by__isnull=True, cancel_reason=""))
                | (Q(status=InstanceStatus.CANCELLED, finished_at__isnull=False, final_step__isnull=True,
                     cancelled_by__isnull=False) & ~Q(cancel_reason="")),
                name="workflow_instance_end_matches_status",
            ),
        ]
        indexes = [models.Index(fields=["subject_type", "subject_id"], name="workflow_instance_subject")]

    @property
    def is_active(self):
        return self.status == InstanceStatus.ACTIVE

    def save(self, *args, **kwargs):
        if self._state.adding:
            check_registered(self.subject_type)
        super().save(*args, **kwargs)

    def __str__(self):
        return f"{self.definition} #{self.pk} — {self.subject_type}:{self.subject_id}"
