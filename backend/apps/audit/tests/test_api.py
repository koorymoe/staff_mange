from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.audit.services import record_event
from core.system_actor import system_actor

SETUP = system_actor("audit api test setup")
ENTRIES = "/api/audit/entries/"
FILTERS = "/api/audit/filters/"


class AuditApiTests(TestCase):
    def setUp(self):
        self.root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        record_event(AuditLog.Action.UPDATE, actor=self.clerk, target=self.clerk, changes={"password": "secret-value", "email": "a@b.c"})

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_anonymous_401_and_anyone_but_an_active_superuser_403(self):
        for path in (ENTRIES, FILTERS):
            with self.subTest(path=path):
                self.assertEqual(APIClient().get(path).status_code, 401)
                self.assertEqual(self.client_for(self.clerk).get(path).status_code, 403)
                self.assertEqual(self.client_for(self.root).get(path).status_code, 200)

    def test_entries_newest_first_with_masked_values(self):
        data = self.client_for(self.root).get(ENTRIES).data
        self.assertGreaterEqual(data["count"], 2)
        update = next(row for row in data["results"] if row["action"] == "UPDATE")
        self.assertEqual((update["actor"], update["target_type"]), ("clerk", "accounts.user"))
        self.assertNotIn("secret-value", str(update["changes"]))
        dates = [row["created_at"] for row in data["results"]]
        self.assertEqual(dates, sorted(dates, reverse=True))

    def test_filters(self):
        client = self.client_for(self.root)
        self.assertTrue(all(row["action"] == "UPDATE" for row in client.get(ENTRIES, {"action": "UPDATE"}).data["results"]))
        only_clerk = client.get(ENTRIES, {"actor": self.clerk.pk}).data["results"]
        self.assertTrue(only_clerk and all(row["actor"] == "clerk" for row in only_clerk))
        about = client.get(ENTRIES, {"target_type": "accounts.user", "target_id": self.clerk.pk}).data["results"]
        self.assertTrue(about and all(row["target_object_id"] == self.clerk.pk for row in about))
        self.assertEqual(client.get(ENTRIES, {"from": "2999-01-01"}).data["count"], 0)
        for bad in ({"action": "NOPE"}, {"target_type": "no.such"}, {"from": "yesterday"}, {"actor": "x"}):
            with self.subTest(bad=bad):
                self.assertEqual(client.get(ENTRIES, bad).status_code, 400)
        filters = client.get(FILTERS).data
        self.assertIn("accounts.user", filters["target_types"])
        self.assertIn("AUTHZ_DECISION", [row["value"] for row in filters["actions"]])

    def test_the_log_cannot_be_changed_through_the_api(self):
        client = self.client_for(self.root)
        entry = AuditLog.objects.first()
        self.assertEqual(client.post(ENTRIES, {}, format="json").status_code, 405)
        for method in ("put", "patch", "delete"):
            with self.subTest(method=method):
                self.assertIn(getattr(client, method)(f"{ENTRIES}{entry.pk}/", {}, format="json").status_code, (404, 405))
