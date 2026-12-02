from django.conf import settings
from django.db import models
from django.db.models import F, Q

from .choices import EventType, TransitionAction
from .instance import WorkflowInstance
from .step import WorkflowStep
from .task import WorkflowTask
from .transition import WorkflowTransition

IMMUTABLE_MESSAGE = "Workflow events are never changed or deleted."


class WorkflowEventImmutable(ValueError):
    pass


class WorkflowEventQuerySet(models.QuerySet):
    def update(self, **kwargs):
        raise WorkflowEventImmutable(IMMUTABLE_MESSAGE)

    def bulk_update(self, *args, **kwargs):
        raise WorkflowEventImmutable(IMMUTABLE_MESSAGE)

    def delete(self):
        raise WorkflowEventImmutable(IMMUTABLE_MESSAGE)


class WorkflowEvent(models.Model):

    instance = models.ForeignKey(WorkflowInstance, on_delete=models.PROTECT, related_name="events")
    event_type = models.CharField(max_length=16, choices=EventType.choices)
    task = models.ForeignKey(WorkflowTask, on_delete=models.PROTECT, null=True, blank=True, related_name="events")
    previous_task = models.ForeignKey(WorkflowTask, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    action = models.CharField(max_length=16, choices=TransitionAction.choices, blank=True)
    transition = models.ForeignKey(WorkflowTransition, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    from_step = models.ForeignKey(WorkflowStep, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    to_step = models.ForeignKey(WorkflowStep, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    actor = models.ForeignKey(settings.AUTH_USER_MODEL, on_delete=models.PROTECT, null=True, blank=True, related_name="+")
    comment = models.CharField(max_length=2000, blank=True)
    created_at = models.DateTimeField(auto_now_add=True)

    objects = WorkflowEventQuerySet.as_manager()

    class Meta:
        ordering = ["created_at", "pk"]
        constraints = [
            models.CheckConstraint(condition=Q(event_type__in=EventType.values), name="workflow_event_type_valid"),
            models.CheckConstraint(
                condition=Q(event_type=EventType.ACTION_TAKEN, transition__isnull=False, actor__isnull=False)
                & ~Q(action="")
                | (~Q(event_type=EventType.ACTION_TAKEN) & Q(action="", transition__isnull=True)),
                name="workflow_event_action_matches_type",
            ),
            models.CheckConstraint(
                condition=Q(event_type=EventType.TASK_REASSIGNED, task__isnull=False, previous_task__isnull=False,
                            actor__isnull=False) & ~Q(comment="") & ~Q(task=F("previous_task"))
                | (~Q(event_type=EventType.TASK_REASSIGNED) & Q(previous_task__isnull=True)),
                name="workflow_event_reassignment_complete",
            ),
        ]

    def save(self, *args, **kwargs):
        if self.pk is not None:
            raise WorkflowEventImmutable(IMMUTABLE_MESSAGE)
        super().save(*args, **kwargs)

    def delete(self, *args, **kwargs):
        raise WorkflowEventImmutable(IMMUTABLE_MESSAGE)

    def __str__(self):
        return f"{self.instance} — {self.get_event_type_display()}"
