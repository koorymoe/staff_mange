"""مركز الصلاحيات (قراءة فقط): ملف الشخص وحمَلة الرمز يطابقان حكم المحرك، ومحصوران بـ superuser الفعّال."""

from django.test import TestCase
from rest_framework.test import APIClient

from apps.authorization import engine
from apps.authorization.models import RoleAssignment
from apps.leaves.tests.test_leaves import World


class AccessCenterTests(World, TestCase):
    def setUp(self):
        self.make_world()
        self.client = APIClient()

    def get(self, user, path):
        self.client.force_authenticate(user)
        return self.client.get(f"/api/authorization/{path}")

    def test_only_an_active_superuser_reads(self):
        for path in (f"people/{self.alice.pk}/access/", "holders/?code=workflow.act"):
            self.assertEqual(self.get(self.hr, path).status_code, 403)
            self.assertEqual(self.get(self.root_user, path).status_code, 200)

    def test_person_profile_explains_every_code_like_the_engine(self):
        data = self.get(self.root_user, f"people/{self.head.pk}/access/").json()
        codes = {row["code"] for row in data["permissions"]}
        self.assertEqual(codes, set(engine.held_codes(self.head)))
        act = next(row for row in data["permissions"] if row["code"] == "workflow.act")
        scopes = {(source["scope"]["type"], source["scope"]["anchor"]) for source in act["sources"]}
        self.assertIn(("UNIT", "المالية"), scopes)
        self.assertIn(("SELF", None), scopes)
        self.assertEqual(len(data["positions"]), 1)
        self.assertTrue(data["positions"][0]["current"])
        self.assertTrue(any(row["unit"]["name"] == "المالية" for row in data["memberships"]))

    def test_position_roles_appear_as_their_own_source(self):
        from apps.authorization import services as authorization_services
        from apps.leaves.tests.test_leaves import SETUP

        position = self.head.profile.position_assignments.first().position
        role = self.role("seat-approver", ["workflow.view"])
        authorization_services.create_position_role(actor=SETUP, role=role, scope_type="UNIT", position=position)
        data = self.get(self.root_user, f"people/{self.head.pk}/access/").json()
        view = next(row for row in data["permissions"] if row["code"] == "workflow.view")
        self.assertIn("position", {source["via"] for source in view["sources"]})

    def test_holders_lists_role_and_position_holders(self):
        data = self.get(self.root_user, "holders/?code=workflow.act").json()
        names = {(row["user"]["name"], row["via"]) for row in data["holders"]}
        self.assertIn(("head", "role"), names)
        self.assertIn("root", [row["username"] for row in data["superusers"]])
        self.assertEqual(self.get(self.root_user, "holders/?code=nope.code").status_code, 404)

    def test_revoked_assignment_is_history_not_a_grant(self):
        assignment = RoleAssignment.objects.filter(profile=self.hr.profile).first()
        from apps.authorization import services as authorization_services
        from apps.leaves.tests.test_leaves import SETUP

        authorization_services.revoke_role(actor=SETUP, assignment=assignment, reason="انتهى التكليف")
        data = self.get(self.root_user, f"people/{self.hr.pk}/access/").json()
        self.assertEqual(data["permissions"], [])
        self.assertFalse(data["direct_roles"][0]["current"])
