"""لوحة الإجازات (قاعدة اختبار معزولة)."""

import datetime
from decimal import Decimal

from django.test import TestCase
from rest_framework.test import APIClient

from apps.workflow.services.runtime import take_action

from .. import balance, codes, privacy
from .test_leaves import A, T, World


class DashboardTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()
        self.today = datetime.date.today()
        self.annual.allows_past = True
        self.annual.save()
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.annual, year=self.today.year,
                            amount=Decimal(20), reference="O")
        # alice في إجازة اليوم ولثلاثة أيام، وbob في إجازة حساسة اليوم.
        self.now_row, _ = self.submit(start=self.today, end=self.today + T(days=2))
        take_action(task=self.task(self.now_row), action=A.APPROVE, actor=self.head)
        self.secret, _ = self.submit(who=self.bob, kind=self.sick, start=self.today)
        take_action(task=self.task(self.secret), action=A.APPROVE, actor=self.head)

    def get(self, user, query=""):
        self.client.force_authenticate(user)
        response = self.client.get(f"/api/leaves/dashboard/{query}")
        self.assertEqual(response.status_code, 200, response.content)
        return response.json()

    def test_hr_sees_who_is_on_leave_today_with_totals_since_appointment(self):
        data = self.get(self.hr, "?period=today")
        self.assertEqual(data["mode"], "team")
        names = {row["person"]["name"]: row for row in data["on_leave"]}
        self.assertEqual(set(names), {"alice", "bob"})
        self.assertEqual(names["alice"]["days_left"], 3)
        self.assertEqual(names["alice"]["since_appointment"]["requests"], 1)
        self.assertEqual(names["alice"]["since_appointment"]["days"], "3")
        self.assertEqual(data["stats"]["on_leave_today"], 2)

    def test_employee_without_the_code_gets_a_personal_dashboard_only(self):
        data = self.get(self.alice)
        self.assertEqual(data["mode"], "personal")
        self.assertEqual({row["person"]["name"] for row in data["on_leave"]}, {"alice"})
        self.assertEqual(data["me"]["approved_since"], 1)
        self.assertEqual(data["units"], [])

    def test_period_window(self):
        later = self.today + T(days=20)
        row, _ = self.submit(start=later, end=later)
        take_action(task=self.task(row), action=A.APPROVE, actor=self.head)
        self.assertNotIn(row.pk, [item["id"] for item in self.get(self.hr, "?period=today")["on_leave"]])
        self.assertIn(row.pk, [item["id"] for item in self.get(self.hr, "?period=today")["upcoming"]])


class DashboardExportTests(DashboardTests):
    def xlsx_text(self, user, query="?period=today"):
        import io
        import zipfile
        from xml.etree import ElementTree

        self.client.force_authenticate(user)
        response = self.client.get(f"/api/leaves/dashboard/export/{query}")
        self.assertEqual(response.status_code, 200, response.content[:200])
        self.assertIn("spreadsheetml", response["Content-Type"])
        book = zipfile.ZipFile(io.BytesIO(response.content))
        self.assertIsNone(book.testzip())
        parts = [name for name in book.namelist() if name.startswith("xl/worksheets/")]
        for name in parts + ["xl/workbook.xml", "xl/styles.xml", "[Content_Types].xml"]:
            ElementTree.fromstring(book.read(name))  # XML سليم
        return "".join(book.read(name).decode() for name in parts)

    def test_export_is_a_valid_rtl_workbook_with_the_same_rows(self):
        text = self.xlsx_text(self.hr)
        self.assertIn("alice", text)
        self.assertIn('rightToLeft="1"', text)
        self.assertIn("sick", text)  # لا أنواع محجوبة: الاسم يظهر كما هو
        self.assertNotIn(privacy.GENERIC_AR, text)  # لا اسم محجوب بعد إلغاء الأنواع الحساسة

    def test_export_respects_search_and_scope(self):
        self.assertNotIn("alice", self.xlsx_text(self.hr, "?period=today&q=bob"))
        own = self.xlsx_text(self.alice)
        self.assertIn("alice", own)
        self.assertNotIn("bob", own)

    def test_export_is_audited(self):
        from apps.audit.models import AuditLog

        self.xlsx_text(self.hr)
        self.assertTrue(AuditLog.objects.filter(actor=self.hr, changes__event="leave_dashboard_exported").exists())

    def test_month_calendar_counts_people_per_day(self):
        data = self.get(self.hr, "?period=month")
        today = next(day for day in data["calendar"] if day["date"] == str(self.today))
        self.assertEqual(today["count"], 2)
        self.assertNotIn("sick", str(data["calendar"]))
