"""خيارات يضبطها المدير (الحزمة 5): جمهور النوع، التصعيد حين يكون المقدّم هو الرئيس، سياسة السحب، ورؤية من عالج.
الافتراضي لكل خيار هو السلوك السابق نفسه (تغطيه اختبارات tests.py كما هي)."""

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import DatabaseError, transaction
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import UserType, UserTypeAssignment
from apps.organisation import memberships
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType, PositionAssignment
from apps.workflow.models import AssignmentStrategy, StepType, WithdrawPolicy, WorkflowDefinition, WorkflowInstance
from apps.workflow.services import manage
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.runtime import can_withdraw, reassign_task, take_action
from apps.workflow.tests.fixtures import definition, step, transition

from . import services
from .models import AdministrativeRequest, RequestType
from .tests import SETUP, A, RequestsWorld
from .workflow_subject import REQUEST


class FlexWorld(RequestsWorld):
    def make_flex_world(self):
        self.make_world()
        self.college_head = organisation_services.create_position(code="college-head", name_en="Dean", unit=self.college,
                                                                  is_leadership=True)
        seated(actor=SETUP, profile=self.superior.profile, position=self.college_head,
                                              start_date=self.since)
        extra = MembershipType.objects.create(code="extra", name_en="Additional")
        memberships.add_membership(actor=SETUP, profile=self.head.profile, organisation_unit=self.finance,
                                   membership_type=extra, start_date=self.since)

    def flow_kind(self, code, *, escalate=False, **options):
        flow = definition(code=code, subject_type=REQUEST.key, **options)
        submitted = step(flow, "submitted", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_HEAD,
                      escalate_own=escalate)
        approved, rejected, withdrawn = (step(flow, name, StepType.END) for name in ("approved", "rejected", "withdrawn"))
        transition(submitted, review, A.SUBMIT)
        transition(submitted, withdrawn, A.CANCEL)
        transition(review, approved, A.APPROVE)
        transition(review, rejected, A.REJECT, requires_comment=True)
        transition(review, submitted, A.RETURN, requires_comment=True)
        flow = publish_definition(definition=flow, actor=self.root_user)
        return RequestType.objects.create(code=code, name_en=code, workflow_code=flow.code)

    def nothing_new(self, count):
        return AdministrativeRequest.objects.count() == count


class EscalationTests(FlexWorld, TestCase):
    def setUp(self):
        self.make_flex_world()
        self.kind = self.flow_kind("escalating", escalate=True)

    def test_the_head_submitting_to_their_own_unit_goes_to_the_head_above_who_handles_it(self):
        _row, instance = self.submit(account=self.head)
        task = self.review_task(instance)
        self.assertEqual((task.assigned_unit_id, task.assigned_position_id), (self.college.pk, self.college_head.pk))
        with self.assertRaises(PermissionDenied):
            take_action(task=task, action=A.APPROVE, actor=self.head)
        take_action(task=task, action=A.APPROVE, actor=self.superior)
        instance.refresh_from_db()
        self.assertEqual(instance.status, "COMPLETED")

    def test_an_employee_still_goes_to_their_own_head(self):
        _row, instance = self.submit()
        self.assertEqual(self.review_task(instance).assigned_position_id, self.head_position.pk)

    def test_no_head_above_refuses_and_writes_nothing(self):
        import datetime

        PositionAssignment.objects.filter(position=self.college_head).update(
            end_date=datetime.date.today() - datetime.timedelta(days=1))
        with self.assertRaises(ValidationError):
            self.submit(account=self.head)
        self.assertTrue(self.nothing_new(0))

    def test_acting_and_suspended_regular_heads_both_go_up(self):
        seated(actor=SETUP, profile=self.colleague.profile, position=self.head_position,
                                              start_date=self.since, assignment_type=PositionAssignment.Type.ACTING)
        _row, instance = self.submit(account=self.head)
        self.assertEqual(self.review_task(instance).assigned_position_id, self.college_head.pk)
        memberships.add_membership(actor=SETUP, profile=self.colleague.profile, organisation_unit=self.finance,
                                   membership_type=MembershipType.objects.get(code="extra"), start_date=self.since)
        _row, instance = self.submit(account=self.colleague)
        self.assertEqual(self.review_task(instance).assigned_position_id, self.college_head.pk)

    def test_without_the_option_the_head_is_still_refused(self):
        self.kind = RequestType.objects.get(code="general")
        with self.assertRaises(ValidationError):
            self.submit(account=self.head)


class WithdrawPolicyTests(FlexWorld, TestCase):
    def setUp(self):
        self.make_flex_world()

    def test_never_refuses_any_withdrawal_and_the_flag_agrees(self):
        self.kind = self.flow_kind("no-withdraw", withdraw_policy=WithdrawPolicy.NEVER)
        row, instance = self.submit()
        self.assertFalse(can_withdraw(instance, self.employee))
        with self.assertRaises(ValidationError) as refused:
            services.withdraw_request(actor=self.employee, request_row=row)
        self.assertEqual(refused.exception.code, "not_allowed")
        instance.refresh_from_db()
        self.assertEqual(instance.status, "ACTIVE")

    def test_until_finished_allows_after_work_started_where_the_default_refuses(self):
        mover = self.role("mover", ["workflow.reassign_task"])
        self.grant(self.superior, mover, "SUBTREE", organisation_unit=self.college)
        for code, policy, allowed in (("until-done", WithdrawPolicy.UNTIL_FINISHED, True), ("before-work", WithdrawPolicy.BEFORE_WORK, False)):
            self.kind = self.flow_kind(code, withdraw_policy=policy)
            row, instance = self.submit()
            reassign_task(task=self.review_task(instance), actor=self.superior, reason="نقل", unit=self.finance)
            self.assertEqual(can_withdraw(instance, self.employee), allowed)
            if allowed:
                services.withdraw_request(actor=self.employee, request_row=row)
                instance.refresh_from_db()
                self.assertEqual(instance.status, "CANCELLED")
            else:
                with self.assertRaises(ValidationError):
                    services.withdraw_request(actor=self.employee, request_row=row)


class PastHandlerTests(FlexWorld, TestCase):
    def setUp(self):
        self.make_flex_world()

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_a_past_handler_keeps_sight_only_when_the_workflow_allows_it(self):
        for code, keeps in (("keeps-sight", True), ("loses-sight", False)):
            self.kind = self.flow_kind(code, past_handlers_see=keeps)
            row, instance = self.submit()
            take_action(task=self.review_task(instance), action=A.RETURN, actor=self.head, comment="عدّل")
            status = self.client_for(self.head).get(f"/api/requests/{row.pk}/").status_code
            self.assertEqual(status, 200 if keeps else 404, code)
        self.assertFalse(WorkflowInstance.objects.filter(tasks__status="OPEN", tasks__step__code="review").exists())


class AudienceTests(FlexWorld, TestCase):
    def setUp(self):
        self.make_flex_world()
        self.staff, _ = UserType.objects.get_or_create(code="teaching_staff", defaults={"name": "تدريسي"})
        self.clerk, _ = UserType.objects.get_or_create(code="employee", defaults={"name": "موظف"})
        UserTypeAssignment.objects.get_or_create(user=self.employee, user_type=self.clerk)
        self.client = APIClient()
        self.client.force_authenticate(self.employee)

    def type_codes(self):
        return [row["code"] for row in self.client.get("/api/requests/types/").json()]

    def test_an_account_type_outside_the_audience_cannot_see_or_submit_it(self):
        self.kind.allowed_user_types.set([self.staff])
        self.assertNotIn("general", self.type_codes())
        with self.assertRaises(ValidationError) as refused:
            self.submit()
        self.assertIn("request_type", refused.exception.message_dict)
        self.assertTrue(self.nothing_new(0))
        self.kind.allowed_user_types.set([self.clerk, self.staff])
        self.assertIn("general", self.type_codes())
        self.submit()

    def test_units_outside_the_audience_are_refused_and_descendants_count_when_asked(self):
        self.kind.allowed_units.set([self.it])
        self.assertNotIn("general", self.type_codes())
        self.assertEqual(self.client.get("/api/requests/units/", {"type": self.kind.pk}).json(), [])
        with self.assertRaises(ValidationError) as refused:
            self.submit()
        self.assertIn("organisation_unit", refused.exception.message_dict)
        self.kind.allowed_units.set([self.college])
        with self.assertRaises(ValidationError):
            self.submit()
        self.kind.include_descendants = True
        self.kind.save()
        self.assertEqual([row["id"] for row in self.client.get("/api/requests/units/", {"type": self.kind.pk}).json()],
                         [self.finance.pk])
        self.submit()
        self.assertEqual(self.client.get("/api/requests/units/", {"type": "x"}).status_code, 200)

    def test_the_audience_is_managed_through_the_types_service_and_audited(self):
        from apps.audit.models import AuditLog

        from . import types

        types.update_request_type(actor=self.root_user, request_type=self.kind,
                                  values={"allowed_user_types": [self.staff.pk], "allowed_units": [self.college.pk],
                                          "include_descendants": True})
        log = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_content_type__model="requesttype").latest("pk")
        self.assertEqual(log.changes["allowed_user_types"], {"old": [], "new": [self.staff.pk]})
        self.assertEqual(log.changes["include_descendants"], {"old": False, "new": True})
        with self.assertRaises(ValidationError):
            types.update_request_type(actor=self.root_user, request_type=self.kind, values={"allowed_units": [999999]})
        root = APIClient()
        root.force_authenticate(self.root_user)
        body = root.get("/api/requests/manage/audience/").json()
        self.assertIn(self.staff.pk, [row["id"] for row in body["user_types"]])
        self.assertIn(self.finance.pk, [row["id"] for row in body["units"]])
        self.assertEqual(self.client.get("/api/requests/manage/audience/").status_code, 403)


class DefinitionOptionsIntegrityTests(FlexWorld, TestCase):
    def setUp(self):
        self.make_flex_world()

    def test_a_published_definitions_options_are_frozen_and_a_new_version_copies_them(self):
        self.flow_kind("frozen", escalate=True, withdraw_policy=WithdrawPolicy.NEVER, past_handlers_see=True)
        flow = WorkflowDefinition.objects.get(code="frozen")
        for change in ({"withdraw_policy": WithdrawPolicy.UNTIL_FINISHED}, {"status": "ARCHIVED", "past_handlers_see": False}):
            with self.assertRaises(DatabaseError), transaction.atomic():
                WorkflowDefinition.objects.filter(pk=flow.pk).update(**change)
        draft = manage.new_version(actor=self.root_user, source=flow)
        self.assertEqual((draft.withdraw_policy, draft.past_handlers_see), (WithdrawPolicy.NEVER, True))
        self.assertTrue(draft.steps.get(code="review").escalate_own)

    def test_escalation_only_on_a_unit_head_step(self):
        flow = definition(code="bad", subject_type=REQUEST.key)
        bad = step(flow, "start", StepType.START)
        bad.escalate_own = True
        with self.assertRaises(ValidationError):
            bad.full_clean()
