from django.db import connection
from django.test import TestCase, TransactionTestCase
from django.test.utils import CaptureQueriesContext
from rest_framework.test import APIClient

from apps.accounts.models import User
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Permission

from ..models import WorkflowInstance, WorkflowTask
from ..services.runtime import take_action
from . import test_concurrency
from .test_runtime import RuntimeFixture
from .test_transition_conditions import ConditionFixture
from .world import SETUP, A


def client_for(account):
    client = APIClient()
    client.force_authenticate(User.objects.get(pk=account.pk))
    return client


class ApiRaceTests(RuntimeFixture, TransactionTestCase):

    serialized_rollback = True
    race = test_concurrency.WorkflowRaceTests.race

    def setUp(self):
        self.make_world()

    def test_the_same_action_sent_twice_at_once_is_taken_once(self):
        run = self.submitted_run()
        review = self.only_task(run)

        def approve():
            return client_for(self.dean_user).post(f"/api/workflow/tasks/{review.pk}/act/", {"action": "APPROVE"}, format="json")

        one, two = self.race(WorkflowTask, approve, approve)
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)
        self.assertEqual(one.result.status_code, 200)
        self.assertEqual(two.result.status_code, 400)
        self.assertEqual(two.result.json().get("code"), "finished")
        run.refresh_from_db()
        self.assertEqual(run.status, "COMPLETED")
        self.assertEqual(run.events.filter(event_type="ACTION_TAKEN", action="APPROVE").count(), 1)
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=run.pk,
                                                 changes__workflow_action="APPROVE").count(), 1)

    def test_the_same_start_sent_twice_at_once_starts_once(self):
        def start():
            return client_for(self.student).post("/api/workflow/runs/", {"definition": self.flow.pk, "subject_id": self.document.pk}, format="json")

        one, two = self.race(WorkflowInstance, start, start)
        self.assertEqual((one.result.status_code, two.result.status_code), (201, 400))
        self.assertEqual(two.result.json().get("code"), "already_running")
        self.assertEqual(WorkflowInstance.objects.count(), 1)


class DisplayOnlyTests(ConditionFixture, TestCase):

    def setUp(self):
        self.make_world()

    def test_an_offered_action_whose_condition_fails_is_refused_and_recorded(self):
        failing = self.condition("RESOURCE_STATE", {"field": "step__step_type", "allowed": ["APPROVAL"]})
        _run, review = self.conditioned_flow(failing)
        client = client_for(self.dean_user)
        offered = [item["action"] for item in client.get(f"/api/workflow/tasks/{review.pk}/").json()["available_actions"]]
        self.assertIn("APPROVE", offered)
        response = client.post(f"/api/workflow/tasks/{review.pk}/act/", {"action": "APPROVE"}, format="json")
        self.assertEqual(response.status_code, 403)
        refusal = AuditLog.objects.get(action=AuditLog.Action.AUTHZ_DECISION)
        self.assertEqual((refusal.actor, refusal.changes["reason"]), (self.dean_user, "CONDITION_FAILED:RESOURCE_STATE"))
        review.refresh_from_db()
        self.assertEqual(review.status, "OPEN")

    def test_an_action_offered_before_the_code_was_disabled_is_not_taken(self):
        review = self.only_task(self.submitted_run())
        client = client_for(self.dean_user)
        self.assertTrue(client.get(f"/api/workflow/tasks/{review.pk}/").json()["can_act"])
        authorization_services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code="workflow.act"), is_active=False)
        self.assertIn(client.post(f"/api/workflow/tasks/{review.pk}/act/", {"action": "APPROVE"}, format="json").status_code, (403, 404))
        review.refresh_from_db()
        self.assertEqual(review.status, "OPEN")


class AuditTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_starts_actions_and_cancellations_are_audited_with_their_actor_and_no_secret(self):
        student = client_for(self.student)
        run_id = student.post("/api/workflow/runs/", {"definition": self.flow.pk, "subject_id": self.document.pk}, format="json").json()["id"]
        start_task = self.only_task(WorkflowInstance.objects.get(pk=run_id))
        student.post(f"/api/workflow/tasks/{start_task.pk}/act/", {"action": "SUBMIT", "comment": "Please review."}, format="json")
        self.grant(self.registrar, ["workflow.view", "workflow.cancel_instance"], "GLOBAL", code="canceller")
        client_for(self.registrar).post(f"/api/workflow/runs/{run_id}/cancel/", {"reason": "Withdrawn."}, format="json")
        entries = AuditLog.objects.filter(target_content_type__model="workflowinstance", target_object_id=run_id).order_by("pk")
        self.assertEqual([(entry.action, entry.actor) for entry in entries],
                         [("CREATE", self.student), ("UPDATE", self.student), ("UPDATE", self.registrar)])
        for entry in AuditLog.objects.all():
            text = str(entry.changes).lower()
            for secret in ("password", "token", "secret"):
                self.assertNotIn(secret, text)
        from django.db import transaction

        event = WorkflowInstance.objects.get(pk=run_id).events.first()
        for write in (lambda: type(event).objects.filter(pk=event.pk).update(comment="rewritten"),
                      lambda: type(event).objects.filter(pk=event.pk).delete()):
            with self.assertRaises(Exception), transaction.atomic():
                write()
        self.assertTrue(type(event).objects.filter(pk=event.pk).exists())

    def test_an_archived_subject_keeps_its_runs_history(self):
        run = self.submitted_run()
        take_action(task=self.only_task(run), action=A.APPROVE, actor=self.dean_user)
        from apps.document.models import Document

        Document.objects.filter(pk=self.document.pk).update(is_active=False)
        self.assertEqual(len(client_for(self.student).get(f"/api/workflow/runs/{run.pk}/history/").json()), 6)


class ListCostTests(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_the_runs_list_costs_the_same_for_one_run_or_many(self):
        self.submitted_run()
        client = client_for(self.student)
        with CaptureQueriesContext(connection) as one:
            self.assertEqual(client.get("/api/workflow/runs/").json()["count"], 1)
        for _ in range(3):
            run = self.start(subject_id=self.make_document(self.student).pk)
            take_action(task=self.only_task(run), action=A.SUBMIT, actor=self.student)
        with CaptureQueriesContext(connection) as four:
            self.assertEqual(client.get("/api/workflow/runs/").json()["count"], 4)
        self.assertEqual(len(four.captured_queries), len(one.captured_queries))

    def test_a_run_page_costs_the_same_however_many_live_tasks_and_events(self):
        run = self.submitted_run()
        client = client_for(self.student)
        with CaptureQueriesContext(connection) as before:
            client.get(f"/api/workflow/runs/{run.pk}/")
        take_action(task=self.only_task(run), action=A.RETURN, actor=self.dean_user)
        take_action(task=self.only_task(run), action=A.SUBMIT, actor=self.student)
        with CaptureQueriesContext(connection) as after:
            client.get(f"/api/workflow/runs/{run.pk}/")
        self.assertEqual(len(after.captured_queries), len(before.captured_queries))
