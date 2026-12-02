"""قاعدة الانتماء في التكليف بالمناصب: الأصالة تتطلب انتماءً فعّالاً إلى وحدة المنصب يغطي الفترة كاملة؛ الوكالة من خارج
الوحدة تتطلب سبباً ورقم أمر يُحفظان في التدقيق؛ ولا يُنهى انتماء أو يُلغى إن ترك تكليفاً بالأصالة بلا غطاء."""

import datetime
import threading

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import connection
from django.test import TestCase, TransactionTestCase

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

from . import memberships, services
from .models import MembershipType, PositionAssignment
from .tests import RACE_TIMEOUT, RaceWorker, held_at_save, wait_until
from .tests_assignments import ACTING, REGULAR, SETUP, AssignmentFixture

D = datetime.date


class Fixture(AssignmentFixture):
    def make(self):
        self.make_structure(members=False)
        self.primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        self.extra = MembershipType.objects.create(code="extra", name_en="Additional", allows_multiple=True)
        self.other = services.create_unit(structure_version=self.version, unit_type=self.unit_type, parent=self.root,
                                          code="other", name_en="Other", name_ar="الوحدة الأخرى", actor=SETUP)

    def member(self, profile, unit, start, end=None, kind=None):
        return memberships.add_membership(actor=SETUP, profile=profile, organisation_unit=unit, membership_type=kind or self.primary,
                                          start_date=start, end_date=end)

    def give(self, start=D(2026, 3, 1), end=None, kind=REGULAR, waiver=None, actor=None, profile=None):
        return services.assign_position(actor=actor or self.root_user, profile=profile or self.ali, position=self.dean,
                                        start_date=start, end_date=end, assignment_type=kind, waiver=waiver)


class RegularAssignmentTests(Fixture, TestCase):
    def setUp(self):
        self.make()

    def test_primary_membership_of_the_unit_covering_the_period(self):
        self.member(self.ali, self.college, D(2026, 1, 1))
        self.assertEqual(self.give().assignment_type, REGULAR)

    def test_any_membership_type_counts(self):
        self.member(self.ali, self.other, D(2026, 1, 1))
        self.member(self.ali, self.college, D(2026, 1, 1), kind=self.extra)
        self.give()

    def test_membership_of_another_unit_only_is_refused(self):
        self.member(self.ali, self.other, D(2026, 1, 1))
        with self.assertRaises(ValidationError) as caught:
            self.give()
        self.assertIn("ليس منتمياً", str(caught.exception))
        self.assertFalse(PositionAssignment.objects.exists())

    def test_ended_membership_does_not_count(self):
        self.member(self.ali, self.college, D(2025, 1, 1), D(2026, 2, 28))
        with self.assertRaises(ValidationError) as caught:
            self.give(start=D(2026, 3, 1))
        self.assertIn("لا يغطي", str(caught.exception))

    def test_cancelled_membership_does_not_count(self):
        row = self.member(self.ali, self.college, D(2026, 1, 1))
        memberships.cancel_membership(actor=SETUP, membership=row, reason="خطأ")
        with self.assertRaises(ValidationError):
            self.give()

    def test_membership_starting_after_the_assignment_is_refused(self):
        self.member(self.ali, self.college, D(2026, 4, 1))
        with self.assertRaises(ValidationError):
            self.give(start=D(2026, 3, 1))

    def test_open_assignment_needs_an_open_membership(self):
        self.member(self.ali, self.college, D(2026, 1, 1), D(2026, 12, 31))
        with self.assertRaises(ValidationError):
            self.give(start=D(2026, 3, 1), end=None)
        self.give(start=D(2026, 3, 1), end=D(2026, 12, 31))

    def test_consecutive_memberships_cover_together_but_a_gap_does_not(self):
        self.member(self.ali, self.college, D(2026, 1, 1), D(2026, 5, 31))
        self.member(self.ali, self.college, D(2026, 6, 1), kind=self.extra)
        self.give(start=D(2026, 3, 1))
        self.member(self.sara, self.college, D(2026, 1, 1), D(2026, 5, 31))
        self.member(self.sara, self.college, D(2026, 6, 2), kind=self.extra)  # فجوة يوم واحد
        with self.assertRaises(ValidationError):
            services.assign_position(actor=self.root_user, profile=self.sara, position=self.lecturer, start_date=D(2026, 3, 1))

    def test_system_actor_is_held_to_the_same_rule(self):
        with self.assertRaises(ValidationError):
            self.give(actor=SETUP)

    def test_a_refused_permission_reveals_nothing_about_memberships(self):
        clerk = create_account(username="clerk").profile
        self.member(clerk, self.college, D(2026, 1, 1))
        with self.assertRaises(PermissionDenied):
            self.give(actor=clerk.user)


class ActingAssignmentTests(Fixture, TestCase):
    def setUp(self):
        self.make()

    def test_acting_from_the_unit_needs_no_waiver(self):
        self.member(self.ali, self.college, D(2026, 1, 1))
        self.give(kind=ACTING)

    def test_external_acting_needs_both_reason_and_reference(self):
        self.member(self.ali, self.other, D(2026, 1, 1))
        for waiver in (None, {"reason": "شاغر", "reference": ""}, {"reason": " ", "reference": "12/ب"}):
            with self.assertRaises(ValidationError) as caught:
                self.give(kind=ACTING, waiver=waiver)
            self.assertIn("waiver_reason", caught.exception.message_dict)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_external_acting_with_waiver_is_saved_and_audited_on_the_assignment(self):
        self.member(self.ali, self.other, D(2026, 1, 1))
        assignment = self.give(kind=ACTING, waiver={"reason": " المنصب شاغر ", "reference": " 1234/ب "})
        event = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=str(assignment.pk))
        self.assertEqual(event.changes["external_acting"], {"reason": "المنصب شاغر", "reference": "1234/ب"})

    def test_acting_still_suspends_the_regular_holder(self):
        self.member(self.ali, self.college, D(2026, 1, 1))
        self.member(self.sara, self.other, D(2026, 1, 1))
        self.give()
        self.give(kind=ACTING, profile=self.sara, waiver={"reason": "سفر الأصيل", "reference": "55"})
        holders = {row.profile_id for row in services.seat_holders(self.dean, self.college, D(2026, 3, 2))}
        self.assertEqual(holders, {self.sara.pk})

    def test_a_waiver_does_not_open_a_regular_assignment(self):
        self.member(self.ali, self.other, D(2026, 1, 1))
        with self.assertRaises(ValidationError):
            self.give(kind=REGULAR, waiver={"reason": "x", "reference": "y"})


class DatesAndMembershipEndTests(Fixture, TestCase):
    def setUp(self):
        self.make()

    def test_widening_dates_is_checked_and_narrowing_is_free(self):
        self.member(self.ali, self.college, D(2026, 1, 1), D(2026, 12, 31))
        assignment = self.give(start=D(2026, 3, 1), end=D(2026, 6, 30))
        with self.assertRaises(ValidationError):
            services.update_assignment(actor=self.root_user, assignment=assignment, end_date=D(2027, 3, 1))
        with self.assertRaises(ValidationError):
            services.update_assignment(actor=self.root_user, assignment=assignment, start_date=D(2025, 12, 1))
        services.update_assignment(actor=self.root_user, assignment=assignment, end_date=D(2026, 12, 31))
        services.end_assignment(actor=self.root_user, assignment=assignment, end_date=D(2026, 9, 30))

    def test_ending_or_cancelling_a_membership_that_an_assignment_relies_on_is_refused(self):
        row = self.member(self.ali, self.college, D(2026, 1, 1))
        assignment = self.give(start=D(2026, 3, 1))
        with self.assertRaises(ValidationError) as caught:
            memberships.end_membership(actor=SETUP, membership=row, end_date=D(2026, 8, 1))
        self.assertIn("أنهِ التكليف أولاً", str(caught.exception))
        with self.assertRaises(ValidationError):
            memberships.cancel_membership(actor=SETUP, membership=row, reason="x")
        services.end_assignment(actor=self.root_user, assignment=assignment, end_date=D(2026, 7, 31))
        memberships.end_membership(actor=SETUP, membership=row, end_date=D(2026, 8, 1))

    def test_a_membership_not_relied_on_may_end(self):
        self.member(self.ali, self.college, D(2026, 1, 1))
        spare = self.member(self.ali, self.college, D(2026, 1, 1), kind=self.extra)
        self.give()
        memberships.end_membership(actor=SETUP, membership=spare, end_date=D(2026, 2, 1))
        memberships.cancel_membership(actor=SETUP, membership=spare, reason="مكرر")

    def test_internal_acting_relying_on_the_membership_blocks_ending_and_cancelling_it(self):
        row = self.member(self.ali, self.college, D(2026, 1, 1))
        assignment = self.give(kind=ACTING, start=D(2026, 3, 1))  # وكالة داخلية: الانتماء يغطيها، بلا استثناء
        events = AuditLog.objects.count()
        with self.assertRaises(ValidationError) as caught:
            memberships.end_membership(actor=SETUP, membership=row, end_date=D(2026, 8, 1))
        self.assertIn("بالوكالة", str(caught.exception))
        with self.assertRaises(ValidationError):
            memberships.cancel_membership(actor=SETUP, membership=row, reason="خطأ")
        row.refresh_from_db()
        assignment.refresh_from_db()
        self.assertEqual((row.end_date, row.is_active), (None, True))  # لا تغيير جزئي
        self.assertEqual((assignment.is_active, assignment.end_date, assignment.assignment_type), (True, None, ACTING))
        self.assertEqual(AuditLog.objects.count(), events)
        services.end_assignment(actor=self.root_user, assignment=assignment, end_date=D(2026, 7, 31))
        memberships.end_membership(actor=SETUP, membership=row, end_date=D(2026, 8, 1))

    def test_regular_assignment_never_left_uncovered_and_nothing_partial(self):
        row = self.member(self.ali, self.college, D(2026, 1, 1))
        self.give(start=D(2026, 3, 1))
        events = AuditLog.objects.count()
        with self.assertRaises(ValidationError):
            memberships.end_membership(actor=SETUP, membership=row, end_date=D(2026, 5, 1))
        row.refresh_from_db()
        self.assertEqual((row.end_date, row.is_active), (None, True))
        self.assertEqual(AuditLog.objects.count(), events)

    def test_external_acting_does_not_block_ending_its_holders_membership(self):
        row = self.member(self.ali, self.other, D(2026, 1, 1))
        self.give(kind=ACTING, waiver={"reason": "شاغر", "reference": "9"})
        memberships.end_membership(actor=SETUP, membership=row, end_date=D(2026, 4, 1))


class MembershipRaceTests(Fixture, TransactionTestCase):
    """تكليف وإنهاء انتماء متزامنان للشخص نفسه: يتسلسلان بقفل صف الملف الشخصي، فلا يبقى تكليف بلا غطاء."""

    serialized_rollback = True

    def setUp(self):
        self.make()
        self.row = self.member(self.ali, self.college, D(2026, 1, 1))

    def test_assign_and_end_membership_never_both_succeed_into_an_uncovered_assignment(self):
        results, barrier = [], threading.Barrier(2)

        def run(work):
            try:
                barrier.wait(timeout=10)
                work()
                results.append("ok")
            except ValidationError:
                results.append("refused")
            except Exception as error:  # noqa: BLE001
                results.append(repr(error))
            finally:
                connection.close()

        workers = [
            threading.Thread(target=run, args=(lambda: self.give(start=D(2026, 3, 1)),)),
            threading.Thread(target=run, args=(lambda: memberships.end_membership(actor=SETUP, membership=self.row,
                                                                                    end_date=D(2026, 2, 1)),)),
        ]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(timeout=60)
        self.assertEqual(sorted(results), ["ok", "refused"])
        assignment = PositionAssignment.objects.filter(is_active=True).first()
        if assignment is not None:
            self.assertTrue(memberships.covers(self.ali.pk, self.college.pk, assignment.start_date, assignment.end_date))

    def test_ending_the_membership_waits_for_an_assignment_in_progress_then_is_refused(self):
        """حتمي: التكليف يُوقف عند لحظة حفظه (بعد فحص الغطاء، وهو ممسك بقفل الشخص)؛ إنهاء الانتماء يجب أن ينتظر القفل، ثم
        يرى التكليف المحفوظ فيُرفض. بلا القفل لا ينتظر، فيرى انتماءً بلا تكليف فيُنهيه، ويبقى التكليف بلا غطاء."""
        from apps.authorization.tests.test_concurrency import lock_waiters

        with held_at_save(PositionAssignment, "assign") as (holding, release):
            first = RaceWorker("assign", lambda: self.give(start=D(2026, 3, 1)))
            first.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the assignment never reached its save: {first.error!r}")
            second = RaceWorker("end", lambda: memberships.end_membership(actor=SETUP, membership=self.row, end_date=D(2026, 2, 1)))
            second.start()
            try:
                self.assertTrue(wait_until(lambda: lock_waiters() > 0), "ending the membership did not wait for the assignment")
            finally:
                release.set()
                first.join(RACE_TIMEOUT)
                second.join(RACE_TIMEOUT)
        self.assertIsNone(first.error)
        self.assertIsInstance(second.error, ValidationError)
        self.row.refresh_from_db()
        self.assertIsNone(self.row.end_date)


class WaiverApiTests(Fixture, TestCase):
    """الـ API يوصل حقلي الاستثناء إلى الخدمة نفسها، فتحفظهما في تدقيق حدث التكليف؛ ويرفض ما ينقصه."""

    def setUp(self):
        from rest_framework.test import APIClient

        self.make()
        self.member(self.ali, self.other, D(2026, 1, 1))
        self.client = APIClient()
        self.client.force_authenticate(self.root_user)

    def post(self, **extra):
        payload = {"user": self.ali.user_id, "position": self.dean.pk, "start_date": "2026-03-01", "assignment_type": ACTING, **extra}
        return self.client.post("/api/organisation/assignments/", payload, format="json")

    def test_external_acting_through_the_api_is_saved_with_its_waiver_in_the_audit(self):
        response = self.post(waiver_reason=" المنصب شاغر ", waiver_reference=" 77/أ ")
        self.assertEqual(response.status_code, 201, response.data)
        event = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=str(response.data["id"]))
        self.assertEqual(event.changes["external_acting"], {"reason": "المنصب شاغر", "reference": "77/أ"})
        self.assertEqual(event.actor_id, self.root_user.pk)

    def test_missing_waiver_or_regular_with_a_waiver_is_400_and_saves_nothing(self):
        self.assertEqual(self.post(waiver_reason="سبب").status_code, 400)
        response = self.post(assignment_type=REGULAR, waiver_reason="x", waiver_reference="y")
        self.assertEqual(response.status_code, 400)
        self.assertIn("profile", response.data)
        self.assertFalse(PositionAssignment.objects.exists())
