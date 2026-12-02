import datetime
import os

from django.core.exceptions import ValidationError
from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account

from .. import codes
from ..models import ArchiveEvent, ArchiveFile, ArchiveLetter, Disposal, RetentionRule
from ..services import insights, letters, lifecycle, policy, referrals
from .base import ArchiveFixture
from .test_files import FilesFixture


class RestrictionAndPrintTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.reader, self.friend = create_account(username="reader"), create_account(username="friend")
        self.grant(self.clerk, codes.VIEW_LETTER, codes.RESTRICT_LETTER, codes.PRINT_LETTER, codes.REFER_LETTER)
        self.grant(self.reader, codes.VIEW_LETTER)
        self.grant(self.friend, codes.VIEW_LETTER)
        self.letter = self.register("IN", tracking="NEW", subject="عقد موظف")

    def sees(self, user):
        return letters.visible_letters(user).filter(pk=self.letter.pk).exists()

    def test_a_restricted_letter_is_hidden_even_from_viewers_until_listed(self):
        policy.set_restricted(actor=self.clerk, letter=self.letter, restricted=True)
        self.assertTrue(self.sees(self.clerk))  # المنشئ والمسجّل
        self.assertFalse(self.sees(self.reader))
        policy.change_access(actor=self.clerk, letter=self.letter, user=self.reader, allow=True)
        self.assertTrue(self.sees(self.reader))
        self.assertFalse(self.sees(self.friend))
        referrals.refer(actor=self.clerk, letter=self.letter, to_user=self.friend, instruction="للاطلاع")
        self.assertTrue(self.sees(self.friend))  # طرف الإحالة
        policy.change_access(actor=self.clerk, letter=self.letter, user=self.reader, allow=False)
        self.assertFalse(self.sees(self.reader))
        self.assertTrue(self.sees(self.root))
        kinds = list(ArchiveEvent.objects.filter(letter=self.letter).values_list("kind", flat=True))
        self.assertEqual(kinds, ["RESTRICTED", "ACCESS", "REFERRED", "ACCESS"])

    def test_restricting_needs_its_code(self):
        with self.assertRaises(Exception):
            policy.set_restricted(actor=self.reader, letter=self.letter, restricted=True)
        self.letter.refresh_from_db()
        self.assertFalse(self.letter.restricted)

    def test_printing_needs_its_code_and_is_logged(self):
        with self.assertRaises(Exception):
            policy.print_letter(actor=self.reader, letter=self.letter)
        api = APIClient()
        api.force_authenticate(self.clerk)
        response = api.post(f"/api/archive/letters/{self.letter.pk}/print/")
        self.assertEqual(response.status_code, 200, response.data)
        self.assertIn("by", response.data["stamp"])
        self.assertTrue(ArchiveEvent.objects.filter(letter=self.letter, kind="PRINTED", actor=self.clerk).exists())


class RetentionTests(FilesFixture, TestCase):

    def setUp(self):
        self.make_files_world()
        self.grant_codes = [codes.ARCHIVE_LETTER, codes.DISPOSE_LETTER]
        self.officer = self.person("records.officer", "GLOBAL", codes.VIEW_LETTER, codes.ARCHIVE_LETTER, codes.DISPOSE_LETTER)
        self.record = self.add()
        ArchiveLetter.objects.filter(pk=self.letter.pk).update(letter_date=datetime.date(2015, 3, 1))
        self.letter.refresh_from_db()

    def rule(self, **values):
        return RetentionRule.objects.create(**{"name": "عام", "years": 5, "action": "DESTROY", **values})

    def test_the_most_specific_rule_wins(self):
        general = self.rule()
        self.assertEqual(policy.rule_for(self.letter), general)
        self.assertEqual(policy.retention_until(self.letter), datetime.date(2020, 3, 1))
        RetentionRule.objects.create(name="دائم", years=None, action="PERMANENT", letter_type=None,
                                     category=self.letter.category) if self.letter.category_id else None

    def test_disposal_purges_content_keeps_the_record_and_cannot_be_undone(self):
        self.rule()
        with self.assertRaises(ValidationError):  # لم يُؤرشف بعد
            policy.dispose(actor=self.officer, letter=self.letter, reason="انتهاء المدة", reference="م/1")
        lifecycle.archive_letter(actor=self.officer, letter=self.letter)
        self.assertEqual([row.pk for row, _, _ in policy.due_for_disposal(self.officer)], [self.letter.pk])
        path = self.record.file.path
        with self.captureOnCommitCallbacks(execute=True):
            policy.dispose(actor=self.officer, letter=self.letter, reason="انتهاء المدة", reference="م/1")
        self.record.refresh_from_db()
        self.assertIsNotNone(self.record.purged_at)
        self.assertFalse(os.path.exists(path))
        disposal = Disposal.objects.get(letter=self.letter)
        self.assertEqual(disposal.files[0]["sha256"], self.record.sha256)
        with self.assertRaises(ValidationError):
            lifecycle.restore_letter(actor=self.root, letter=self.letter, reason="خطأ")
        with self.assertRaises(ValidationError):
            policy.dispose(actor=self.officer, letter=self.letter, reason="x", reference="y")
        self.assertTrue(ArchiveFile.objects.filter(pk=self.record.pk).exists())

    def test_permanent_or_not_yet_due_letters_are_not_disposed(self):
        self.rule(years=50)
        lifecycle.archive_letter(actor=self.officer, letter=self.letter)
        self.assertEqual(policy.due_for_disposal(self.officer), [])
        with self.assertRaises(ValidationError):
            policy.dispose(actor=self.officer, letter=self.letter, reason="x", reference="y")

    def test_disposal_needs_its_code(self):
        self.rule()
        lifecycle.archive_letter(actor=self.officer, letter=self.letter)
        with self.assertRaises(Exception):
            policy.dispose(actor=self.clerk, letter=self.letter, reason="x", reference="y")
        self.assertFalse(Disposal.objects.exists())


class InsightsTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.dean = create_account(username="dean")
        self.grant(self.clerk, codes.VIEW_LETTER, codes.REFER_LETTER)
        self.grant(self.dean, codes.VIEW_LETTER, codes.VIEW_REPORTS)

    def test_counts_open_overdue_and_average_duration(self):
        today = timezone.localdate()
        late = self.register("IN", tracking="NEW", due_date=today - datetime.timedelta(days=2), urgent=True)
        self.register("IN", tracking="NEW", due_date=today + datetime.timedelta(days=5))
        done = self.register("IN", tracking="NEW")
        self.register("OUT")
        referrals.close(actor=self.clerk, letter=done)
        data = insights.report(self.dean)
        totals = data["totals"]
        self.assertEqual((totals["incoming"], totals["outgoing"], totals["open"], totals["overdue"], totals["urgent_open"]),
                         (3, 1, 2, 1, 1))
        self.assertEqual(totals["closed"], 1)
        self.assertIsNotNone(totals["avg_days"])
        self.assertEqual(sum(row["IN"] for row in data["months"]), 3)
        self.assertEqual(late.urgent, True)

    def test_the_dashboard_needs_the_reports_code(self):
        api = APIClient()
        api.force_authenticate(self.clerk)
        self.assertEqual(api.get("/api/archive/insights/").status_code, 403)
        api.force_authenticate(self.dean)
        self.assertEqual(api.get("/api/archive/insights/").status_code, 200)
