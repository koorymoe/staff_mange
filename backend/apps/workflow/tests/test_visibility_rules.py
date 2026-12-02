"""قواعد الرؤية والتنفيذ المعتمدة للمعاملات (المرحلة A):

- المعاملة يراها مقدّمها (workflow.view بنطاق SELF) ومن لديه مهمة مفتوحة فيها الآن فقط؛ المعالج السابق لا يحتفظ برؤيتها.
- من يُنفّذ هو شاغل المقعد عند التنفيذ (الوكيل قبل الأصيل)، لا من كان شاغله عند فتح المهمة.
- الأعلى في الهيكل لا ينفّذ في مهمة وحدة أدنى إلا إن غطّاها نطاق صلاحيته فعلاً (UNIT لا يصل إلى ما تحته).
"""

import datetime

from django.core.exceptions import PermissionDenied
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import PositionAssignment
from apps.organisation.tests import make_unit_type, unit

from ..models import AssignmentStrategy, StepType
from ..services.publishing import publish_definition
from ..services.queries import actionable_tasks, visible_instances
from ..services.runtime import start_workflow, take_action
from .fixtures import definition, step, transition
from .world import A, SETUP, WorkflowWorld


class VisibilityRulesTests(WorkflowWorld, TestCase):
    def setUp(self):
        self.make_world()

    def run_to_review(self, flow=None):
        instance = start_workflow(definition=flow or self.flow, subject_id=self.document.pk, actor=self.student)
        take_action(task=instance.tasks.get(status="OPEN"), action=A.SUBMIT, actor=self.student)
        return instance

    def open_task(self, instance):
        return instance.tasks.get(status="OPEN")

    def sees(self, account, instance):
        return visible_instances(account).filter(pk=instance.pk).exists()

    def test_the_requester_and_the_current_handler_see_it_and_nobody_else(self):
        instance = self.run_to_review()
        self.assertTrue(self.sees(self.student, instance))
        self.assertTrue(self.sees(self.dean_user, instance))
        self.assertFalse(self.sees(self.outsider, instance))
        self.assertFalse(self.sees(self.registrar, instance))

    def test_a_handler_whose_task_closed_no_longer_sees_the_run(self):
        instance = self.run_to_review()
        take_action(task=self.open_task(instance), action=A.RETURN, actor=self.dean_user, comment="أكمل البيانات")
        self.assertFalse(self.sees(self.dean_user, instance))
        self.assertTrue(self.sees(self.student, instance))
        self.assertEqual(instance.events.filter(event_type="ACTION_TAKEN").count(), 2)

    def test_a_replaced_holder_is_refused_and_the_new_holder_acts(self):
        instance = self.run_to_review()
        held = PositionAssignment.objects.get(profile=self.dean_user.profile, position=self.dean)
        organisation_services.end_assignment(actor=SETUP, assignment=held, end_date=datetime.date.today() - datetime.timedelta(days=1))
        newcomer = create_account(username="new.dean")
        self.grant(newcomer, [], "SUBTREE", organisation_unit=self.root, role=self.actor_role)
        seated(actor=SETUP, profile=newcomer.profile, position=self.dean, start_date=datetime.date.today())
        with self.assertRaises(PermissionDenied):
            take_action(task=self.open_task(instance), action=A.APPROVE, actor=self.dean_user)
        self.assertFalse(self.sees(self.dean_user, instance))
        self.assertTrue(self.sees(newcomer, instance))
        take_action(task=self.open_task(instance), action=A.APPROVE, actor=newcomer)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "COMPLETED")

    def test_a_unit_grant_above_does_not_reach_a_task_at_a_unit_below(self):
        department = unit(self.version, make_unit_type("division"), "dept", "Department", "القسم", self.college)
        flow = definition(code="unit-review")
        start = step(flow, "submitted", StepType.START)
        review = step(flow, "review", StepType.REVIEW, assignment_strategy=AssignmentStrategy.UNIT, unit=department)
        done = step(flow, "done", StepType.END)
        transition(start, review, A.SUBMIT)
        transition(review, done, A.APPROVE)
        flow = publish_definition(definition=flow, actor=self.root_user)

        above = create_account(username="above")
        below = create_account(username="below")
        role = self.grant(above, ["workflow.act"], "UNIT", organisation_unit=self.college, code="unit-actor")
        self.grant(below, [], "UNIT", organisation_unit=department, role=role)
        instance = self.run_to_review(flow)
        task = self.open_task(instance)

        self.assertFalse(actionable_tasks(above).filter(pk=task.pk).exists())
        self.assertFalse(self.sees(above, instance))
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=above)
        self.assertTrue(actionable_tasks(below).filter(pk=task.pk).exists())
        take_action(task=task, action=A.APPROVE, actor=below)
