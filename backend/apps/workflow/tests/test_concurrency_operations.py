from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TransactionTestCase

from apps.accounts.models import User
from apps.authorization import services as authorization_services
from apps.authorization.models import Condition
from core.system_actor import system_actor

from ..models import InstanceStatus, WorkflowInstance, WorkflowTask
from ..services.runtime import cancel_instance, reassign_task, take_action
from . import test_concurrency
from .test_reassign_cancel import SeatsFixture
from .test_transition_conditions import ConditionFixture
from .world import A


class OperationRaceTests(SeatsFixture, ConditionFixture, TransactionTestCase):

    serialized_rollback = True
    race = test_concurrency.WorkflowRaceTests.race

    def setUp(self):
        self.make_world()
        self.make_seats()
        self.grant(self.registrar, ["workflow.cancel_instance"], "GLOBAL", code="canceller")

    def as_user(self, account):
        return User.objects.get(pk=account.pk)

    def test_two_reassignments_of_one_task_move_it_once(self):
        instance = self.submitted_run()
        task = self.only_task(instance)

        def move():
            return reassign_task(task=WorkflowTask.objects.get(pk=task.pk), actor=self.as_user(self.registrar),
                                 reason="The dean is away.", position=self.vice)

        one, two = self.race(WorkflowTask, move, move)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("Only a live task", str(two.error))
        self.assertEqual(WorkflowTask.objects.filter(instance=instance, status__in=["OPEN", "BLOCKED"]).count(), 1)
        self.assertEqual(instance.events.filter(event_type="TASK_REASSIGNED").count(), 1)

    def test_a_cancellation_and_an_action_at_once_end_the_run_once(self):
        instance = self.submitted_run()
        task = self.only_task(instance)

        def cancel():
            return cancel_instance(instance=WorkflowInstance.objects.get(pk=instance.pk), actor=self.as_user(self.registrar), reason="Withdrawn.")

        def approve():
            return take_action(task=WorkflowTask.objects.get(pk=task.pk), action=A.APPROVE, actor=self.as_user(self.dean_user))

        one, two = self.race(WorkflowTask, cancel, approve)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("already finished", str(two.error))
        instance.refresh_from_db()
        self.assertEqual((instance.status, instance.final_step_id, instance.cancel_reason), (InstanceStatus.CANCELLED, None, "Withdrawn."))
        self.assertEqual(instance.events.filter(event_type="FINISHED").count(), 1)

    def test_two_cancellations_at_once_cancel_once(self):
        instance = self.submitted_run()

        def cancel():
            return cancel_instance(instance=WorkflowInstance.objects.get(pk=instance.pk), actor=self.as_user(self.registrar), reason="Withdrawn.")

        one, two = self.race(WorkflowTask, cancel, cancel)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertEqual(instance.events.filter(event_type="FINISHED").count(), 1)

    def test_a_condition_deactivated_while_its_transition_is_taken(self):
        holds = self.condition("RESOURCE_STATE", {"field": "instance__subject_type", "allowed": ["document.document"]})
        instance, task = self.conditioned_flow(holds)

        def deactivate():
            return authorization_services.set_condition_active(
                actor=system_actor("race"), condition=Condition.objects.get(pk=holds.pk), is_active=False)

        def approve():
            return take_action(task=WorkflowTask.objects.get(pk=task.pk), action=A.APPROVE, actor=self.as_user(self.dean_user))

        one, two = self.race(Condition, deactivate, approve)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, PermissionDenied)
        task.refresh_from_db()
        instance.refresh_from_db()
        self.assertEqual((task.status, instance.status), ("OPEN", "ACTIVE"))
