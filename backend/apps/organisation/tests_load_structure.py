from io import StringIO

from django.core.management import call_command
from django.core.management.base import CommandError
from django.test import TestCase

from .management.commands.load_structure import plan, walk
from .models import Organisation, OrganisationStructureVersion, OrganisationUnit, OrganisationUnitType
from .structure_data import asbat


class LoadStructureDryRunTests(TestCase):
    def setUp(self):
        self.organisation = Organisation.objects.create(code="ASBAT", name_en="Asbat", name_ar="كلية الأسباط الجامعة")
        for code in ("ACADEMIC", "PRESIDENCY", "ACADEMIC_DEPT", "ADMIN_DIVISION", "ADMIN_UNIT"):
            OrganisationUnitType.objects.create(code=code, name_en=code, name_ar=code)
        self.test_version = OrganisationStructureVersion.objects.create(
            organisation=self.organisation, name_en="Test", effective_from="2026-10-10")
        OrganisationUnit.objects.create(structure_version=self.test_version, unit_type=OrganisationUnitType.objects.first(),
                                        code="ASBAT-COLLEGE-TEST", name_en="Test root")

    def snapshot(self):
        return [list(model.objects.values()) for model in (OrganisationStructureVersion, OrganisationUnit, OrganisationUnitType)]

    def test_dry_run_writes_nothing_and_leaves_the_test_version_alone(self):
        before = self.snapshot()
        call_command("load_structure", "asbat", "--dry-run", stdout=StringIO())
        call_command("load_structure", "asbat", "--dry-run", stdout=StringIO())
        self.assertEqual(self.snapshot(), before)

    def test_a_mode_is_required(self):
        with self.assertRaises(CommandError):
            call_command("load_structure", "asbat", stdout=StringIO())

    def test_apply_matches_the_paper_is_idempotent_and_leaves_the_test_version_alone(self):
        from .models import Position
        from .tests_assignments import administrator

        administrator("root")
        before = list(OrganisationUnit.objects.filter(structure_version=self.test_version).values())
        total = len(list(walk(asbat.TREE)))
        for _ in range(2):
            call_command("load_structure", "asbat", "--apply", "--actor", "root", stdout=StringIO())
            version = OrganisationStructureVersion.objects.get(name_ar=asbat.VERSION["name_ar"])
            units = OrganisationUnit.objects.filter(structure_version=version)
            self.assertEqual(units.count(), total)
            self.assertEqual(Position.objects.filter(code__startswith="ASBAT-").count(), 3)
        self.assertEqual(units.get(parent=None).code, "ASBAT-COUNCIL")
        self.assertEqual(units.get(code="ASBAT-DEAN").parent.code, "ASBAT-COUNCIL")
        self.assertEqual(Position.objects.get(code="ASBAT-SCI-POS").parent.code, "ASBAT-DEAN-POS")
        self.assertFalse(version.is_active)
        self.assertEqual(list(OrganisationUnit.objects.filter(structure_version=self.test_version).values()), before)

    def test_tree_is_valid_one_root_no_cycles_no_duplicates(self):
        result = plan(asbat)
        self.assertEqual(result["errors"], [])
        nodes = list(walk(asbat.TREE))
        self.assertEqual(sum(parent is None for _, parent, *_ in nodes), 1)
        self.assertEqual(len({node["code"] for node, *_ in nodes}), len(nodes))
        self.assertTrue(all(row["state"] == "جديدة" for row in result["rows"]))

    def test_parents_follow_the_chart(self):
        parent = {node["code"]: p and p["code"] for node, p, *_ in walk(asbat.TREE)}
        self.assertEqual(parent["ASBAT-COUNCIL-SECRETARIAT"], "ASBAT-DEAN")
        self.assertEqual(parent["ASBAT-ADM-FIN-CASH"], "ASBAT-ADM-FIN")
        self.assertEqual(parent["ASBAT-SCI-CBRN"], "ASBAT-SCI")
        for code in ("ASBAT-SEC-PERMITS", "ASBAT-AUDIT", "ASBAT-FOLLOWUP", "ASBAT-WOMEN"):
            self.assertEqual(parent[code], "ASBAT-DEAN")

    def test_report_shows_order_and_open_issues(self):
        out = StringIO()
        call_command("load_structure", "asbat", "--dry-run", stdout=out)
        text = out.getvalue()
        self.assertIn("لم يُكتب أي شيء", text)
        self.assertIn("[N10]", text)
        self.assertIn(f"المجموع: {len(list(walk(asbat.TREE)))}", text)
