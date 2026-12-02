from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase, TransactionTestCase

from apps.accounts.models import User
from apps.audit.models import AuditLog

from ..models import EventType, WorkflowEvent, WorkflowTask
from ..services.runtime import RETRY_OPENED, RETRY_STILL_BLOCKED, retry_task, take_action
from . import test_concurrency
from .test_runtime import RuntimeFixture
from .world import A


class RetryFixture(RuntimeFixture):
    def blocked_review(self):
        instance = self.start()
        type(self.college).objects.filter(pk=self.college.pk).update(is_active=False)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        task = self.only_task(instance)
        self.assertEqual((task.status, task.blocked_reason), ("BLOCKED", "INACTIVE_UNIT"))
        return instance, task

    def reactivate_college(self):
        type(self.college).objects.filter(pk=self.college.pk).update(is_active=True)


class RetryTests(RetryFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_retry_on_the_restored_seat_reopens_the_same_task(self):
        instance, task = self.blocked_review()
        tasks_before = WorkflowTask.objects.count()
        self.reactivate_college()
        retried, outcome = retry_task(task=task, actor=self.dean_user)
        self.assertEqual(outcome, RETRY_OPENED)
        self.assertEqual((retried.pk, retried.status, retried.blocked_reason), (task.pk, "OPEN", ""))
        self.assertEqual((retried.assigned_position_id, retried.assigned_unit_id, retried.step_id), (self.dean.pk, self.college.pk, self.review.pk))
        self.assertEqual(WorkflowTask.objects.count(), tasks_before)
        last = instance.events.order_by("pk").last()
        self.assertEqual((last.event_type, last.task_id, last.actor), (EventType.TASK_OPENED, task.pk, self.dean_user))
        audit = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=instance.pk).latest("pk")
        self.assertEqual(audit.changes["workflow_retry"]["outcome"], "OPENED")
        self.assertEqual(audit.changes["workflow_retry"]["blocked_reason"], {"old": "INACTIVE_UNIT", "new": ""})
        take_action(task=retried, action=A.APPROVE, actor=self.dean_user)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "COMPLETED")

    def test_a_retry_on_a_seat_still_unusable_is_recorded_and_changes_nothing_else(self):
        instance, task = self.blocked_review()
        events_before = instance.events.count()
        type(self.dean).objects.filter(pk=self.dean.pk).update(is_active=False)
        self.reactivate_college()
        retried, outcome = retry_task(task=task, actor=self.dean_user)
        self.assertEqual(outcome, RETRY_STILL_BLOCKED)
        self.assertEqual((retried.status, retried.blocked_reason), ("BLOCKED", "INACTIVE_POSITION"))
        self.assertEqual(instance.events.count(), events_before + 1)
        self.assertEqual(instance.events.order_by("pk").last().event_type, EventType.TASK_BLOCKED)
        audit = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=instance.pk).latest("pk")
        self.assertEqual(audit.changes["workflow_retry"]["outcome"], "STILL_BLOCKED")

    def test_only_a_blocked_task_of_an_active_run(self):
        instance = self.submitted_run()
        open_task = self.only_task(instance)
        with self.assertRaisesMessage(ValidationError, "Only a blocked task"):
            retry_task(task=open_task, actor=self.dean_user)
        take_action(task=open_task, action=A.APPROVE, actor=self.dean_user)
        with self.assertRaisesMessage(ValidationError, "already finished"):
            retry_task(task=open_task, actor=self.dean_user)

    def test_whoever_may_not_act_on_the_task_may_not_retry_it_and_is_recorded(self):
        _instance, task = self.blocked_review()
        self.reactivate_college()
        for account, reason in ((self.registrar, "NOT_SEAT_HOLDER"), (self.outsider, "NO_GRANT")):
            with self.subTest(account=account.username), self.assertRaises(PermissionDenied):
                retry_task(task=task, actor=account)
            refusal = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=account).latest("pk")
            self.assertEqual(refusal.changes["reason"], reason)
        task.refresh_from_db()
        self.assertEqual(task.status, "BLOCKED")

    def test_a_failure_during_a_retry_leaves_the_task_blocked(self):
        from unittest import mock

        from ..services import runtime

        instance, task = self.blocked_review()
        self.reactivate_college()
        events_before = WorkflowEvent.objects.count()
        with mock.patch.object(runtime, "record_event", side_effect=RuntimeError("audit store down")), self.assertRaises(RuntimeError):
            retry_task(task=task, actor=self.dean_user)
        task.refresh_from_db()
        self.assertEqual((task.status, WorkflowEvent.objects.count()), ("BLOCKED", events_before))


class RetryRaceTests(RetryFixture, TransactionTestCase):
    serialized_rollback = True
    race = test_concurrency.WorkflowRaceTests.race

    def setUp(self):
        self.make_world()

    def test_two_retries_at_once_reopen_the_task_once(self):
        instance, task = self.blocked_review()
        self.reactivate_college()

        def retry():
            return retry_task(task=WorkflowTask.objects.get(pk=task.pk), actor=User.objects.get(pk=self.dean_user.pk))

        one, two = self.race(WorkflowTask, retry, retry)
        self.assertIsNone(one.error)
        self.assertEqual(one.result[1], RETRY_OPENED)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("Only a blocked task", str(two.error))
        self.assertEqual(WorkflowTask.objects.filter(instance=instance, step=self.review).count(), 1)
        self.assertEqual(instance.events.filter(task_id=task.pk, event_type=EventType.TASK_OPENED).count(), 1)
