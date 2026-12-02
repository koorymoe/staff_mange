import datetime
from io import StringIO

from django.core.management import call_command
from django.core.management.base import CommandError
from django.test import TestCase
from rest_framework.test import APIClient

from apps.authorization import services as authorization_services
from apps.authorization.models import Permission

from . import services
from .models import MembershipType, UnitMembership
from .tests_assignments import SETUP, AssignmentFixture

BASE = "/api/organisation/"
MANAGE = "organisation.manage_unitmembership"
SETTINGS = "organisation.change_unit_settings"


class DelegationTests(AssignmentFixture, TestCase):
    """إدارة الانتماءات وإعدادات الوحدة تُفوَّض برمزيهما وبنطاقهما فقط، ولا تفتح غيرهما."""

    def setUp(self):
        self.make_structure()
        self.other = services.create_unit(structure_version=self.version, unit_type=self.unit_type, parent=self.root,
                                          code="other", name_en="Other", name_ar=None, actor=SETUP)
        self.kind = MembershipType.objects.create(code="extra", name_en="Additional")
        self.client = APIClient()
        self.client.force_authenticate(self.omar.user)

    def grant(self, code, where, scope_type="UNIT"):
        permission = authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
        role = authorization_services.create_role(actor=SETUP, code=code.replace(".", "-"), name_en="R")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=permission)
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, organisation_unit=where)[0]
        authorization_services.assign_role(actor=SETUP, profile=self.omar, role=role, scope=scope)

    def add(self, unit):
        return self.client.post(BASE + "memberships/", {"user": self.ali.user_id, "organisation_unit": unit.pk,
                                                        "membership_type": self.kind.pk, "start_date": "2026-01-01"}, format="json")

    def test_without_the_code_nothing_is_managed(self):
        self.assertEqual(self.add(self.college).status_code, 403)
        self.assertEqual(self.client.patch(f"{BASE}units/{self.college.pk}/", {"requires_head": True}, format="json").status_code, 403)

    def test_membership_management_stays_in_its_scope(self):
        self.grant(MANAGE, self.college)
        added = self.add(self.college)
        self.assertEqual(added.status_code, 201, added.content)
        self.assertEqual(self.add(self.other).status_code, 403)
        ended = self.client.post(f"{BASE}memberships/{added.json()['id']}/end/", {"end_date": "2026-06-30"}, format="json")
        self.assertEqual(ended.status_code, 200, ended.content)
        elsewhere = UnitMembership.objects.create(profile=self.sara, organisation_unit=self.other, membership_type=self.kind,
                                                  start_date=datetime.date(2026, 1, 1))
        self.assertIn(self.client.post(f"{BASE}memberships/{elsewhere.pk}/cancel/", {"reason": "x"}, format="json").status_code, (403, 404))

    def test_settings_are_delegated_but_not_the_name_or_type(self):
        self.grant(SETTINGS, self.college)
        url = f"{BASE}units/{self.college.pk}/"
        self.assertEqual(self.client.patch(url, {"requires_head": True, "official_email": "c@x.iq"}, format="json").status_code, 200)
        self.college.refresh_from_db()
        self.assertTrue(self.college.requires_head)
        self.assertEqual(self.client.patch(url, {"name_en": "Renamed"}, format="json").status_code, 403)
        self.assertEqual(self.client.patch(url, {"requires_head": False, "name_en": "Renamed"}, format="json").status_code, 403)
        self.assertEqual(self.client.patch(f"{BASE}units/{self.other.pk}/", {"requires_head": True}, format="json").status_code, 403)


class AddPermissionCodesTests(TestCase):
    def test_creates_only_the_named_catalogue_codes_and_grants_nothing(self):
        from .tests_assignments import administrator

        administrator("root")
        before = Permission.objects.count()
        call_command("add_permission_codes", "organisation.view_unitmembership", "--dry-run", stdout=StringIO())
        self.assertEqual(Permission.objects.count(), before)
        call_command("add_permission_codes", "organisation.view_unitmembership", MANAGE, "--actor", "root", stdout=StringIO())
        self.assertEqual(Permission.objects.count(), before + 2)
        call_command("add_permission_codes", MANAGE, "--actor", "root", stdout=StringIO())
        self.assertEqual(Permission.objects.count(), before + 2)
        self.assertFalse(Permission.objects.get(code=MANAGE).role_permissions.exists())
        with self.assertRaises(CommandError):
            call_command("add_permission_codes", "organisation.not_a_code", stdout=StringIO())
