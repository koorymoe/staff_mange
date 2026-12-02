import datetime

from django.test import TestCase
from rest_framework.test import APIClient

from apps.authorization import services as authorization_services
from apps.authorization.codes import crud_code

from . import memberships, services
from .models import MembershipType, UnitMembership
from .tests_assignments import SETUP, AssignmentFixture

D = datetime.date
BASE = "/api/organisation/"


class PeopleVisibilityTests(AssignmentFixture, TestCase):
    """الشجرة للجميع؛ من يشغل المناصب ومن ينتمي للوحدات بنطاق الصلاحية."""

    def setUp(self):
        self.make_structure(members=False)
        self.other = services.create_unit(structure_version=self.version, unit_type=self.unit_type, parent=self.root,
                                          code="other", name_en="Other", name_ar=None, actor=SETUP)
        self.clerk_head = services.create_position(code="clerk-head", name_en="Clerk head", unit=self.other)
        # الانتماء أولاً: التكليف بالأصالة يتطلبه (البيانات نفسها، بالترتيب الصحيح).
        kind = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True)
        memberships.add_membership(actor=SETUP, profile=self.ali, organisation_unit=self.college, membership_type=kind, start_date=D(2026, 1, 1))
        memberships.add_membership(actor=SETUP, profile=self.sara, organisation_unit=self.other, membership_type=kind, start_date=D(2026, 1, 1))
        self.assign(self.ali, self.dean, D(2026, 1, 1))
        self.assign(self.sara, self.clerk_head, D(2026, 1, 1))

    def client_for(self, profile):
        client = APIClient()
        client.force_authenticate(profile.user)
        return client

    def grant(self, profile, code, scope_type, where):
        permission = authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
        role = authorization_services.create_role(actor=SETUP, code=f"r-{code.replace('.', '-')}-{where.pk}", name_en="R")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=permission)
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, organisation_unit=where)[0]
        authorization_services.assign_role(actor=SETUP, profile=profile, role=role, scope=scope)

    def ids(self, response):
        return {row["id"] for row in response.data}

    def test_a_person_sees_their_own_rows_only(self):
        client = self.client_for(self.omar)
        self.assertEqual(client.get(BASE + "assignments/").data, [])
        self.assertEqual(client.get(BASE + "memberships/").data, [])
        mine = self.client_for(self.ali)
        self.assertEqual({row["person"]["user_id"] for row in mine.get(BASE + "assignments/").data}, {self.ali.user_id})
        self.assertEqual({row["person"]["user_id"] for row in mine.get(BASE + "memberships/").data}, {self.ali.user_id})

    def test_a_unit_grant_shows_that_units_people_only(self):
        self.grant(self.omar, crud_code(UnitMembership, "view"), "UNIT", self.other)
        rows = self.client_for(self.omar).get(BASE + "memberships/").data
        self.assertEqual({row["organisation_unit"]["id"] for row in rows}, {self.other.pk})
        self.assertEqual(self.client_for(self.omar).get(BASE + "assignments/").data, [])

    def test_assignment_codes_scope_the_holders_shown_on_positions(self):
        self.grant(self.omar, "organisation.view_positionassignment", "UNIT", self.other)
        positions = {row["id"]: row for row in self.client_for(self.omar).get(BASE + "positions/").data}
        self.assertEqual([holder["user_id"] for holder in positions[self.clerk_head.pk]["holders"]], [self.sara.user_id])
        self.assertEqual(positions[self.dean.pk]["holders"], [])

    def test_the_superuser_sees_everyone(self):
        client = APIClient()
        client.force_authenticate(self.root_user)
        self.assertEqual(len(client.get(BASE + "assignments/").data), 2)
        self.assertEqual(len(client.get(BASE + "memberships/").data), 2)
