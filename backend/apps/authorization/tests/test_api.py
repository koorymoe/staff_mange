from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import engine
from apps.authorization import services
from apps.authorization.models import Role, RoleAssignment, RolePermission, Scope
from core.system_actor import system_actor

SETUP = system_actor("authorization api test setup")
BASE = "/api/authorization/"


class AuthorizationApiTestCase(TestCase):
    def setUp(self):
        self.view_user = services.create_permission(actor=SETUP, code="accounts.view_user", name_en="View accounts")
        self.add_user = services.create_permission(actor=SETUP, code="accounts.add_user", name_en="Create accounts")
        self.root = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.clerk = create_account(username="clerk")
        self.role = services.create_role(actor=SETUP, code="registry", name_en="Registry")
        services.grant_role_permission(actor=SETUP, role=self.role, permission=self.view_user)

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client


class AccessTests(AuthorizationApiTestCase):
    def test_anonymous_is_401_and_anyone_but_an_active_superuser_403(self):
        paths = [f"{BASE}permissions/", f"{BASE}roles/", f"{BASE}assignments/", f"{BASE}scope-anchors/"]
        for path in paths:
            with self.subTest(path=path):
                self.assertEqual(APIClient().get(path).status_code, 401)
                self.assertEqual(self.client_for(self.clerk).get(path).status_code, 403)
                self.assertEqual(self.client_for(self.root).get(path).status_code, 200)

    def test_holding_codes_does_not_open_it(self):
        scope = services.get_or_create_scope(actor=SETUP, scope_type=Scope.Type.GLOBAL)[0]
        services.assign_role(actor=SETUP, profile=self.clerk.profile, role=self.role, scope=scope)
        client = self.client_for(self.clerk)
        self.assertEqual(client.get(f"{BASE}roles/").status_code, 403)
        self.assertEqual(client.post(f"{BASE}roles/", {"code": "x", "name_en": "X"}, format="json").status_code, 403)
        self.assertFalse(Role.objects.filter(code="x").exists())

    def test_me_reports_whether_the_account_is_a_superuser(self):
        self.assertIs(self.client_for(self.root).get("/api/auth/me/").data["is_superuser"], True)
        self.assertIs(self.client_for(self.clerk).get("/api/auth/me/").data["is_superuser"], False)


class RoleTests(AuthorizationApiTestCase):
    def test_lists_permissions_and_roles_with_what_they_grant(self):
        client = self.client_for(self.root)
        codes = [row["code"] for row in client.get(f"{BASE}permissions/").data]
        self.assertEqual(codes, ["accounts.add_user", "accounts.view_user"])
        role = next(row for row in client.get(f"{BASE}roles/").data if row["code"] == "registry")
        self.assertEqual((role["permissions"], role["active_assignments"]), (["accounts.view_user"], 0))

    def test_create_grant_withdraw_and_deactivate_a_role_audited(self):
        client = self.client_for(self.root)
        created = client.post(f"{BASE}roles/", {"code": "admissions", "name_en": "Admissions", "name_ar": "القبول"}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        role_id = created.data["id"]
        granted = client.post(f"{BASE}roles/{role_id}/grant/", {"permission": self.add_user.pk}, format="json")
        self.assertEqual((granted.status_code, granted.data["permissions"]), (200, ["accounts.add_user"]))
        withdrawn = client.post(f"{BASE}roles/{role_id}/withdraw/", {"permission": self.add_user.pk}, format="json")
        self.assertEqual((withdrawn.status_code, withdrawn.data["permissions"]), (200, []))
        self.assertTrue(RolePermission.objects.filter(role_id=role_id, permission=self.add_user, is_active=False).exists())
        deactivated = client.post(f"{BASE}roles/{role_id}/deactivate/")
        self.assertEqual((deactivated.status_code, deactivated.data["is_active"]), (200, False))
        self.assertTrue(AuditLog.objects.filter(actor=self.root, target_object_id=str(role_id)).exists())

    def test_permissions_come_grouped_by_section_with_arabic_labels(self):
        services.create_permission(actor=SETUP, code="inventory.view_stock", name_en="View stock", name_ar="عرض المخزون")
        response = self.client_for(self.root).get(f"{BASE}permissions/sections/")
        self.assertEqual(response.status_code, 200)
        by_section = {row["section"]: row for row in response.data}
        self.assertEqual(list(by_section), ["accounts", "inventory"])
        self.assertEqual((by_section["inventory"]["label"], by_section["inventory"]["count"]), ("المخزن", 1))
        self.assertEqual([row["code"] for row in by_section["accounts"]["permissions"]], ["accounts.add_user", "accounts.view_user"])
        self.assertEqual(self.client_for(self.clerk).get(f"{BASE}permissions/sections/").status_code, 403)

    def test_a_role_becomes_a_template_with_a_section_audited(self):
        client = self.client_for(self.root)
        url = f"{BASE}roles/{self.role.pk}/template/"
        marked = client.post(url, {"is_template": True, "section": "inventory"}, format="json")
        self.assertEqual(marked.status_code, 200, marked.data)
        self.assertEqual((marked.data["is_template"], marked.data["section"]), (True, "inventory"))
        self.assertTrue(AuditLog.objects.filter(actor=self.root, target_object_id=str(self.role.pk),
                                                changes__is_template__new=True).exists())
        self.assertEqual(client.post(url, {"is_template": True, "section": "Not A Section"}, format="json").status_code, 400)
        self.assertEqual(self.client_for(self.clerk).post(url, {"is_template": False}, format="json").status_code, 403)

    def test_invalid_inputs_are_400(self):
        client = self.client_for(self.root)
        self.assertEqual(client.post(f"{BASE}roles/", {"code": "registry", "name_en": "Again"}, format="json").status_code, 400)
        self.assertEqual(client.post(f"{BASE}roles/", {"code": "not a slug", "name_en": "X"}, format="json").status_code, 400)
        url = f"{BASE}roles/{self.role.pk}/"
        self.assertEqual(client.post(f"{url}grant/", {"permission": self.view_user.pk}, format="json").status_code, 400)
        self.assertEqual(client.post(f"{url}grant/", {"permission": 999999}, format="json").status_code, 400)
        self.assertEqual(client.post(f"{url}withdraw/", {"permission": self.add_user.pk}, format="json").status_code, 400)
        self.assertEqual(client.get(f"{BASE}roles/999999/").status_code, 404)


class AssignmentTests(AuthorizationApiTestCase):
    def assign(self, account, scope_type="SELF", actor=None, **extra):
        payload = {"role": self.role.pk, "user": account.pk, "scope_type": scope_type, **extra}
        return self.client_for(actor or self.root).post(f"{BASE}assignments/", payload, format="json")

    def test_assigning_a_role_opens_its_codes_through_the_engine(self):
        self.assertFalse(engine.authorize(self.clerk, "accounts.view_user", self.clerk))
        response = self.assign(self.clerk)
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual((response.data["scope"]["scope_type"], response.data["person"]["username"]), ("SELF", "clerk"))
        self.assertTrue(engine.authorize(self.clerk, "accounts.view_user", self.clerk))
        self.assertEqual(self.client_for(self.clerk).get("/api/auth/me/").data["permissions"], ["accounts.view_user"])

    def test_nobody_gives_a_role_to_themselves(self):
        self.assertEqual(self.assign(self.root).status_code, 403)
        self.assertFalse(RoleAssignment.objects.filter(profile=self.root.profile).exists())

    def test_a_held_assignment_refuses_a_duplicate_and_bad_inputs_are_400(self):
        self.assertEqual(self.assign(self.clerk).status_code, 201)
        self.assertEqual(self.assign(self.clerk).status_code, 400)
        self.assertEqual(self.assign(self.clerk, scope_type="NOWHERE").status_code, 400)
        self.assertEqual(self.assign(self.clerk, scope_type="UNIT").status_code, 400)
        self.assertEqual(self.assign(self.clerk, user=999999).status_code, 400)

    def test_revoking_needs_a_reason_and_ends_the_grant(self):
        assignment_id = self.assign(self.clerk).data["id"]
        client = self.client_for(self.root)
        self.assertEqual(client.post(f"{BASE}assignments/{assignment_id}/revoke/", {"reason": ""}, format="json").status_code, 400)
        revoked = client.post(f"{BASE}assignments/{assignment_id}/revoke/", {"reason": "Left the office."}, format="json")
        self.assertEqual((revoked.status_code, revoked.data["is_active"], revoked.data["revoke_reason"]), (200, False, "Left the office."))
        self.assertFalse(engine.authorize(self.clerk, "accounts.view_user", self.clerk))

    def test_filters(self):
        self.assign(self.clerk)
        client = self.client_for(self.root)
        self.assertEqual(len(client.get(f"{BASE}assignments/", {"user": self.clerk.pk}).data), 1)
        self.assertEqual(len(client.get(f"{BASE}assignments/", {"user": self.root.pk}).data), 0)
        self.assertEqual(len(client.get(f"{BASE}assignments/", {"is_active": "false"}).data), 0)
        self.assertEqual(client.get(f"{BASE}assignments/", {"role": "x"}).status_code, 400)
