"""مصفوفة الخصوصية: لا يظهر النوع الحساس (اسمه، رمزه، رقمه، علامته، رصيده، سببه، مرفقه، تعليق الموافق عليه) في أي
استجابة API لغير المخوّل. الاستثناء الوحيد: فهرس الأنواع والقواعد لأصحاب صلاحيات القواعد."""

import json
from decimal import Decimal
from io import StringIO
from unittest import mock

from django.core.management import call_command
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization.models import Permission, RoleAssignment
from apps.workflow.services.runtime import take_action
from apps.workflow.models import WorkflowEvent

from .. import balance, codes, privacy
from ..models import LeaveProfile
from .test_leaves import SETUP, A, World, pdf

SECRET_NAME = "sick"          # رمز النوع واسمه معاً في عالم الاختبار
REASON = "تشخيص سري للاختبار"
COMMENT = "ملاحظة طبية من الموافق"
FILE_NAME = "note.pdf"


class PrivacyMatrixTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()
        # alice وحدها مؤهلة للنوع الحساس (فئة مختلفة)، وله رصيد خاص.
        self.sick.user_types.set([self.other_type])
        self.sick.has_balance = True
        self.sick.save()
        LeaveProfile.objects.filter(user=self.alice).update(user_type=self.other_type)
        balance.set_opening(actor=self.root_user, user=self.alice, balance_type=self.sick, year=self.workday().year,
                            amount=Decimal(5), reference="O")
        self.row, instance = self.submit(kind=self.sick, reason=REASON, files=[pdf()])
        take_action(task=self.task(self.row), action=A.RETURN, actor=self.head, comment=COMMENT)
        self.types_only = create_account(username="typesonly", actor=SETUP)
        self.rules_only = create_account(username="rulesonly", actor=SETUP)
        self.grant(self.types_only, self.role("t-only", [codes.MANAGE_TYPES]), "GLOBAL")
        self.grant(self.rules_only, self.role("r-only", [codes.MANAGE_RULES, codes.APPROVE_RULES]), "GLOBAL")
        self.missing = 987654

    def paths(self, user):
        year = self.workday().year
        return [
            "options/", "dashboard/?period=month", "dashboard/?period=today", "balance/", f"preview/?leave_type={self.sick.pk}&start_date={self.workday()}",
            "requests/?box=mine", "requests/?box=team", f"requests/?box=team&leave_type={self.sick.pk}",
            f"requests/{self.row.pk}/", f"attachments/{self.row.attachments.first().pk}/",
            f"ledger/?user={self.alice.pk}&leave_type={self.sick.pk}&year={year}", f"employees/?year={year}",
            f"reports/?year={year}", "types/", "rules/", "calendar/", "settings/",
        ]

    def body(self, user, path):
        self.client.force_authenticate(user)
        response = self.client.get(f"/api/leaves/{path}")
        content = b"".join(response.streaming_content) if getattr(response, "streaming", False) else response.content
        return response.status_code, content.decode("utf-8", "replace")

    def assert_clean(self, user, *, catalog=False):
        for path in self.paths(user):
            code, text = self.body(user, path)
            if catalog and path == "types/":
                continue
            for secret in (SECRET_NAME, REASON, COMMENT, FILE_NAME, '"sensitive": true', '"sensitive":true'):
                self.assertNotIn(secret, text, f"{user.username} {path} [{code}] كشف {secret!r}")
            if path.startswith(("ledger", "employees")) and code == 200:
                self.assertNotIn(f'"leave_type": {self.sick.pk}', text.replace('"leave_type":', '"leave_type": '), path)

    def test_owner_and_sensitive_holder_see_details(self):
        detail = json.loads(self.body(self.alice, f"requests/{self.row.pk}/")[1])
        self.assertEqual((detail["leave_type"]["name_ar"], detail["reason"]), (SECRET_NAME, REASON))
        self.assertIn(COMMENT, json.dumps(detail["history"], ensure_ascii=False))
        self.grant(self.hr, self.role("medical", [codes.VIEW_SENSITIVE]), "UNIT", organisation_unit=self.finance)
        detail = json.loads(self.body(self.hr, f"requests/{self.row.pk}/")[1])
        self.assertEqual(detail["reason"], REASON)
        employees = json.loads(self.body(self.hr, f"employees/?year={self.workday().year}")[1])["employees"]
        alice = next(row for row in employees if row["id"] == self.alice.pk)
        self.assertIn(self.sick.pk, [row["leave_type"] for row in alice["balances"]])

    def test_audit_keeps_the_original_details(self):
        submitted = AuditLog.objects.get(target_object_id=self.row.pk, changes__event="leave_submitted")
        self.assertEqual(submitted.changes["leave_type"], SECRET_NAME)
        self.assertTrue(WorkflowEvent.objects.filter(comment=COMMENT).exists())

    def test_control_the_sweep_fails_when_the_mask_is_disabled(self):
        with mock.patch.object(privacy, "type_label", lambda kind, visible=False: kind.name_ar):
            with self.assertRaises(AssertionError):
                self.assert_clean(self.hr)


class ReadinessCommandTests(World, TestCase):
    def setUp(self):
        self.make_world()

    def counts(self):
        return (Permission.objects.count(), RoleAssignment.objects.count(), AuditLog.objects.count(), LeaveProfile.objects.count())

    def test_report_writes_nothing_and_flags_blockers(self):
        before = self.counts()
        out = StringIO()
        Permission.objects.filter(code="workflow.reassign_task").delete()
        before = self.counts()
        with self.assertRaises(SystemExit):
            call_command("leave_readiness", stdout=out)
        self.assertEqual(self.counts(), before)
        text = out.getvalue()
        self.assertIn("workflow.reassign_task: غير موجود في الفهرس", text)
        self.assertIn("موانع التشغيل", text)
