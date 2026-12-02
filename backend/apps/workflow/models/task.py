from django.conf import settings
from django.db import models
from django.db.models import Q

from core.models import TimeStampedModel

from .choices import LIVE_TASK_STATUSES, AssignmentStrategy, TaskStatus
from .definition import WorkflowDefinition
from .instance import WorkflowInstance
from .step import WorkflowStep


# مقاعد تُحسب من المعاملة عند فتح المهمة: يُخزَّن منصبها، أو تُعلَّق المهمة بسبب إن لم يوجد.
SEAT_FROM_SUBJECT = [AssignmentStrategy.SUBJECT_UNIT_HEAD, AssignmentStrategy.SUBJECT_POSITION,
                     AssignmentStrategy.SUBJECT_UNIT_KIND]


class WorkflowTask(TimeStampedModel):

    instance = models.ForeignKey(WorkflowInstance, on_delete=models.PROTECT, related_name="tasks")
    definition = models.ForeignKey(WorkflowDefinition, on_delete=models.PROTECT, related_name="+", editable=False)
    step = models.ForeignKey(WorkflowStep, on_delete=models.PROTECT, related_name="tasks")
    status = models.CharField(max_length=16, choices=TaskStatus.choices, default=TaskStatus.OPEN)

    assignment_strategy = models.CharField(max_length=16, choices=AssignmentStrategy.choices)
    assigned_unit = models.ForeignKey(
        "organisation.OrganisationUnit", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
    )
    assigned_position = models.ForeignKey(
        "organisation.Position", on_delete=models.PROTECT, null=True, blank=True, related_name="+",
    )
    assignee = models.ForeignKey("profile.Profile", on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    assigned_unit_name = models.CharField(max_length=255, blank=True)
    assigned_position_name = models.CharField(max_length=255, blank=True)
    blocked_reason = models.CharField(max_length=64, blank=True)

    opened_at = models.DateTimeField()
    due_at = models.DateTimeField(null=True, blank=True)
    closed_at = models.DateTimeField(null=True, blank=True)
    closed_by = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+")

    class Meta:
        ordering = ["opened_at", "pk"]
        constraints = [
            models.UniqueConstraint(
                fields=["instance", "step"], condition=Q(status__in=LIVE_TASK_STATUSES), name="unique_live_workflow_task_per_step",
            ),
            models.UniqueConstraint(fields=["id", "instance"], name="unique_workflow_task_in_instance"),
            models.CheckConstraint(condition=Q(status__in=TaskStatus.values), name="workflow_task_status_valid"),
            models.CheckConstraint(
                condition=Q(status__in=LIVE_TASK_STATUSES, closed_at__isnull=True, closed_by__isnull=True)
                | Q(status=TaskStatus.DONE, closed_at__isnull=False, closed_by__isnull=False)
                | Q(status=TaskStatus.CANCELLED, closed_at__isnull=False),
                name="workflow_task_closed_matches_status",
            ),
            models.CheckConstraint(
                condition=~Q(status=TaskStatus.BLOCKED) | ~Q(blocked_reason=""), name="workflow_task_blocked_has_reason",
            ),
            models.CheckConstraint(
                condition=Q(assignment_strategy=AssignmentStrategy.NONE, assigned_unit__isnull=True, assigned_position__isnull=True)
                | Q(assignment_strategy=AssignmentStrategy.UNIT, assigned_unit__isnull=False, assigned_position__isnull=True, assignee__isnull=True)
                | Q(assignment_strategy=AssignmentStrategy.POSITION, assigned_position__isnull=False, assignee__isnull=True)
                | Q(assignment_strategy=AssignmentStrategy.SUBJECT_UNIT, assigned_position__isnull=True, assignee__isnull=True)
                # رئيس وحدة صاحب المعاملة: منصبه مُخزَّن، إلا إن لم يُعثر عليه فتُعلَّق المهمة بسببها (ويبقى السبب بعد إلغائها).
                # ومثله منصب تسمّيه المعاملة، ومنصب من نوع معيّن في وحدة صاحبها.
                | Q(assignment_strategy__in=SEAT_FROM_SUBJECT, assignee__isnull=True, assigned_position__isnull=False)
                | (Q(assignment_strategy__in=SEAT_FROM_SUBJECT, assignee__isnull=True, assigned_position__isnull=True)
                   & ~Q(blocked_reason="")),
                name="workflow_task_seat_matches_strategy",
            ),
        ]

    @property
    def is_live(self):
        return self.status in LIVE_TASK_STATUSES

    def __str__(self):
        return f"{self.instance} — {self.step.name} ({self.get_status_display()})"
