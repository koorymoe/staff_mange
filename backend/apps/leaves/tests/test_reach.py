"""توجيه مهام الإجازة: من يعالج اعتيادياً، ومن يتدخّل، ومتى لا أحد — من حكم المحرك الفعلي (قاعدة اختبار معزولة)."""

import datetime

from django.core.exceptions import ValidationError
from django.test import TestCase

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.authorization.models import Permission
from apps.notifications.models import Notification
from apps.organisation import memberships
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType, PositionAssignment
from apps.organisation.tests import make_unit_type, unit
from apps.workflow.models import AssignmentStrategy, StepType, TaskStatus
from apps.workflow.services.publishing import publish_definition
from apps.workflow.tests.fixtures import definition, step, transition

from .. import reach, services
from ..models import LeaveProfile, LeaveRequest, LeaveType
from ..workflow_subject import LEAVE
from .test_leaves import SETUP, A, T, World

ACT, REASSIGN, CANCEL = "workflow.act", "workflow.reassign_task", "workflow.cancel_instance"


class ReachWorld(World):
    def make_reach_world(self):
        self.make_world()
        from apps.authorization import services as authorization_services

        for code in (REASSIGN, CANCEL):
            self.codes[code] = Permission.objects.filter(code=code).first() or authorization_services.create_permission(
                actor=SETUP, code=code, name_en=code)
        self.audit = unit(self.finance.structure_version, make_unit_type("section"), "audit", "Audit", "التدقيق", self.finance)
        self.unit_kind = self.make_flow_type("unitflow", AssignmentStrategy.UNIT, unit=self.audit)

    def make_flow_type(self, code, strategy, **extra):
        flow = definition(code=f"leave-{code}", subject_type=LEAVE.key)
        start = step(flow, "drafted", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=strategy, **extra)
        ok, no, gone = (step(flow, c, StepType.END) for c in ("approved", "rejected", "withdrawn"))
        transition(start, review, A.SUBMIT)
        transition(start, gone, A.CANCEL)
        transition(review, ok, A.APPROVE)
        transition(review, no, A.REJECT)
        publish_definition(definition=flow, actor=self.root_user)
        kind = LeaveType.objects.create(code=code, name_ar=code, workflow_code=f"leave-{code}")
        kind.user_types.set([self.staff_type])
        return kind

    def give(self, user, code, scope="UNIT", **anchor):
        self.grant(user, self.role(f"{code.replace('.', '-')}-{user.username}-{scope}-{len(anchor)}", [code]), scope, **anchor)

    def deactivate_root(self):
        type(self.root_user).objects.filter(pk=self.root_user.pk).update(is_active=False)

    def go(self, kind=None, who=None):
        with self.captureOnCommitCallbacks(execute=True):
            row, instance = self.submit(who=who, kind=kind or self.unit_kind)
        return row, instance

    def state(self, instance):
        return reach.routing_state(instance)

    def task_of(self, instance):
        return reach.decision_tasks(instance)[0]

    def titles(self, user):
        return set(Notification.objects.filter(deliveries__recipient=user).values_list("title", flat=True))


class RoutingTests(ReachWorld, TestCase):
    def setUp(self):
        self.make_reach_world()

    def test_unit_scope_actor_routes_normally_and_alone_is_notified(self):
        self.give(self.bob, ACT, "UNIT", organisation_unit=self.audit)
        row, instance = self.go()
        self.assertEqual(self.state(instance), reach.ROUTINE)
        self.assertEqual([u.pk for u in reach.routine_actors(self.task_of(instance), instance)], [self.bob.pk])
        self.assertIn("طلب إجازة بانتظار قرارك", self.titles(self.bob))
        self.assertFalse(self.titles(self.root_user))
        self.assertFalse(self.titles(self.head))

    def test_subtree_on_parent_covers_the_child_but_unit_on_parent_does_not(self):
        # head يملك act بنطاق UNIT على finance (الأم): لا يغطي مهمة audit (الفرع).
        row, instance = self.go()
        self.assertNotIn(self.head.pk, [u.pk for u in reach.routine_actors(self.task_of(instance), instance)])
        self.give(self.bob, ACT, "SUBTREE", organisation_unit=self.finance)
        self.assertEqual([u.pk for u in reach.routine_actors(self.task_of(instance), instance)], [self.bob.pk])

    def test_superuser_only_intervenes_and_is_not_a_routine_actor(self):
        row, instance = self.go()
        found = reach.reach_of(self.task_of(instance), instance)
        self.assertEqual(found.state, reach.INTERVENTION)
        self.assertEqual(found.routine, [])
        self.assertIn(self.root_user.pk, [u.pk for u in found.interveners])
        self.assertIn("طلب إجازة يحتاج تدخّلك: لا مخوّل بقراره في مساره", self.titles(self.root_user))
        self.assertNotIn("طلب إجازة بانتظار قرارك", self.titles(self.root_user))

    def test_routing_never_changes_the_task_or_the_request(self):
        row, instance = self.go()
        task = self.task_of(instance)
        before = (row.status, task.status, task.updated_at)
        for _ in range(2):
            self.state(instance)
            reach.reach_of(task, instance)
        row.refresh_from_db()
        task.refresh_from_db()
        self.assertEqual((row.status, task.status, task.updated_at), before)
        self.assertEqual((row.status, task.status), (LeaveRequest.Status.PENDING, TaskStatus.OPEN))

    def test_reassigner_with_a_valid_destination_intervenes(self):
        self.deactivate_root()
        self.give(self.hr, REASSIGN, "SUBTREE", organisation_unit=self.finance)
        row, instance = self.go()
        found = reach.reach_of(self.task_of(instance), instance)
        self.assertEqual((found.state, [u.pk for u in found.interveners]), (reach.INTERVENTION, [self.hr.pk]))
        self.assertNotIn(self.hr.pk, [u.pk for u in found.routine])
        self.assertIn("طلب إجازة يحتاج تدخّلك: لا مخوّل بقراره في مساره", self.titles(self.hr))

    def test_reassign_permission_without_a_destination_with_an_actor_is_not_intervention(self):
        self.deactivate_root()
        self.give(self.hr, REASSIGN, "UNIT", organisation_unit=self.audit)  # الوجهة الوحيدة هي المقعد نفسه
        row, instance = self.go()
        found = reach.reach_of(self.task_of(instance), instance)
        self.assertEqual((found.state, found.interveners), (reach.NO_ACTOR, []))
        self.assertIn("طلبك مقبول، لكن لا يوجد حالياً من يستطيع معالجته؛ راجع مسؤول الإجازات", self.titles(self.alice))
        self.assertFalse(self.titles(self.hr))

    def test_destination_without_routine_actors_does_not_count(self):
        self.deactivate_root()
        sibling = unit(self.finance.structure_version, make_unit_type("other"), "stores", "Stores", "المخازن", self.finance)
        self.give(self.hr, REASSIGN, "GLOBAL")
        # finance فيها head بمنح UNIT ⇒ وجهة صالحة؛ نزيل منحه فتبقى الوجهات بلا مخوّل.
        from apps.authorization.models import RoleAssignment

        RoleAssignment.objects.filter(profile=self.head.profile, role__code="approver").update(
            valid_until=datetime.date.today() - datetime.timedelta(days=1))
        row, instance = self.go()
        self.assertIsNotNone(sibling)
        self.assertEqual(reach.reach_of(self.task_of(instance), instance).state, reach.NO_ACTOR)

    def test_out_of_scope_reassign_or_cancel_is_ignored(self):
        self.deactivate_root()
        sibling = unit(self.finance.structure_version, make_unit_type("other2"), "garage", "Garage", "المرآب", self.finance)
        self.give(self.hr, REASSIGN, "UNIT", organisation_unit=sibling)
        self.give(self.bob, CANCEL, "UNIT", organisation_unit=sibling)
        row, instance = self.go()
        found = reach.reach_of(self.task_of(instance), instance)
        self.assertEqual((found.state, found.interveners, found.cancellers), (reach.NO_ACTOR, [], []))
        self.assertFalse(self.titles(self.hr) | self.titles(self.bob))

    def test_cancel_alone_does_not_raise_the_state_but_the_canceller_is_told(self):
        self.deactivate_root()
        self.give(self.hr, CANCEL, "GLOBAL")
        row, instance = self.go()
        found = reach.reach_of(self.task_of(instance), instance)
        self.assertEqual((found.state, [u.pk for u in found.cancellers]), (reach.NO_ACTOR, [self.hr.pk]))
        self.assertIn("طلب إجازة لا يوجد من يعالجه (يمكنك إلغاء المعاملة)", self.titles(self.hr))

    def test_inactive_superuser_and_disabled_code_count_for_nothing(self):
        self.deactivate_root()
        row, instance = self.go()
        self.assertEqual(self.state(instance), reach.NO_ACTOR)
        self.give(self.bob, ACT, "UNIT", organisation_unit=self.audit)
        self.assertEqual(self.state(instance), reach.ROUTINE)
        Permission.objects.filter(code=ACT).update(is_active=False)
        self.assertEqual(self.state(instance), reach.NO_ACTOR)

    def test_requester_who_is_the_only_actor_is_refused_and_nothing_is_kept(self):
        self.give(self.alice, ACT, "UNIT", organisation_unit=self.audit)
        with self.assertRaises(ValidationError) as caught:
            self.submit(kind=self.unit_kind)
        self.assertIn("المخوّل الوحيد", str(caught.exception))
        self.assertFalse(LeaveRequest.objects.exists())

    def test_no_actor_is_audited(self):
        from apps.audit.models import AuditLog

        self.deactivate_root()
        row, _ = self.go()
        event = AuditLog.objects.get(target_object_id=row.pk, changes__event="leave_task_unhandled")
        self.assertEqual((event.changes["state"], event.changes["no_followup_recipient"]), (reach.NO_ACTOR, True))

    def test_notifications_are_not_repeated(self):
        self.give(self.bob, ACT, "UNIT", organisation_unit=self.audit)
        row, instance = self.go()
        from .. import notify

        notify.dispatch(row, instance)
        notify.dispatch(row, instance)
        self.assertEqual(Notification.objects.filter(deliveries__recipient=self.bob, title="طلب إجازة بانتظار قرارك").count(), 1)

    def test_subject_unit_strategy_uses_the_request_unit(self):
        kind = self.make_flow_type("subjunit", AssignmentStrategy.SUBJECT_UNIT)
        row, instance = self.go(kind=kind)
        self.assertEqual([u.pk for u in reach.routine_actors(self.task_of(instance), instance)], [self.head.pk])


class UnitHeadTests(ReachWorld, TestCase):
    def setUp(self):
        self.make_reach_world()
        self.head_kind = self.make_flow_type("headflow", AssignmentStrategy.SUBJECT_UNIT_HEAD)

    def test_head_requesting_for_themself_without_deputy_is_refused_and_rolled_back(self):
        with self.assertRaises(ValidationError) as caught:
            self.submit(who=self.head, kind=self.head_kind)
        self.assertIn("أنت شاغل منصب الموافق", str(caught.exception))
        self.assertFalse(LeaveRequest.objects.exists())
        from apps.workflow.models import WorkflowInstance

        self.assertFalse(WorkflowInstance.objects.filter(subject_type=LEAVE.key).exists())

    def test_head_with_an_acting_deputy_is_accepted_and_the_deputy_is_notified(self):
        position = PositionAssignment.objects.get(profile=self.head.profile).position
        organisation_services.assign_position(actor=SETUP, profile=self.bob.profile, position=position, start_date=self.since,
                                              assignment_type=PositionAssignment.Type.ACTING)
        self.give(self.bob, ACT, "UNIT", organisation_unit=self.finance)
        row, instance = self.go(kind=self.head_kind, who=self.head)
        self.assertEqual(self.state(instance), reach.ROUTINE)
        self.assertIn("طلب إجازة بانتظار قرارك", self.titles(self.bob))
        self.assertFalse(self.titles(self.head) & {"طلب إجازة بانتظار قرارك"})

    def test_deputy_requesting_while_the_principal_exists_is_refused(self):
        position = PositionAssignment.objects.get(profile=self.head.profile).position
        organisation_services.assign_position(actor=SETUP, profile=self.bob.profile, position=position, start_date=self.since,
                                              assignment_type=PositionAssignment.Type.ACTING)
        with self.assertRaises(ValidationError):
            self.submit(who=self.bob, kind=self.head_kind)

    def test_escalation_to_a_higher_head_is_accepted(self):
        version = self.finance.structure_version
        college = unit(version, make_unit_type("college"), "college", "College", "الكلية", self.finance)
        dept = unit(version, make_unit_type("dept"), "dept", "Dept", "القسم", college)
        staff = UserType.objects.get(code="employee")
        dean, chief = (create_account(username=name, user_types=[staff], actor=SETUP) for name in ("dean", "chief"))
        primary = MembershipType.objects.get(code="primary")
        for person, place in ((dean, college), (chief, dept)):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=place, membership_type=primary,
                                       start_date=self.since)
            seat = organisation_services.create_position(code=f"{place.code}-head", name_en="Head", unit=place, is_leadership=True)
            organisation_services.assign_position(actor=SETUP, profile=person.profile, position=seat, start_date=self.since)
        self.grant(chief, self.role("self-chief", ["workflow.start", "workflow.act", "workflow.view"]), "SELF")
        self.give(dean, ACT, "UNIT", organisation_unit=college)
        LeaveProfile.objects.create(user=chief, user_type=self.staff_type, service_start=self.since, source_note="t")
        kind = self.make_flow_type("upflow", AssignmentStrategy.SUBJECT_UNIT_HEAD, escalate_own=True)
        with self.captureOnCommitCallbacks(execute=True):
            row, instance = services.submit(actor=chief, leave_type=kind, organisation_unit=dept, start_date=self.workday(),
                                            end_date=self.workday())
        self.assertEqual(self.task_of(instance).assigned_unit_id, college.pk)
        self.assertIn("طلب إجازة بانتظار قرارك", self.titles(dean))

    def test_vacant_seat_for_an_ordinary_requester_is_refused(self):
        PositionAssignment.objects.all().delete()
        with self.assertRaises(ValidationError) as caught:
            self.submit(kind=self.head_kind)
        self.assertIn("شاغر", str(caught.exception))


__all__ = ["T", "datetime"]
