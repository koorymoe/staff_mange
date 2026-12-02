from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase
from django.urls import reverse

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services

from ..models import DefinitionStatus, StepType, WorkflowDefinition, WorkflowStep
from ..services import publishing
from ..services.publishing import publish_definition
from .fixtures import definition, step, transition
from .world import SETUP, A, WorkflowWorld


class PublishingTests(WorkflowWorld, TestCase):
    def setUp(self):
        self.make_world()

    def statuses(self, code="document-review"):
        return list(WorkflowDefinition.objects.filter(code=code).order_by("version").values_list("version", "status"))

    def test_a_valid_draft_is_published_and_audited(self):
        self.assertEqual(self.flow.status, DefinitionStatus.ACTIVE)
        self.assertIsNotNone(self.flow.activated_at)
        entry = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=self.flow.pk).latest("pk")
        self.assertEqual(entry.actor, self.root_user)
        self.assertEqual(entry.changes["status"], {"old": "DRAFT", "new": "ACTIVE"})

    def test_a_new_version_archives_the_one_before_in_the_same_operation(self):
        second = self.review_flow(version=2, publish=False)
        publish_definition(definition=second, actor=self.root_user)
        self.assertEqual(self.statuses(), [(1, "ARCHIVED"), (2, "ACTIVE")])
        archived = AuditLog.objects.filter(target_object_id=self.flow.pk, changes__status__new="ARCHIVED")
        self.assertEqual(archived.count(), 1)

    def test_an_invalid_draft_is_refused_whole_and_nothing_changes(self):
        broken = definition(code="document-review", version=2)
        step(broken, "start", StepType.START)
        with self.assertRaises(ValidationError) as caught:
            publish_definition(definition=broken, actor=self.root_user)
        self.assertEqual({error.code for error in caught.exception.error_list}, {"NO_END"})
        self.assertEqual(self.statuses(), [(1, "ACTIVE"), (2, "DRAFT")])

    def test_every_problem_is_listed_at_once(self):
        broken = definition(code="other")
        start = step(broken, "start", StepType.START)
        end = step(broken, "end", StepType.END)
        step(broken, "island")
        transition(start, end, A.RETURN)
        with self.assertRaises(ValidationError) as caught:
            publish_definition(definition=broken, actor=self.root_user)
        self.assertEqual({error.code for error in caught.exception.error_list}, {"RETURN_TO_END", "UNREACHABLE"})

    def test_only_a_draft_and_never_an_older_version(self):
        with self.assertRaisesMessage(ValidationError, "Only a draft"):
            publish_definition(definition=self.flow, actor=self.root_user)
        later = self.review_flow(version=3)
        older = self.review_flow(version=2, publish=False)
        with self.assertRaisesMessage(ValidationError, "later version"):
            publish_definition(definition=older, actor=self.root_user)
        with self.assertRaisesMessage(ValidationError, "Only a draft"):
            publish_definition(definition=self.flow, actor=self.root_user)
        self.assertEqual(self.statuses(), [(1, "ARCHIVED"), (2, "DRAFT"), (3, "ACTIVE")])
        self.assertEqual(later.status, "ACTIVE")

    def test_the_engine_decides_who_publishes(self):
        draft = self.review_flow(version=2, publish=False)
        for account in (self.dean_user, self.outsider):
            with self.subTest(account=account.username), self.assertRaises(PermissionDenied):
                publish_definition(definition=draft, actor=account)
        self.grant(self.registrar, ["workflow.publish_definition"], "GLOBAL", code="publisher")
        publish_definition(definition=draft, actor=self.registrar)
        self.assertEqual(self.statuses(), [(1, "ARCHIVED"), (2, "ACTIVE")])

    def test_an_inactive_code_refuses_even_a_superuser(self):
        authorization_services.set_permission_active(actor=SETUP, permission=self.codes["workflow.publish_definition"], is_active=False)
        with self.assertRaises(PermissionDenied):
            publish_definition(definition=self.review_flow(version=2, publish=False), actor=self.root_user)
        self.assertEqual(self.statuses(), [(1, "ACTIVE"), (2, "DRAFT")])

    def test_a_code_with_no_row_refuses_everyone(self):
        from apps.authorization.models import Permission

        draft = self.review_flow(version=2, publish=False)
        Permission.objects.filter(code="workflow.publish_definition").delete()
        with self.assertRaises(PermissionDenied):
            publish_definition(definition=draft, actor=self.root_user)
        refusal = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).latest("pk")
        self.assertEqual(refusal.changes["reason"], "UNKNOWN_PERMISSION")
        self.assertEqual(self.statuses(), [(1, "ACTIVE"), (2, "DRAFT")])

    def test_a_failure_midway_leaves_everything_as_it_was(self):
        second = self.review_flow(version=2, publish=False)
        calls = []

        def record(actor, definition, old, new, request):
            calls.append(new)
            if new == DefinitionStatus.ACTIVE:
                raise RuntimeError("audit store down")
            return original(actor, definition, old, new, request)

        original = publishing._record
        with mock.patch.object(publishing, "_record", record), self.assertRaises(RuntimeError):
            publish_definition(definition=second, actor=self.root_user)
        self.assertEqual(calls, ["ARCHIVED", "ACTIVE"])
        self.assertEqual(self.statuses(), [(1, "ACTIVE"), (2, "DRAFT")])
        self.assertFalse(AuditLog.objects.filter(target_object_id=self.flow.pk, changes__status__new="ARCHIVED").exists())

    def test_a_published_version_stays_frozen(self):
        with self.assertRaises(IntegrityError), transaction.atomic():
            WorkflowStep.objects.filter(pk=self.review.pk).update(due_days=1)
        with self.assertRaises(IntegrityError), transaction.atomic():
            step(self.flow, "added")


class PublishAdminTests(WorkflowWorld, TestCase):
    def setUp(self):
        self.make_world()
        self.client.force_login(self.root_user)
        self.changelist = reverse("admin:workflow_workflowdefinition_changelist")

    def publish(self, *definitions):
        return self.client.post(self.changelist, {"action": "publish", "_selected_action": [d.pk for d in definitions]}, follow=True)

    def test_the_admin_publishes_through_the_service(self):
        draft = self.review_flow(version=2, publish=False)
        response = self.publish(draft)
        self.assertContains(response, "is published")
        draft.refresh_from_db()
        self.assertEqual(draft.status, "ACTIVE")
        self.assertTrue(AuditLog.objects.filter(target_object_id=draft.pk, changes__status__new="ACTIVE").exists())

    def test_its_refusals_are_shown_and_nothing_changes(self):
        broken = definition(code="broken")
        step(broken, "start", StepType.START)
        self.assertContains(self.publish(broken), "no END step")
        self.assertContains(self.publish(self.flow), "Only a draft")
        draft = self.review_flow(version=2, publish=False)
        self.assertContains(self.publish(draft, broken), "exactly one")
        draft.refresh_from_db()
        self.assertEqual(draft.status, "DRAFT")
