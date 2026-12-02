import datetime

from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import engine

from . import memberships, services
from .models import MembershipType, UnitMembership
from .tests_assignments import SETUP, AssignmentFixture

D = datetime.date
BASE = "/api/organisation/"


class MembershipFixture(AssignmentFixture):
    def make_memberships(self):
        self.make_structure(members=False)
        self.other = services.create_unit(structure_version=self.version, unit_type=self.unit_type, parent=self.root,
                                          code="other", name_en="Other", name_ar=None, actor=SETUP)
        self.primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        self.extra = MembershipType.objects.create(code="extra", name_en="Additional", allows_multiple=True)
        self.single = MembershipType.objects.create(code="secondment", name_en="Secondment", allows_multiple=False)

    def add(self, profile, unit, kind, start, end=None, actor=SETUP):
        return memberships.add_membership(actor=actor, profile=profile, organisation_unit=unit, membership_type=kind,
                                          start_date=start, end_date=end)


class MembershipRulesTests(MembershipFixture, TestCase):
    def setUp(self):
        self.make_memberships()

    def test_a_person_belongs_to_several_units_without_a_second_record(self):
        self.add(self.ali, self.college, self.primary, D(2026, 1, 1))
        self.add(self.ali, self.other, self.extra, D(2026, 2, 1))
        self.add(self.ali, self.root, self.extra, D(2026, 3, 1))
        self.assertEqual(UnitMembership.objects.filter(profile=self.ali).count(), 3)
        self.assertEqual(self.ali.user.__class__.objects.filter(pk=self.ali.user_id).count(), 1)

    def test_one_primary_membership_at_a_time_and_history_is_kept(self):
        first = self.add(self.ali, self.college, self.primary, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            self.add(self.ali, self.other, self.primary, D(2026, 6, 1))
        memberships.end_membership(actor=SETUP, membership=first, end_date=D(2026, 5, 31))
        second = self.add(self.ali, self.other, self.primary, D(2026, 6, 1))
        self.assertEqual(UnitMembership.objects.filter(profile=self.ali, membership_type=self.primary).count(), 2)
        first.refresh_from_db()
        self.assertEqual(first.end_date, D(2026, 5, 31))
        self.assertTrue(second.is_active)

    def test_a_type_that_allows_one_at_a_time_is_refused_twice(self):
        self.add(self.ali, self.college, self.single, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            self.add(self.ali, self.other, self.single, D(2026, 2, 1))

    def test_the_same_unit_and_type_cannot_overlap_but_can_follow(self):
        self.add(self.ali, self.college, self.extra, D(2026, 1, 1), D(2026, 3, 31))
        with self.assertRaises(ValidationError):
            self.add(self.ali, self.college, self.extra, D(2026, 3, 1))
        self.add(self.ali, self.college, self.extra, D(2026, 4, 1))

    def test_dates_are_checked(self):
        with self.assertRaises(ValidationError):
            self.add(self.ali, self.college, self.extra, D(2026, 5, 1), D(2026, 4, 1))

    def test_cancelling_keeps_the_row_and_frees_the_rule(self):
        first = self.add(self.ali, self.college, self.primary, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            memberships.cancel_membership(actor=SETUP, membership=first, reason=" ")
        memberships.cancel_membership(actor=SETUP, membership=first, reason="سُجّل خطأً")
        first.refresh_from_db()
        self.assertFalse(first.is_active)
        self.assertEqual(first.cancellation_reason, "سُجّل خطأً")
        self.add(self.ali, self.other, self.primary, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            memberships.end_membership(actor=SETUP, membership=first)

    def test_inactive_types_and_inactive_units_take_no_new_members(self):
        self.extra.is_active = False
        self.extra.save()
        with self.assertRaises(ValidationError):
            self.add(self.ali, self.college, self.extra, D(2026, 1, 1))
        services.deactivate_unit(unit=self.other, actor=SETUP)
        with self.assertRaises(ValidationError):
            self.add(self.ali, self.other, self.primary, D(2026, 1, 1))

    def test_only_a_superuser_manages_memberships_and_it_is_audited(self):
        clerk = create_account(username="clerk", actor=SETUP)
        with self.assertRaises(PermissionDenied):
            self.add(self.ali, self.college, self.extra, D(2026, 1, 1), actor=clerk)
        membership = self.add(self.ali, self.college, self.extra, D(2026, 1, 1), actor=self.root_user)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_object_id=str(membership.pk)).exists())

    def test_the_head_may_come_from_another_unit_without_changing_the_membership(self):
        # القاعدة المعتمدة: الأصالة تتطلب انتماءً إلى وحدة المنصب. فرئيس من وحدة أخرى يحتفظ بانتمائه الأساسي هناك،
        # ويُضاف له انتماء إضافي في وحدة المنصب؛ والتكليف لا يغيّر أياً منهما (غرض هذا الاختبار الأصلي).
        primary = self.add(self.ali, self.other, self.primary, D(2026, 1, 1))
        extra = self.add(self.ali, self.college, self.extra, D(2026, 1, 1))
        self.assign(self.ali, self.dean, D(2026, 2, 1))
        primary.refresh_from_db()
        extra.refresh_from_db()
        self.assertEqual((primary.organisation_unit, extra.organisation_unit), (self.other, self.college))
        self.assertIsNone(primary.end_date)
        self.assertIsNone(extra.end_date)
        self.assertEqual(self.dean.unit, self.college)

    def test_a_head_from_another_unit_without_a_membership_there_is_refused(self):
        self.add(self.ali, self.other, self.primary, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            self.assign(self.ali, self.dean, D(2026, 2, 1))

    def test_membership_grants_no_permission(self):
        user = self.ali.user
        before = set(engine.held_codes(user))
        self.add(self.ali, self.college, self.primary, D(2026, 1, 1))
        self.add(self.ali, self.other, self.extra, D(2026, 1, 1))
        self.assertEqual(set(engine.held_codes(user)), before)


class MembershipApiTests(MembershipFixture, TestCase):
    def setUp(self):
        self.make_memberships()
        self.client = APIClient()
        self.client.force_authenticate(self.root_user)

    def post(self, path, data, client=None):
        return (client or self.client).post(f"{BASE}{path}", data, format="json")

    def test_add_list_by_unit_end_and_cancel(self):
        response = self.post("memberships/", {"user": self.ali.user_id, "organisation_unit": self.college.pk,
                                              "membership_type": self.primary.pk, "start_date": "2026-01-01"})
        self.assertEqual(response.status_code, 201, response.content)
        membership = response.json()
        self.assertEqual(membership["membership_type"]["is_primary"], True)
        listed = self.client.get(f"{BASE}memberships/", {"unit": self.college.pk}).json()
        self.assertEqual([row["id"] for row in listed], [membership["id"]])
        self.assertEqual(self.client.get(f"{BASE}memberships/", {"unit": self.other.pk}).json(), [])
        ended = self.post(f"memberships/{membership['id']}/end/", {"end_date": "2026-06-30"})
        self.assertEqual(ended.json()["end_date"], "2026-06-30")
        cancelled = self.post(f"memberships/{membership['id']}/cancel/", {"reason": "خطأ"})
        self.assertFalse(cancelled.json()["is_active"])

    def test_a_rule_breach_is_a_400_and_a_non_superuser_a_403(self):
        self.post("memberships/", {"user": self.ali.user_id, "organisation_unit": self.college.pk,
                                   "membership_type": self.primary.pk, "start_date": "2026-01-01"})
        again = self.post("memberships/", {"user": self.ali.user_id, "organisation_unit": self.other.pk,
                                           "membership_type": self.primary.pk, "start_date": "2026-02-01"})
        self.assertEqual(again.status_code, 400)
        clerk = APIClient()
        clerk.force_authenticate(create_account(username="clerk", actor=SETUP))
        refused = self.post("memberships/", {"user": self.sara.user_id, "organisation_unit": self.college.pk,
                                             "membership_type": self.extra.pk, "start_date": "2026-01-01"}, client=clerk)
        self.assertEqual(refused.status_code, 403)

    def test_membership_types_are_listed_and_managed_as_reference_data(self):
        listed = self.client.get(f"{BASE}membership-types/").json()
        self.assertEqual({row["code"] for row in listed}, {"primary", "extra", "secondment"})
        response = self.client.post("/api/settings/lookups/membership-types/", {
            "code": "acting-head", "name_en": "Acting", "name_ar": "تكليف", "is_primary": False, "allows_multiple": True,
        }, format="json")
        self.assertIn(response.status_code, (200, 201), response.content)
        self.assertTrue(MembershipType.objects.filter(code="acting-head", allows_multiple=True).exists())
