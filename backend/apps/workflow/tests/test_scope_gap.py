from django.apps import apps
from django.test import TestCase

from apps.authorization import engine, targets

from ..codes import ACT
from ..models import WorkflowTask
from ..services import queries
from .test_runtime import RuntimeFixture
from .world import A


class ScopeGapTests(RuntimeFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.instance = self.start()
        self.start_task = self.only_task(self.instance)

    def test_self_on_a_row_with_no_unit_decision_allows_list_omits(self):
        self.assertIsNone(self.start_task.assigned_unit_id)
        self.assertTrue(engine.authorize(self.student, ACT, self.start_task))
        self.assertFalse(engine.scope_queryset(self.student, ACT, WorkflowTask.objects.all()).filter(pk=self.start_task.pk).exists())
        self.assertEqual(list(queries.actionable_tasks(self.student)), [self.start_task])
        self.assertEqual(list(queries.actionable_tasks(self.outsider)), [])

    def test_global_reaches_a_row_with_no_unit_in_both(self):
        self.grant(self.outsider, ["workflow.act"], "GLOBAL", code="everywhere")
        self.assertTrue(engine.authorize(self.outsider, ACT, self.start_task))
        self.assertTrue(engine.scope_queryset(self.outsider, ACT, WorkflowTask.objects.all()).filter(pk=self.start_task.pk).exists())

    def test_a_row_with_a_unit_is_answered_alike_by_both(self):
        from ..services.runtime import take_action

        take_action(task=self.start_task, action=A.SUBMIT, actor=self.student)
        review = self.only_task(self.instance)
        for account, expected in ((self.registrar, True), (self.student, False), (self.outsider, False)):
            with self.subTest(account=account.username):
                listed = engine.scope_queryset(account, ACT, WorkflowTask.objects.all()).filter(pk=review.pk).exists()
                self.assertEqual((bool(engine.authorize(account, ACT, review)), listed), (expected, expected))

    def test_the_gap_reaches_only_the_workflow_task_today(self):
        exposed = []
        for label, spec in targets._REGISTRY.items():
            if spec.unit in (None, targets.SELF) or not (spec.owner_profile or spec.owner_user):
                continue
            if apps.get_model(label)._meta.get_field(spec.unit).null:
                exposed.append(label)
        self.assertEqual(exposed, ["workflow.workflowtask"])
