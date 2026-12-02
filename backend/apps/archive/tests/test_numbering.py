import datetime
import threading

from django.core.exceptions import PermissionDenied, ValidationError
from django.db import connection, transaction
from django.test import TestCase, TransactionTestCase
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.authorization.models import Permission
from apps.organisation.tests import RaceWorker

from .. import codes
from ..models import ArchiveLetter, NumberingPolicy, NumberingSequence
from ..services import numbering
from .base import ArchiveFixture

D = datetime.date


def policy(**fields):
    values = {"direction": "IN", "version": 99, "parts": ["PREFIX", "YEAR", "SEQUENCE"], "prefix": "IN",
              "separator": "-", "padding": 4, "reset": "YEARLY", **fields}
    return NumberingPolicy(**values)


class RenderTests(TestCase):

    # --- الصيغ ---
    def test_numeric_text_and_compound_formats(self):
        cases = [
            (policy(parts=["SEQUENCE"], prefix="", padding=6, reset="NEVER"), 2026, 123, "000123"),
            (policy(parts=["PREFIX", "SEQUENCE"], prefix="ASBAT", padding=6, reset="NEVER"), 2026, 123, "ASBAT-000123"),
            (policy(parts=["PREFIX", "YEAR", "SEQUENCE"], prefix="و", separator="/"), 2026, 1, "و/2026/0001"),
            (policy(parts=["PREFIX", "YEAR", "SEQUENCE"], prefix="OUT", padding=5), 2026, 125, "OUT-2026-00125"),
            (policy(parts=["YEAR", "SEQUENCE"], prefix="", separator=""), 2027, 7, "20270007"),
        ]
        for rule, year, value, expected in cases:
            with self.subTest(expected=expected):
                rule.full_clean(exclude=["is_current"])
                self.assertEqual(rule.render(year=year, value=value), expected)

    def test_invalid_policies_are_explained(self):
        cases = {
            "parts": policy(parts=["PREFIX", "YEAR"]),
            "reset": policy(parts=["PREFIX", "SEQUENCE"]),
            "prefix": policy(prefix=""),
            "separator": policy(separator="|"),
            "padding": policy(padding=11),
        }
        for field, rule in cases.items():
            with self.subTest(field=field), self.assertRaises(ValidationError) as caught:
                rule.full_clean(exclude=["is_current"])
            self.assertIn(field, caught.exception.message_dict)
        with self.assertRaises(ValidationError):
            policy(parts=["SEQUENCE", "SEQUENCE"]).full_clean(exclude=["is_current"])
        with self.assertRaises(ValidationError):
            policy(parts=["SEQUENCE"], prefix="IN", reset="NEVER").full_clean(exclude=["is_current"])


class IssueTests(ArchiveFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.year = timezone.localdate().year

    def issue(self, direction="IN", **kwargs):
        with transaction.atomic():
            return numbering.issue(direction, **kwargs)[0]

    # --- الإصدار ---
    def test_defaults_follow_the_current_year_and_directions_are_independent(self):
        self.assertEqual(numbering.preview("IN"), f"IN-{self.year}-0001")
        self.assertEqual([self.issue("IN"), self.issue("IN"), self.issue("OUT")],
                         [f"IN-{self.year}-0001", f"IN-{self.year}-0002", f"OUT-{self.year}-0001"])
        self.assertEqual(numbering.preview("IN"), f"IN-{self.year}-0003")

    def test_the_sequence_restarts_each_year_and_never_when_told(self):
        self.assertEqual(self.issue(registered_on=D(2026, 12, 31)), "IN-2026-0001")
        self.assertEqual(self.issue(registered_on=D(2027, 1, 1)), "IN-2027-0001")
        self.assertEqual(self.issue(registered_on=D(2026, 6, 1)), "IN-2026-0002")
        self.grant(self.clerk, codes.MANAGE_SETTINGS)
        numbering.publish_policy(actor=self.clerk, direction="IN", parts=["PREFIX", "SEQUENCE"], reset="NEVER")
        self.assertEqual([self.issue(registered_on=D(2026, 1, 1)), self.issue(registered_on=D(2028, 1, 1))],
                         ["IN-0001", "IN-0002"])

    def test_the_year_can_come_from_the_letter_date(self):
        self.grant(self.clerk, codes.MANAGE_SETTINGS)
        numbering.publish_policy(actor=self.clerk, direction="IN", year_source="LETTER_DATE")
        self.assertEqual(self.issue(registered_on=D(2027, 1, 3), letter_date=D(2026, 12, 20)), "IN-2026-0001")
        with self.assertRaises(ValidationError):
            self.issue(registered_on=D(2027, 1, 3))

    def test_numbers_already_taken_by_hand_are_skipped(self):
        with transaction.atomic():
            self.register(number=f"IN-{self.year}-0001", manual=True)
            self.register(number=f"IN-{self.year}-0002", manual=True)
        self.assertEqual(self.issue(), f"IN-{self.year}-0003")

    def test_raising_the_start_moves_the_sequence_forward(self):
        self.grant(self.clerk, codes.MANAGE_SETTINGS)
        self.issue()
        numbering.publish_policy(actor=self.clerk, direction="IN", start_at=500)
        self.assertEqual(self.issue(), f"IN-{self.year}-0500")

    # --- تغيير السياسة لا يمس الماضي ---
    def test_a_new_policy_never_renumbers_registered_letters(self):
        with transaction.atomic():
            first = self.register()
        original = (first.registry_number, first.numbering_policy_id)
        self.grant(self.clerk, codes.MANAGE_SETTINGS)
        new = numbering.publish_policy(actor=self.clerk, direction="IN", prefix="WARID", separator="/", padding=6)
        with transaction.atomic():
            second = self.register()
        first.refresh_from_db()
        self.assertEqual((first.registry_number, first.numbering_policy_id), original)
        self.assertEqual((second.registry_number, second.numbering_policy_id), (f"WARID/{self.year}/000002", new.pk))
        old = NumberingPolicy.objects.get(pk=original[1])
        self.assertEqual((old.is_current, old.retired_at is not None, new.version), (False, True, 2))


class PublishTests(ArchiveFixture, TestCase):
    def setUp(self):
        self.make_world()

    def denials(self):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, changes__code=codes.MANAGE_SETTINGS)

    # --- صلاحية تغيير السياسة ---
    def test_without_the_permission_publishing_is_refused_and_recorded(self):
        with self.assertRaises(PermissionDenied):
            numbering.publish_policy(actor=self.clerk, direction="IN", prefix="NEW")
        self.assertEqual((self.denials().count(), NumberingPolicy.objects.filter(direction="IN").count()), (1, 1))

    def test_the_missing_code_refuses_even_a_superuser(self):
        self.assertFalse(Permission.objects.filter(code=codes.MANAGE_SETTINGS).exists())
        with self.assertRaises(PermissionDenied):
            numbering.publish_policy(actor=self.root, direction="IN", prefix="NEW")

    def test_a_publication_is_audited_with_only_what_changed(self):
        self.grant(self.clerk, codes.MANAGE_SETTINGS)
        numbering.publish_policy(actor=self.clerk, direction="OUT", padding=5)
        entry = AuditLog.objects.get(changes__event="numbering_policy_published")
        self.assertEqual(entry.actor, self.clerk)
        self.assertEqual(entry.changes["changed"], {"padding": {"old": 4, "new": 5}})

    def test_an_invalid_policy_leaves_the_current_one_in_place(self):
        self.grant(self.clerk, codes.MANAGE_SETTINGS)
        for fields in ({"parts": ["PREFIX", "SEQUENCE"]}, {"colour": "red"}):
            with self.subTest(fields=fields), self.assertRaises(ValidationError):
                numbering.publish_policy(actor=self.clerk, direction="IN", **fields)
        self.assertEqual(NumberingPolicy.objects.get(direction="IN", is_current=True).version, 1)


class ConcurrencyTests(ArchiveFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    # --- التزامن ---
    def test_issuing_needs_the_letters_transaction(self):
        with self.assertRaises(RuntimeError):
            numbering.issue("IN")

    def test_parallel_registrations_never_share_a_number(self):
        start = threading.Barrier(8)

        def work():
            start.wait(10)
            with transaction.atomic():
                letter = self.register()
            return letter.registry_number

        workers = [RaceWorker(f"clerk-{index}", work) for index in range(8)]
        for worker in workers:
            worker.start()
        for worker in workers:
            worker.join(30)
        self.assertEqual([worker.error for worker in workers], [None] * 8)
        numbers = sorted(worker.result for worker in workers)
        year = timezone.localdate().year
        self.assertEqual(numbers, [f"IN-{year}-{value:04d}" for value in range(1, 9)])
        self.assertEqual(NumberingSequence.objects.get(direction="IN").next_value, 9)
        self.assertEqual(ArchiveLetter.objects.count(), 8)
        self.assertTrue(connection.is_usable())
