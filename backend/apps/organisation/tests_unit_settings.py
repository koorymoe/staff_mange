from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from apps.authorization import engine

from . import services
from .models import Organisation, OrganisationStructureVersion, OrganisationUnit, OrganisationUnitType
from .tests_assignments import SETUP, administrator

BASE = "/api/organisation/"


class UnitSettingsTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.client = APIClient()
        self.client.force_authenticate(self.root)
        org = Organisation.objects.create(code="ORG", name_en="Org")
        kind = OrganisationUnitType.objects.create(code="UNIT", name_en="Unit")
        version = OrganisationStructureVersion.objects.create(organisation=org, name_en="V", effective_from="2026-10-10")
        self.unit = services.create_unit(structure_version=version, unit_type=kind, code="u", name_en="U", name_ar=None, actor=SETUP)

    def patch(self, client, **changes):
        return client.patch(f"{BASE}units/{self.unit.pk}/", changes, format="json")

    def test_existing_and_new_units_need_neither_a_head_nor_an_email(self):
        self.assertFalse(self.unit.requires_head)
        self.assertFalse(self.unit.requires_official_email)
        self.assertEqual(self.unit.official_email, "")

    def test_a_unit_that_needs_a_head_still_saves_without_one(self):
        response = self.patch(self.client, requires_head=True)
        self.assertEqual(response.status_code, 200, response.content)
        self.assertTrue(response.json()["requires_head"])
        self.unit.refresh_from_db()
        self.assertTrue(self.unit.requires_head)
        self.assertFalse(self.unit.positions.exists())

    def test_the_official_email_is_optional_validated_and_clearable(self):
        self.assertEqual(self.patch(self.client, requires_official_email=True).status_code, 200)
        self.assertEqual(self.patch(self.client, official_email="not-an-email").status_code, 400)
        self.assertEqual(self.patch(self.client, official_email="hr@asbat.edu.iq").status_code, 200)
        self.unit.refresh_from_db()
        self.assertEqual(self.unit.official_email, "hr@asbat.edu.iq")
        self.assertEqual(self.patch(self.client, official_email="").status_code, 200)
        self.unit.refresh_from_db()
        self.assertEqual(self.unit.official_email, "")
        self.assertTrue(self.unit.requires_official_email)

    def test_only_a_superuser_changes_the_settings(self):
        clerk = APIClient()
        clerk.force_authenticate(create_account(username="clerk", actor=SETUP))
        self.assertEqual(self.patch(clerk, requires_head=True).status_code, 403)
        self.unit.refresh_from_db()
        self.assertFalse(self.unit.requires_head)

    def test_the_settings_grant_no_permission(self):
        clerk = create_account(username="clerk", actor=SETUP)
        before = set(engine.held_codes(clerk))
        OrganisationUnit.objects.filter(pk=self.unit.pk).update(requires_head=True, requires_official_email=True)
        self.assertEqual(set(engine.held_codes(clerk)), before)
