import datetime
from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.authorization.models import RolePermission
from apps.organisation.models import PositionAssignment

from ..models import (
    AssignmentStrategy,
    EventType,
    InstanceStatus,
    StepType,
    TaskStatus,
    WorkflowEvent,
    WorkflowInstance,
    WorkflowTask,
    WorkflowTransition,
)
from ..services import runtime
from ..services.publishing import publish_definition
from ..services.runtime import start_workflow, take_action
from .fixtures import definition, step, transition
from .world import SETUP, A, WorkflowWorld


class RuntimeFixture(WorkflowWorld):
    def start(self, actor=None, flow=None, subject_id=None):
        return start_workflow(definition=flow or self.flow, subject_id=subject_id or self.document.pk, actor=actor or self.student)

    def live(self, instance):
        return list(instance.tasks.filter(status__in=[TaskStatus.OPEN, TaskStatus.BLOCKED]))

    def only_task(self, instance):
        live = self.live(instance)
        self.assertEqual(len(live), 1, live)
        return live[0]

    def events(self, instance):
        return list(instance.events.order_by("pk").values_list("event_type", flat=True))

    def submitted_run(self):
        instance = self.start()
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        return instance


class StartTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_run_starts_on_the_active_version_and_opens_start_for_its_initiator(self):
        instance = self.start()
        self.assertEqual((instance.status, instance.definition_id, instance.workflow_code), ("ACTIVE", self.flow.pk, "document-review"))
        self.assertEqual((instance.subject_type, instance.subject_id), ("document.document", self.document.pk))
        self.assertEqual(instance.subject_owner_id, self.student.profile.pk)
        task = self.only_task(instance)
        self.assertEqual((task.step_id, task.status, task.assignee_id), (self.submitted.pk, "OPEN", self.student.profile.pk))
        self.assertEqual(self.events(instance), ["STARTED", "TASK_OPENED"])
        audit = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=instance.pk)
        self.assertEqual((audit.actor, audit.changes["workflow"], audit.changes["subject_id"]), (self.student, "document-review", self.document.pk))

    def test_the_run_keeps_its_version_when_a_new_one_is_published(self):
        instance = self.start()
        second = self.review_flow(version=2, publish=False)
        publish_definition(definition=second, actor=self.root_user)
        instance.refresh_from_db()
        self.assertEqual(instance.definition_id, self.flow.pk)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        self.assertEqual(self.only_task(instance).step.definition_id, self.flow.pk)

    def test_only_an_active_version_starts(self):
        draft = self.review_flow(version=2, publish=False)
        with self.assertRaisesMessage(ValidationError, "Only the active version"):
            self.start(flow=draft)
        publish_definition(definition=draft, actor=self.root_user)
        self.flow.refresh_from_db()
        self.assertEqual(self.flow.status, "ARCHIVED")
        with self.assertRaisesMessage(ValidationError, "Only the active version"):
            self.start(flow=self.flow)
        self.assertFalse(WorkflowInstance.objects.exists())

    def test_an_unregistered_subject_type_is_refused(self):
        with self.assertRaisesMessage(ValidationError, "not registered"):
            runtime.get_subject("accounts.user")

    def test_a_missing_or_archived_subject_is_refused_after_the_decision(self):
        root = self.root_user
        with self.assertRaisesMessage(ValidationError, "does not exist"):
            self.start(actor=root, subject_id=self.document.pk + 1000)
        with self.assertRaises(PermissionDenied):
            self.start(subject_id=self.document.pk + 1000)
        with self.assertRaisesMessage(ValidationError, "positive number"):
            self.start(subject_id="1")
        type(self.document).objects.filter(pk=self.document.pk).update(is_active=False)
        with self.assertRaisesMessage(ValidationError, "no longer active"):
            self.start(actor=root)
        self.assertFalse(WorkflowInstance.objects.exists())

    def test_the_engine_decides_who_starts(self):
        with self.assertRaises(PermissionDenied):
            self.start(actor=self.outsider)
        foreign = self.make_document(self.outsider)
        with self.assertRaises(PermissionDenied):
            self.start(subject_id=foreign.pk)
        self.assertFalse(WorkflowInstance.objects.exists())

    def test_the_same_workflow_runs_once_at_a_time_on_a_subject(self):
        first = self.start()
        with self.assertRaisesMessage(ValidationError, "already running"):
            self.start()
        take_action(task=self.only_task(first), action=A.CANCEL, actor=self.student)
        self.assertEqual(self.start().status, "ACTIVE")
        other = self.review_flow(code="another-review")
        self.assertEqual(self.start(flow=other).status, "ACTIVE")

    def test_a_failure_while_starting_leaves_nothing(self):
        with mock.patch.object(runtime, "record_event", side_effect=RuntimeError("audit store down")), self.assertRaises(RuntimeError):
            self.start()
        self.assertFalse(WorkflowInstance.objects.exists())
        self.assertFalse(WorkflowTask.objects.exists())
        self.assertFalse(WorkflowEvent.objects.exists())


class ActionTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_submit_opens_the_review_at_the_deans_seat_with_its_due_date(self):
        instance = self.submitted_run()
        task = self.only_task(instance)
        self.assertEqual((task.step_id, task.assignment_strategy), (self.review.pk, "POSITION"))
        self.assertEqual((task.assigned_position_id, task.assigned_unit_id), (self.dean.pk, self.college.pk))
        self.assertEqual((task.assigned_position_name, task.assigned_unit_name), ("Dean", "College"))
        self.assertEqual(task.due_at - task.opened_at, datetime.timedelta(days=7))
        self.assertEqual(self.events(instance), ["STARTED", "TASK_OPENED", "ACTION_TAKEN", "TASK_OPENED"])
        done = instance.tasks.get(step=self.submitted)
        self.assertEqual((done.status, done.closed_by), ("DONE", self.student))

    def test_approve_completes_and_leaves_nothing_open(self):
        instance = self.submitted_run()
        take_action(task=self.only_task(instance), action=A.APPROVE, actor=self.dean_user, comment="  fine  ")
        instance.refresh_from_db()
        self.assertEqual((instance.status, instance.final_step_id), ("COMPLETED", self.approved.pk))
        self.assertIsNotNone(instance.finished_at)
        self.assertEqual(self.live(instance), [])
        acted = instance.events.get(event_type=EventType.ACTION_TAKEN, action=A.APPROVE)
        self.assertEqual((acted.actor, acted.comment, acted.from_step_id, acted.to_step_id), (self.dean_user, "fine", self.review.pk, self.approved.pk))
        self.assertEqual(self.events(instance)[-1], "FINISHED")
        audit = AuditLog.objects.filter(target_object_id=instance.pk, action=AuditLog.Action.UPDATE).latest("pk")
        self.assertEqual(audit.changes["status"], {"old": "ACTIVE", "new": "COMPLETED"})

    def test_reject_needs_its_comment_and_ends_rejected(self):
        instance = self.submitted_run()
        task = self.only_task(instance)
        with self.assertRaisesMessage(ValidationError, "needs a comment"):
            take_action(task=task, action=A.REJECT, actor=self.dean_user, comment="   ")
        take_action(task=task, action=A.REJECT, actor=self.dean_user, comment="The scan is unreadable.")
        instance.refresh_from_db()
        self.assertEqual(instance.status, InstanceStatus.REJECTED)

    def test_return_reopens_start_for_the_initiator_and_cancel_ends_cancelled(self):
        instance = self.submitted_run()
        take_action(task=self.only_task(instance), action=A.RETURN, actor=self.dean_user)
        reopened = self.only_task(instance)
        self.assertEqual((reopened.step_id, reopened.assignee_id), (self.submitted.pk, self.student.profile.pk))
        self.assertEqual(instance.tasks.filter(step=self.submitted).count(), 2)
        take_action(task=reopened, action=A.CANCEL, actor=self.student)
        instance.refresh_from_db()
        self.assertEqual((instance.status, instance.final_step_id), ("CANCELLED", self.withdrawn.pk))

    def test_only_a_transition_of_the_tasks_own_step(self):
        instance = self.start()
        task = self.only_task(instance)
        for action in (A.APPROVE, "TELEPORT"):
            with self.subTest(action=action), self.assertRaisesMessage(ValidationError, "not available at this step"):
                take_action(task=task, action=action, actor=self.student)
        self.assertEqual(self.events(instance), ["STARTED", "TASK_OPENED"])

    def test_who_may_act(self):
        instance = self.submitted_run()
        task = self.only_task(instance)
        for account in (self.registrar, self.student, self.outsider):
            with self.subTest(account=account.username), self.assertRaises(PermissionDenied):
                take_action(task=task, action=A.APPROVE, actor=account)
        self.assertEqual(self.only_task(instance).pk, task.pk)
        refusals = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("pk")
        self.assertEqual(
            [(entry.actor, entry.target_object_id, entry.changes["code"], entry.changes["reason"]) for entry in refusals],
            [(self.registrar, task.pk, "workflow.act", "NOT_SEAT_HOLDER"),
             (self.student, task.pk, "workflow.act", "NOT_COVERED"),
             (self.outsider, task.pk, "workflow.act", "NO_GRANT")],
        )

    def test_the_initiators_task_is_theirs_only(self):
        instance = self.start()
        with self.assertRaises(PermissionDenied):
            take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.dean_user)

    def test_an_acting_holder_stands_in_for_the_regular_one(self):
        instance = self.submitted_run()
        seated(
            actor=SETUP, profile=self.registrar.profile, position=self.dean, start_date=self.since,
            assignment_type=PositionAssignment.Type.ACTING,
        )
        with self.assertRaises(PermissionDenied):
            take_action(task=self.only_task(instance), action=A.APPROVE, actor=self.dean_user)
        take_action(task=self.only_task(instance), action=A.APPROVE, actor=self.registrar)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "COMPLETED")

    def test_a_failing_condition_on_the_grant_refuses(self):
        link = RolePermission.objects.get(role=self.actor_role, permission=self.codes["workflow.act"])
        condition = authorization_services.create_condition(
            actor=SETUP, condition_type="RESOURCE_STATE", params={"field": "step__step_type", "allowed": ["APPROVAL"]},
        )
        authorization_services.attach_condition(actor=SETUP, role_permission=link, condition=condition)
        instance = self.submitted_run()
        with self.assertRaises(PermissionDenied):
            take_action(task=self.only_task(instance), action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(self.only_task(instance).status, "OPEN")

    def test_nothing_after_the_run_finished(self):
        instance = self.submitted_run()
        task = self.only_task(instance)
        take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        with self.assertRaisesMessage(ValidationError, "already finished"):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        closed = instance.tasks.get(step=self.submitted)
        with self.assertRaises((ValidationError, PermissionDenied)):
            take_action(task=closed, action=A.SUBMIT, actor=self.student)

    def test_a_failure_while_acting_leaves_the_run_as_it_was(self):
        instance = self.submitted_run()
        task = self.only_task(instance)
        before = (WorkflowTask.objects.count(), WorkflowEvent.objects.count(), AuditLog.objects.count())
        with mock.patch.object(runtime, "record_event", side_effect=RuntimeError("audit store down")), self.assertRaises(RuntimeError):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        self.assertEqual((WorkflowTask.objects.count(), WorkflowEvent.objects.count(), AuditLog.objects.count()), before)
        instance.refresh_from_db()
        task.refresh_from_db()
        self.assertEqual((instance.status, task.status), ("ACTIVE", "OPEN"))


class RestructuringTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()

    def test_an_open_task_on_an_inactive_position_is_refused_and_kept(self):
        instance = self.submitted_run()
        task = self.only_task(instance)
        type(self.dean).objects.filter(pk=self.dean.pk).update(is_active=False)
        with self.assertRaisesMessage(ValidationError, "position of this step is inactive"):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        task.refresh_from_db()
        self.assertEqual((task.status, task.assigned_position_id, task.assigned_unit_id), ("OPEN", self.dean.pk, self.college.pk))

    def test_an_archived_structure_version_refuses_the_action(self):
        instance = self.submitted_run()
        type(self.version).objects.filter(pk=self.version.pk).update(is_active=False, effective_to=datetime.date(2026, 6, 30))
        with self.assertRaises((ValidationError, PermissionDenied)):
            take_action(task=self.only_task(instance), action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(self.only_task(instance).assigned_unit_id, self.college.pk)

    def test_a_task_opening_on_an_unusable_seat_is_blocked_not_moved(self):
        instance = self.start()
        type(self.college).objects.filter(pk=self.college.pk).update(is_active=False)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        blocked = self.only_task(instance)
        self.assertEqual((blocked.status, blocked.blocked_reason), ("BLOCKED", "INACTIVE_UNIT"))
        self.assertEqual((blocked.assigned_position_id, blocked.assigned_unit_id), (self.dean.pk, self.college.pk))
        self.assertEqual(self.events(instance)[-1], "TASK_BLOCKED")
        with self.assertRaises((ValidationError, PermissionDenied)):
            take_action(task=blocked, action=A.APPROVE, actor=self.dean_user)

    def test_a_moved_position_is_not_followed(self):
        instance = self.start()
        type(self.dean).objects.filter(pk=self.dean.pk).update(unit=self.root)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        task = self.only_task(instance)
        self.assertEqual((task.status, task.assigned_unit_id), ("OPEN", self.root.pk))
        type(self.dean).objects.filter(pk=self.dean.pk).update(unit=self.college)
        with self.assertRaises((ValidationError, PermissionDenied)):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        task.refresh_from_db()
        self.assertEqual((task.status, task.assigned_unit_id), ("OPEN", self.root.pk))
        from .. import seats

        self.assertEqual(seats.seat_problem(task.assigned_unit_id, task.assigned_position_id), seats.POSITION_MOVED)


class SequentialBoundaryTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()

    def test_one_action_cannot_lead_to_two_steps(self):
        from django.db import IntegrityError, transaction

        draft = self.review_flow(version=2, publish=False)
        extra = step(draft, "second-opinion", StepType.APPROVAL)
        with self.assertRaises(IntegrityError), transaction.atomic():
            transition(self.submitted, extra, A.SUBMIT)
        self.assertEqual(WorkflowTransition.objects.get(from_step=self.submitted, action=A.SUBMIT).to_step_id, self.review.pk)

    def test_every_action_leaves_at_most_one_live_task(self):
        instance = self.start()
        for action, actor in ((A.SUBMIT, self.student), (A.RETURN, self.dean_user), (A.SUBMIT, self.student)):
            take_action(task=self.only_task(instance), action=action, actor=actor)
            self.assertEqual(len(self.live(instance)), 1)
        take_action(task=self.only_task(instance), action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(self.live(instance), [])
        self.assertEqual(instance.events.filter(event_type__in=["TASK_OPENED", "TASK_BLOCKED"]).count(), 4)


class SeatWithoutUnitTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_position_task_blocked_with_no_unit_is_refused_not_crashed(self):
        instance = self.start()
        type(self.dean).objects.filter(pk=self.dean.pk).update(unit=None)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        blocked = self.only_task(instance)
        self.assertEqual((blocked.status, blocked.blocked_reason, blocked.assigned_unit_id), ("BLOCKED", "NO_SEAT_UNIT", None))
        with self.assertRaises(PermissionDenied):
            take_action(task=blocked, action=A.APPROVE, actor=self.root_user)
        refusal = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).latest("pk")
        self.assertEqual(refusal.changes["reason"], "NOT_SEAT_HOLDER")


class UnitTaskTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()
        flow = definition(code="unit-review")
        start = step(flow, "submitted", StepType.START)
        check = step(flow, "check", assignment_strategy=AssignmentStrategy.UNIT, unit=self.college)
        end = step(flow, "done", StepType.END)
        transition(start, check, A.SUBMIT)
        transition(check, end, A.COMPLETE)
        self.unit_flow = publish_definition(definition=flow, actor=self.root_user)

    def test_anyone_the_engine_covers_at_the_unit_acts(self):
        instance = self.start(flow=self.unit_flow)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        task = self.only_task(instance)
        self.assertEqual((task.assigned_unit_id, task.assigned_position_id), (self.college.pk, None))
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.COMPLETE, actor=self.outsider)
        take_action(task=task, action=A.COMPLETE, actor=self.registrar)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "COMPLETED")
