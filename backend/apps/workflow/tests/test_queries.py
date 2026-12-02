from django.core.exceptions import PermissionDenied
from django.test import TestCase

from ..services import queries
from ..services.runtime import take_action
from .test_runtime import RuntimeFixture
from .world import A


class QueryTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.instance = self.submitted_run()
        self.task = self.only_task(self.instance)

    def test_tasks_reach_the_seat_holder_only(self):
        self.assertEqual(list(queries.actionable_tasks(self.dean_user)), [self.task])
        for account in (self.registrar, self.student, self.outsider):
            with self.subTest(account=account.username):
                self.assertEqual(list(queries.actionable_tasks(account)), [])

    def test_the_initiator_sees_their_own_start_task(self):
        take_action(task=self.task, action=A.RETURN, actor=self.dean_user)
        reopened = self.only_task(self.instance)
        self.assertEqual(list(queries.actionable_tasks(self.student)), [reopened])
        self.assertEqual(list(queries.actionable_tasks(self.dean_user)), [])

    def test_who_reads_a_run_its_history_and_its_state(self):
        for account in (self.student, self.dean_user):
            with self.subTest(account=account.username):
                self.assertEqual(list(queries.visible_instances(account)), [self.instance])
                history = [event.event_type for event in queries.instance_history(account, self.instance)]
                self.assertEqual(history, ["STARTED", "TASK_OPENED", "ACTION_TAKEN", "TASK_OPENED"])
                state = queries.instance_state(account, self.instance)
                self.assertEqual((state["status"], [task.pk for task in state["live_tasks"]]), ("ACTIVE", [self.task.pk]))
        for account in (self.registrar, self.outsider):
            with self.subTest(account=account.username):
                self.assertEqual(list(queries.visible_instances(account)), [])
                with self.assertRaises(PermissionDenied):
                    queries.instance_history(account, self.instance)
                with self.assertRaises(PermissionDenied):
                    queries.instance_state(account, self.instance)

    def test_a_finished_run_leaves_the_task_list_and_stays_readable_to_its_owner(self):
        take_action(task=self.task, action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(list(queries.actionable_tasks(self.dean_user)), [])
        self.assertEqual(list(queries.visible_instances(self.student, active_only=True)), [])
        self.assertEqual(list(queries.visible_instances(self.student)), [self.instance])
        self.assertEqual(queries.instance_state(self.student, self.instance)["live_tasks"], [])

    def test_startable_definitions_for_those_holding_start(self):
        self.assertEqual(list(queries.startable_definitions(self.student, "document.document")), [self.flow])
        self.assertEqual(list(queries.startable_definitions(self.outsider)), [])
