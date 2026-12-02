from unittest import mock

from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

from ..models import DefinitionStatus, InstanceStatus, WorkflowDefinition, WorkflowStep, WorkflowTransition
from ..services import manage
from ..services.runtime import start_workflow
from .world import WorkflowWorld

BASE = "/api/workflow/manage/"
REQUESTS = "requests.administrativerequest"


class ManageWorld(WorkflowWorld):
    def make_manage_world(self):
        self.make_world()
        self.editor = create_account(username="editor")
        self.grant(self.editor, ["workflow.manage_definition"], "GLOBAL", code="editor")
        self.publisher = create_account(username="publisher")
        self.grant(self.publisher, ["workflow.manage_definition", "workflow.publish_definition"], "GLOBAL", code="publisher")

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def denials(self, account):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=account).count()

    def build_request_flow(self, client):
        created = client.post(f"{BASE}definitions/", {"code": "general-request", "subject_type": REQUESTS,
                                                      "name_en": "General request", "name_ar": "طلب عام"}, format="json")
        self.assertEqual(created.status_code, 201, created.content)
        pk = created.json()["id"]
        steps = {}
        for code, kind, strategy in (("submitted", "START", "NONE"), ("review", "APPROVAL", "SUBJECT_HEAD"),
                                     ("approved", "END", "NONE"), ("rejected", "END", "NONE"), ("withdrawn", "END", "NONE")):
            body = client.post(f"{BASE}definitions/{pk}/steps/", {"code": code, "name_en": code.title(), "step_type": kind,
                                                                  "assignment_strategy": strategy}, format="json")
            self.assertEqual(body.status_code, 201, body.content)
            steps[code] = next(row["id"] for row in body.json()["steps"] if row["code"] == code)
        for source, target, action, comment in (("submitted", "review", "SUBMIT", False), ("submitted", "withdrawn", "CANCEL", False),
                                                ("review", "approved", "APPROVE", False), ("review", "rejected", "REJECT", True),
                                                ("review", "submitted", "RETURN", True)):
            body = client.post(f"{BASE}definitions/{pk}/transitions/", {"from_step": steps[source], "to_step": steps[target],
                                                                        "action": action, "requires_comment": comment}, format="json")
            self.assertEqual(body.status_code, 201, body.content)
        return pk, steps


class ManageApiTests(ManageWorld, TestCase):
    def setUp(self):
        self.make_manage_world()

    def test_the_superuser_builds_the_request_workflow_sees_no_problems_and_publishes_it(self):
        client = self.client_for(self.root_user)
        pk, _steps = self.build_request_flow(client)
        detail = client.get(f"{BASE}definitions/{pk}/").json()
        self.assertEqual(detail["problems"], [])
        self.assertEqual((len(detail["steps"]), len(detail["transitions"])), (5, 5))
        published = client.post(f"{BASE}definitions/{pk}/publish/")
        self.assertEqual(published.status_code, 200, published.content)
        self.assertEqual(published.json()["status"], "ACTIVE")
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_content_type__model="workflowstep").exists())

    def test_problems_are_listed_and_block_publishing(self):
        client = self.client_for(self.root_user)
        pk = client.post(f"{BASE}definitions/", {"code": "broken", "subject_type": REQUESTS, "name_en": "Broken"},
                         format="json").json()["id"]
        client.post(f"{BASE}definitions/{pk}/steps/", {"code": "start", "name_en": "Start", "step_type": "START"}, format="json")
        problems = client.get(f"{BASE}definitions/{pk}/").json()["problems"]
        self.assertTrue(problems)
        refused = client.post(f"{BASE}definitions/{pk}/publish/")
        self.assertEqual(refused.status_code, 400)
        self.assertEqual(WorkflowDefinition.objects.get(pk=pk).status, DefinitionStatus.DRAFT)

    def test_an_editor_edits_but_cannot_publish_and_others_are_refused_audited_and_change_nothing(self):
        pk, steps = self.build_request_flow(self.client_for(self.editor))
        before = self.denials(self.editor)
        self.assertEqual(self.client_for(self.editor).post(f"{BASE}definitions/{pk}/publish/").status_code, 403)
        self.assertEqual(self.denials(self.editor), before + 1)
        for account in (self.outsider, self.student):
            client = self.client_for(account)
            before = self.denials(account)
            self.assertEqual(client.get(f"{BASE}definitions/").status_code, 403)
            self.assertEqual(client.get(f"{BASE}choices/").status_code, 403)
            self.assertEqual(client.post(f"{BASE}definitions/", {"code": "x", "subject_type": REQUESTS, "name_en": "X"},
                                         format="json").status_code, 403)
            self.assertEqual(client.patch(f"{BASE}definitions/{pk}/steps/{steps['review']}/", {"name_en": "Hacked"},
                                          format="json").status_code, 403)
            self.assertEqual(client.delete(f"{BASE}definitions/{pk}/").status_code, 403)
            self.assertEqual(self.denials(account), before + 5)
        self.assertEqual(WorkflowStep.objects.get(pk=steps["review"]).name_en, "Review")
        self.assertFalse(WorkflowDefinition.objects.filter(code="x").exists())
        self.assertEqual(WorkflowDefinition.objects.get(pk=pk).status, DefinitionStatus.DRAFT)
        self.assertEqual(self.client_for(self.publisher).post(f"{BASE}definitions/{pk}/publish/").status_code, 200)

    def test_a_published_definition_is_read_only_and_never_deleted(self):
        client = self.client_for(self.root_user)
        flow = self.flow
        step = WorkflowStep.objects.filter(definition=flow).first()
        self.assertEqual(client.patch(f"{BASE}definitions/{flow.pk}/steps/{step.pk}/", {"name_en": "X"}, format="json").status_code, 400)
        self.assertEqual(client.post(f"{BASE}definitions/{flow.pk}/steps/", {"code": "extra", "name_en": "Extra"},
                                     format="json").status_code, 400)
        self.assertEqual(client.delete(f"{BASE}definitions/{flow.pk}/").status_code, 400)
        self.assertTrue(WorkflowDefinition.objects.filter(pk=flow.pk, status=DefinitionStatus.ACTIVE).exists())
        self.assertEqual(client.post(f"{BASE}definitions/", {"code": flow.code, "subject_type": flow.subject_type, "name_en": "Again"},
                                     format="json").status_code, 400)

    def test_a_step_with_transitions_cannot_be_deleted_and_a_draft_is_deleted_whole_with_its_audit(self):
        client = self.client_for(self.root_user)
        pk, steps = self.build_request_flow(client)
        self.assertEqual(client.delete(f"{BASE}definitions/{pk}/steps/{steps['review']}/").status_code, 400)
        self.assertEqual(client.delete(f"{BASE}definitions/{pk}/").status_code, 204)
        self.assertFalse(WorkflowDefinition.objects.filter(pk=pk).exists())
        self.assertFalse(WorkflowStep.objects.filter(pk__in=steps.values()).exists())
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.DELETE, target_content_type__model="workflowstep").count(), 5)

    def test_choices_offer_registered_subjects_and_no_system_step(self):
        body = self.client_for(self.publisher).get(f"{BASE}choices/").json()
        self.assertIn(REQUESTS, [row["key"] for row in body["subjects"]])
        self.assertNotIn("SYSTEM", [row["value"] for row in body["step_types"]])
        self.assertIn(self.dean.pk, [row["id"] for row in body["positions"]])


class NewVersionTests(ManageWorld, TestCase):
    def setUp(self):
        self.make_manage_world()

    def test_a_new_version_copies_everything_and_publishing_it_keeps_running_runs_intact(self):
        run = start_workflow(definition=self.flow, subject_id=self.document.pk, actor=self.root_user)
        client = self.client_for(self.root_user)
        created = client.post(f"{BASE}definitions/{self.flow.pk}/new-version/")
        self.assertEqual(created.status_code, 201, created.content)
        body = created.json()
        self.assertEqual((body["version"], body["status"], body["predecessor"]), (self.flow.version + 1, "DRAFT", self.flow.pk))
        self.assertEqual(len(body["steps"]), WorkflowStep.objects.filter(definition=self.flow).count())
        self.assertEqual(len(body["transitions"]), WorkflowTransition.objects.filter(definition=self.flow).count())
        self.assertEqual(body["problems"], [])
        self.assertEqual(client.post(f"{BASE}definitions/{self.flow.pk}/new-version/").status_code, 400)
        self.assertEqual(client.post(f"{BASE}definitions/{body['id']}/publish/").status_code, 200)
        self.flow.refresh_from_db()
        run.refresh_from_db()
        self.assertEqual(self.flow.status, DefinitionStatus.ARCHIVED)
        self.assertEqual((run.status, run.definition_id), (InstanceStatus.ACTIVE, self.flow.pk))

    def test_a_failure_while_copying_leaves_nothing(self):
        count = WorkflowDefinition.objects.count()
        real = manage.save_part
        calls = {"n": 0}

        def failing(**kwargs):
            calls["n"] += 1
            if calls["n"] == 3:
                raise RuntimeError("boom")
            return real(**kwargs)

        with mock.patch.object(manage, "save_part", side_effect=failing), self.assertRaises(RuntimeError):
            manage.new_version(actor=self.root_user, source=self.flow)
        self.assertEqual(WorkflowDefinition.objects.count(), count)

    def test_an_editor_without_the_code_is_refused_and_audited(self):
        before = self.denials(self.outsider)
        self.assertEqual(self.client_for(self.outsider).post(f"{BASE}definitions/{self.flow.pk}/new-version/").status_code, 403)
        self.assertEqual(self.denials(self.outsider), before + 1)
        self.assertEqual(WorkflowDefinition.objects.filter(code=self.flow.code).count(), 1)
