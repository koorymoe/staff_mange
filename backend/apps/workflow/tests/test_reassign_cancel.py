from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف

from ..models import EventType, InstanceStatus, TaskStatus, WorkflowEvent, WorkflowInstance, WorkflowTask
from ..services import runtime
from ..services.runtime import cancel_instance, reassign_task, retry_task, take_action
from .test_runtime import RuntimeFixture
from .world import SETUP, A


class SeatsFixture(RuntimeFixture):
    def make_seats(self):
        self.vice = organisation_services.create_position(code="vice", name_en="Vice dean", unit=self.root)
        seated(actor=SETUP, profile=self.registrar.profile, position=self.vice, start_date=self.since)
        self.grant(self.registrar, ["workflow.reassign_task"], "SUBTREE", organisation_unit=self.root, code="reassigner")

    def counts(self):
        return (WorkflowTask.objects.count(), WorkflowEvent.objects.count(),
                AuditLog.objects.exclude(action=AuditLog.Action.AUTHZ_DECISION).count())


class ReassignTests(SeatsFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.make_seats()
        self.instance = self.submitted_run()
        self.task = self.only_task(self.instance)

    def test_a_task_moves_to_the_seat_named_with_its_reason_and_history(self):
        moved = reassign_task(task=self.task, actor=self.registrar, reason="  The dean is away.  ", position=self.vice)
        self.task.refresh_from_db()
        self.assertEqual((self.task.status, self.task.closed_by), (TaskStatus.CANCELLED, self.registrar))
        self.assertEqual((self.task.assigned_position_id, self.task.assigned_unit_id), (self.dean.pk, self.college.pk))
        self.assertEqual((moved.status, moved.step_id, moved.assigned_position_id, moved.assigned_unit_id),
                         ("OPEN", self.review.pk, self.vice.pk, self.root.pk))
        self.assertEqual(moved.due_at, self.task.due_at)
        self.assertEqual(self.live(self.instance), [moved])
        event = self.instance.events.order_by("pk").last()
        self.assertEqual((event.event_type, event.task_id, event.previous_task_id, event.comment, event.actor),
                         (EventType.TASK_REASSIGNED, moved.pk, self.task.pk, "The dean is away.", self.registrar))
        audit = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=self.instance.pk).latest("pk")
        record = audit.changes["workflow_reassign"]
        self.assertEqual((record["from_task"], record["to_task"], record["reason"]), (self.task.pk, moved.pk, "The dean is away."))
        self.assertEqual((record["old_seat"]["position"], record["new_seat"]["position"]), (self.dean.pk, self.vice.pk))
        with self.assertRaises(PermissionDenied):
            take_action(task=moved, action=A.APPROVE, actor=self.dean_user)
        take_action(task=moved, action=A.APPROVE, actor=self.registrar)
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "COMPLETED")

    def test_to_a_unit(self):
        moved = reassign_task(task=self.task, actor=self.registrar, reason="To the college office.", unit=self.college)
        self.assertEqual((moved.assignment_strategy, moved.assigned_unit_id, moved.assigned_position_id), ("UNIT", self.college.pk, None))

    def test_a_reason_is_required(self):
        before = self.counts()
        for reason in ("", "   ", None):
            with self.subTest(reason=reason), self.assertRaisesMessage(ValidationError, "reason is required"):
                reassign_task(task=self.task, actor=self.registrar, reason=reason, position=self.vice)
        self.assertEqual(self.counts(), before)

    def test_the_engine_decides_and_one_grant_must_cover_both_seats(self):
        for account, reason in ((self.dean_user, "NO_GRANT"), (self.outsider, "NO_GRANT")):
            with self.subTest(account=account.username), self.assertRaises(PermissionDenied):
                reassign_task(task=self.task, actor=account, reason="x", position=self.vice)
            self.assertEqual(AuditLog.objects.filter(action="AUTHZ_DECISION", actor=account).latest("pk").changes["reason"], reason)
        self.grant(self.dean_user, ["workflow.reassign_task"], "SUBTREE", organisation_unit=self.college, code="college-reassigner")
        with self.assertRaises(PermissionDenied):
            reassign_task(task=self.task, actor=self.dean_user, reason="x", position=self.vice)
        self.assertEqual(self.only_task(self.instance).pk, self.task.pk)

    def test_the_new_seat_must_be_usable_named_and_different(self):
        clerk = organisation_services.create_position(code="clerk", name_en="Clerk")
        before = self.counts()
        with self.assertRaisesMessage(ValidationError, "Name the unit or the position"):
            reassign_task(task=self.task, actor=self.registrar, reason="x")
        with self.assertRaisesMessage(ValidationError, "sits in another unit"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.vice, unit=self.college)
        with self.assertRaisesMessage(ValidationError, "sits in no unit"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=clerk)
        with self.assertRaisesMessage(ValidationError, "already at this seat"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.dean)
        type(self.vice).objects.filter(pk=self.vice.pk).update(is_active=False)
        with self.assertRaisesMessage(ValidationError, "position of this step is inactive"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.vice)
        self.assertEqual(self.counts(), before)

    def test_only_a_live_task_of_an_active_run(self):
        take_action(task=self.task, action=A.RETURN, actor=self.dean_user)
        with self.assertRaisesMessage(ValidationError, "Only a live task"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.vice)
        take_action(task=self.only_task(self.instance), action=A.CANCEL, actor=self.student)
        with self.assertRaisesMessage(ValidationError, "already finished"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.vice)

    def test_a_blocked_task_moved_away_cannot_be_retried_or_moved_again(self):
        type(self.dean).objects.filter(pk=self.dean.pk).update(is_active=False)
        moved = reassign_task(task=self.task, actor=self.registrar, reason="The dean's seat is closed.", position=self.vice)
        with self.assertRaisesMessage(ValidationError, "Only a blocked task"):
            retry_task(task=self.task, actor=self.dean_user)
        with self.assertRaisesMessage(ValidationError, "Only a live task"):
            reassign_task(task=self.task, actor=self.registrar, reason="again", position=self.vice)
        self.assertEqual(self.live(self.instance), [moved])

    def test_a_failure_midway_leaves_the_task_where_it_was(self):
        before = self.counts()
        with mock.patch.object(runtime, "record_event", side_effect=RuntimeError("audit store down")), self.assertRaises(RuntimeError):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.vice)
        self.assertEqual(self.counts(), before)
        self.task.refresh_from_db()
        self.assertEqual(self.task.status, "OPEN")

    def test_the_database_holds_a_reassignment_together(self):
        other_run = self.start(subject_id=self.make_document(self.student).pk)
        foreign = self.only_task(other_run)
        for fields in (
            dict(task=self.task),
            dict(task=self.task, previous_task=self.task, comment="x"),
            dict(task=self.task, previous_task=foreign, comment="x"),
            dict(task=self.task, previous_task=self.task, comment=""),
        ):
            with self.subTest(fields=list(fields)), self.assertRaises(IntegrityError), transaction.atomic():
                WorkflowEvent.objects.create(instance=self.instance, event_type=EventType.TASK_REASSIGNED, actor=self.registrar, **fields)
        with self.assertRaises(IntegrityError), transaction.atomic():
            WorkflowEvent.objects.create(instance=self.instance, event_type=EventType.TASK_OPENED, task=foreign)


class CancelTests(SeatsFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.make_seats()
        self.grant(self.registrar, ["workflow.cancel_instance"], "GLOBAL", code="canceller")
        self.instance = self.submitted_run()
        self.task = self.only_task(self.instance)

    def test_a_run_is_cancelled_with_its_reason_and_no_invented_end(self):
        cancelled = cancel_instance(instance=self.instance, actor=self.registrar, reason="Submitted by mistake.")
        self.assertEqual((cancelled.status, cancelled.final_step_id, cancelled.cancelled_by, cancelled.cancel_reason),
                         (InstanceStatus.CANCELLED, None, self.registrar, "Submitted by mistake."))
        self.assertIsNotNone(cancelled.finished_at)
        self.task.refresh_from_db()
        self.assertEqual((self.task.status, self.task.closed_by), ("CANCELLED", self.registrar))
        self.assertEqual(self.live(self.instance), [])
        last_two = list(self.instance.events.order_by("-pk")[:2])
        self.assertEqual([(e.event_type, e.comment) for e in reversed(last_two)],
                         [("TASK_CANCELLED", "Submitted by mistake."), ("FINISHED", "Submitted by mistake.")])
        audit = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=self.instance.pk).latest("pk")
        self.assertEqual(audit.changes["status"], {"old": "ACTIVE", "new": "CANCELLED"})
        self.assertEqual(audit.changes["workflow_cancel"], {"reason": "Submitted by mistake.", "cancelled_tasks": [self.task.pk]})

    def test_a_reason_and_the_code_are_required(self):
        before = self.counts()
        with self.assertRaisesMessage(ValidationError, "reason is required"):
            cancel_instance(instance=self.instance, actor=self.registrar, reason="  ")
        for account in (self.dean_user, self.student, self.outsider):
            with self.subTest(account=account.username), self.assertRaises(PermissionDenied):
                cancel_instance(instance=self.instance, actor=account, reason="x")
        self.assertEqual(self.counts(), before)
        self.assertEqual(AuditLog.objects.filter(action="AUTHZ_DECISION").count(), 3)

    def test_a_finished_run_is_not_cancelled_and_nothing_follows_a_cancellation(self):
        cancel_instance(instance=self.instance, actor=self.registrar, reason="x")
        with self.assertRaisesMessage(ValidationError, "already finished"):
            cancel_instance(instance=self.instance, actor=self.registrar, reason="again")
        with self.assertRaisesMessage(ValidationError, "already finished"):
            take_action(task=self.task, action=A.APPROVE, actor=self.dean_user)
        with self.assertRaisesMessage(ValidationError, "already finished"):
            reassign_task(task=self.task, actor=self.registrar, reason="x", position=self.vice)
        done = self.start(subject_id=self.make_document(self.student).pk)
        take_action(task=self.only_task(done), action=A.CANCEL, actor=self.student)
        with self.assertRaisesMessage(ValidationError, "already finished"):
            cancel_instance(instance=done, actor=self.registrar, reason="x")

    def test_a_failure_midway_leaves_the_run_running(self):
        before = self.counts()
        with mock.patch.object(runtime, "record_event", side_effect=RuntimeError("audit store down")), self.assertRaises(RuntimeError):
            cancel_instance(instance=self.instance, actor=self.registrar, reason="x")
        self.assertEqual(self.counts(), before)
        self.instance.refresh_from_db()
        self.assertEqual(self.instance.status, "ACTIVE")

    def test_the_database_holds_the_two_kinds_of_end_apart(self):
        rows = WorkflowInstance.objects.filter(pk=self.instance.pk)
        now = timezone.now()
        for changes in (
            dict(status="CANCELLED", finished_at=now),
            dict(status="CANCELLED", finished_at=now, cancelled_by=self.registrar),
            dict(status="COMPLETED", finished_at=now, cancelled_by=self.registrar, cancel_reason="x"),
            dict(status="CANCELLED", finished_at=now, final_step=self.withdrawn, cancelled_by=self.registrar, cancel_reason="x"),
            dict(cancel_reason="x"),
        ):
            with self.subTest(changes=list(changes)), self.assertRaises(IntegrityError), transaction.atomic():
                rows.update(**changes)
