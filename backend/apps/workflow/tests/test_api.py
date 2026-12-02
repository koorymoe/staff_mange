from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext
from rest_framework.test import APIClient

from apps.audit.models import AuditLog

from ..models import WorkflowInstance, WorkflowTask
from ..services.runtime import take_action
from .test_runtime import RuntimeFixture
from .world import A

TASKS, RUNS, STARTABLE = "/api/workflow/tasks/", "/api/workflow/runs/", "/api/workflow/definitions/startable/"


def task_url(task, action=""):
    return f"{TASKS}{task.pk}/" + (f"{action}/" if action else "")


def run_url(run, action=""):
    return f"{RUNS}{run.pk}/" + (f"{action}/" if action else "")


class ApiTestCase(RuntimeFixture, TestCase):
    def setUp(self):
        self.make_world()

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def ids(self, response):
        body = response.json()
        rows = body["results"] if isinstance(body, dict) else body
        return [row["id"] for row in rows]

    def refusals(self):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION)


class AuthenticationTests(ApiTestCase):
    def test_every_endpoint_needs_a_signed_in_account(self):
        run = self.start()
        task = self.only_task(run)
        anonymous = APIClient()
        for method, path in (("get", TASKS), ("get", task_url(task)), ("post", task_url(task, "act")), ("get", RUNS),
                             ("get", run_url(run)), ("get", run_url(run, "history")), ("post", RUNS), ("get", STARTABLE),
                             ("post", run_url(run, "cancel")), ("post", task_url(task, "retry")), ("post", task_url(task, "reassign"))):
            with self.subTest(path=path, method=method):
                self.assertEqual(getattr(anonymous, method)(path).status_code, 401)


class TaskListTests(ApiTestCase):
    def test_each_account_lists_only_the_tasks_it_may_act_on_now(self):
        run = self.submitted_run()
        review = self.only_task(run)
        self.assertEqual(self.ids(self.client_for(self.dean_user).get(TASKS)), [review.pk])
        for account in (self.student, self.outsider, self.registrar):
            with self.subTest(account=account.username):
                self.assertEqual(self.ids(self.client_for(account).get(TASKS)), [])

    def test_a_task_opened_to_a_person_is_theirs(self):
        run = self.start()
        self.assertEqual(self.ids(self.client_for(self.student).get(TASKS)), [self.only_task(run).pk])
        self.assertEqual(self.ids(self.client_for(self.dean_user).get(TASKS)), [])

    def test_an_inactive_account_lists_nothing(self):
        self.submitted_run()
        self.dean_user.is_active = False
        self.dean_user.save(update_fields=["is_active"])
        self.assertEqual(self.ids(self.client_for(self.dean_user).get(TASKS)), [])

    def test_the_list_costs_the_same_for_one_task_or_many(self):
        self.submitted_run()
        client = self.client_for(self.dean_user)
        with CaptureQueriesContext(connection) as one:
            self.assertEqual(len(self.ids(client.get(TASKS))), 1)
        for _ in range(3):
            document = self.make_document(self.student)
            take_action(task=self.only_task(self.start(subject_id=document.pk)), action=A.SUBMIT, actor=self.student)
        with CaptureQueriesContext(connection) as four:
            self.assertEqual(len(self.ids(client.get(TASKS))), 4)
        self.assertEqual(len(four.captured_queries), len(one.captured_queries))


class TaskDetailTests(ApiTestCase):
    def test_the_seat_holder_sees_the_task_and_the_actions_offered(self):
        review = self.only_task(self.submitted_run())
        body = self.client_for(self.dean_user).get(task_url(review)).json()
        self.assertTrue(body["can_act"])
        self.assertEqual(sorted(item["action"] for item in body["available_actions"]), ["APPROVE", "REJECT", "RETURN"])
        reject = next(item for item in body["available_actions"] if item["action"] == "REJECT")
        self.assertTrue(reject["requires_comment"])
        self.assertEqual((body["step"]["code"], body["run"]["subject_type"], body["seat"]["position"]), ("review", "document.document", self.dean.pk))

    def test_a_reader_of_the_run_sees_it_but_is_offered_nothing(self):
        review = self.only_task(self.submitted_run())
        body = self.client_for(self.student).get(task_url(review)).json()
        self.assertEqual((body["can_act"], body["available_actions"]), (False, []))

    def test_whoever_may_not_read_the_run_is_told_nothing(self):
        review = self.only_task(self.submitted_run())
        for account in (self.outsider, self.registrar):
            with self.subTest(account=account.username):
                self.assertEqual(self.client_for(account).get(task_url(review)).status_code, 404)
        self.assertEqual(self.client_for(self.dean_user).get(f"{TASKS}999999/").status_code, 404)

    def test_a_closed_task_offers_nothing(self):
        run = self.submitted_run()
        review = self.only_task(run)
        take_action(task=review, action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(self.client_for(self.dean_user).get(task_url(review)).status_code, 404)
        body = self.client_for(self.student).get(task_url(review)).json()
        self.assertEqual((body["status"], body["can_act"], body["available_actions"]), ("DONE", False, []))


class ActTests(ApiTestCase):
    def act(self, account, task, **data):
        return self.client_for(account).post(task_url(task, "act"), data, format="json")

    def test_the_seat_holder_approves_through_the_runtime(self):
        run = self.submitted_run()
        response = self.act(self.dean_user, self.only_task(run), action="APPROVE")
        self.assertEqual(response.status_code, 200)
        self.assertEqual(response.json()["status"], "COMPLETED")
        self.assertEqual(self.events(run)[-2:], ["ACTION_TAKEN", "FINISHED"])

    def test_return_then_submit_again(self):
        run = self.submitted_run()
        self.assertEqual(self.act(self.dean_user, self.only_task(run), action="RETURN").status_code, 200)
        returned = self.only_task(run)
        self.assertEqual(returned.step.code, "submitted")
        self.assertEqual(self.act(self.student, returned, action="SUBMIT").status_code, 200)

    def test_a_reader_who_may_not_act_is_refused_and_recorded(self):
        review = self.only_task(self.submitted_run())
        response = self.act(self.student, review, action="APPROVE")
        self.assertEqual(response.status_code, 403)
        self.assertEqual(self.refusals().get().changes["code"], "workflow.act")
        review.refresh_from_db()
        self.assertEqual(review.status, "OPEN")

    def test_whoever_may_not_read_it_gets_not_found_and_nothing_changes(self):
        review = self.only_task(self.submitted_run())
        self.assertEqual(self.act(self.outsider, review, action="APPROVE").status_code, 404)
        self.assertEqual(self.act(self.registrar, review, action="APPROVE").status_code, 404)
        review.refresh_from_db()
        self.assertEqual(review.status, "OPEN")

    def test_the_runtime_rules_come_back_as_400_with_their_code(self):
        run = self.submitted_run()
        review = self.only_task(run)
        cases = (
            ({"action": "SUBMIT"}, "no_transition"),
            ({"action": "REJECT"}, "comment_required"),
        )
        for data, code in cases:
            with self.subTest(code=code):
                response = self.act(self.dean_user, review, **data)
                self.assertEqual((response.status_code, response.json().get("code")), (400, code))
        self.assertEqual(self.act(self.dean_user, review, action="NOPE").status_code, 400)
        self.assertEqual(self.act(self.dean_user, review, action="APPROVE", comment="x" * 2001).status_code, 400)
        self.assertEqual(self.act(self.dean_user, review, action="REJECT", comment="Incomplete.").status_code, 200)
        run.refresh_from_db()
        self.assertEqual(run.status, "REJECTED")

    def test_the_same_action_twice_is_taken_once(self):
        review = self.only_task(self.submitted_run())
        self.assertEqual(self.act(self.dean_user, review, action="APPROVE").status_code, 200)
        again = self.act(self.dean_user, review, action="APPROVE")
        self.assertIn(again.status_code, (400, 404))
        self.assertEqual(WorkflowTask.objects.filter(instance=review.instance, status="DONE").count(), 2)

    def test_a_seat_left_since_the_page_was_read_is_refused(self):
        from apps.organisation import services as organisation_services
        from apps.organisation.models import PositionAssignment

        review = self.only_task(self.submitted_run())
        assignment = PositionAssignment.objects.get(profile=self.dean_user.profile)
        organisation_services.cancel_assignment(actor=self.root_user, assignment=assignment, reason="Recorded in error.")
        response = self.act(self.dean_user, review, action="APPROVE")
        self.assertEqual(response.status_code, 404)
        review.refresh_from_db()
        self.assertEqual(review.status, "OPEN")

    def test_a_revoked_grant_acts_no_more(self):
        from apps.authorization import services as authorization_services
        from apps.authorization.models import RoleAssignment

        review = self.only_task(self.submitted_run())
        assignment = RoleAssignment.objects.get(profile=self.dean_user.profile)
        authorization_services.revoke_role(actor=self.root_user, assignment=assignment, reason="Left.")
        self.assertIn(self.act(self.dean_user, review, action="APPROVE").status_code, (403, 404))
        review.refresh_from_db()
        self.assertEqual(review.status, "OPEN")


class RunTests(ApiTestCase):
    def test_the_owner_reads_their_run_its_state_and_history(self):
        run = self.submitted_run()
        client = self.client_for(self.student)
        self.assertEqual(self.ids(client.get(RUNS)), [run.pk])
        state = client.get(run_url(run)).json()
        self.assertEqual((state["status"], [task["step"]["code"] for task in state["live_tasks"]]), ("ACTIVE", ["review"]))
        history = client.get(run_url(run, "history")).json()
        self.assertEqual([event["event_type"] for event in history], ["STARTED", "TASK_OPENED", "ACTION_TAKEN", "TASK_OPENED"])
        self.assertEqual(history[2]["actor"]["id"], self.student.pk)

    def test_the_seat_holder_reads_the_run_they_hold_a_task_of(self):
        run = self.submitted_run()
        self.assertEqual(self.client_for(self.dean_user).get(run_url(run, "history")).status_code, 200)

    def test_anyone_else_is_told_nothing(self):
        run = self.submitted_run()
        for path in (run_url(run), run_url(run, "history")):
            with self.subTest(path=path):
                self.assertEqual(self.client_for(self.outsider).get(path).status_code, 404)
        self.assertEqual(self.ids(self.client_for(self.outsider).get(RUNS)), [])

    def test_active_filter(self):
        run = self.submitted_run()
        take_action(task=self.only_task(run), action=A.APPROVE, actor=self.dean_user)
        client = self.client_for(self.student)
        self.assertEqual(self.ids(client.get(RUNS, {"active": "true"})), [])
        self.assertEqual(self.ids(client.get(RUNS)), [run.pk])
        self.assertEqual(client.get(RUNS, {"active": "maybe"}).status_code, 400)

    def test_the_history_costs_the_same_however_long(self):
        run = self.submitted_run()
        client = self.client_for(self.student)
        with CaptureQueriesContext(connection) as short:
            client.get(run_url(run, "history"))
        take_action(task=self.only_task(run), action=A.RETURN, actor=self.dean_user)
        take_action(task=self.only_task(run), action=A.SUBMIT, actor=self.student)
        with CaptureQueriesContext(connection) as longer:
            client.get(run_url(run, "history"))
        self.assertEqual(len(longer.captured_queries), len(short.captured_queries))


class StartTests(ApiTestCase):
    def start_api(self, account, **data):
        return self.client_for(account).post(RUNS, data, format="json")

    def test_the_owner_starts_on_their_document(self):
        response = self.start_api(self.student, definition=self.flow.pk, subject_id=self.document.pk)
        self.assertEqual(response.status_code, 201)
        run = WorkflowInstance.objects.get(pk=response.json()["id"])
        self.assertEqual((run.subject_type, run.subject_id, run.started_by), ("document.document", self.document.pk, self.student))

    def test_someone_else_is_refused_recorded_and_learns_nothing_of_the_subject(self):
        for subject_id in (self.document.pk, 999999):
            with self.subTest(subject_id=subject_id):
                self.assertEqual(self.start_api(self.outsider, definition=self.flow.pk, subject_id=subject_id).status_code, 403)
        self.assertFalse(WorkflowInstance.objects.exists())
        self.assertEqual(self.refusals().filter(changes__code="workflow.start").count(), 2)

    def test_invalid_starts(self):
        self.start_api(self.student, definition=self.flow.pk, subject_id=self.document.pk)
        again = self.start_api(self.student, definition=self.flow.pk, subject_id=self.document.pk)
        self.assertEqual((again.status_code, again.json().get("code")), (400, "already_running"))
        draft = self.review_flow(code="draft-flow", publish=False)
        self.assertEqual(self.start_api(self.student, definition=draft.pk, subject_id=self.document.pk).status_code, 400)
        self.assertEqual(self.start_api(self.student, definition=999999, subject_id=self.document.pk).status_code, 400)
        self.assertEqual(self.start_api(self.student, definition=self.flow.pk, subject_id=0).status_code, 400)
        self.assertEqual(self.start_api(self.student, definition="x").status_code, 400)
        self.assertEqual(WorkflowInstance.objects.count(), 1)

    def test_an_archived_document_does_not_start(self):
        self.document.is_active = False
        self.document.save(update_fields=["is_active"])
        response = self.start_api(self.student, definition=self.flow.pk, subject_id=self.document.pk)
        self.assertEqual(response.status_code, 400, response.content)
        self.assertEqual(self.start_api(self.outsider, definition=self.flow.pk, subject_id=self.document.pk).status_code, 403)
        self.assertFalse(WorkflowInstance.objects.exists())


class StartableDefinitionTests(ApiTestCase):
    def test_offered_to_holders_of_workflow_start_only(self):
        self.assertEqual(self.ids(self.client_for(self.student).get(STARTABLE)), [self.flow.pk])
        self.assertEqual(self.ids(self.client_for(self.student).get(STARTABLE, {"subject_type": "document.document"})), [self.flow.pk])
        self.assertEqual(self.ids(self.client_for(self.outsider).get(STARTABLE)), [])
        self.assertEqual(self.client_for(self.student).get(STARTABLE, {"subject_type": "nope.nope"}).status_code, 400)


class AdministrativeTests(ApiTestCase):
    def test_cancelling_needs_its_code_and_a_reason(self):
        run = self.submitted_run()
        refused = self.client_for(self.student).post(run_url(run, "cancel"), {"reason": "No longer needed."}, format="json")
        self.assertEqual(refused.status_code, 403)
        self.grant(self.registrar, ["workflow.view", "workflow.cancel_instance"], "GLOBAL", code="canceller")
        client = self.client_for(self.registrar)
        self.assertEqual(client.post(run_url(run, "cancel"), {}, format="json").status_code, 400)
        response = client.post(run_url(run, "cancel"), {"reason": "Withdrawn by the office."}, format="json")
        self.assertEqual((response.status_code, response.json()["status"], response.json()["cancel_reason"]),
                         (200, "CANCELLED", "Withdrawn by the office."))

    def test_reassigning_needs_its_code(self):
        review = self.only_task(self.submitted_run())
        response = self.client_for(self.dean_user).post(task_url(review, "reassign"), {"reason": "Away.", "unit": self.root.pk}, format="json")
        self.assertEqual(response.status_code, 403)
        self.assertEqual(self.refusals().get().changes["code"], "workflow.reassign_task")
        bad = self.client_for(self.dean_user).post(task_url(review, "reassign"), {"reason": "Away.", "unit": 999999}, format="json")
        self.assertEqual(bad.status_code, 400)

    def test_retrying_an_open_task_is_refused_by_the_runtime(self):
        review = self.only_task(self.submitted_run())
        response = self.client_for(self.dean_user).post(task_url(review, "retry"), {}, format="json")
        self.assertEqual(response.status_code, 400)
