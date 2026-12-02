from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.document.models import DocumentType
from apps.organisation.models import PositionKind
from core.system_actor import system_actor

from .lookups import LOOKUPS

SETUP = system_actor("system settings test setup")
BASE = "/api/settings/lookups/"


class LookupApiTests(TestCase):
    def setUp(self):
        self.root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.staff = create_account(username="staff", is_staff=True, actor=SETUP)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_anonymous_401_and_anyone_but_an_active_superuser_403(self):
        for path in (BASE, f"{BASE}document-types/"):
            with self.subTest(path=path):
                self.assertEqual(APIClient().get(path).status_code, 401)
                self.assertEqual(self.client_for(self.staff).get(path).status_code, 403)
        refused = self.client_for(self.staff).post(f"{BASE}document-types/", {"code": "x", "name_en": "X"}, format="json")
        self.assertEqual(refused.status_code, 403)
        self.assertFalse(DocumentType.objects.filter(code="x").exists())

    def test_every_kind_lists(self):
        client = self.client_for(self.root)
        kinds = [row["key"] for row in client.get(BASE).data]
        self.assertEqual(kinds, list(LOOKUPS))
        for kind in kinds:
            with self.subTest(kind=kind):
                self.assertEqual(client.get(f"{BASE}{kind}/").status_code, 200)
        self.assertEqual(client.get(f"{BASE}no-such-kind/").status_code, 404)

    def test_create_change_and_deactivate_audited_and_never_deleted(self):
        client = self.client_for(self.root)
        created = client.post(f"{BASE}position-kinds/", {"code": "dean", "name_en": "Dean", "name_ar": "عميد", "is_leadership": True}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        url = f"{BASE}position-kinds/{created.data['id']}/"
        changed = client.patch(url, {"name_en": "College dean", "name_ar": ""}, format="json")
        self.assertEqual((changed.status_code, changed.data["name_en"], changed.data["name_ar"]), (200, "College dean", None))
        off = client.patch(url, {"is_active": False}, format="json")
        self.assertIs(off.data["is_active"], False)
        self.assertEqual(client.delete(url).status_code, 405)
        self.assertTrue(PositionKind.objects.filter(code="dean", is_active=False).exists())
        actions = list(AuditLog.objects.filter(actor=self.root, target_object_id=created.data["id"],
                                               target_content_type__model="positionkind").values_list("action", flat=True))
        self.assertEqual(sorted(actions), sorted(["CREATE", "UPDATE", "SOFT_DELETE"]))

    def test_the_code_is_set_once(self):
        client = self.client_for(self.root)
        row = client.post(f"{BASE}user-types/", {"code": "visitor", "name": "Visitor"}, format="json").data
        client.patch(f"{BASE}user-types/{row['id']}/", {"code": "guest", "name": "Guest"}, format="json")
        self.assertEqual(UserType.objects.get(pk=row["id"]).code, "visitor")

    def test_invalid_values_are_400(self):
        client = self.client_for(self.root)
        DocumentType.objects.create(code="id-card", name_en="ID card")
        for payload in (
            {"name_en": "No code"},
            {"code": "id-card", "name_en": "Again"},
            {"code": "not a slug", "name_en": "X"},
            {"code": "ok", "name_en": ""},
            {"code": "ok", "name_en": "X", "is_active": "yes"},
            {"code": "ok", "name_en": 5},
        ):
            with self.subTest(payload=payload):
                self.assertEqual(client.post(f"{BASE}document-types/", payload, format="json").status_code, 400)
        self.assertEqual(client.patch(f"{BASE}document-types/999999/", {}, format="json").status_code, 404)


class CommendationListsTests(TestCase):
    def test_kinds_and_issuers_are_managed_like_any_list(self):
        root = create_account(username="root2", is_staff=True, is_superuser=True, actor=SETUP)
        client = APIClient()
        client.force_authenticate(root)
        made = client.post(f"{BASE}commendation-kinds/", {"code": "thanks", "name_en": "Thanks", "name_ar": "شكر", "seniority_months": "1"}, format="json")
        self.assertEqual((made.status_code, made.data["seniority_months"]), (201, 1), made.data)
        url = f"{BASE}commendation-kinds/{made.data['id']}/"
        self.assertEqual(client.patch(url, {"seniority_months": ""}, format="json").data["seniority_months"], None)
        self.assertEqual(client.patch(url, {"seniority_months": "abc"}, format="json").status_code, 400)
        issuer = client.post(f"{BASE}commendation-issuers/", {"code": "ministry", "name_ar": "الوزارة"}, format="json")
        self.assertEqual(issuer.status_code, 201, issuer.data)
