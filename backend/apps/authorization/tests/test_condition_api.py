"""شروط الصلاحيات من الواجهة: للمدير العام فقط، تمر بالخدمات (تدقيق)، ولا حذف."""

from django.test import TestCase
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.authorization.models import Condition, RolePermissionCondition
from apps.leaves.tests.test_leaves import World

BASE = "/api/authorization/"


class ConditionApiTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.approver = self.role("cond-approver", ["workflow.act"])
        self.client = APIClient()

    def as_(self, user):
        self.client.force_authenticate(user)
        return self.client

    def test_only_an_active_superuser(self):
        self.assertEqual(self.as_(self.hr).get(f"{BASE}conditions/").status_code, 403)
        self.assertEqual(self.as_(self.hr).post(f"{BASE}conditions/", {"condition_type": "ORG_RELATION", "params": {"relation": "same_unit"}}, format="json").status_code, 403)
        self.assertEqual(self.as_(self.hr).get(f"{BASE}condition-links/").status_code, 403)
        self.assertFalse(Condition.objects.exists())

    def test_create_attach_detach_and_toggle_are_audited(self):
        client = self.as_(self.root_user)
        bad = client.post(f"{BASE}conditions/", {"condition_type": "ORG_RELATION", "params": {"relation": "x"}}, format="json")
        self.assertEqual(bad.status_code, 400)
        made = client.post(f"{BASE}conditions/", {"name": "نفس الوحدة", "condition_type": "ORG_RELATION", "params": {"relation": "same_unit"}}, format="json")
        self.assertEqual(made.status_code, 201, made.data)
        cid = made.data["id"]
        refused = client.post(f"{BASE}condition-links/", {"role": self.approver.pk, "permission": "leaves.manage_balances", "condition": cid}, format="json")
        self.assertEqual(refused.status_code, 400)
        link = client.post(f"{BASE}condition-links/", {"role": self.approver.pk, "permission": "workflow.act", "condition": cid}, format="json")
        self.assertEqual(link.status_code, 201, link.data)
        self.assertEqual(link.data["permission"]["code"], "workflow.act")
        again = client.post(f"{BASE}condition-links/", {"role": self.approver.pk, "permission": "workflow.act", "condition": cid}, format="json")
        self.assertEqual(again.status_code, 400)
        off = client.post(f"{BASE}condition-links/{link.data['id']}/detach/")
        self.assertIs(off.data["is_active"], False)
        self.assertTrue(RolePermissionCondition.objects.filter(pk=link.data["id"]).exists())
        self.assertIs(client.post(f"{BASE}conditions/{cid}/deactivate/").data["is_active"], False)
        self.assertEqual(client.post(f"{BASE}conditions/{cid}/explode/").status_code, 404)
        self.assertEqual(len(client.get(f"{BASE}conditions/").data), 1)
        self.assertTrue(AuditLog.objects.filter(actor=self.root_user, target_content_type__model="condition").exists())
        self.assertTrue(AuditLog.objects.filter(actor=self.root_user, target_content_type__model="rolepermissioncondition").exists())
