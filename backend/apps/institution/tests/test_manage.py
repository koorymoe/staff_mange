from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.institution.models import Institution, InstitutionType
from core.system_actor import system_actor

BASE = "/api/institutions/manage/"


def client_for(user):
    client = APIClient()
    client.force_authenticate(user)
    return client


class ManageTests(TestCase):
    def setUp(self):
        self.root = create_account(username="inst.root", is_staff=True, is_superuser=True, actor=system_actor("inst tests"))
        self.clerk = create_account(username="inst.clerk")
        self.ministry_type = InstitutionType.objects.create(code="ministry", name_ar="وزارة", name_en="Ministry")
        self.office_type = InstitutionType.objects.create(code="directorate", name_ar="مديرية", name_en="Directorate")
        self.api = client_for(self.root)

    def add(self, name, kind, parent=None):
        return self.api.post(BASE, {"name_ar": name, "type": kind.pk, "parent": parent}, format="json")

    def test_permissions(self):
        self.assertEqual(client_for(self.clerk).get(BASE).status_code, 403)
        self.assertFalse(client_for(self.clerk).get(BASE + "access/").data["can_manage"])

    def test_tree_add_and_choices(self):
        ministry = self.add("وزارة الداخلية", self.ministry_type)
        self.assertEqual(ministry.status_code, 201, ministry.data)
        office = self.add("مديرية الأحوال المدنية", self.office_type, ministry.data["id"])
        self.assertEqual(office.status_code, 201, office.data)
        top = self.api.get(BASE).data["results"]
        self.assertEqual((top[0]["name_ar"], top[0]["children"]), ("وزارة الداخلية", 1))
        under = self.api.get(BASE, {"parent": ministry.data["id"]}).data
        self.assertEqual(under["trail"][0]["name_ar"], "وزارة الداخلية")
        choices = client_for(self.clerk).get("/api/institutions/choices/").data
        self.assertEqual({row["name_ar"]: row["parent"] for row in choices}["مديرية الأحوال المدنية"], ministry.data["id"])
        self.assertEqual(self.add("وزارة الداخلية", self.ministry_type).status_code, 400)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE).exists())

    def test_deactivate_cascades_and_cycle_rejected(self):
        ministry = self.add("وزارة التعليم", self.ministry_type).data["id"]
        office = self.add("مديرية البعثات", self.office_type, ministry).data["id"]
        off = self.api.patch(f"{BASE}{ministry}/", {"is_active": False}, format="json")
        self.assertEqual(off.data["affected"], 2)
        self.assertFalse(Institution.objects.get(pk=office).is_active)
        self.assertEqual(self.api.patch(f"{BASE}{office}/", {"is_active": True}, format="json").status_code, 400)
        self.api.patch(f"{BASE}{ministry}/", {"is_active": True}, format="json")
        self.assertEqual(self.api.patch(f"{BASE}{ministry}/", {"parent": office}, format="json").status_code, 400)
