import datetime

from apps.authorization import services as authorization_services
from apps.hr import codes
from apps.organisation import memberships
from apps.organisation import services as organisation_services
from apps.organisation.models import MembershipType
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit
from core.system_actor import system_actor

from .test_personal_record import HrFixture

SETUP = system_actor("test setup")
D = datetime.date
STAFF = "/api/hr/staff/"


class HrScopeTests(HrFixture):
    """صلاحية الموارد البشرية بنطاق وحدة تصل إلى موظفي تلك الوحدة فقط، عبر انتماءاتهم الفعّالة."""

    def setUp(self):
        super().setUp()
        organisation = make_organisation()
        version = make_structure_version(organisation)
        kind = make_unit_type()
        self.root = unit(version, kind, "root", "Root", "الجذر")
        self.finance = unit(version, kind, "finance", "Finance", "المالية", self.root)
        self.salaries = unit(version, kind, "salaries", "Salaries", "الرواتب", self.finance)
        self.it = unit(version, kind, "it", "IT", "التقنيات", self.root)
        organisation_services.activate_structure_version(version=version, actor=SETUP)
        self.primary = MembershipType.objects.create(code="primary", name_en="Primary", is_primary=True, allows_multiple=False)
        self.extra = MembershipType.objects.create(code="extra", name_en="Additional")

    def belong(self, user, where, kind=None, start=D(2026, 1, 1), end=None):
        return memberships.add_membership(actor=SETUP, profile=user.profile, organisation_unit=where,
                                          membership_type=kind or self.primary, start_date=start, end_date=end)

    def grant_in(self, account, code, scope_type, where):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"scoped-{self.roles}", name_en="Scoped")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.permissions[code])
        scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, organisation_unit=where)[0]
        authorization_services.assign_role(actor=SETUP, profile=account.profile, role=role, scope=scope)

    def listed(self, account):
        rows = self.client_for(account).get(STAFF).data
        rows = rows["results"] if isinstance(rows, dict) else rows
        return {row["id"] for row in rows}

    def test_a_unit_grant_reaches_only_that_units_members(self):
        self.belong(self.employee, self.finance)
        self.belong(self.teacher, self.it)
        self.grant_in(self.stranger, codes.VIEW_RECORD, "UNIT", self.finance)
        self.assertEqual(self.listed(self.stranger), {self.employee.pk})
        client = self.client_for(self.stranger)
        self.assertEqual(client.get(f"{STAFF}{self.employee.pk}/record/").status_code, 200)
        self.assertEqual(client.get(f"{STAFF}{self.teacher.pk}/record/").status_code, 404)

    def test_unit_does_not_reach_below_but_subtree_does(self):
        self.belong(self.employee, self.salaries)
        self.grant_in(self.stranger, codes.VIEW_RECORD, "UNIT", self.finance)
        self.assertEqual(self.listed(self.stranger), set())
        self.grant_in(self.stranger, codes.VIEW_RECORD, "SUBTREE", self.finance)
        self.assertEqual(self.listed(self.stranger), {self.employee.pk})

    def test_an_additional_membership_counts_and_an_ended_one_does_not(self):
        self.belong(self.employee, self.it)
        self.belong(self.employee, self.finance, kind=self.extra)
        self.belong(self.teacher, self.finance, kind=self.extra, start=D(2025, 1, 1), end=D(2025, 12, 31))
        self.grant_in(self.stranger, codes.VIEW_RECORD, "UNIT", self.finance)
        self.assertEqual(self.listed(self.stranger), {self.employee.pk})

    def test_viewing_in_scope_does_not_mean_editing(self):
        self.belong(self.employee, self.finance)
        self.grant_in(self.stranger, codes.VIEW_RECORD, "UNIT", self.finance)
        response = self.client_for(self.stranger).get(f"{STAFF}{self.employee.pk}/record/")
        self.assertFalse(response.data["can_edit"])
        self.assertEqual(self.client_for(self.stranger).put(f"{STAFF}{self.employee.pk}/record/", {"first_name_ar": "س"}, format="json").status_code, 403)

    def test_a_global_grant_and_a_member_without_memberships(self):
        self.assertIn(self.employee.pk, self.listed(self.hr_viewer))
        self.grant_in(self.stranger, codes.VIEW_RECORD, "UNIT", self.finance)
        self.assertNotIn(self.employee.pk, self.listed(self.stranger))

    def test_membership_alone_grants_nothing(self):
        self.belong(self.stranger, self.finance)
        self.belong(self.employee, self.finance)
        self.assertEqual(self.client_for(self.stranger).get(STAFF).status_code, 403)
