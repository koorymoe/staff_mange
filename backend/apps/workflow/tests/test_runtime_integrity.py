from django.db import IntegrityError, connection, transaction
from django.db.models import ProtectedError
from django.test import TestCase
from django.urls import reverse
from django.utils import timezone

from ..models import EventType, TaskStatus, WorkflowEvent, WorkflowEventImmutable, WorkflowInstance, WorkflowTask
from ..services.runtime import take_action
from .fixtures import definition, step
from .test_runtime import RuntimeFixture
from .world import A


class RuntimeDatabaseTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.instance = self.submitted_run()
        self.task = self.only_task(self.instance)

    def refused(self, write):
        with self.assertRaises(IntegrityError), transaction.atomic():
            write()

    def sql(self, statement, params):
        with connection.cursor() as cursor:
            cursor.execute(statement, params)

    def test_events_are_never_changed_or_deleted(self):
        event = self.instance.events.first()
        with self.assertRaises(WorkflowEventImmutable):
            event.save()
        with self.assertRaises(WorkflowEventImmutable):
            event.delete()
        with self.assertRaises(WorkflowEventImmutable):
            WorkflowEvent.objects.filter(pk=event.pk).update(comment="x")
        with self.assertRaises(WorkflowEventImmutable):
            WorkflowEvent.objects.filter(pk=event.pk).delete()
        self.refused(lambda: self.sql("UPDATE workflow_workflowevent SET comment = 'x' WHERE id = %s", [event.pk]))
        self.refused(lambda: self.sql("DELETE FROM workflow_workflowevent WHERE id = %s", [event.pk]))

    def test_an_action_event_names_its_transition_and_actor(self):
        self.refused(lambda: WorkflowEvent.objects.create(instance=self.instance, event_type=EventType.ACTION_TAKEN, action=A.APPROVE))
        self.refused(lambda: WorkflowEvent.objects.create(instance=self.instance, event_type=EventType.STARTED, action=A.APPROVE))

    def test_runs_and_tasks_are_never_deleted_and_keep_their_identity(self):
        self.refused(lambda: self.sql("DELETE FROM workflow_workflowtask WHERE id = %s", [self.task.pk]))
        self.refused(lambda: self.sql("DELETE FROM workflow_workflowinstance WHERE id = %s", [self.instance.pk]))
        self.refused(lambda: WorkflowInstance.objects.filter(pk=self.instance.pk).update(subject_id=999))
        self.refused(lambda: WorkflowTask.objects.filter(pk=self.task.pk).update(assigned_unit=self.root))
        self.refused(lambda: WorkflowTask.objects.filter(pk=self.task.pk).update(step=self.approved))
        with self.assertRaises(ProtectedError):
            self.flow.delete()

    def test_a_closed_task_and_a_finished_run_never_change(self):
        take_action(task=self.task, action=A.APPROVE, actor=self.dean_user)
        self.refused(lambda: WorkflowTask.objects.filter(pk=self.task.pk).update(status=TaskStatus.OPEN, closed_at=None, closed_by=None))
        self.refused(lambda: WorkflowInstance.objects.filter(pk=self.instance.pk).update(status="ACTIVE", finished_at=None, final_step=None))
        self.refused(lambda: WorkflowTask.objects.create(
            instance=self.instance, definition=self.flow, step=self.review, assignment_strategy="NONE", opened_at=timezone.now()))

    def test_a_step_is_live_once_per_run(self):
        self.refused(lambda: WorkflowTask.objects.create(
            instance=self.instance, definition=self.flow, step=self.review, assignment_strategy="POSITION",
            assigned_position=self.dean, assigned_unit=self.college, opened_at=timezone.now()))

    def test_a_task_is_a_step_of_its_own_runs_version(self):
        other = definition(code="other")
        foreign = step(other, "elsewhere")
        self.refused(lambda: WorkflowTask.objects.create(
            instance=self.instance, definition=self.flow, step=foreign, assignment_strategy="NONE", opened_at=timezone.now()))
        self.refused(lambda: WorkflowTask.objects.create(
            instance=self.instance, definition=other, step=foreign, assignment_strategy="NONE", opened_at=timezone.now()))

    def test_a_run_matches_its_definition_and_starts_only_on_an_active_one(self):
        fields = dict(subject_type="document.document", subject_id=self.document.pk + 1, started_by=self.student, started_at=timezone.now())
        self.refused(lambda: WorkflowInstance.objects.create(definition=self.flow, workflow_code="forged", **fields))
        draft = self.review_flow(version=2, publish=False)
        self.refused(lambda: WorkflowInstance.objects.create(definition=draft, workflow_code=draft.code, **fields))
        self.refused(lambda: WorkflowInstance.objects.create(
            definition=self.flow, workflow_code=self.flow.code, status="COMPLETED", **fields))
        self.refused(lambda: WorkflowInstance.objects.filter(pk=self.instance.pk).update(final_step=self.submitted))

    def test_task_seat_and_closing_hold_together(self):
        base = dict(instance=self.instance, definition=self.flow, step=self.approved, opened_at=timezone.now())
        self.refused(lambda: WorkflowTask.objects.create(assignment_strategy="UNIT", **base))
        self.refused(lambda: WorkflowTask.objects.create(assignment_strategy="POSITION", **base))
        self.refused(lambda: WorkflowTask.objects.create(assignment_strategy="NONE", status="BLOCKED", **base))
        self.refused(lambda: WorkflowTask.objects.filter(pk=self.task.pk).update(status=TaskStatus.DONE))


class RuntimeAdminTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.client.force_login(self.root_user)
        self.instance = self.submitted_run()

    def test_runs_tasks_and_events_are_shown_and_never_written(self):
        task, event = self.only_task(self.instance), self.instance.events.first()
        for model, pk in (("workflowinstance", self.instance.pk), ("workflowtask", task.pk), ("workflowevent", event.pk)):
            with self.subTest(model=model):
                self.assertEqual(self.client.get(reverse(f"admin:workflow_{model}_changelist")).status_code, 200)
                page = self.client.get(reverse(f"admin:workflow_{model}_change", args=[pk]))
                self.assertEqual(page.status_code, 200)
                self.assertFalse(page.context["has_change_permission"])
                self.assertEqual(self.client.get(reverse(f"admin:workflow_{model}_add")).status_code, 403)
                self.assertEqual(self.client.post(reverse(f"admin:workflow_{model}_delete", args=[pk]), {"post": "yes"}).status_code, 403)
        self.client.force_login(self.dean_user)
        self.assertEqual(self.client.get(reverse("admin:workflow_workflowinstance_changelist")).status_code, 302)
