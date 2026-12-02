"""قوالب ورقة الطباعة: الإدارة بصلاحية الإعدادات، والتحقق من القيم، والقالب الافتراضي يصل مع نسخة الطباعة."""

from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

from .. import codes
from ..models import PrintLayout
from .test_policy_insights import RestrictionAndPrintTests

URL = "/api/archive/settings/print-layouts/"


class PrintLayoutTests(RestrictionAndPrintTests):
    test_a_restricted_letter_is_hidden_even_from_viewers_until_listed = None
    test_restricting_needs_its_code = None
    test_printing_needs_its_code_and_is_logged = None

    def setUp(self):
        super().setUp()
        self.admin = create_account(username="layout.admin")
        self.grant(self.admin, codes.MANAGE_SETTINGS)

    def api(self, user):
        client = APIClient()
        client.force_authenticate(user)
        return client

    def test_manage_needs_settings_code(self):
        self.assertEqual(self.api(self.clerk).get(URL).status_code, 403)
        self.assertEqual(self.api(self.clerk).post(URL, {"name": "x", "config": {}}, format="json").status_code, 403)
        listing = self.api(self.admin).get(URL)
        self.assertEqual(listing.status_code, 200)
        self.assertTrue(listing.data["defaults"]["qr"]["show"])

    def test_invalid_values_are_rejected(self):
        bad = [{"logo": {"size": 999}}, {"accent": "red"}, {"fields": ["subject"]}, {"unknown": 1}, {"qr": {"position": "top"}}]
        for config in bad:
            self.assertEqual(self.api(self.admin).post(URL, {"name": "x", "config": config}, format="json").status_code, 400, config)

    def test_first_layout_is_default_and_reaches_print(self):
        made = self.api(self.admin).post(URL, {"name": "رسمي", "config": {"logo": {"position": "right"}, "header": {"right": "وزارة التعليم العالي"}}},
                                         format="json")
        self.assertEqual(made.status_code, 201, made.data)
        self.assertTrue(made.data["is_default"])
        printed = self.api(self.clerk).post(f"/api/archive/letters/{self.letter.pk}/print/")
        self.assertEqual(printed.status_code, 200, printed.data)
        self.assertEqual(printed.data["layout"]["config"]["logo"]["position"], "right")
        second = self.api(self.admin).post(URL, {"name": "داخلي", "config": {}, "is_default": True}, format="json").data
        self.assertEqual(PrintLayout.objects.get(is_default=True).pk, second["id"])
        self.assertEqual(self.api(self.admin).delete(f"{URL}{second['id']}/").status_code, 400)
        self.assertEqual(self.api(self.admin).delete(f"{URL}{made.data['id']}/").status_code, 204)
        self.assertTrue(AuditLog.objects.filter(changes__event="print_layout_saved").exists())

