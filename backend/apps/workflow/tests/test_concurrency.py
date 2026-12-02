from django.core.exceptions import ValidationError
from django.db import IntegrityError
from django.test import TransactionTestCase

from apps.accounts.models import User
from apps.authorization.tests.test_concurrency import lock_waiters
from apps.organisation import services as organisation_services
from apps.organisation.models import OrganisationUnit, Position
from apps.organisation.tests import RACE_TIMEOUT, RaceWorker, held_at_save, wait_until
from core.system_actor import system_actor

from ..models import DefinitionStatus, StepType, WorkflowDefinition, WorkflowInstance, WorkflowStep, WorkflowTask
from ..services.publishing import publish_definition
from ..services.runtime import start_workflow, take_action
from .fixtures import step
from .test_runtime import RuntimeFixture
from .world import A


class WorkflowRaceTests(RuntimeFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def race(self, model, first, second, *, second_waits=True):
        with held_at_save(model, "first") as (holding, release):
            one = RaceWorker("first", first)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the first request never reached its save: {one.error!r}")
            two = RaceWorker("second", second)
            two.start()
            try:
                if second_waits:
                    waited = wait_until(lambda: lock_waiters() > 0)
                else:
                    two.join(RACE_TIMEOUT)
                    waited = None
            finally:
                release.set()
                one.join(RACE_TIMEOUT)
                two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        if second_waits:
            self.assertTrue(waited, "the second request did not wait for the first one's locks")
        return one, two

    def publisher(self, draft):
        return lambda: publish_definition(definition=WorkflowDefinition.objects.get(pk=draft.pk), actor=User.objects.get(pk=self.root_user.pk))

    def active_versions(self):
        return list(WorkflowDefinition.objects.filter(code="document-review", status=DefinitionStatus.ACTIVE).values_list("version", flat=True))

    def test_two_publications_of_one_workflow_leave_one_active_version(self):
        second, third = self.review_flow(version=2, publish=False), self.review_flow(version=3, publish=False)
        one, two = self.race(WorkflowDefinition, self.publisher(second), self.publisher(third))
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)
        self.assertEqual(self.active_versions(), [3])
        self.assertEqual(WorkflowDefinition.objects.get(pk=second.pk).status, DefinitionStatus.ARCHIVED)

    def test_the_same_draft_published_twice_at_once_is_published_once(self):
        draft = self.review_flow(version=2, publish=False)
        one, two = self.race(WorkflowDefinition, self.publisher(draft), self.publisher(draft))
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("Only a draft", str(two.error))
        self.assertEqual(self.active_versions(), [2])

    def test_a_step_added_while_its_draft_is_published_waits_and_is_refused(self):
        draft = self.review_flow(version=2, publish=False)
        one, two = self.race(WorkflowDefinition, self.publisher(draft), lambda: step(WorkflowDefinition.objects.get(pk=draft.pk), "late"))
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, IntegrityError)
        self.assertFalse(WorkflowStep.objects.filter(definition=draft, code="late").exists())
        self.assertEqual(self.active_versions(), [2])

    def test_two_actions_on_one_task_take_effect_once(self):
        instance = self.start()
        task = self.only_task(instance)

        def submit():
            return take_action(task=WorkflowTask.objects.get(pk=task.pk), action=A.SUBMIT, actor=User.objects.get(pk=self.student.pk))

        one, two = self.race(WorkflowTask, submit, submit)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("already closed", str(two.error))
        self.assertEqual(WorkflowTask.objects.filter(instance=instance, step__step_type=StepType.REVIEW).count(), 1)
        self.assertEqual(instance.events.filter(event_type="ACTION_TAKEN").count(), 1)

    def test_two_starts_on_one_subject_make_one_run(self):
        def start(account):
            return lambda: start_workflow(definition=WorkflowDefinition.objects.get(pk=self.flow.pk), subject_id=self.document.pk,
                                          actor=User.objects.get(pk=account.pk))

        one, two = self.race(WorkflowInstance, start(self.student), start(self.root_user))
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("already running", str(two.error))
        self.assertEqual(WorkflowInstance.objects.count(), 1)
        self.assertEqual(WorkflowTask.objects.count(), 1)

    def test_a_start_waits_for_a_publication_under_way_and_runs_on_the_new_version(self):
        draft = self.review_flow(version=2, publish=False)

        def start_old():
            return start_workflow(definition=WorkflowDefinition.objects.get(pk=self.flow.pk), subject_id=self.document.pk,
                                  actor=User.objects.get(pk=self.student.pk))

        one, two = self.race(WorkflowDefinition, self.publisher(draft), start_old)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn("Only the active version", str(two.error))
        self.assertFalse(WorkflowInstance.objects.exists())

    def approve(self, task):
        return lambda: take_action(task=WorkflowTask.objects.get(pk=task.pk), action=A.APPROVE, actor=User.objects.get(pk=self.dean_user.pk))

    def assert_seat_change_wins(self, model, change, reason_text):
        instance = self.submitted_run()
        task = self.only_task(instance)
        one, two = self.race(model, change, self.approve(task))
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertIn(reason_text, str(two.error))
        task.refresh_from_db()
        instance.refresh_from_db()
        self.assertEqual((task.status, instance.status), ("OPEN", "ACTIVE"))

    def test_a_position_deactivated_while_its_task_is_acted_on(self):
        def deactivate():
            position = Position.objects.get(pk=self.dean.pk)
            position.is_active = False
            return organisation_services.update_position(position=position, actor=system_actor("race"))

        self.assert_seat_change_wins(Position, deactivate, "position of this step is inactive")

    def test_a_unit_deactivated_while_its_task_is_acted_on(self):
        def deactivate():
            return organisation_services.deactivate_unit(unit=OrganisationUnit.objects.get(pk=self.college.pk), actor=system_actor("race"))

        self.assert_seat_change_wins(OrganisationUnit, deactivate, "is inactive")
