from django.contrib.admin.sites import AdminSite
from django.core.exceptions import PermissionDenied, ValidationError
from django.test import RequestFactory, TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.codes import BUSINESS_CODES
from apps.workflow.models import StepType
from apps.workflow.tests.fixtures import definition, step

from . import services, types
from .admin import RequestTypeAdmin, RequestTypeForm
from .models import AdministrativeRequest, RequestType
from .tests import SETUP, RequestsWorld

BASE = "/api/requests/manage/"


class TypesWorld(RequestsWorld):
    """فوق عالم الطلبات: مسار فعّال general-request، ومسودة لموضوع الطلبات، ومسودة لموضوع آخر بالرمز نفسه."""

    def make_types_world(self):
        self.make_world()
        self.draft = definition(code="draft-request", subject_type="requests.administrativerequest")
        step(self.draft, "start", StepType.START)
        self.foreign = definition(code="document-only")
        entry = next(entry for entry in BUSINESS_CODES if entry.code == types.MANAGE)
        manage = authorization_services.create_permission(actor=SETUP, code=entry.code, name_en=entry.name_en)
        role = authorization_services.create_role(actor=SETUP, code="type-manager", name_en="Type manager")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=manage)
        self.manager = create_account(username="type-manager")
        self.grant(self.manager, role, "GLOBAL")
        self.org_manager = create_account(username="org-manager")
        self.grant(self.org_manager, role, "ORGANISATION", organisation=self.version.organisation)

    def denials(self, account):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION, actor=account).count()

    def values(self, **extra):
        return {"code": "leave", "name_en": "Leave request", "name_ar": "طلب إجازة", "workflow_code": "general-request", **extra}


class ManageTypeServiceTests(TypesWorld, TestCase):
    def setUp(self):
        self.make_types_world()

    def test_superuser_creates_and_the_creation_is_audited(self):
        row = types.create_request_type(actor=self.root_user, values=self.values())
        self.assertEqual((row.code, row.workflow_code, row.is_active), ("leave", "general-request", True))
        log = AuditLog.objects.get(action=AuditLog.Action.CREATE, target_object_id=str(row.pk), target_content_type__model="requesttype")
        self.assertEqual(log.changes["code"], "leave")
        self.assertEqual(log.changes["workflow_code"], "general-request")

    def test_a_global_grant_manages_but_an_organisation_grant_or_none_is_refused_audited_and_writes_nothing(self):
        types.create_request_type(actor=self.manager, values=self.values())
        for account in (self.org_manager, self.employee):
            before = self.denials(account)
            with self.assertRaises(PermissionDenied):
                types.create_request_type(actor=account, values=self.values(code=f"x-{account.username}"))
            with self.assertRaises(PermissionDenied):
                types.update_request_type(actor=account, request_type=self.kind, values={"name_en": "Changed"})
            self.assertEqual(self.denials(account), before + 2)
        self.assertEqual(RequestType.objects.count(), 2)
        self.kind.refresh_from_db()
        self.assertEqual(self.kind.name_en, "General request")

    def test_a_draft_workflow_is_accepted_but_a_missing_or_foreign_one_is_not(self):
        row = types.create_request_type(actor=self.root_user, values=self.values(workflow_code="draft-request"))
        self.assertEqual(types.workflow_state(row.workflow_code), types.DRAFT)
        for code in ("no-such-flow", "document-only"):
            with self.assertRaises(ValidationError) as refused:
                types.create_request_type(actor=self.root_user, values=self.values(code=f"t-{code}", workflow_code=code))
            self.assertIn("workflow_code", refused.exception.message_dict)
        self.assertEqual([row["code"] for row in types.workflow_choices()], ["draft-request", "general-request"])

    def test_no_request_is_submitted_through_a_draft_workflow(self):
        draft_kind = types.create_request_type(actor=self.root_user, values=self.values(workflow_code="draft-request"))
        with self.assertRaises(ValidationError):
            services.submit_request(actor=self.employee, organisation_unit=self.finance, request_type=draft_kind,
                                    title="t", body="b")
        self.assertFalse(AdministrativeRequest.objects.exists())

    def test_the_code_is_set_once_unique_and_well_formed(self):
        with self.assertRaises(ValidationError) as refused:
            types.update_request_type(actor=self.root_user, request_type=self.kind, values={"code": "renamed"})
        self.assertIn("code", refused.exception.message_dict)
        for bad in ("general", "Has Spaces", ""):
            with self.assertRaises(ValidationError):
                types.create_request_type(actor=self.root_user, values=self.values(code=bad))
        self.kind.refresh_from_db()
        self.assertEqual(self.kind.code, "general")

    def test_an_update_records_old_and_new_values_and_nothing_when_unchanged(self):
        types.update_request_type(actor=self.root_user, request_type=self.kind,
                                  values={"name_en": "General", "workflow_code": "draft-request"})
        log = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_content_type__model="requesttype").latest("pk")
        self.assertEqual(log.changes, {"name_en": {"old": "General request", "new": "General"},
                                       "workflow_code": {"old": "general-request", "new": "draft-request"}})
        count = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_content_type__model="requesttype").count()
        types.update_request_type(actor=self.root_user, request_type=self.kind, values={"name_en": "General"})
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_content_type__model="requesttype").count(), count)

    def test_a_deactivated_type_leaves_the_list_and_submission_but_its_requests_stay(self):
        row, _instance = self.submit()
        types.update_request_type(actor=self.root_user, request_type=self.kind, values={"is_active": False})
        client = APIClient()
        client.force_authenticate(self.employee)
        self.assertEqual(client.get("/api/requests/types/").json(), [])
        self.kind.refresh_from_db()
        with self.assertRaises(ValidationError):
            self.submit()
        refused = client.post("/api/requests/", {"organisation_unit": self.finance.pk, "request_type": self.kind.pk,
                                                 "title": "t", "body": "b"}, format="json")
        self.assertEqual(refused.status_code, 400)
        self.assertEqual(client.get(f"/api/requests/{row.pk}/").status_code, 200)
        types.update_request_type(actor=self.root_user, request_type=self.kind, values={"is_active": True})
        self.assertEqual(len(client.get("/api/requests/types/").json()), 1)


class ManageTypeApiTests(TypesWorld, TestCase):
    def setUp(self):
        self.make_types_world()

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def test_manager_lists_creates_and_patches_with_the_workflow_state(self):
        client = self.client_for(self.manager)
        created = client.post(f"{BASE}types/", self.values(workflow_code="draft-request"), format="json")
        self.assertEqual(created.status_code, 201, created.content)
        self.assertEqual(created.json()["workflow_state"], "DRAFT")
        listed = client.get(f"{BASE}types/").json()
        self.assertEqual({row["code"]: row["workflow_state"] for row in listed}, {"general": "ACTIVE", "leave": "DRAFT"})
        patched = client.patch(f"{BASE}types/{created.json()['id']}/", {"is_active": False}, format="json")
        self.assertEqual((patched.status_code, patched.json()["is_active"]), (200, False))
        self.assertEqual([row["code"] for row in client.get(f"{BASE}workflows/").json()], ["draft-request", "general-request"])

    def test_no_delete_and_errors_are_400(self):
        client = self.client_for(self.root_user)
        self.assertEqual(client.delete(f"{BASE}types/{self.kind.pk}/").status_code, 405)
        self.assertTrue(RequestType.objects.filter(pk=self.kind.pk).exists())
        bad = client.post(f"{BASE}types/", self.values(workflow_code="document-only"), format="json")
        self.assertEqual(bad.status_code, 400)
        self.assertIn("workflow_code", bad.json())
        renamed = client.patch(f"{BASE}types/{self.kind.pk}/", {"code": "other"}, format="json")
        self.assertEqual(renamed.status_code, 400)

    def test_others_get_403_audited_and_nothing_changes(self):
        for account in (self.employee, self.org_manager):
            client = self.client_for(account)
            before = self.denials(account)
            self.assertEqual(client.get(f"{BASE}types/").status_code, 403)
            self.assertEqual(client.get(f"{BASE}workflows/").status_code, 403)
            self.assertEqual(client.post(f"{BASE}types/", self.values(), format="json").status_code, 403)
            self.assertEqual(client.patch(f"{BASE}types/{self.kind.pk}/", {"name_en": "x"}, format="json").status_code, 403)
            self.assertEqual(self.denials(account), before + 4)
        self.assertEqual(RequestType.objects.count(), 1)
        self.kind.refresh_from_db()
        self.assertEqual(self.kind.name_en, "General request")
        self.assertEqual(APIClient().get(f"{BASE}types/").status_code, 401)


class ManageTypeAdminTests(TypesWorld, TestCase):
    """لوحة Django تمرّ بالتحقق والتدقيق نفسيهما، وللمدير العام فقط، ولا حذف."""

    def setUp(self):
        self.make_types_world()
        self.admin = RequestTypeAdmin(RequestType, AdminSite())
        self.factory = RequestFactory()

    def request_for(self, account):
        request = self.factory.post("/admin/requests/requesttype/")
        request.user = account
        return request

    def test_only_an_active_superuser_and_never_delete(self):
        self.assertTrue(self.admin.has_change_permission(self.request_for(self.root_user)))
        self.assertFalse(self.admin.has_module_permission(self.request_for(self.manager)))
        self.assertFalse(self.admin.has_delete_permission(self.request_for(self.root_user), self.kind))

    def test_the_form_uses_the_shared_validation(self):
        form = RequestTypeForm(data=self.values(workflow_code="document-only", is_active=True))
        self.assertFalse(form.is_valid())
        self.assertIn("workflow_code", form.errors)

    def test_saving_goes_through_the_service_and_is_audited(self):
        form = RequestTypeForm(data=self.values(is_active=True))
        self.assertTrue(form.is_valid(), form.errors)
        obj = form.instance
        self.admin.save_model(self.request_for(self.root_user), obj, form, change=False)
        row = RequestType.objects.get(code="leave")
        self.assertEqual(obj.pk, row.pk)
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_object_id=str(row.pk),
                                                target_content_type__model="requesttype").exists())
        form = RequestTypeForm(data={"name_en": "Leave", "name_ar": "إجازة", "workflow_code": "general-request", "is_active": True},
                               instance=row)
        form.fields.pop("code")
        self.assertTrue(form.is_valid(), form.errors)
        self.admin.save_model(self.request_for(self.root_user), row, form, change=True)
        row.refresh_from_db()
        self.assertEqual((row.code, row.name_en), ("leave", "Leave"))
        log = AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=str(row.pk)).latest("pk")
        self.assertEqual(log.changes["name_en"], {"old": "Leave request", "new": "Leave"})
