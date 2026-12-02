from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import Policy
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from core.system_actor import system_actor

SETUP = system_actor("policy management test setup")
BASE = "/api/accounts/policies/"


class PolicyManagementApiTests(TestCase):
    def setUp(self):
        self.root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.staff = create_account(username="staff", is_staff=True, actor=SETUP)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def create(self, code="conduct", **extra):
        payload = {"code": code, "title": "Conduct", "content": "Be kind.", **extra}
        return self.client_for(self.root).post(BASE, payload, format="json")

    def test_anonymous_401_and_anyone_but_an_active_superuser_403(self):
        self.assertEqual(APIClient().get(BASE).status_code, 401)
        staff = self.client_for(self.staff)
        self.assertEqual(staff.get(BASE).status_code, 403)
        self.assertEqual(staff.post(BASE, {"code": "x", "title": "X", "content": "Y"}, format="json").status_code, 403)
        self.assertFalse(Policy.objects.filter(code="x").exists())

    def test_the_whole_life_of_a_policy_audited(self):
        client = self.client_for(self.root)
        created = self.create()
        self.assertEqual((created.status_code, created.data["version"], created.data["published_at"]), (201, 1, None))
        draft = created.data["id"]
        edited = client.patch(f"{BASE}{draft}/", {"title": "Code of conduct"}, format="json")
        self.assertEqual((edited.status_code, edited.data["title"]), (200, "Code of conduct"))
        published = client.post(f"{BASE}{draft}/publish/")
        self.assertEqual(published.status_code, 200)
        self.assertIsNotNone(published.data["published_at"])
        self.assertEqual(client.patch(f"{BASE}{draft}/", {"title": "Again"}, format="json").status_code, 400)
        following = client.post(f"{BASE}{draft}/next-version/")
        self.assertEqual((following.status_code, following.data["version"]), (201, 2))
        self.assertEqual(client.post(f"{BASE}{draft}/next-version/").status_code, 400)
        suspended = client.post(f"{BASE}{draft}/suspend/")
        self.assertEqual((suspended.status_code, suspended.data["is_active"]), (200, False))
        self.assertFalse(Policy.objects.filter(code="conduct", is_active=True).exists())
        self.assertEqual(client.post(f"{BASE}{following.data['id']}/publish/").status_code, 400)
        self.assertIs(client.post(f"{BASE}{draft}/reactivate/").data["is_active"], True)
        events = AuditLog.objects.filter(actor=self.root, target_content_type__model="policy")
        self.assertGreaterEqual(events.count(), 6)

    def test_invalid_inputs_are_400(self):
        self.create()
        self.assertEqual(self.create().status_code, 400)
        self.assertEqual(self.create(code="not a slug").status_code, 400)
        self.assertEqual(self.create(code="empty", content="").status_code, 400)
        self.assertEqual(self.client_for(self.root).get(f"{BASE}999999/").status_code, 404)

    def test_the_list_counts_acceptances(self):
        self.create()
        row = next(item for item in self.client_for(self.root).get(BASE).data if item["code"] == "conduct")
        self.assertEqual(row["acceptance_count"], 0)
