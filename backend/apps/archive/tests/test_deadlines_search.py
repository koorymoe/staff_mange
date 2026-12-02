import datetime
import uuid
from unittest import mock

from django.core.exceptions import ValidationError
from django.test import TestCase
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.notifications.models import NotificationDelivery
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.tests import make_structure_version, make_unit_type, unit

from .. import codes
from ..models import ArchiveEvent, ArchiveLetter, ExternalParty, TrackingSettings
from ..services import deadlines, files, letters, referrals, search
from .base import SETUP, ArchiveFixture
from .test_files import FilesFixture, upload

TODAY = timezone.localdate


def days(n):
    return TODAY() + datetime.timedelta(days=n)


class DeadlineTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        version = make_structure_version(self.organisation)
        kind = make_unit_type()
        self.college = unit(version, kind, "college", "College", "العمادة")
        self.finance = unit(version, kind, "finance", "Finance", "المالية", self.college)
        self.dean, self.head, self.worker = (create_account(username=name) for name in ("dean", "fin.head", "worker"))
        for person, place, code in ((self.dean, self.college, "dean"), (self.head, self.finance, "fin-head")):
            position = organisation_services.create_position(code=code, name_en=code, unit=place, is_leadership=True)
            seated(actor=SETUP, profile=person.profile, position=position,
                                                  start_date=datetime.date(2020, 1, 1))
        self.grant(self.clerk, codes.VIEW_LETTER, codes.REFER_LETTER, codes.ESCALATE_REFERRAL, codes.MANAGE_SETTINGS)
        self.letter = self.register("IN", tracking="NEW", owning_unit=self.finance)

    def titles(self, user):
        return list(NotificationDelivery.objects.filter(recipient=user).values_list("notification__title", flat=True))

    def test_default_due_follows_urgent_then_ministry_then_default(self):
        deadlines.save_settings(actor=self.clerk, values={"default_days": 10, "ministry_days": 5, "urgent_days": 2})
        ministry = ExternalParty.objects.create(name_ar="وزارة التعليم", name_en="MoHE", kind="MINISTRY")
        settings = TrackingSettings.current()
        self.assertEqual(deadlines.default_due(ArchiveLetter(), settings), days(10))
        self.assertEqual(deadlines.default_due(ArchiveLetter(party=ministry), settings), days(5))
        self.assertEqual(deadlines.default_due(ArchiveLetter(party=ministry, urgent=True), settings), days(2))

    def test_setting_the_deadline_is_logged_and_referrals_inherit_it(self):
        deadlines.set_deadline(actor=self.clerk, letter=self.letter, due_date=days(4), urgent=True)
        self.letter.refresh_from_db()
        self.assertTrue(self.letter.urgent)
        event = ArchiveEvent.objects.get(letter=self.letter, kind="DEADLINE")
        self.assertEqual(event.details["new"], days(4).isoformat())
        row = referrals.refer(actor=self.clerk, letter=self.letter, to_user=self.worker, instruction="x")
        self.assertEqual(row.due_date, days(4))
        with self.assertRaises(ValidationError):
            deadlines.set_deadline(actor=self.clerk, letter=self.letter, due_date=days(-1), urgent=False)

    def test_reminders_before_on_and_after_the_due_date_are_sent_once(self):
        row = referrals.refer(actor=self.clerk, letter=self.letter, to_user=self.worker, instruction="x", due_date=days(2))
        with self.captureOnCommitCallbacks(execute=True):
            self.assertEqual(deadlines.remind(TODAY()), 1)
        with self.captureOnCommitCallbacks(execute=True):
            deadlines.remind(TODAY())
        with self.captureOnCommitCallbacks(execute=True):
            deadlines.remind(days(2))
        with self.captureOnCommitCallbacks(execute=True):
            deadlines.remind(days(3))
        titles = self.titles(self.worker)
        self.assertEqual(len(titles), 3, titles)
        self.assertTrue(any("متأخرة" in title for title in self.titles(self.clerk)))
        row.refresh_from_db()
        self.assertIsNone(row.escalated_at)  # التصعيد التلقائي معطّل افتراضياً

    def test_automatic_escalation_goes_to_the_head_above_once_enabled(self):
        deadlines.save_settings(actor=self.clerk, values={"escalation_enabled": True, "escalate_after_days": 1})
        row = referrals.refer(actor=self.clerk, letter=self.letter, to_unit=self.finance, instruction="x", due_date=days(1))
        with self.captureOnCommitCallbacks(execute=True):
            deadlines.remind(days(3))
        row.refresh_from_db()
        self.assertEqual(row.escalated_to, self.dean)
        self.assertTrue(any("تصعيد" in title for title in self.titles(self.dean)))
        self.assertTrue(ArchiveEvent.objects.filter(letter=self.letter, kind="ESCALATED").exists())

    def test_manual_escalation_needs_its_code_and_happens_once(self):
        row = referrals.refer(actor=self.clerk, letter=self.letter, to_unit=self.finance, instruction="x")
        self.grant(self.worker, codes.VIEW_LETTER)
        with self.assertRaises(Exception):
            deadlines.escalate(actor=self.worker, referral=row)
        deadlines.escalate(actor=self.clerk, referral=row)
        with self.assertRaises(ValidationError):
            deadlines.escalate(actor=self.clerk, referral=row)

    def test_settings_need_the_manage_code(self):
        with self.assertRaises(Exception):
            deadlines.save_settings(actor=self.worker, values={"escalation_enabled": True})
        self.assertFalse(TrackingSettings.current().escalation_enabled)


class SearchTests(FilesFixture, TestCase):

    def setUp(self):
        self.make_files_world()

    def test_arabic_letters_are_normalised(self):
        self.assertEqual(search.normalise("الإدارة  العامّة"), "الاداره العامه")

    def test_search_finds_words_inside_attachments_and_shows_a_snippet(self):
        with mock.patch.object(search, "extract", return_value=("نرجو تزويدنا بجدول الملاك الوظيفي للعام الدراسي", "PDF")):
            self.add()
        self.letter.refresh_from_db()
        visible = letters.visible_letters(self.clerk)
        self.assertTrue(visible.filter(search.matches_q("الملاك الوظيفى")).filter(pk=self.letter.pk).exists())
        self.assertFalse(visible.filter(search.matches_q("ميزانية")).exists())
        self.assertIn("الملاك", search.snippet(self.letter, "الملاك"))
        api = APIClient()
        api.force_authenticate(self.clerk)
        rows = api.get("/api/archive/letters/", {"search": "جدول الملاك"}).data["results"]
        self.assertEqual([row["id"] for row in rows], [self.letter.pk])
        self.assertIn("جدول", rows[0]["match"])

    def test_a_pdf_without_text_waits_for_ocr(self):
        record = self.add()
        self.assertEqual(record.text_source, "")
        from django.core.management import call_command

        from ..services import ocr

        with mock.patch.object(ocr, "available", return_value=False):
            call_command("archive_index_text", stdout=open("/dev/null", "w"))
        record.refresh_from_db()
        self.assertEqual(record.text_source, "WAIT")
        # بعد تثبيت OCR يُعاد الملف نفسه، فإن لم يُعثر على نص يُوسم «لا نص».
        with mock.patch.object(ocr, "available", return_value=True), mock.patch.object(ocr, "read", return_value=""):
            call_command("archive_index_text", stdout=open("/dev/null", "w"))
        record.refresh_from_db()
        self.assertEqual(record.text_source, "NONE")

    def test_similar_letters_rank_the_same_reference_first(self):
        def letter(subject, **fields):
            draft = self.draft(self.clerk, **fields)
            ArchiveLetter.objects.filter(pk=draft.pk).update(subject=subject)
            return letters.register_letter(actor=self.clerk, letter=draft)

        same = letter("طلب جدول الملاك الوظيفي", external_reference="1234")
        other = letter("جدول الملاك للأقسام")
        found = search.similar(letters.visible_letters(self.clerk), subject="جدول الملاك الوظيفي", external_reference="1234")
        self.assertEqual([row.pk for row, _ in found][:2], [same.pk, other.pk])
        self.assertIn("reference", found[0][1])
        api = APIClient()
        api.force_authenticate(self.clerk)
        response = api.get("/api/archive/letters/similar/", {"subject": "جدول الملاك الوظيفي"})
        self.assertEqual(response.status_code, 200)
        self.assertTrue({same.pk, other.pk} <= {row["id"] for row in response.data})


__all__ = ["files", "upload", "uuid"]
