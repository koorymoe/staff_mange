import datetime
import pathlib
import re

from django.core.exceptions import ValidationError
from django.db import IntegrityError, transaction
from django.test import SimpleTestCase, TestCase
from django.utils import timezone

from apps.organisation import services as organisation_services
from apps.organisation.models import OrganisationUnit, PositionKind

from ..codes import BUSINESS_CODES, crud_code
from ..conditions import validate_params
from ..models import Condition, Permission, PositionRole, Role, RoleAssignment, RolePermission, Scope
from ..models.catalog import CODE_PATTERN
from .fixtures import AuthorizationFixture

D = datetime.date


class DatabaseConstraintTests(AuthorizationFixture, TestCase):

    def setUp(self):
        self.make_world()

    def refused(self, instance):
        with self.assertRaises(IntegrityError), transaction.atomic():
            instance.save()

    def test_a_permission_code_has_its_format_and_is_unique(self):
        self.refused(Permission(code="Move Unit", name_en="x"))
        self.refused(Permission(code="organisation.move_unit", name_en="again"))

    def test_a_scope_anchor_matches_its_type_and_each_scope_exists_once(self):
        self.refused(Scope(scope_type=Scope.Type.UNIT))
        self.refused(Scope(scope_type=Scope.Type.GLOBAL, organisation=self.org))
        self.refused(Scope(scope_type=Scope.Type.ORGANISATION, organisation=self.org, organisation_unit=self.college))
        Scope(scope_type=Scope.Type.SELF).save()
        self.refused(Scope(scope_type=Scope.Type.SELF))
        Scope(scope_type=Scope.Type.UNIT, organisation_unit=self.college).save()
        self.refused(Scope(scope_type=Scope.Type.UNIT, organisation_unit=self.college))

    def test_role_assignment_rules(self):
        scope = self.scope()
        base = {"profile": self.ali, "role": self.role, "scope": scope, "valid_from": D(2026, 1, 1)}
        self.refused(RoleAssignment(**base, valid_until=D(2025, 12, 31)))
        self.refused(RoleAssignment(**base, is_active=False))
        RoleAssignment(**base).save()
        self.refused(RoleAssignment(**base))
        RoleAssignment(**base, is_active=False, revoked_at=timezone.now()).save()
        RoleAssignment(**{**base, "scope": self.scope(Scope.Type.SELF)}).save()

    def test_position_role_rules(self):
        position = organisation_services.create_position(code="dean", name_en="Dean", unit=self.college)
        kind = PositionKind.objects.create(code="dean", name_en="Dean")
        self.refused(PositionRole(position=position, position_kind=kind, role=self.role))
        self.refused(PositionRole(role=self.role))
        self.refused(PositionRole(position=position, role=self.role, scope_type="GLOBAL"))
        PositionRole(position=position, role=self.role).save()
        self.refused(PositionRole(position=position, role=self.role, scope_type="SUBTREE"))
        PositionRole(position=position, role=self.role, is_active=False).save()

    def test_a_role_grants_a_permission_through_one_row(self):
        RolePermission(role=self.role, permission=self.permission).save()
        self.refused(RolePermission(role=self.role, permission=self.permission, is_active=False))


class ConditionParamsTests(SimpleTestCase):
    def test_each_type_reads_only_its_own_shape(self):
        valid = {
            "TIME_WINDOW": {"start_time": "08:00", "end_time": "14:30", "weekdays": [6, 0, 1, 2, 3]},
            "OWNERSHIP": {"field": "profile", "owner": "profile"},
            "RESOURCE_STATE": {"field": "verification_status", "allowed": ["PENDING"]},
            "ORG_RELATION": {"relation": "subtree"},
        }
        for condition_type, params in valid.items():
            with self.subTest(condition_type=condition_type):
                validate_params(condition_type, params)
        invalid = [
            ("TIME_WINDOW", {}), ("TIME_WINDOW", {"start_time": "8 o'clock"}), ("TIME_WINDOW", {"weekdays": [7]}),
            ("TIME_WINDOW", {"weekdays": [1, 1]}), ("TIME_WINDOW", {"start_date": "2026-02-01", "end_date": "2026-01-01"}),
            ("TIME_WINDOW", {"expression": "now.hour < 14"}),
            ("OWNERSHIP", {"field": "__import__('os')"}), ("OWNERSHIP", {"field": "profile", "owner": "anyone"}),
            ("RESOURCE_STATE", {"field": "status", "allowed": []}), ("RESOURCE_STATE", {"field": "status", "allowed": [{"x": 1}]}),
            ("ORG_RELATION", {"relation": "anywhere"}), ("UNKNOWN", {}), ("OWNERSHIP", "profile"),
        ]
        for condition_type, params in invalid:
            with self.subTest(condition_type=condition_type, params=params), self.assertRaises(ValidationError):
                validate_params(condition_type, params)

    def test_the_model_validates_its_params(self):
        with self.assertRaises(ValidationError):
            Condition(condition_type=Condition.Type.ORG_RELATION, params={"relation": "x"}).full_clean()


class CatalogueTests(TestCase):
    def test_business_codes_are_unique_well_formed_and_not_seeded(self):
        codes = [entry.code for entry in BUSINESS_CODES]
        self.assertEqual(len(codes), len(set(codes)))
        for code in codes:
            self.assertRegex(code, CODE_PATTERN)
        self.assertEqual((Permission.objects.count(), Role.objects.count(), RoleAssignment.objects.count()), (0, 0, 0))
        migrations = pathlib.Path(__file__).resolve().parent.parent / "migrations"
        for path in migrations.glob("0*.py"):
            self.assertIsNone(re.search(r"RunPython|RunSQL", path.read_text(encoding="utf-8")), path.name)

    def test_crud_codes_follow_djangos_naming(self):
        self.assertEqual(crud_code(OrganisationUnit, "change"), "organisation.change_organisationunit")
        with self.assertRaises(ValueError):
            crud_code(OrganisationUnit, "move")
