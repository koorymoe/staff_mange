import datetime

from apps.authorization import engine
from apps.authorization.models import PositionRole
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import PositionKind
from apps.organisation.tests import make_organisation, make_structure_version, make_unit_type, unit

from .test_api import BASE, SETUP, AuthorizationApiTestCase

URL = f"{BASE}position-roles/"


class PositionRoleApiTests(AuthorizationApiTestCase):
    """ربط المناصب بالأدوار من الواجهة: للمدير العام فقط، ونطاقه نسبي إلى وحدة المنصب، ولا يكون عاماً."""

    def setUp(self):
        super().setUp()
        version = make_structure_version(make_organisation())
        kind = make_unit_type()
        self.college = unit(version, kind, "college", "College", "الكلية")
        self.department = unit(version, kind, "dept", "Department", "القسم", self.college)
        self.head_kind = PositionKind.objects.create(code="head", name_en="Head")
        self.head = organisation_services.create_position(code="dept-head", name_en="Head", unit=self.department, kind=self.head_kind)

    def test_only_an_active_superuser(self):
        self.assertEqual(self.client_for(self.clerk).get(URL).status_code, 403)
        refused = self.client_for(self.clerk).post(URL, {"role": self.role.pk, "scope_type": "UNIT", "position": self.head.pk}, format="json")
        self.assertEqual(refused.status_code, 403)
        self.assertFalse(PositionRole.objects.exists())

    def test_confer_on_a_position_list_deactivate_and_activate(self):
        client = self.client_for(self.root)
        created = client.post(URL, {"role": self.role.pk, "scope_type": "UNIT", "position": self.head.pk}, format="json")
        self.assertEqual(created.status_code, 201, created.content)
        row = created.json()
        self.assertEqual((row["position"]["id"], row["position"]["unit"]["id"], row["scope_type"]), (self.head.pk, self.department.pk, "UNIT"))
        self.assertEqual([item["id"] for item in client.get(URL).json()], [row["id"]])
        self.assertFalse(client.post(f"{URL}{row['id']}/deactivate/").json()["is_active"])
        self.assertTrue(client.post(f"{URL}{row['id']}/activate/").json()["is_active"])

    def test_a_kind_works_and_global_or_both_are_refused(self):
        client = self.client_for(self.root)
        self.assertEqual(client.post(URL, {"role": self.role.pk, "scope_type": "SUBTREE", "position_kind": self.head_kind.pk}, format="json").status_code, 201)
        self.assertEqual(client.post(URL, {"role": self.role.pk, "scope_type": "GLOBAL", "position": self.head.pk}, format="json").status_code, 400)
        both = {"role": self.role.pk, "scope_type": "UNIT", "position": self.head.pk, "position_kind": self.head_kind.pk}
        self.assertEqual(client.post(URL, both, format="json").status_code, 400)
        self.assertEqual(client.post(URL, {"role": self.role.pk, "scope_type": "UNIT"}, format="json").status_code, 400)

    def test_the_holder_gets_the_role_only_while_holding_and_only_in_scope(self):
        client = self.client_for(self.root)
        row = client.post(URL, {"role": self.role.pk, "scope_type": "UNIT", "position": self.head.pk}, format="json").json()
        self.assertNotIn("accounts.view_user", engine.held_codes(self.clerk))
        seated(actor=SETUP, profile=self.clerk.profile, position=self.head,
                                              organisation_unit=self.department, start_date=datetime.date(2026, 1, 1))
        self.assertIn("accounts.view_user", engine.held_codes(self.clerk))
        client.post(f"{URL}{row['id']}/deactivate/")
        self.assertNotIn("accounts.view_user", engine.held_codes(self.clerk))
