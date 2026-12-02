from django.contrib.auth.models import Permission as DjangoPermission
from django.test import TestCase
from django.urls import reverse

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.organisation import services as organisation_services

from .. import services
from ..models import Permission, PositionRole, RoleAssignment, RolePermission
from .fixtures import SETUP, AuthorizationFixture

MODELS = ("permission", "role", "rolepermission", "scope", "roleassignment", "positionrole", "condition", "rolepermissioncondition")


def url(model, view, *args):
    return reverse(f"admin:authorization_{model}_{view}", args=args)


class AuthorizationAdminTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.client.force_login(self.root_user)

    def test_staff_holding_every_django_permission_here_sees_and_writes_nothing(self):
        clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        clerk.user_permissions.add(*DjangoPermission.objects.filter(content_type__app_label="authorization"))
        self.client.force_login(clerk)
        self.assertNotContains(self.client.get(reverse("admin:index")), "/admin/authorization/")
        for model in MODELS:
            with self.subTest(model=model):
                self.assertEqual(self.client.get(url(model, "changelist")).status_code, 403)
                self.assertEqual(self.client.post(url(model, "add"), {}).status_code, 403)
        self.assertEqual(self.client.post(url("permission", "add"), {"code": "x.y", "name_en": "X"}).status_code, 403)
        self.assertFalse(Permission.objects.filter(code="x.y").exists())

    def test_nothing_is_deleted_here(self):
        changelist = self.client.get(url("role", "changelist"))
        self.assertIsNone(changelist.context["action_form"])
        self.assertEqual(self.client.post(url("role", "delete", self.role.pk), {"post": "yes"}).status_code, 403)
        self.assertTrue(type(self.role).objects.filter(pk=self.role.pk).exists())

    def test_a_definition_is_created_and_changed_through_the_services_and_its_code_stays(self):
        self.assertEqual(self.client.post(url("permission", "add"), {"code": "document.verify_document", "name_en": "Verify"}).status_code, 302)
        permission = Permission.objects.get(code="document.verify_document")
        response = self.client.post(url("permission", "change", permission.pk),
                                    {"code": "document.anything", "name_en": "Verify a document", "name_ar": "", "description": ""})
        self.assertEqual(response.status_code, 302)
        permission.refresh_from_db()
        self.assertEqual((permission.code, permission.name_en, permission.is_active), ("document.verify_document", "Verify a document", False))
        actions = list(AuditLog.objects.filter(target_object_id=permission.pk, target_content_type__model="permission")
                       .order_by("id").values_list("action", flat=True))
        self.assertEqual(actions, ["CREATE", "UPDATE", "SOFT_DELETE"])

    def test_a_role_permission_is_withdrawn_not_deleted(self):
        self.client.post(url("rolepermission", "add"), {"role": self.role.pk, "permission": self.permission.pk})
        link = RolePermission.objects.get()
        self.client.post(url("rolepermission", "change", link.pk), {})
        link.refresh_from_db()
        self.assertFalse(link.is_active)

    def test_role_assignments_go_through_the_service_its_self_rule_and_revocation(self):
        scope = self.scope()
        data = {"profile": self.root_user.profile.pk, "role": self.role.pk, "scope": scope.pk, "valid_from": "2026-01-01"}
        self.assertEqual(self.client.post(url("roleassignment", "add"), data).status_code, 403)
        self.assertEqual(self.client.post(url("roleassignment", "add"), {**data, "profile": self.ali.pk}).status_code, 302)
        assignment = RoleAssignment.objects.get()
        change = url("roleassignment", "change", assignment.pk)
        forged = {"profile": self.sara.pk, "role": self.role.pk, "scope": scope.pk, "valid_from": "2026-01-01", "valid_until": "", "revoke": "on"}
        self.assertEqual(self.client.post(change, forged).status_code, 200)
        self.assertEqual(self.client.post(change, {**forged, "reason": "left"}).status_code, 302)
        assignment.refresh_from_db()
        self.assertEqual((assignment.profile, assignment.is_active, assignment.revoke_reason), (self.ali, False, "left"))

    def test_a_position_role_offers_no_global_scope(self):
        dean = organisation_services.create_position(code="dean", name_en="Dean", unit=self.college)
        response = self.client.get(url("positionrole", "add"))
        self.assertNotIn("GLOBAL", [value for value, _label in response.context["adminform"].form.fields["scope_type"].choices])
        response = self.client.post(url("positionrole", "add"), {"position": dean.pk, "role": self.role.pk, "scope_type": "GLOBAL"})
        self.assertEqual(response.status_code, 200)
        self.assertFalse(PositionRole.objects.exists())
