import datetime
import uuid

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
from ..models import ArchiveEvent, ArchiveLetter, ArchiveReferral
from ..services import letters, referrals
from .base import SETUP, ArchiveFixture


class ReferralTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        version = make_structure_version(self.organisation)
        kind = make_unit_type()
        self.college = unit(version, kind, "college", "College", "العمادة")
        self.finance = unit(version, kind, "finance", "Finance", "الشعبة المالية", self.college)
        self.dean, self.head, self.worker, self.outsider = (
            create_account(username=name) for name in ("dean", "fin.head", "worker", "outsider"))
        position = organisation_services.create_position(code="finance-head", name_en="Head", unit=self.finance,
                                                         is_leadership=True)
        seated(actor=SETUP, profile=self.head.profile, position=position,
                                              start_date=datetime.date(2020, 1, 1))
        self.grant(self.clerk, codes.VIEW_LETTER, codes.REFER_LETTER, codes.DOWNLOAD_FILE, codes.REGISTER_OUTGOING)
        self.letter = self.register("IN", tracking="NEW", subject="طلب بيانات الملاك", owning_unit=self.finance)

    def refer(self, actor=None, **values):
        values.setdefault("instruction", "للاطلاع واتخاذ اللازم")
        return referrals.refer(actor=actor or self.clerk, letter=self.letter, **values)

    def kinds(self):
        return list(ArchiveEvent.objects.filter(letter=self.letter).values_list("kind", flat=True))

    def reload(self):
        self.letter.refresh_from_db()
        return self.letter.tracking

    def inbox(self, user):
        return list(NotificationDelivery.objects.filter(recipient=user).values_list("notification__title", flat=True))

    # --- المسار الكامل ---
    def test_full_path_from_receipt_to_closure(self):
        with self.captureOnCommitCallbacks(execute=True):
            first = self.refer(to_user=self.dean, due_date=timezone.localdate() + datetime.timedelta(days=3))
        self.assertEqual(self.reload(), "REFERRED")
        self.assertTrue(any("كتاب محال إليك" in title for title in self.inbox(self.dean)))
        # العميد لا يملك رمز العرض، لكنه طرف في الإحالة فيرى الكتاب.
        self.assertTrue(letters.visible_letters(self.dean).filter(pk=self.letter.pk).exists())
        self.assertFalse(letters.visible_letters(self.outsider).filter(pk=self.letter.pk).exists())
        letters.require_view(self.dean, self.letter)
        referrals.acknowledge(actor=self.dean, referral=first)
        self.assertEqual(self.reload(), "IN_PROGRESS")
        with self.captureOnCommitCallbacks(execute=True):
            second = referrals.refer(actor=self.dean, letter=self.letter, parent=first, to_unit=self.finance,
                                     instruction="تهيئة الجواب")
        first.refresh_from_db()
        self.assertEqual(first.status, ArchiveReferral.Status.FORWARDED)
        self.assertEqual(self.reload(), "REFERRED")
        # الإحالة إلى الوحدة يستلمها رئيسها الحالي.
        self.assertTrue(any("كتاب محال إليك" in title for title in self.inbox(self.head)))
        self.assertEqual([row.pk for row in referrals.inbox(self.head)], [second.pk])
        with self.captureOnCommitCallbacks(execute=True):
            referrals.answer(actor=self.head, referral=second, text="أُعدّ الجدول المطلوب")
        self.assertEqual(self.reload(), "ANSWERED")
        # الإجابة تصل إلى كل من أحال في السلسلة.
        self.assertTrue(any("أُجيبت الإحالة" in title for title in self.inbox(self.dean)))
        self.assertTrue(any("أُجيبت الإحالة" in title for title in self.inbox(self.clerk)))
        reply = self.register("OUT", subject="جواب: بيانات الملاك")
        referrals.link_reply(actor=self.clerk, letter=self.letter, reply=reply)
        referrals.close(actor=self.clerk, letter=self.letter, note="أُنجز")
        self.assertEqual(self.reload(), "CLOSED")
        self.assertEqual(self.letter.reply_letter_id, reply.pk)
        self.assertEqual(self.kinds(), ["REFERRED", "VIEWED", "ACKNOWLEDGED", "REFERRED", "ANSWERED", "REPLIED", "CLOSED"])
        with self.assertRaises(ValidationError):
            self.refer(to_user=self.dean)
        referrals.reopen(actor=self.clerk, letter=self.letter, reason="ملاحظة من الجهة")
        self.assertEqual(self.reload(), "ANSWERED")

    # --- القواعد ---
    def test_first_referral_needs_the_refer_code(self):
        self.grant(self.worker, codes.VIEW_LETTER)
        with self.assertRaises(Exception):
            self.refer(actor=self.worker, to_user=self.dean)
        self.assertFalse(ArchiveReferral.objects.exists())

    def test_only_the_recipient_acts_and_only_while_open(self):
        row = self.refer(to_user=self.dean)
        with self.assertRaises(ValidationError):
            referrals.acknowledge(actor=self.clerk, referral=row)
        with self.assertRaises(ValidationError):
            referrals.refer(actor=self.clerk, letter=self.letter, parent=row, to_user=self.worker, instruction="x")
        referrals.withdraw(actor=self.clerk, referral=row, reason="خطأ في الجهة")
        with self.assertRaises(ValidationError):
            referrals.answer(actor=self.dean, referral=row, text="تم")
        self.assertEqual(self.reload(), "NEW")

    def test_unit_without_a_head_and_bad_input_are_refused(self):
        empty = unit(self.finance.structure_version, self.finance.unit_type, "hr", "HR", "الموارد", self.college)
        for values in ({"to_unit": empty}, {"to_user": self.clerk}, {"to_user": self.dean, "instruction": " "},
                       {"to_user": self.dean, "to_unit": self.finance},
                       {"to_user": self.dean, "due_date": timezone.localdate() - datetime.timedelta(days=1)}):
            with self.subTest(values=values), self.assertRaises(ValidationError):
                self.refer(**values)

    def test_closing_waits_for_open_referrals_and_outgoing_cannot_be_tracked(self):
        self.refer(to_user=self.dean)
        with self.assertRaises(ValidationError):
            referrals.close(actor=self.clerk, letter=self.letter)
        outgoing = self.register("OUT")
        with self.assertRaises(ValidationError):
            referrals.refer(actor=self.clerk, letter=outgoing, to_user=self.dean, instruction="x")

    def test_the_head_seat_follows_the_current_holder(self):
        row = self.refer(to_unit=self.finance)
        self.assertTrue(referrals.is_recipient(self.head, row))
        self.assertFalse(referrals.is_recipient(self.worker, row))

    def test_overdue_referrals_are_flagged(self):
        row = self.refer(to_user=self.dean, due_date=timezone.localdate())
        self.assertFalse(referrals.overdue(row))
        self.assertTrue(referrals.overdue(row, today=timezone.localdate() + datetime.timedelta(days=1)))

    # --- سجل الحركة ---
    def test_viewing_is_logged_once_a_day_and_edits_keep_old_values(self):
        self.grant(self.clerk, codes.CHANGE_LETTER)
        letters.require_view(self.clerk, self.letter)
        letters.require_view(self.clerk, self.letter)
        letters.update_letter(actor=self.clerk, letter=self.letter, letter_date=datetime.date(2026, 3, 1),
                              subject="موضوع جديد")
        self.assertEqual(self.kinds(), ["VIEWED", "CHANGED"])
        change = ArchiveEvent.objects.get(letter=self.letter, kind="CHANGED").details
        self.assertEqual(change["fields"], ["letter_date", "subject"])
        self.assertEqual(change["values"], {"letter_date": {"old": None, "new": "2026-03-01"}})


class ReferralApiTests(ArchiveFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.dean = create_account(username="dean")
        self.grant(self.clerk, codes.VIEW_LETTER, codes.REFER_LETTER)
        self.letter = self.register("IN", tracking="NEW")
        self.api = APIClient()

    def test_refer_inbox_answer_and_close_over_http(self):
        self.api.force_authenticate(self.clerk)
        response = self.api.post(f"/api/archive/letters/{self.letter.pk}/referrals/",
                                 {"to_user": self.dean.pk, "instruction": "للإجابة"}, format="json")
        self.assertEqual(response.status_code, 201, response.data)
        referral = response.data["id"]
        self.assertTrue(self.api.get(f"/api/archive/letters/{self.letter.pk}/referrals/").data["can_refer"])
        self.api.force_authenticate(self.dean)
        self.assertEqual(self.api.get("/api/archive/referrals/count/").data, {"waiting": 1, "overdue": 0})
        rows = self.api.get("/api/archive/referrals/").data
        self.assertEqual([row["id"] for row in rows], [referral])
        self.assertTrue(rows[0]["mine"])
        self.assertEqual(self.api.get(f"/api/archive/letters/{self.letter.pk}/").status_code, 200)
        answered = self.api.post(f"/api/archive/referrals/{referral}/answer/", {"answer": "تم"}, format="json")
        self.assertEqual(answered.status_code, 200, answered.data)
        self.assertEqual(answered.data["status"], "ANSWERED")
        self.api.force_authenticate(self.clerk)
        closed = self.api.post(f"/api/archive/letters/{self.letter.pk}/close/", {"note": ""}, format="json")
        self.assertEqual(closed.data["tracking"], "CLOSED")
        listed = self.api.get("/api/archive/letters/", {"tracking": "CLOSED"}).data
        self.assertEqual([row["id"] for row in listed["results"]], [self.letter.pk])

    def test_an_outsider_cannot_see_or_act(self):
        row = referrals.refer(actor=self.clerk, letter=self.letter, to_user=self.dean, instruction="x")
        stranger = create_account(username="stranger")
        self.api.force_authenticate(stranger)
        self.assertEqual(self.api.post(f"/api/archive/referrals/{row.pk}/answer/", {"answer": "x"}, format="json").status_code, 404)
        self.assertEqual(self.api.get(f"/api/archive/letters/{self.letter.pk}/").status_code, 404)
        self.assertEqual(self.api.get("/api/archive/referrals/").data, [])


__all__ = ["ArchiveLetter", "uuid"]
