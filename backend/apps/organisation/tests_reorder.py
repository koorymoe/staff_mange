from io import StringIO

from django.core.exceptions import PermissionDenied
from django.core.management import call_command
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import User
from apps.audit.models import AuditLog

from . import services
from .structure_data import asbat
from .models import Organisation, OrganisationStructureVersion, OrganisationUnit, OrganisationUnitType
from .tests_assignments import SETUP, administrator


class ReorderTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.org = Organisation.objects.create(code="ASBAT", name_en="Asbat", name_ar="كلية الأسباط الجامعة")
        for code in ("ACADEMIC", "PRESIDENCY", "ACADEMIC_DEPT", "ADMIN_DIVISION", "ADMIN_UNIT"):
            OrganisationUnitType.objects.create(code=code, name_en=code, name_ar=code)
        self.kind = OrganisationUnitType.objects.get(code="ADMIN_UNIT")
        self.version = OrganisationStructureVersion.objects.create(organisation=self.org, name_en="V", effective_from="2026-10-10")
        self.top = self.unit("top", None)
        self.a, self.b, self.c = (self.unit(code, self.top) for code in "abc")

    def unit(self, code, parent):
        return services.create_unit(structure_version=self.version, unit_type=self.kind, parent=parent,
                                    code=code, name_en=code, name_ar=code, actor=self.root)

    def order(self):
        return list(OrganisationUnit.objects.filter(parent=self.top).order_by("sort_order", "pk").values_list("code", flat=True))

    def test_new_units_go_last_among_their_siblings(self):
        self.assertEqual(self.order(), ["a", "b", "c"])
        self.assertEqual([self.a.sort_order, self.b.sort_order, self.c.sort_order], [10, 20, 30])

    def test_reorder_moves_and_renumbers_and_is_audited(self):
        services.reorder_unit(unit=self.c, index=0, actor=self.root)
        self.assertEqual(self.order(), ["c", "a", "b"])
        self.assertEqual(sorted(OrganisationUnit.objects.filter(parent=self.top).values_list("sort_order", flat=True)), [10, 20, 30])
        self.assertTrue(AuditLog.objects.filter(changes__sort_order__new=10).exists())
        services.reorder_unit(unit=self.c, index=99, actor=self.root)
        self.assertEqual(self.order(), ["a", "b", "c"])

    def test_only_a_superuser_reorders(self):
        with self.assertRaises(PermissionDenied):
            services.reorder_unit(unit=self.c, index=0, actor=None)

    def test_moved_unit_goes_last_under_its_new_parent(self):
        services.move_unit(unit=self.a, new_parent=self.b, actor=SETUP)
        child = self.unit("d", self.b)
        self.a.refresh_from_db()
        self.assertLess(self.a.sort_order, child.sort_order)

    def test_api_reorder_and_list_order(self):
        client = APIClient()
        client.force_authenticate(self.root)
        response = client.post(f"/api/organisation/units/{self.b.pk}/reorder/", {"index": 0}, format="json")
        self.assertEqual(response.status_code, 200, response.content)
        listed = client.get("/api/organisation/units/", {"structure_version": self.version.pk}).json()
        rows = listed["results"] if isinstance(listed, dict) else listed
        self.assertEqual([row["code"] for row in rows if row["parent"] == self.top.pk], ["b", "a", "c"])


class OrderStructureCommandTests(TestCase):
    def test_orders_siblings_like_the_paper_and_is_idempotent(self):
        administrator("root")
        org = Organisation.objects.create(code="ASBAT", name_en="Asbat", name_ar="كلية الأسباط الجامعة")
        for code in ("ACADEMIC", "PRESIDENCY", "ACADEMIC_DEPT", "ADMIN_DIVISION", "ADMIN_UNIT"):
            OrganisationUnitType.objects.create(code=code, name_en=code, name_ar=code)
        call_command("load_structure", "asbat", "--apply", "--actor", "root", stdout=StringIO())
        version = OrganisationStructureVersion.objects.get(organisation=org)
        dean = OrganisationUnit.objects.get(structure_version=version, code="ASBAT-DEAN")
        sci = OrganisationUnit.objects.get(structure_version=version, code="ASBAT-SCI")
        services.reorder_unit(unit=sci, index=0, actor=User.objects.get(username="root"))
        call_command("order_structure", "asbat", "--structure-version", str(version.pk), "--apply", "--actor", "root", stdout=StringIO())
        codes = list(OrganisationUnit.objects.filter(parent=dean).order_by("sort_order", "pk").values_list("code", flat=True))
        expected = [node["code"] for node in asbat.TREE["children"][0]["children"]]
        self.assertEqual(codes, expected)
        out = StringIO()
        call_command("order_structure", "asbat", "--structure-version", str(version.pk), "--dry-run", stdout=out)
        self.assertIn("مطابق", out.getvalue())
