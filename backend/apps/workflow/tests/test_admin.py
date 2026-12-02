from django.contrib.auth.models import Permission as DjangoPermission
from django.test import TestCase
from django.urls import reverse

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from core.system_actor import system_actor

from ..codes import MANAGE_DEFINITION

from ..models import AssignmentStrategy, StepType, TransitionAction, WorkflowDefinition, WorkflowStep, WorkflowTransition
from .fixtures import WorkflowFixture, publish, transition

SETUP = system_actor("test setup")
MODELS = ("workflowdefinition", "workflowstep", "workflowtransition")


def url(model, view, *args):
    return reverse(f"admin:workflow_{model}_{view}", args=args)


class WorkflowAdminTests(WorkflowFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.client.force_login(self.root_user)
        self.manage_code = authorization_services.create_permission(actor=SETUP, code=MANAGE_DEFINITION, name_en="Manage")

    def definition_form(self, **fields):
        return {
            "code": "leave-request", "subject_type": "document.document", "version": "1", "name_en": "Leave request",
            "name_ar": "", "predecessor": "",
            "steps-TOTAL_FORMS": "0", "steps-INITIAL_FORMS": "0", "steps-MIN_NUM_FORMS": "0", "steps-MAX_NUM_FORMS": "1000",
            **fields,
        }

    def test_staff_holding_every_django_permission_here_sees_and_writes_nothing(self):
        clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        clerk.user_permissions.add(*DjangoPermission.objects.filter(content_type__app_label="workflow"))
        self.client.force_login(clerk)
        self.assertNotContains(self.client.get(reverse("admin:index")), "/admin/workflow/")
        for model in MODELS:
            with self.subTest(model=model):
                self.assertEqual(self.client.get(url(model, "changelist")).status_code, 403)
                self.assertEqual(self.client.post(url(model, "add"), {}).status_code, 403)
        self.client.post(url("workflowdefinition", "add"), self.definition_form())
        self.assertFalse(WorkflowDefinition.objects.filter(code="leave-request").exists())

    def test_every_page_opens(self):
        link = transition(self.start, self.review, TransitionAction.SUBMIT)
        for model, pk in (("workflowdefinition", self.draft.pk), ("workflowstep", self.review.pk), ("workflowtransition", link.pk)):
            with self.subTest(model=model):
                self.assertEqual(self.client.get(url(model, "changelist")).status_code, 200)
                self.assertEqual(self.client.get(url(model, "add")).status_code, 200)
                self.assertEqual(self.client.get(url(model, "change", pk)).status_code, 200)

    def test_a_definition_is_created_as_a_draft_and_its_status_is_not_a_form_field(self):
        response = self.client.post(url("workflowdefinition", "add"), self.definition_form(status="ACTIVE", activated_at="2026-01-01"))
        self.assertEqual(response.status_code, 302)
        created = WorkflowDefinition.objects.get(code="leave-request")
        self.assertEqual((created.status, created.activated_at), ("DRAFT", None))

    def test_a_transition_takes_its_definition_from_its_steps(self):
        response = self.client.post(url("workflowtransition", "add"), {
            "from_step": self.start.pk, "to_step": self.review.pk, "action": TransitionAction.SUBMIT, "conditions-TOTAL_FORMS": "0", "conditions-INITIAL_FORMS": "0", "conditions-MIN_NUM_FORMS": "0", "conditions-MAX_NUM_FORMS": "1000",
        })
        self.assertEqual(response.status_code, 302)
        self.assertEqual(WorkflowTransition.objects.get().definition, self.draft)

    def test_a_published_definition_is_shown_but_neither_changed_nor_deleted(self):
        link = transition(self.start, self.review, TransitionAction.SUBMIT)
        publish(self.draft)
        page = self.client.get(url("workflowdefinition", "change", self.draft.pk))
        self.assertEqual(page.status_code, 200)
        self.assertFalse(page.context["has_change_permission"])
        self.client.post(url("workflowdefinition", "change", self.draft.pk), self.definition_form(code=self.draft.code, name_en="Renamed"))
        self.client.post(url("workflowstep", "change", self.review.pk), {
            "name_en": "Renamed", "code": "review", "step_type": StepType.REVIEW, "order": "0",
            "assignment_strategy": AssignmentStrategy.NONE,
        })
        self.client.post(url("workflowtransition", "change", link.pk), {
            "from_step": self.start.pk, "to_step": self.review.pk, "action": TransitionAction.SUBMIT, "requires_comment": "on",
            "conditions-TOTAL_FORMS": "0", "conditions-INITIAL_FORMS": "0", "conditions-MIN_NUM_FORMS": "0", "conditions-MAX_NUM_FORMS": "1000",
        })
        for model, pk in (("workflowdefinition", self.draft.pk), ("workflowstep", self.review.pk), ("workflowtransition", link.pk)):
            with self.subTest(model=model):
                self.assertEqual(self.client.post(url(model, "delete", pk), {"post": "yes"}).status_code, 403)
        self.draft.refresh_from_db()
        self.review.refresh_from_db()
        link.refresh_from_db()
        self.assertEqual((self.draft.name_en, self.review.name_en, link.requires_comment), ("Document Verification", "Review", False))
        self.assertEqual(WorkflowStep.objects.filter(definition=self.draft).count(), 3)

    def test_no_bulk_delete(self):
        form = self.client.get(url("workflowdefinition", "changelist")).context["action_form"]
        self.assertEqual([name for name, _label in form.fields["action"].choices if name], ["publish"])
        for model in ("workflowstep", "workflowtransition"):
            with self.subTest(model=model):
                self.assertIsNone(self.client.get(url(model, "changelist")).context["action_form"])

    def test_draft_edits_are_decided_by_the_engine_and_audited(self):
        self.client.post(url("workflowdefinition", "add"), self.definition_form())
        created = WorkflowDefinition.objects.get(code="leave-request")
        entry = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=created.pk,
                                     target_content_type__model="workflowdefinition")
        self.assertEqual((entry.actor, entry.changes["code"], entry.changes["status"]), (self.root_user, "leave-request", "DRAFT"))
        response = self.client.post(url("workflowstep", "change", self.review.pk), {
            "name_en": "Second look", "name_ar": "", "code": "review", "step_type": StepType.REVIEW, "order": "0",
            "assignment_strategy": AssignmentStrategy.NONE, "due_days": "3",
        })
        self.assertEqual(response.status_code, 302)
        entry = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=self.review.pk,
                                        target_content_type__model="workflowstep").latest("pk")
        self.assertEqual(entry.changes, {"name_en": {"old": "Review", "new": "Second look"}, "due_days": {"old": None, "new": 3}})
        link = transition(self.start, self.end, TransitionAction.CANCEL)
        self.assertEqual(self.client.post(url("workflowtransition", "delete", link.pk), {"post": "yes"}).status_code, 302)
        self.assertFalse(WorkflowTransition.objects.filter(pk=link.pk).exists())
        entry = AuditLog.objects.get(action=AuditLog.Action.DELETE, target_object_id=link.pk)
        self.assertEqual(entry.changes["action"], "CANCEL")

    def test_without_the_code_in_the_catalogue_even_a_superuser_edits_nothing(self):
        authorization_services.set_permission_active(actor=SETUP, permission=self.manage_code, is_active=False)
        self.assertEqual(self.client.post(url("workflowdefinition", "add"), self.definition_form()).status_code, 403)
        self.assertFalse(WorkflowDefinition.objects.filter(code="leave-request").exists())
        self.assertEqual(self.client.post(url("workflowtransition", "add"), {
            "from_step": self.start.pk, "to_step": self.review.pk, "action": TransitionAction.SUBMIT, "conditions-TOTAL_FORMS": "0", "conditions-INITIAL_FORMS": "0", "conditions-MIN_NUM_FORMS": "0", "conditions-MAX_NUM_FORMS": "1000",
        }).status_code, 403)
        self.assertFalse(WorkflowTransition.objects.exists())
