"""الصلاحيات المباشرة: ما يُختار هو بالضبط ما يملكه الشخص عبرها، والمحرك يحترمه، وكل شيء مدقَّق ولا حذف."""

from django.test import TestCase
from rest_framework.test import APIClient

from apps.authorization import engine
from apps.authorization.models import RoleAssignment
from apps.leaves.tests.test_leaves import World


class DirectPermissionsTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()
        self.client.force_authenticate(self.root_user)
        self.url = f"/api/authorization/people/{self.alice.pk}/direct-permissions/"

    def put(self, **body):
        return self.client.put(self.url, body, format="json")

    def test_only_superuser(self):
        other = APIClient()
        other.force_authenticate(self.hr)
        self.assertEqual(other.get(self.url).status_code, 403)
        self.assertEqual(other.put(self.url, {"codes": []}, format="json").status_code, 403)

    def test_choose_replace_and_clear(self):
        self.assertEqual(self.client.get(self.url).json(), {"codes": [], "scope": None})
        self.assertNotIn("leaves.view_reports", engine.held_codes(self.alice))
        saved = self.put(codes=["leaves.view_reports", "leaves.manage_balances"], scope_type="GLOBAL")
        self.assertEqual(saved.status_code, 200, saved.content)
        self.assertEqual(saved.json()["codes"], ["leaves.manage_balances", "leaves.view_reports"])
        self.assertTrue({"leaves.view_reports", "leaves.manage_balances"} <= set(engine.held_codes(self.alice)))

        changed = self.put(codes=["leaves.view_reports"], scope_type="UNIT", unit=self.finance.pk).json()
        self.assertEqual(changed["codes"], ["leaves.view_reports"])
        self.assertEqual(changed["scope"]["type"], "UNIT")
        self.assertNotIn("leaves.manage_balances", engine.held_codes(self.alice))
        role_rows = RoleAssignment.objects.filter(profile=self.alice.profile, role__code=f"personal-u{self.alice.pk}")
        self.assertEqual(role_rows.filter(is_active=True).count(), 1)

        self.assertEqual(self.put(codes=[]).json(), {"codes": [], "scope": None})
        self.assertNotIn("leaves.view_reports", engine.held_codes(self.alice))
        self.assertEqual(role_rows.filter(is_active=True).count(), 0)
        self.assertTrue(role_rows.exists())

    def test_bad_input(self):
        self.assertEqual(self.put(codes=["no.such"], scope_type="GLOBAL").status_code, 400)
        self.assertEqual(self.put(codes=["leaves.view_reports"]).status_code, 400)
