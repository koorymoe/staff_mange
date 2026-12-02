from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .test_management_api import ManagementTestCase
from .test_tables_api import client_for


class ActivityTests(ManagementTestCase):
    def setUp(self):
        super().setUp()
        record_event(AuditLog.Action.LOGIN, actor=self.clerk, target=self.clerk)
        record_event(AuditLog.Action.UPDATE, actor=self.root, target=self.clerk, changes={"event": "x"})

    def test_superuser_only(self):
        self.assertEqual(client_for(self.clerk).get("/api/accounts/activity/").status_code, 403)
        self.assertEqual(client_for(self.clerk).get("/api/accounts/activity/export/").status_code, 403)

    def test_list_filters_and_summary(self):
        data = client_for(self.root).get("/api/accounts/activity/", {"action": "LOGIN"}).data
        self.assertTrue(all(row["action"] == "LOGIN" for row in data["results"]))
        self.assertIn("by_action", data["summary"])
        mine = client_for(self.root).get("/api/accounts/activity/", {"user": self.clerk.pk}).data
        self.assertGreaterEqual(mine["count"], 2)
        self.assertEqual(client_for(self.root).get("/api/accounts/activity/", {"date_from": "bad"}).status_code, 400)

    def test_csv_export_all_and_selected(self):
        response = client_for(self.root).get("/api/accounts/activity/export/", {"user": self.clerk.pk})
        self.assertEqual(response.status_code, 200)
        text = response.content.decode("utf-8-sig")
        self.assertIn("الإجراء", text.splitlines()[0])
        first = AuditLog.objects.filter(action="LOGIN").first()
        picked = client_for(self.root).get("/api/accounts/activity/export/", {"ids": str(first.pk)}).content.decode("utf-8-sig")
        self.assertEqual(len(picked.strip().splitlines()), 2)
        self.assertTrue(AuditLog.objects.filter(changes__event="activity_exported").exists())

    def test_export_chosen_columns(self):
        text = client_for(self.root).get("/api/accounts/activity/export/", {"columns": "created_at,action_label,details"}).content.decode("utf-8-sig")
        self.assertEqual(text.splitlines()[0], "الوقت,الإجراء,التفاصيل")
        self.assertEqual(client_for(self.root).get("/api/accounts/activity/export/", {"columns": "password"}).status_code, 400)

    def test_search_matches_action_label_and_details(self):
        by_label = client_for(self.root).get("/api/accounts/activity/", {"search": "تسجيل دخول"}).data
        self.assertTrue(by_label["count"] >= 1 and all(row["action"] == "LOGIN" for row in by_label["results"]))
        by_user = client_for(self.root).get("/api/accounts/activity/", {"search": "clerk"}).data
        self.assertGreaterEqual(by_user["count"], 1)
