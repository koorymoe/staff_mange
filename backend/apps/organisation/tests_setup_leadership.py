from io import StringIO

from django.core.management import call_command
from django.core.management.base import CommandError
from django.test import TestCase

from apps.accounts.services.account import create_account
from apps.authorization import engine
from apps.authorization import services as authorization
from apps.authorization.models import PositionRole, Role

from . import services
from .models import OrganisationUnitType, Position, PositionKind
from .tests import make_organisation, make_structure_version
from .tests_assignments import SETUP, administrator

CODES = ("hr.view_personal_record", "organisation.view_unitmembership", "organisation.view_positionassignment")


class SetupLeadershipTests(TestCase):
    def setUp(self):
        administrator("root")
        version = make_structure_version(make_organisation())
        types = {name: OrganisationUnitType.objects.create(code=f"t{index}", name_en=name, name_ar=name)
                 for index, name in enumerate(("عمادة", "معاون", "شعبة", "وحدة", "أمانة مجلس"))}
        for index, name in enumerate(("عميد الكلية", "معاون العميد للشؤون الإدارية", "رئيس شعبة", "مسؤول وحدة")):
            PositionKind.objects.create(code=f"k{index}", name_en=name, name_ar=name, is_leadership=True)

        def add(code, name, kind, parent=None):
            return services.create_unit(structure_version=version, unit_type=types[kind], parent=parent, code=code,
                                        name_en=code, name_ar=name, actor=SETUP)

        self.dean = add("dean", "العميد", "عمادة")
        self.adm = add("adm", "معاون العميد للشؤون الإدارية", "معاون", self.dean)
        self.finance = add("fin", "شعبة الشؤون المالية", "شعبة", self.adm)
        self.salaries = add("sal", "وحدة الرواتب", "وحدة", self.finance)
        self.secretariat = add("sec", "أمانة مجلس الكلية", "أمانة مجلس", self.dean)

    def run_command(self, *args):
        out = StringIO()
        call_command("setup_leadership", *args, stdout=out)
        return out.getvalue()

    def test_it_needs_the_codes_first_and_dry_run_writes_nothing(self):
        with self.assertRaises(CommandError):
            self.run_command("--dry-run")
        self.assertFalse(Position.objects.exists())

    def test_positions_reporting_line_role_and_links(self):
        for code in CODES:
            authorization.create_permission(actor=SETUP, code=code, name_en=code)
        report = self.run_command("--dry-run")
        self.assertIn("مسؤول وحدة الرواتب", report)
        self.assertIn("أمانة مجلس الكلية", report)
        self.assertFalse(Position.objects.exists())
        self.run_command("--apply", "--actor", "root")
        seats = {position.unit_id: position for position in Position.objects.all()}
        self.assertEqual(len(seats), 4)
        self.assertNotIn(self.secretariat.pk, seats)
        self.assertEqual(seats[self.salaries.pk].name_ar, "مسؤول وحدة الرواتب")
        self.assertEqual(seats[self.salaries.pk].parent, seats[self.finance.pk])
        self.assertEqual(seats[self.finance.pk].parent, seats[self.adm.pk])
        self.assertEqual(seats[self.adm.pk].parent, seats[self.dean.pk])
        role = Role.objects.get(code="unit-head-view")
        self.assertEqual(set(role.role_permissions.values_list("permission__code", flat=True)), set(CODES))
        self.assertEqual(PositionRole.objects.filter(role=role, scope_type="SUBTREE").count(), 4)
        self.run_command("--apply", "--actor", "root")
        self.assertEqual(Position.objects.count(), 4)
        self.assertEqual(PositionRole.objects.count(), 4)

    def test_nobody_is_assigned_so_nobody_gains_anything(self):
        for code in CODES:
            authorization.create_permission(actor=SETUP, code=code, name_en=code)
        person = create_account(username="person", actor=SETUP)
        self.run_command("--apply", "--actor", "root")
        self.assertEqual(set(engine.held_codes(person)) & set(CODES), set())
        self.assertFalse(Position.objects.filter(assignments__isnull=False).exists())
