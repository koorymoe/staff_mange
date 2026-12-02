"""الرقم الداخلي ش/YYYY/NNNN: يُمنح عند الاعتماد فقط، مرة واحدة، بلا تكرار ولا إعادة استخدام."""

import datetime
import threading
from unittest import mock

from django.db import IntegrityError, close_old_connections, transaction
from django.test import TestCase, TransactionTestCase
from django.utils import timezone

from apps.audit.models import AuditLog
from apps.workflow.services.runtime import take_action

from . import serials, services
from .codes import ACKNOWLEDGE, CANCEL, VIEW_REPORTS
from .models import Commendation, CommendationSerialCounter
from .test_insights import Insights
from .tests import API, A, pdf

UTC = datetime.timezone.utc


def this_year():
    return serials.year_of(timezone.now())


class SerialTests(Insights, TestCase):
    def setUp(self):
        self.make_world()

        # كتب الاختبار متشابهة عمداً (العنوان والمستفيد نفساهما)؛ الإقرار بالتشابه يفصل هذا عن موضوع الترقيم.
        self.grant(self.registrar, self.role("acknowledger", [ACKNOWLEDGE]), "GLOBAL")

    def create(self, actor=None, users=None, **extra):
        extra.setdefault("acknowledge", True)
        extra.setdefault("note", "كتاب اختبار مستقل")
        return super().create(actor=actor, users=users, **extra)

    def submitted(self, number):
        item = self.create(users=[self.alice], reference_number=number, upload=pdf(extra=number.encode()))
        services.submit(actor=self.registrar, commendation=item)
        return item

    def approve(self, item):
        take_action(task=self.review_task(item), action=A.APPROVE, actor=self.head)
        item.refresh_from_db()
        return item

    def test_numbers_follow_each_other_within_the_year_and_keep_the_issuer_number(self):
        letters = [self.approved([self.alice], number) for number in ("12/ب", "13", "14")]
        year = this_year()
        self.assertEqual([item.serial_number for item in letters], [f"ش/{year}/000{n}" for n in (1, 2, 3)])
        self.assertEqual([item.reference_number for item in letters], ["12/ب", "13", "14"])
        self.assertEqual([(item.serial_year, item.serial_seq) for item in letters], [(year, 1), (year, 2), (year, 3)])
        self.assertTrue(all(item.serial_at for item in letters))
        self.assertEqual(CommendationSerialCounter.objects.get(year=year).last, 3)

    def test_the_year_is_the_baghdad_year_of_approval_and_each_year_starts_again(self):
        # 21:30 بتوقيت غرينتش ليلة رأس السنة = 00:30 في بغداد من السنة التالية.
        self.assertEqual(serials.year_of(datetime.datetime(2026, 12, 31, 21, 30, tzinfo=UTC)), 2027)
        self.assertEqual(serials.year_of(datetime.datetime(2026, 12, 31, 20, 30, tzinfo=UTC)), 2026)
        old = self.approved([self.alice], "1", days_ago=400)
        item = self.submitted("2")
        with mock.patch.object(serials.timezone, "now", return_value=datetime.datetime(2099, 1, 1, 9, tzinfo=UTC)):
            self.approve(item)
        self.assertEqual(item.serial_number, "ش/2099/0001")
        self.assertEqual(old.serial_year, this_year())  # سنة الاعتماد، لا سنة تاريخ الكتاب
        self.assertNotEqual(old.letter_date.year, old.serial_year)

    def test_drafts_letters_in_review_returned_and_rejected_get_no_number(self):
        draft = self.create(users=[self.alice], reference_number="1", upload=pdf(extra=b"1"))
        returned = self.submitted("2")
        take_action(task=self.review_task(returned), action=A.RETURN, actor=self.head, comment="صحّح")
        services.submit(actor=self.registrar, commendation=returned)
        rejected = self.submitted("3")
        take_action(task=self.review_task(rejected), action=A.REJECT, actor=self.head, comment="لا")
        for item in (draft, returned, rejected):
            item.refresh_from_db()
            self.assertEqual((item.serial_number, item.serial_seq, item.serial_year, item.serial_at), ("", None, None, None))
        self.assertEqual((returned.state, rejected.state), ("IN_REVIEW", "REJECTED"))
        self.assertFalse(CommendationSerialCounter.objects.exists())
        self.assertEqual(self.approve(returned).serial_number, f"ش/{this_year()}/0001")

    def test_the_number_is_given_once_and_the_grant_is_audited(self):
        item = self.approved([self.alice], "1")
        with transaction.atomic():
            self.assertEqual(serials.assign(item), {})
        self.assertEqual(CommendationSerialCounter.objects.get(year=this_year()).last, 1)
        log = AuditLog.objects.filter(target_object_id=item.pk, changes__state__new="APPROVED").get()
        self.assertEqual(log.changes["serial_number"], {"old": "", "new": item.serial_number})

    def test_a_cancelled_letter_keeps_its_number_and_it_is_never_reused(self):
        first = self.approved([self.alice], "1")
        self.grant(self.registrar, self.role("canceller", [CANCEL]), "UNIT", organisation_unit=self.finance)
        services.cancel(actor=self.registrar, commendation=first, reason="خطأ")
        first.refresh_from_db()
        self.assertEqual((first.state, first.serial_number), ("CANCELLED", f"ش/{this_year()}/0001"))
        self.assertEqual(self.approved([self.alice], "2").serial_number, f"ش/{this_year()}/0002")

    def test_a_replacement_gets_a_new_number_and_the_original_keeps_its_own(self):
        original = self.approved([self.alice], "1")
        fix = services.correct(actor=self.registrar, commendation=original)
        self.assertEqual(fix.serial_number, "")
        services.submit(actor=self.registrar, commendation=fix)
        self.approve(fix)
        original.refresh_from_db()
        self.assertEqual((original.state, original.serial_number), ("CANCELLED", f"ش/{this_year()}/0001"))
        self.assertEqual((fix.supersedes_id, fix.serial_number), (original.pk, f"ش/{this_year()}/0002"))
        self.assertEqual(fix.reference_number, original.reference_number)

    def test_the_database_refuses_repeated_partial_or_misplaced_numbers(self):
        item = self.approved([self.alice], "1")
        other = self.approved([self.alice], "2")
        cases = [
            dict(serial_seq=item.serial_seq, serial_number="ش/x/1"),           # الزوج نفسه
            dict(serial_seq=99, serial_number=item.serial_number),             # النص نفسه
            dict(serial_seq=None, serial_year=None, serial_at=None, serial_number=""),  # معتمد بلا رقم
            dict(serial_number=""),                                            # رقم ناقص
        ]
        for values in cases:
            with self.subTest(values=values), self.assertRaises(IntegrityError), transaction.atomic():
                Commendation.objects.filter(pk=other.pk).update(**values)
        draft = self.create(users=[self.alice], reference_number="3", upload=pdf(extra=b"3"))
        with self.assertRaises(IntegrityError), transaction.atomic():
            Commendation.objects.filter(pk=draft.pk).update(serial_year=2026, serial_seq=50, serial_number="ش/2026/0050",
                                                            serial_at=timezone.now())

    def test_the_number_cannot_be_set_through_the_api(self):
        item = self.create(users=[self.alice], reference_number="1", upload=pdf(extra=b"1"))
        response = self.client_for(self.registrar).patch(f"{API}{item.pk}/", {"serial_number": "ش/2026/9999", "serial_seq": 9999},
                                                         format="multipart")
        self.assertIn(response.status_code, (200, 400))
        item.refresh_from_db()
        self.assertEqual((item.serial_number, item.serial_seq), ("", None))

    def test_the_number_shows_in_the_list_detail_search_and_export(self):
        item = self.approved([self.alice], "77")
        self.approved([self.bob], "78")
        client = self.client_for(self.registrar)
        self.assertEqual(client.get(f"{API}{item.pk}/").json()["serial_number"], item.serial_number)
        listed = {row["id"]: row["serial_number"] for row in client.get(API).json()["results"]}
        self.assertEqual(listed[item.pk], item.serial_number)
        for params in ({"number": item.serial_number}, {"q": item.serial_number}):
            self.assertEqual([row["id"] for row in client.get(API, params).json()["results"]], [item.pk])
        self.grant(self.registrar, self.role("reports", [VIEW_REPORTS]), "UNIT", organisation_unit=self.finance)
        response = client.get(f"{API}reports/export/")
        body = b"".join(response.streaming_content) if response.streaming else response.content
        text = body.decode("utf-8-sig")
        self.assertIn("الرقم الداخلي", text.splitlines()[0])
        self.assertIn(item.serial_number, text)


class ConcurrentSerialTests(TransactionTestCase):
    """معاملات حقيقية متزامنة على PostgreSQL: كل خيط باتصاله ومعاملته."""

    # كبقية اختبارات التزامن في المشروع: تُستعاد بيانات القاعدة الأولية بعد كل اختبار.
    serialized_rollback = True

    def run_threads(self, count, year=2030):
        barrier, results, errors = threading.Barrier(count), [], []

        def work():
            try:
                barrier.wait(timeout=10)
                with transaction.atomic():
                    results.append(serials.take(year))
            except Exception as error:  # noqa: BLE001 — يُفحص في الاختبار
                errors.append(error)
            finally:
                close_old_connections()

        threads = [threading.Thread(target=work) for _ in range(count)]
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join(timeout=30)
        return results, errors

    def test_simultaneous_approvals_get_distinct_consecutive_numbers(self):
        results, errors = self.run_threads(8)
        self.assertEqual(errors, [])
        self.assertEqual(sorted(results), list(range(1, 9)))
        self.assertEqual(CommendationSerialCounter.objects.get(year=2030).last, 8)

    def test_a_second_approval_waits_for_the_first_to_finish(self):
        holding, release, order = threading.Event(), threading.Event(), []

        def first():
            try:
                with transaction.atomic():
                    order.append(("first", serials.take(2031)))
                    holding.set()
                    release.wait(timeout=10)
            finally:
                close_old_connections()

        def second():
            try:
                holding.wait(timeout=10)
                with transaction.atomic():
                    order.append(("second", serials.take(2031)))
            finally:
                close_old_connections()

        a, b = threading.Thread(target=first), threading.Thread(target=second)
        a.start()
        b.start()
        holding.wait(timeout=10)
        b.join(timeout=1)
        self.assertTrue(b.is_alive())  # ينتظر قفل سطر السنة
        release.set()
        a.join(timeout=10)
        b.join(timeout=10)
        self.assertEqual(order, [("first", 1), ("second", 2)])

    def test_taking_a_number_outside_a_transaction_is_refused(self):
        with self.assertRaises(RuntimeError):
            serials.take(2026)

    def test_a_rolled_back_approval_releases_its_number(self):
        with self.assertRaises(ZeroDivisionError), transaction.atomic():
            serials.take(2032)
            raise ZeroDivisionError
        with transaction.atomic():
            self.assertEqual(serials.take(2032), 1)
