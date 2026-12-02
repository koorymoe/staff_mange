from unittest import mock

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import IntegrityError, transaction
from django.test import TestCase

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services

from ..models import WorkflowEvent, WorkflowTask, WorkflowTransition, WorkflowTransitionCondition
from ..services import definitions as definition_services
from ..services.publishing import publish_definition
from ..services.runtime import take_action
from .fixtures import definition
from .test_runtime import RuntimeFixture
from .world import SETUP, A


class ConditionFixture(RuntimeFixture):
    def condition(self, condition_type, params):
        return authorization_services.create_condition(actor=SETUP, condition_type=condition_type, params=params)

    def link(self, transition_row, condition):
        return WorkflowTransitionCondition.objects.create(definition_id=transition_row.definition_id, transition=transition_row, condition=condition)

    def conditioned_flow(self, *conditions):
        draft = self.review_flow(code="conditioned-review", publish=False)
        approve = WorkflowTransition.objects.get(from_step=self.review, action=A.APPROVE)
        for condition in conditions:
            self.link(approve, condition)
        flow = publish_definition(definition=draft, actor=self.root_user)
        instance = self.start(flow=flow)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        return instance, self.only_task(instance)


class TransitionConditionTests(ConditionFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_condition_that_holds_lets_the_transition_through(self):
        on_documents = self.condition("RESOURCE_STATE", {"field": "instance__subject_type", "allowed": ["document.document"]})
        instance, task = self.conditioned_flow(on_documents)
        take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "COMPLETED")

    def test_a_failing_condition_refuses_whoever_holds_workflow_act_and_changes_nothing(self):
        approval_only = self.condition("RESOURCE_STATE", {"field": "step__step_type", "allowed": ["APPROVAL"]})
        instance, task = self.conditioned_flow(approval_only)
        counts = (WorkflowTask.objects.count(), WorkflowEvent.objects.count(), AuditLog.objects.exclude(action="AUTHZ_DECISION").count())
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        refusal = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).latest("pk")
        self.assertEqual((refusal.actor, refusal.target_object_id, refusal.changes["reason"]),
                         (self.dean_user, task.pk, "CONDITION_FAILED:RESOURCE_STATE"))
        self.assertEqual((WorkflowTask.objects.count(), WorkflowEvent.objects.count(), AuditLog.objects.exclude(action="AUTHZ_DECISION").count()), counts)
        task.refresh_from_db()
        instance.refresh_from_db()
        self.assertEqual((task.status, instance.status), ("OPEN", "ACTIVE"))
        take_action(task=task, action=A.REJECT, actor=self.dean_user, comment="Not approvable here.")
        instance.refresh_from_db()
        self.assertEqual(instance.status, "REJECTED")

    def test_every_condition_must_hold(self):
        holds = self.condition("RESOURCE_STATE", {"field": "instance__subject_type", "allowed": ["document.document"]})
        fails = self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["elsewhere"]})
        _instance, task = self.conditioned_flow(holds, fails)
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)

    def test_a_condition_deactivated_after_publication_refuses(self):
        holds = self.condition("RESOURCE_STATE", {"field": "instance__subject_type", "allowed": ["document.document"]})
        _instance, task = self.conditioned_flow(holds)
        authorization_services.set_condition_active(actor=SETUP, condition=holds, is_active=False)
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(AuditLog.objects.filter(action="AUTHZ_DECISION").latest("pk").changes["reason"], "CONDITION_INACTIVE")

    def test_an_unreadable_condition_refuses(self):
        holds = self.condition("RESOURCE_STATE", {"field": "instance__subject_type", "allowed": ["document.document"]})
        _instance, task = self.conditioned_flow(holds)
        from apps.authorization.models import Condition

        Condition.objects.filter(pk=holds.pk).update(params={"field": "instance__subject_type"})
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        self.assertEqual(AuditLog.objects.filter(action="AUTHZ_DECISION").latest("pk").changes["reason"], "CONDITION_UNAVAILABLE:RESOURCE_STATE")

    def test_the_condition_reads_this_actor_and_this_task(self):
        own_subject = self.condition("OWNERSHIP", {"field": "instance__subject_owner"})
        draft = self.review_flow(code="own-only", publish=False)
        submit = WorkflowTransition.objects.get(from_step=self.submitted, action=A.SUBMIT)
        self.link(submit, own_subject)
        flow = publish_definition(definition=draft, actor=self.root_user)
        instance = self.start(flow=flow)
        take_action(task=self.only_task(instance), action=A.SUBMIT, actor=self.student)
        self.assertEqual(self.only_task(instance).step_id, self.review.pk)

    def test_a_failure_after_the_conditions_leaves_nothing(self):
        holds = self.condition("RESOURCE_STATE", {"field": "instance__subject_type", "allowed": ["document.document"]})
        instance, task = self.conditioned_flow(holds)
        from ..services import runtime

        with mock.patch.object(runtime, "record_event", side_effect=RuntimeError("audit store down")), self.assertRaises(RuntimeError):
            take_action(task=task, action=A.APPROVE, actor=self.dean_user)
        task.refresh_from_db()
        self.assertEqual(task.status, "OPEN")


class TransitionConditionDefinitionTests(ConditionFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.draft = self.review_flow(code="draft-review", publish=False)
        self.approve = WorkflowTransition.objects.get(from_step=self.review, action=A.APPROVE)

    def test_publication_refuses_inactive_and_grant_bound_conditions(self):
        inactive = self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["review"]})
        self.link(self.approve, inactive)
        authorization_services.set_condition_active(actor=SETUP, condition=inactive, is_active=False)
        self.link(self.approve, self.condition("ORG_RELATION", {"relation": "same_unit"}))
        with self.assertRaises(ValidationError) as caught:
            publish_definition(definition=self.draft, actor=self.root_user)
        self.assertEqual({error.code for error in caught.exception.error_list}, {"CONDITION_INACTIVE", "CONDITION_GRANT_BOUND"})

    def test_a_published_definitions_conditions_are_frozen(self):
        link = self.link(self.approve, self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["review"]}))
        publish_definition(definition=self.draft, actor=self.root_user)
        other = self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["x"]})
        for write in (
            lambda: self.link(self.approve, other),
            lambda: WorkflowTransitionCondition.objects.filter(pk=link.pk).update(condition=other),
            lambda: WorkflowTransitionCondition.objects.filter(pk=link.pk).delete(),
        ):
            with self.subTest(write=write), self.assertRaises(IntegrityError), transaction.atomic():
                write()

    def test_a_condition_belongs_to_its_transitions_own_definition_and_once(self):
        condition = self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["review"]})
        other = definition(code="other")
        with self.assertRaises(IntegrityError), transaction.atomic():
            WorkflowTransitionCondition.objects.create(definition=other, transition=self.approve, condition=condition)
        self.link(self.approve, condition)
        with self.assertRaises(IntegrityError), transaction.atomic():
            self.link(self.approve, condition)

    def test_written_through_the_service_validated_and_audited(self):
        condition = self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["review"]})
        link = definition_services.save_part(instance=WorkflowTransitionCondition(transition=self.approve, condition=condition), actor=self.root_user)
        self.assertEqual(link.definition_id, self.draft.pk)
        entry = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=link.pk, target_content_type__model="workflowtransitioncondition")
        self.assertEqual((entry.changes["transition"], entry.changes["condition"]), (self.approve.pk, condition.pk))
        inactive = self.condition("RESOURCE_STATE", {"field": "step__code", "allowed": ["x"]})
        authorization_services.set_condition_active(actor=SETUP, condition=inactive, is_active=False)
        with self.assertRaisesMessage(ValidationError, "inactive condition"):
            definition_services.save_part(instance=WorkflowTransitionCondition(transition=self.approve, condition=inactive), actor=self.root_user)
        definition_services.delete_part(instance=link, actor=self.root_user)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.DELETE, target_object_id=link.pk).exists())
        relinked = self.link(self.approve, condition)
        from django.db.models import ProtectedError

        with self.assertRaises(ProtectedError):
            condition.delete()
        self.assertTrue(WorkflowTransitionCondition.objects.filter(pk=relinked.pk).exists())
