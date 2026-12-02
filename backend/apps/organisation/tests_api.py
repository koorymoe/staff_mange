import datetime

from django.test import TestCase
from rest_framework.test import APIClient

from apps.audit.models import AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Scope

from .models import OrganisationUnit, PositionAssignment
from .tests_assignments import SETUP, AssignmentFixture

BASE = "/api/organisation/"
D = datetime.date


class OrganisationApiTestCase(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()
        self.clerk = self.omar.user

    def client_for(self, account):
        client = APIClient()
        client.force_authenticate(account)
        return client

    def as_root(self):
        return self.client_for(self.root_user)

    def grant_assigning(self, scope_type=Scope.Type.SUBTREE, **anchor):
        role = authorization_services.create_role(actor=SETUP, code="assigner", name_en="Assigner")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.assign_code)
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)[0]
        authorization_services.assign_role(actor=SETUP, profile=self.omar, role=role, scope=scope)


class ReadingTests(OrganisationApiTestCase):
    PATHS = ["organisations/", "versions/", "unit-types/", "position-kinds/", "units/", "positions/", "assignments/"]

    def test_anonymous_401_and_any_signed_in_account_reads_the_tree(self):
        for path in self.PATHS:
            with self.subTest(path=path):
                self.assertEqual(APIClient().get(BASE + path).status_code, 401)
                self.assertEqual(self.client_for(self.clerk).get(BASE + path).status_code, 200)
                self.assertEqual(self.as_root().get(BASE + path).status_code, 200)

    def test_without_a_code_the_people_in_the_tree_stay_hidden(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        client = self.client_for(self.clerk)
        self.assertEqual(client.get(BASE + "assignments/").data, [])
        dean = next(row for row in client.get(BASE + "positions/").data if row["id"] == self.dean.pk)
        self.assertEqual(dean["holders"], [])
        self.assertEqual(len(self.as_root().get(BASE + "assignments/").data), 1)

    def test_holding_an_organisation_code_opens_reading_only(self):
        self.grant_assigning(organisation_unit=self.root)
        client = self.client_for(self.clerk)
        self.assertEqual(client.get(BASE + "units/").status_code, 200)
        self.assertEqual(client.post(BASE + "units/", {}, format="json").status_code, 403)

    def test_units_by_version_and_positions_with_their_current_holders(self):
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        client = self.as_root()
        codes = [row["code"] for row in client.get(BASE + "units/", {"structure_version": self.version.pk}).data]
        self.assertEqual(sorted(codes), ["college", "root"])
        dean = next(row for row in client.get(BASE + "positions/", {"unit": self.college.pk}).data if row["code"] == "dean")
        self.assertEqual([holder["user_id"] for holder in dean["holders"]], [self.ali.user_id])
        self.assertEqual(client.get(BASE + "units/", {"structure_version": "x"}).status_code, 400)


class BuildingTests(OrganisationApiTestCase):
    def test_only_an_active_superuser_builds(self):
        self.grant_assigning(organisation_unit=self.root)
        client = self.client_for(self.clerk)
        payload = {"structure_version": self.version.pk, "unit_type": self.unit_type.pk, "parent": self.root.pk, "code": "law", "name_en": "Law"}
        self.assertEqual(client.post(BASE + "units/", payload, format="json").status_code, 403)
        self.assertEqual(client.post(f"{BASE}units/{self.college.pk}/deactivate/").status_code, 403)
        self.assertEqual(client.post(BASE + "positions/", {"code": "x", "name_en": "X"}, format="json").status_code, 403)
        self.assertFalse(OrganisationUnit.objects.filter(code="law").exists())

    def test_a_superuser_creates_renames_deactivates_and_reactivates_a_unit_audited(self):
        client = self.as_root()
        payload = {"structure_version": self.version.pk, "unit_type": self.unit_type.pk, "parent": self.root.pk, "code": "law", "name_en": "Law", "name_ar": "القانون"}
        created = client.post(BASE + "units/", payload, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        unit_id = created.data["id"]
        renamed = client.patch(f"{BASE}units/{unit_id}/", {"name_en": "Law School"}, format="json")
        self.assertEqual((renamed.status_code, renamed.data["name_en"]), (200, "Law School"))
        self.assertIs(client.post(f"{BASE}units/{unit_id}/deactivate/").data["is_active"], False)
        self.assertIs(client.post(f"{BASE}units/{unit_id}/reactivate/").data["is_active"], True)
        self.assertTrue(AuditLog.objects.filter(actor=self.root_user, target_object_id=str(unit_id)).exists())

    def test_rename_never_moves_and_invalid_inputs_are_400(self):
        client = self.as_root()
        self.assertEqual(client.post(BASE + "units/", {"structure_version": self.version.pk, "unit_type": 999999, "code": "x", "name_en": "X"}, format="json").status_code, 400)
        self.assertEqual(client.post(BASE + "units/", {"structure_version": self.version.pk, "unit_type": self.unit_type.pk, "code": "not a slug", "name_en": "X"}, format="json").status_code, 400)
        self.assertEqual(client.patch(f"{BASE}units/{self.college.pk}/", {"parent": None}, format="json").status_code, 200)
        self.college.refresh_from_db()
        self.assertEqual(self.college.parent_id, self.root.pk)

    def test_a_superuser_creates_and_deactivates_a_position(self):
        client = self.as_root()
        created = client.post(BASE + "positions/", {"code": "registrar", "name_en": "Registrar", "unit": self.college.pk}, format="json")
        self.assertEqual(created.status_code, 201, created.data)
        self.assertIs(client.post(f"{BASE}positions/{created.data['id']}/deactivate/").data["is_active"], False)
        self.assertEqual(client.post(BASE + "positions/", {"code": "registrar", "name_en": "Again"}, format="json").status_code, 400)

    def test_versions_are_created_by_a_superuser_and_activation_archives_the_current_one(self):
        client = self.as_root()
        created = client.post(BASE + "versions/", {"organisation": self.org.pk, "name_en": "2027", "effective_from": "2027-01-01"}, format="json")
        self.assertEqual((created.status_code, created.data["is_active"]), (201, False))
        self.assertEqual(self.client_for(self.clerk).post(f"{BASE}versions/{created.data['id']}/activate/", {}, format="json").status_code, 403)
        activated = client.post(f"{BASE}versions/{created.data['id']}/activate/", {}, format="json")
        self.assertEqual((activated.status_code, activated.data["is_active"]), (200, True), activated.data)
        self.version.refresh_from_db()
        self.assertFalse(self.version.is_active)


class AssignmentTests(OrganisationApiTestCase):
    def give(self, client, **extra):
        payload = {"user": self.ali.user_id, "position": self.dean.pk, "start_date": "2026-01-01", **extra}
        return client.post(BASE + "assignments/", payload, format="json")

    def test_assigning_is_the_engines_decision(self):
        self.grant_assigning(organisation_unit=self.root)
        response = self.give(self.client_for(self.clerk))
        self.assertEqual(response.status_code, 201, response.data)
        self.assertEqual(response.data["person"]["user_id"], self.ali.user_id)

    def test_a_grant_outside_the_seat_is_refused(self):
        self.grant_assigning(scope_type=Scope.Type.UNIT, organisation_unit=self.root)
        self.assertEqual(self.give(self.client_for(self.clerk)).status_code, 403)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_nobody_assigns_themselves_a_superuser_included(self):
        self.assertEqual(self.give(self.as_root(), user=self.root_user.pk).status_code, 403)

    def test_ending_and_cancelling_are_a_superusers(self):
        assignment_id = self.give(self.as_root()).data["id"]
        self.grant_assigning(organisation_unit=self.root)
        clerk = self.client_for(self.clerk)
        self.assertEqual(clerk.post(f"{BASE}assignments/{assignment_id}/end/", {}, format="json").status_code, 403)
        client = self.as_root()
        self.assertEqual(client.post(f"{BASE}assignments/{assignment_id}/cancel/", {"reason": ""}, format="json").status_code, 400)
        ended = client.post(f"{BASE}assignments/{assignment_id}/end/", {"end_date": "2026-06-30"}, format="json")
        self.assertEqual((ended.status_code, ended.data["end_date"]), (200, "2026-06-30"))
        cancelled = client.post(f"{BASE}assignments/{assignment_id}/cancel/", {"reason": "Recorded in error."}, format="json")
        self.assertEqual((cancelled.status_code, cancelled.data["is_active"]), (200, False))

    def test_bad_inputs_are_400(self):
        client = self.as_root()
        self.assertEqual(self.give(client, user=999999).status_code, 400)
        self.assertEqual(self.give(client, position=999999).status_code, 400)
        self.assertEqual(self.give(client, start_date="not-a-date").status_code, 400)
        self.assertEqual(self.give(client, assignment_type="NOPE").status_code, 400)
