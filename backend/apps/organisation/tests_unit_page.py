import datetime

from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog

from . import services
from .models import Organisation, OrganisationStructureVersion, OrganisationUnit, OrganisationUnitType, Position
from .tests_assignments import SETUP, AssignmentFixture, administrator

BASE = "/api/organisation/"


class UnitPageApiTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.client = APIClient()
        self.client.force_authenticate(self.root)
        org = Organisation.objects.create(code="ORG", name_en="Org")
        kind = OrganisationUnitType.objects.create(code="UNIT", name_en="Unit")
        self.version = OrganisationStructureVersion.objects.create(organisation=org, name_en="V", effective_from="2026-10-10")
        self.top = services.create_unit(structure_version=self.version, unit_type=kind, code="top", name_en="Top", name_ar=None, actor=SETUP)
        self.leaf = services.create_unit(structure_version=self.version, unit_type=kind, parent=self.top, code="leaf",
                                         name_en="Leaf", name_ar=None, actor=SETUP)

    def test_a_leaf_unit_is_deleted_through_the_service_and_audited(self):
        response = self.client.delete(f"{BASE}units/{self.leaf.pk}/")
        self.assertEqual(response.status_code, 204, response.content)
        self.assertFalse(OrganisationUnit.objects.filter(pk=self.leaf.pk).exists())
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.DELETE).exists())

    def test_a_unit_with_children_is_refused(self):
        response = self.client.delete(f"{BASE}units/{self.top.pk}/")
        self.assertEqual(response.status_code, 400, response.content)
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.top.pk).exists())

    def test_a_position_is_deleted_and_a_non_superuser_is_refused(self):
        position = services.create_position(code="head", name_en="Head", unit=self.leaf, actor=SETUP)
        clerk = APIClient()
        clerk.force_authenticate(create_account(username="clerk", actor=SETUP))
        self.assertEqual(clerk.delete(f"{BASE}positions/{position.pk}/").status_code, 403)
        self.assertEqual(self.client.delete(f"{BASE}positions/{position.pk}/").status_code, 204)
        self.assertFalse(Position.objects.filter(pk=position.pk).exists())


class AssignmentsByUnitTests(AssignmentFixture, TestCase):
    def setUp(self):
        self.make_structure()

    def test_assignments_filter_by_unit(self):
        client = APIClient()
        client.force_authenticate(self.root_user)
        self.assign(self.ali, self.dean, datetime.date(2026, 1, 1))
        unit = self.college.pk
        filtered = client.get(f"{BASE}assignments/", {"unit": unit}).json()
        filtered = filtered["results"] if isinstance(filtered, dict) else filtered
        self.assertTrue(filtered)
        self.assertTrue(all(row["organisation_unit"]["id"] == unit for row in filtered))
