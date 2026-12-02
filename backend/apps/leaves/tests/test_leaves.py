"""اختبارات الإجازات (قاعدة اختبار معزولة). الأرقام هنا قيم اختبار اعتباطية، لا سياسة."""

import datetime
import shutil
import tempfile
from decimal import Decimal

from django.core.exceptions import PermissionDenied, ValidationError
from django.core.files.uploadedfile import SimpleUploadedFile
from django.db import IntegrityError, transaction
from django.test import TestCase, override_settings
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.organisation import memberships
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from apps.workflow.models import AssignmentStrategy, StepType, TransitionAction
from apps.workflow.services.publishing import publish_definition
from apps.workflow.services.runtime import take_action
from apps.workflow.tests.fixtures import definition, step, transition
from core.system_actor import system_actor

from .. import balance, calendar, codes, rules, services
from ..models import Holiday, LeaveProfile, LeaveRequest, LeaveRule, LeaveType, LedgerEntry, RuleKey, RuleSource, WorkWeek
from ..workflow_subject import LEAVE

SETUP = system_actor("leaves test setup")
A = TransitionAction
D = datetime.date
T = datetime.timedelta
PDF = b"%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"


def pdf():
    return SimpleUploadedFile("note.pdf", PDF, content_type="application/pdf")


class World:
    """وحدة المالية: رئيسها يوافق؛ موظفان؛ موظف موارد بشرية بصلاحيات النطاق؛ دخيل."""

    def make_world(self):
        root = tempfile.mkdtemp(prefix="leaves-tests-")
        self.addCleanup(shutil.rmtree, root, ignore_errors=True)
        media = override_settings(MEDIA_ROOT=root)
        media.enable()
        self.addCleanup(media.disable)
        self.today = D.today()
        self.root_user = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        version = make_structure_version(make_organisation())
        kind = make_unit_type()
        self.finance = unit(version, kind, "finance", "Finance", "المالية")
        self.staff_type = UserType.objects.get_or_create(code="employee", defaults={"name": "موظف"})[0]
        self.other_type = UserType.objects.get_or_create(code="teacher", defaults={"name": "تدريسي"})[0]
        make = lambda name: create_account(username=name, user_types=[self.staff_type], actor=SETUP)  # noqa: E731
        self.head, self.alice, self.bob, self.hr, self.outsider = (make(n) for n in ("head", "alice", "bob", "hr", "outsider"))
        since = self.today - T(days=800)
        primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        for person in (self.head, self.alice, self.bob, self.hr):
            memberships.add_membership(actor=SETUP, profile=person.profile, organisation_unit=self.finance,
                                       membership_type=primary, start_date=since)
        seat = organisation_services.create_position(code="finance-head", name_en="Head", unit=self.finance, is_leadership=True)
        organisation_services.assign_position(actor=SETUP, profile=self.head.profile, position=seat, start_date=since)
        wanted = set(codes.LEAVE_CODES) | {"workflow.start", "workflow.act", "workflow.view", "workflow.manage_definition",
                                           "workflow.publish_definition", "workflow.cancel_instance"}
        self.codes = {e.code: authorization_services.create_permission(actor=SETUP, code=e.code, name_en=e.name_en)
                      for e in BUSINESS_CODES if e.code in wanted}
        self.since = since
        for person in (self.alice, self.bob, self.head):
            self.grant(person, self.role(f"self-{person.username}", ["workflow.start", "workflow.act", "workflow.view"]), "SELF")
        self.grant(self.head, self.role("approver", ["workflow.act", "workflow.view"]), "UNIT", organisation_unit=self.finance)
        self.grant(self.hr, self.role("hr", [codes.VIEW_REQUEST, codes.MANAGE_BALANCES, codes.VIEW_REPORTS]), "UNIT",
                   organisation_unit=self.finance)
        self.flow = self.make_flow()
        WorkWeek.objects.create(weekend_days=[4, 5], effective_from=D(2000, 1, 1), source_note="test", created_by=self.root_user)
        self.annual = self.make_type("annual", deducts=True, has_balance=True)
        self.sick = self.make_type("sick", sensitive=True)
        for person in (self.alice, self.bob, self.head):
            LeaveProfile.objects.create(user=person, user_type=self.staff_type, service_start=since, source_note="test")

    def role(self, code, names):
        role = authorization_services.create_role(actor=SETUP, code=code, name_en=code)
        for name in names:
            authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.codes[name])
        return role

    def grant(self, account, role, scope_type, **anchor):
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope, valid_from=self.since)

    def make_flow(self):
        flow = definition(code="leave-basic", subject_type=LEAVE.key)
        start = step(flow, "drafted", StepType.START)
        review = step(flow, "review", StepType.APPROVAL, assignment_strategy=AssignmentStrategy.SUBJECT_UNIT_HEAD)
        ok, no, gone = (step(flow, c, StepType.END) for c in ("approved", "rejected", "withdrawn"))
        transition(start, review, A.SUBMIT)
        transition(start, gone, A.CANCEL)
        transition(review, ok, A.APPROVE)
        transition(review, no, A.REJECT)
        transition(review, start, A.RETURN, requires_comment=True)
        return publish_definition(definition=flow, actor=self.root_user)

    def make_type(self, code, **extra):
        kind = LeaveType.objects.create(code=code, name_ar=code, workflow_code="leave-basic", **extra)
        kind.user_types.set([self.staff_type])
        return kind

    def rule(self, kind, key, value, *, source=RuleSource.OPERATIONAL, user_type=None, start=D(2000, 1, 1), end=None, approve=True,
             reference="", supersedes=None):
        if source != RuleSource.OPERATIONAL and not reference:
            reference = "REF-1"
        # يصوغها موظف الموارد ويعتمدها المدير: فصل المهام.
        row = rules.create_rule(actor=self.hr, leave_type=kind, key=key, value=Decimal(value), source=source,
                                user_type=user_type, effective_from=start, effective_to=end, reference_number=reference,
                                supersedes=supersedes)
        return rules.approve(actor=self.root_user, rule=row) if approve else row

    def workday(self, offset=14):
        day = self.today + T(days=offset)
        while day.weekday() in (4, 5):
            day += T(days=1)
        return day

    def submit(self, who=None, kind=None, start=None, end=None, **extra):
        start = start or self.workday()
        return services.submit(actor=who or self.alice, leave_type=kind or self.annual, organisation_unit=self.finance,
                               start_date=start, end_date=end or start, **extra)

    def task(self, row):
        return services.instance_of(row).tasks.get(status="OPEN", step__code="review")

    def fund(self, user, amount="10", year=None):
        return balance.set_opening(actor=self.root_user, user=user, balance_type=self.annual, year=year or self.workday().year,
                                   amount=Decimal(amount), reference="OPEN-1")


class RuleResolutionTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_no_rule_returns_none(self):
        self.assertIsNone(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, self.staff_type, self.today))

    def test_draft_does_not_apply_and_effective_dates_are_respected(self):
        self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "3", approve=False)
        self.assertIsNone(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, self.staff_type, self.today))
        self.rule(self.annual, RuleKey.NOTICE_DAYS, "2", start=D(2030, 1, 1))
        self.assertIsNone(rules.resolve(self.annual, RuleKey.NOTICE_DAYS, self.staff_type, D(2029, 12, 31)))
        self.assertIsNotNone(rules.resolve(self.annual, RuleKey.NOTICE_DAYS, self.staff_type, D(2030, 1, 1)))

    def test_category_specific_beats_general_and_other_category_is_ignored(self):
        self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "5")
        self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "7", user_type=self.staff_type)
        self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, self.staff_type, self.today).value, 7)
        self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, self.other_type, self.today).value, 5)

    def test_binding_source_wins_and_an_operational_rule_cannot_override_it(self):
        self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "9", source=RuleSource.LAW)
        draft = self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "2", user_type=self.staff_type, approve=False)
        with self.assertRaises(ValidationError):
            rules.approve(actor=self.root_user, rule=draft)
        self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, self.staff_type, self.today).value, 9)

    def test_binding_source_needs_a_reference(self):
        with self.assertRaises(ValidationError):
            rules.create_rule(actor=self.root_user, leave_type=self.annual, key=RuleKey.MAX_PER_REQUEST, value=Decimal(1),
                              source=RuleSource.LAW, effective_from=self.today, reference_number="")

    def test_supersede_closes_old_period_and_approved_rules_are_immutable(self):
        old = self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "4")
        with self.assertRaises(ValidationError):
            rules.update_draft(actor=self.root_user, rule=old, value=Decimal(6))
        self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "6", start=D(2020, 1, 1), supersedes=old)
        old.refresh_from_db()
        self.assertEqual(old.effective_to, D(2019, 12, 31))
        self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, None, D(2019, 6, 1)).value, 4)
        self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, None, D(2021, 6, 1)).value, 6)

    def test_retire_is_not_retroactive(self):
        old = self.rule(self.annual, RuleKey.MAX_PER_REQUEST, "4")
        with self.assertRaises(ValidationError):
            rules.retire(actor=self.root_user, rule=old, reason="")
        rules.retire(actor=self.root_user, rule=old, reason="انتهى العمل به")
        self.assertEqual(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, None, D(2010, 1, 1)).value, 4)
        self.assertIsNone(rules.resolve(self.annual, RuleKey.MAX_PER_REQUEST, None, self.today + T(days=30)))


class DurationTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_weekend_and_holiday_excluded_only_when_the_type_says_so(self):
        monday = D(2031, 1, 6)  # الاثنين؛ العطلة في الاختبار الجمعة والسبت
        self.annual.excludes_weekends = self.annual.excludes_holidays = True
        Holiday.objects.create(date=monday + T(days=1), name="عطلة اختبار")
        self.assertEqual(calendar.duration(self.annual, monday, monday + T(days=6)), 4)  # 7 - جمعة - سبت - عطلة
        self.assertEqual(calendar.duration(self.sick, monday, monday + T(days=6)), 7)

    def test_missing_workweek_refuses_instead_of_assuming(self):
        WorkWeek.objects.all().delete()
        self.annual.excludes_weekends = True
        with self.assertRaises(ValidationError):
            calendar.duration(self.annual, D(2031, 1, 6), D(2031, 1, 7))

    def test_half_day_and_hours(self):
        day = D(2031, 1, 6)
        with self.assertRaises(ValidationError):
            calendar.duration(self.annual, day, day, part=LeaveRequest.Part.FIRST_HALF)
        self.annual.allows_half_day = True
        self.assertEqual(calendar.duration(self.annual, day, day, part=LeaveRequest.Part.FIRST_HALF), Decimal("0.5"))
        hourly = self.make_type("hourly", unit=LeaveType.Unit.HOUR)
        self.assertEqual(calendar.duration(hourly, day, day, hours=Decimal(2)), 2)
        with self.assertRaises(ValidationError):
            calendar.duration(hourly, day, day + T(days=1), hours=Decimal(2))


class SubmissionAndBalanceTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def test_unconfigured_balance_refuses_submission(self):
        with self.assertRaises(ValidationError):
            self.submit()
        self.assertFalse(LeaveRequest.objects.exists())

    def test_reserve_then_approve_deducts_once(self):
        self.fund(self.alice, "5")
        row, _ = self.submit()
        year = row.start_date.year
        self.assertEqual(balance.summary(self.alice, self.annual, year)["available"], 4)
        take_action(task=self.task(row), action=A.APPROVE, actor=self.head)
        row.refresh_from_db()
        self.assertEqual(row.status, "APPROVED")
        state = balance.summary(self.alice, self.annual, year)
        self.assertEqual((state["used"], state["reserved"], state["available"]), (1, 0, 4))
        with self.assertRaises(IntegrityError), transaction.atomic():
            LedgerEntry.objects.create(user=self.alice, leave_type=self.annual, year=year, kind="DEDUCT", amount=-1, request=row, round=1)

    def test_reject_releases_and_insufficient_balance_refuses(self):
        self.fund(self.alice, "1")
        row, _ = self.submit()
        with self.assertRaises(ValidationError):
            self.submit(start=self.workday(30))
        take_action(task=self.task(row), action=A.REJECT, actor=self.head)
        row.refresh_from_db()
        self.assertEqual(row.status, "REJECTED")
        self.assertEqual(balance.summary(self.alice, self.annual, row.start_date.year)["available"], 1)

    def test_overlap_refused(self):
        self.fund(self.alice)
        self.submit()
        with self.assertRaises(ValidationError):
            self.submit()

    def test_return_and_resubmit_moves_reservation_to_new_round(self):
        self.fund(self.alice, "5")
        row, _ = self.submit()
        take_action(task=self.task(row), action=A.RETURN, actor=self.head, comment="غيّر التاريخ")
        self.assertEqual(services.current_status(row), "RETURNED")
        end = row.start_date + T(days=1)
        row = services.resubmit(actor=self.alice, row=row, end_date=end)
        self.assertEqual(row.round, 2)
        state = balance.summary(self.alice, self.annual, row.start_date.year)
        self.assertEqual(state["reserved"], row.amount)

    def test_withdraw_releases(self):
        self.fund(self.alice, "5")
        row, _ = self.submit()
        with self.assertRaises(PermissionDenied):
            services.withdraw(actor=self.bob, row=row)
        services.withdraw(actor=self.alice, row=row)
        row.refresh_from_db()
        self.assertEqual(row.status, "WITHDRAWN")
        self.assertEqual(balance.summary(self.alice, self.annual, row.start_date.year)["reserved"], 0)

    def test_category_not_covered_and_no_profile_refuse(self):
        self.annual.user_types.set([self.other_type])
        self.assertIsNotNone(services.eligibility(self.alice, self.annual))
        LeaveProfile.objects.filter(user=self.bob).delete()
        self.assertIsNotNone(services.eligibility(self.bob, self.sick))

    def test_document_required_and_rule_limits(self):
        self.sick.requires_document = True
        self.sick.save()
        with self.assertRaises(ValidationError):
            self.submit(kind=self.sick)
        self.rule(self.sick, RuleKey.MAX_PER_REQUEST, "1")
        start = self.workday()
        with self.assertRaises(ValidationError):
            self.submit(kind=self.sick, start=start, end=start + T(days=3), files=[pdf()])
        row, _ = self.submit(kind=self.sick, files=[pdf()])
        self.assertIn(RuleKey.MAX_PER_REQUEST, row.rules_snapshot)

    def test_manual_entries_need_reference_and_are_audited(self):
        with self.assertRaises(ValidationError):
            balance.adjust(actor=self.root_user, user=self.alice, balance_type=self.annual, year=2031, amount=Decimal(1),
                           reference="", note="")
        self.fund(self.alice, "3", year=2031)
        self.assertTrue(AuditLog.objects.filter(changes__kind="OPENING").exists() or AuditLog.objects.filter(actor=self.root_user).exists())

    def test_grant_without_entitlement_rule_is_refused_for_each_user(self):
        done, refused = balance.grant_annual(actor=self.root_user, balance_type=self.annual, year=2031, users=[self.alice])
        self.assertEqual(done, [])
        self.assertEqual(len(refused), 1)
        self.rule(self.annual, RuleKey.ANNUAL_ENTITLEMENT, "12")
        done, refused = balance.grant_annual(actor=self.root_user, balance_type=self.annual, year=2031, users=[self.alice])
        self.assertEqual(len(done), 1)
        self.assertEqual(balance.summary(self.alice, self.annual, 2031)["available"], 12)
        _, again = balance.grant_annual(actor=self.root_user, balance_type=self.annual, year=2031, users=[self.alice])
        self.assertEqual(len(again), 1)


class PrivacyAndApiTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.row, _ = self.submit(kind=self.sick, reason="تشخيص طبي", files=[pdf()])
        self.client = APIClient()

    def get(self, user, path):
        self.client.force_authenticate(user)
        return self.client.get(f"/api/leaves/{path}")

    def test_outsider_cannot_see_the_request(self):
        self.assertEqual(self.get(self.outsider, f"requests/{self.row.pk}/").status_code, 404)

    def test_sensitive_code_unlocks_details(self):
        self.grant(self.hr, self.role("medical", [codes.VIEW_SENSITIVE]), "UNIT", organisation_unit=self.finance)
        self.assertEqual(self.get(self.hr, f"requests/{self.row.pk}/").json()["reason"], "تشخيص طبي")

    def test_admin_endpoints_need_codes(self):
        self.assertEqual(self.get(self.alice, "types/").status_code, 403)
        self.assertEqual(self.get(self.alice, "rules/").status_code, 403)
        self.assertEqual(self.get(self.alice, "employees/").status_code, 403)
        self.assertEqual(self.get(self.hr, "employees/").status_code, 200)
        self.assertEqual(self.get(self.hr, "reports/").status_code, 200)
        self.assertEqual(self.get(self.root_user, "types/").status_code, 200)

    def test_my_list_and_options(self):
        rows = self.get(self.alice, "requests/").json()
        self.assertEqual([row["id"] for row in rows], [self.row.pk])
        options = self.get(self.alice, "options/").json()
        self.assertEqual(len(options["units"]), 1)
        self.assertFalse(options["can"]["manage_rules"])

    def test_audit_on_submit(self):
        self.assertTrue(AuditLog.objects.filter(target_object_id=self.row.pk, changes__event="leave_submitted").exists())
