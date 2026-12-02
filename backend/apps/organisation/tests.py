import datetime
import signal
import threading
import time
from contextlib import contextmanager
from unittest import mock

from django.contrib import admin
from django.contrib.admin.models import ADDITION, CHANGE, LogEntry
from django.contrib.auth import get_user_model
from django.contrib.auth.models import Permission
from django.contrib.contenttypes.models import ContentType
from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import IntegrityError, connection, connections, transaction
from django.db.models import ProtectedError
from django.test import Client, TestCase, TransactionTestCase
from django.urls import reverse
from django.utils import translation

from apps.audit.models import AuditLog
from core.system_actor import system_actor
from . import services
from .models.unit import ancestor_chain
from .models import (
    Organisation,
    OrganisationStructureVersion,
    OrganisationUnit,
    OrganisationUnitType,
    Position,
    PositionKind,
)

User = get_user_model()


def make_profile(username):
    user = User.objects.create_user(username=username, password="pass12345")
    # apps.profile.signals.create_profile() already created this via
    # post_save on the line above — a further Profile.objects.create()
    # here would collide with it (duplicate PK/OneToOne).
    return user.profile


def make_organisation(code="alasbat"):
    return Organisation.objects.create(name_en="Alasbat", name_ar="الأسباط", code=code)


def make_structure_version(organisation, *, is_active=True, effective_from=None, code_suffix="v1"):
    return OrganisationStructureVersion.objects.create(
        organisation=organisation,
        name_en=f"Structure {code_suffix}",
        name_ar=f"هيكل {code_suffix}",
        effective_from=effective_from or datetime.date(2026, 1, 1),
        is_active=is_active,
    )


def make_unit_type(code="department"):
    return OrganisationUnitType.objects.create(code=code, name_en=code.title(), name_ar=code)


def make_position(code="head_of_department", is_leadership=True):
    return Position.objects.create(
        code=code, name_en=code.replace("_", " ").title(), name_ar=code, is_leadership=is_leadership
    )


# Moves are authorized (services.move_unit()): tests of the tree's own rules move as an explicit system operation;
# tests of a person's move create the code (in the test database only) and, for a non-superuser, a grant of it
SYSTEM = system_actor("organisation tests")


def make_move_unit_code():
    from apps.authorization import services as authorization_services

    return authorization_services.create_permission(actor=SYSTEM, code=services.MOVE_UNIT, name_en="Move a unit")


def grant_moves(user, organisation):
    from apps.authorization import services as authorization_services

    permission = make_move_unit_code()
    role = authorization_services.create_role(actor=SYSTEM, code="unit-mover", name_en="Unit mover")
    authorization_services.grant_role_permission(actor=SYSTEM, role=role, permission=permission)
    scope, _created = authorization_services.get_or_create_scope(actor=SYSTEM, scope_type="ORGANISATION", organisation=organisation)
    authorization_services.assign_role(actor=SYSTEM, profile=user.profile, role=role, scope=scope)


class OrganisationTests(TestCase):
    def test_create_organisation(self):
        org = make_organisation()
        self.assertTrue(org.is_active)
        with translation.override("en"):
            self.assertEqual(str(org), "Alasbat")


class StructureVersionTests(TestCase):
    def setUp(self):
        self.org = make_organisation()

    def test_create_structure_version(self):
        version = make_structure_version(self.org)
        self.assertTrue(version.is_active)
        self.assertIsNone(version.effective_to)

    def test_only_one_active_version_per_organisation_at_db_level(self):
        make_structure_version(self.org, is_active=True, code_suffix="v1")
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                make_structure_version(self.org, is_active=True, code_suffix="v2")

    def test_active_version_cannot_have_effective_to_set(self):
        version = OrganisationStructureVersion(
            organisation=self.org,
            name_en="Bad",
            name_ar="سيئ",
            effective_from=datetime.date(2026, 1, 1),
            effective_to=datetime.date(2026, 6, 1),
            is_active=True,
        )
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                version.save()

    def test_activate_structure_version_archives_previous_one(self):
        old = make_structure_version(self.org, is_active=True, code_suffix="v1")
        new = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )
        services.activate_structure_version(actor=system_actor("test setup"), version=new, effective_from=datetime.date(2027, 1, 1))

        old.refresh_from_db()
        new.refresh_from_db()
        self.assertFalse(old.is_active)
        self.assertEqual(old.effective_to, datetime.date(2027, 1, 1))
        self.assertTrue(new.is_active)

    def test_structure_version_cannot_be_deleted_while_units_reference_it(self):
        version = make_structure_version(self.org)
        unit_type = make_unit_type()
        OrganisationUnit.objects.create(
            structure_version=version, unit_type=unit_type, name_en="Root", name_ar="جذر", code="root"
        )
        with self.assertRaises(ProtectedError):
            version.delete()


class UnitHierarchyTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()

    def _unit(self, code, parent=None, structure_version=None):
        return OrganisationUnit.objects.create(
            structure_version=structure_version or self.version,
            unit_type=self.unit_type,
            parent=parent,
            name_en=code.title(),
            name_ar=code,
            code=code,
        )

    def test_root_unit_has_no_parent(self):
        root = self._unit("dean")
        self.assertIsNone(root.parent)

    def test_only_one_root_per_structure_version_at_db_level(self):
        self._unit("dean")
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                self._unit("dean2")

    def test_second_root_allowed_in_a_different_structure_version(self):
        self._unit("dean")
        other_version = make_structure_version(self.org, is_active=False, code_suffix="v2")
        other_root = self._unit("dean2", structure_version=other_version)
        self.assertIsNone(other_root.parent)

    def test_parent_child_relationship(self):
        root = self._unit("dean")
        dept = self._unit("cs_dept", parent=root)
        self.assertEqual(dept.parent, root)
        self.assertIn(dept, root.children.all())

    def test_multiple_children_same_parent_allowed(self):
        root = self._unit("dean")
        a = self._unit("dept_a", parent=root)
        b = self._unit("dept_b", parent=root)
        self.assertCountEqual(root.children.all(), [a, b])

    def test_unit_cannot_be_its_own_parent(self):
        root = self._unit("dean")
        root.parent = root
        with self.assertRaises(ValidationError):
            root.full_clean()

    def test_cycle_of_depth_two_is_rejected(self):
        root = self._unit("dean")
        child = self._unit("cs_dept", parent=root)
        root.parent = child
        with self.assertRaises(ValidationError):
            root.full_clean()

    def test_cycle_of_greater_depth_is_rejected(self):
        root = self._unit("dean")
        dept = self._unit("cs_dept", parent=root)
        division = self._unit("programming_division", parent=dept)
        root.parent = division
        with self.assertRaises(ValidationError):
            root.full_clean()

    def test_parent_must_belong_to_same_structure_version(self):
        root = self._unit("dean")
        other_version = make_structure_version(self.org, is_active=False, code_suffix="v2")
        unit = OrganisationUnit(
            structure_version=other_version,
            unit_type=self.unit_type,
            parent=root,
            name_en="Cross version",
            name_ar="عبر النسخ",
            code="cross",
        )
        with self.assertRaises(ValidationError):
            unit.full_clean()

    def test_unit_type_is_admin_managed_not_hardcoded(self):
        custom_type = OrganisationUnitType.objects.create(
            code="research_center", name_en="Research Center", name_ar="مركز بحثي"
        )
        unit = self._unit("rc")
        unit.unit_type = custom_type
        unit.save()
        self.assertEqual(unit.unit_type.code, "research_center")


class UnitServicesTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.actor = User.objects.create_user(username="admin1", password="pass12345")
        grant_moves(self.actor, self.org)

    def test_create_unit_records_audit_event(self):
        unit = services.create_unit(
            structure_version=self.version,
            unit_type=self.unit_type,
            name_en="Dean",
            name_ar="عمادة",
            code="dean",
            actor=self.actor,
        )
        self.assertTrue(
            AuditLog.objects.filter(actor=self.actor, action=AuditLog.Action.CREATE).exists()
        )
        self.assertEqual(unit.name_en, "Dean")

    def test_move_unit_updates_parent_and_records_audit(self):
        root = services.create_unit(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Dean", name_ar="عمادة", code="dean", actor=self.actor,
        )
        other_root_child = services.create_unit(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Deputy", name_ar="معاونية", code="deputy", parent=root, actor=self.actor,
        )
        dept = services.create_unit(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="CS Dept", name_ar="قسم الحاسوب", code="cs", parent=root, actor=self.actor,
        )
        moved = services.move_unit(unit=dept, new_parent=other_root_child, actor=self.actor)
        self.assertEqual(moved.parent, other_root_child)
        self.assertTrue(
            AuditLog.objects.filter(actor=self.actor, action=AuditLog.Action.UPDATE).exists()
        )

    def test_move_unit_rejects_cycle(self):
        root = services.create_unit(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Dean", name_ar="عمادة", code="dean", actor=self.actor,
        )
        dept = services.create_unit(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="CS Dept", name_ar="قسم الحاسوب", code="cs", parent=root, actor=self.actor,
        )
        with self.assertRaises(ValidationError):
            services.move_unit(unit=root, new_parent=dept, actor=self.actor)

    def test_deactivate_unit_does_not_delete_it(self):
        unit = services.create_unit(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Dean", name_ar="عمادة", code="dean", actor=self.actor,
        )
        services.deactivate_unit(unit=unit, actor=self.actor)
        unit.refresh_from_db()
        self.assertFalse(unit.is_active)
        self.assertTrue(OrganisationUnit.objects.filter(pk=unit.pk).exists())


class PredecessorSuccessorTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.old_version = make_structure_version(self.org, is_active=False, code_suffix="v1")
        self.new_version = make_structure_version(
            self.org, is_active=True, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )

    def test_unit_can_link_to_predecessor_in_older_version(self):
        old_dept = OrganisationUnit.objects.create(
            structure_version=self.old_version, unit_type=self.unit_type,
            name_en="CS Dept (old)", name_ar="قسم الحاسوب", code="cs",
        )
        new_dept = OrganisationUnit.objects.create(
            structure_version=self.new_version, unit_type=self.unit_type,
            name_en="CS Dept (new)", name_ar="قسم الحاسوب", code="cs", predecessor=old_dept,
        )
        self.assertEqual(new_dept.predecessor, old_dept)
        self.assertIn(new_dept, old_dept.successors.all())

    def test_predecessor_in_same_structure_version_is_rejected(self):
        a = OrganisationUnit.objects.create(
            structure_version=self.new_version, unit_type=self.unit_type,
            name_en="A", name_ar="أ", code="a",
        )
        b = OrganisationUnit(
            structure_version=self.new_version, unit_type=self.unit_type,
            name_en="B", name_ar="ب", code="b", predecessor=a,
        )
        with self.assertRaises(ValidationError):
            b.full_clean()

    def test_unit_cannot_be_its_own_predecessor(self):
        unit = OrganisationUnit.objects.create(
            structure_version=self.new_version, unit_type=self.unit_type,
            name_en="A", name_ar="أ", code="a",
        )
        unit.predecessor = unit
        with self.assertRaises(ValidationError):
            unit.full_clean()


class PositionTests(TestCase):
    def test_create_position_with_leadership_flag(self):
        position = make_position(code="dean", is_leadership=True)
        self.assertTrue(position.is_leadership)

    def test_general_position_needs_no_unit_kind_or_parent(self):
        position = make_position()
        position.full_clean()
        self.assertIsNone(position.unit)
        self.assertIsNone(position.kind)
        self.assertIsNone(position.parent)


def make_position_kind(code="dean", is_leadership=True):
    return PositionKind.objects.create(
        code=code, name_en=code.replace("_", " ").title(), name_ar=code, is_leadership=is_leadership
    )


class PositionKindTests(TestCase):
    def test_create_position_kind(self):
        kind = make_position_kind(code="department_head")
        self.assertTrue(kind.is_active)
        self.assertTrue(kind.is_leadership)
        with translation.override("en"):
            self.assertEqual(str(kind), "Department Head")

    def test_code_is_unique(self):
        make_position_kind(code="dean")
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                make_position_kind(code="dean")

    def test_name_is_translated(self):
        kind = PositionKind.objects.create(code="secretary", name_en="Secretary", name_ar="سكرتير")
        with translation.override("ar"):
            self.assertEqual(kind.name, "سكرتير")
        with translation.override("en"):
            self.assertEqual(kind.name, "Secretary")

    def test_kind_in_use_cannot_be_deleted(self):
        kind = make_position_kind()
        Position.objects.create(code="dean-a", name_en="Dean A", name_ar="عميد", kind=kind)
        with self.assertRaises(ProtectedError):
            kind.delete()


class PositionTreeTests(TestCase):
    """Position.unit ("where") and Position.parent ("reports to whom") — a tree independent of OrganisationUnit.parent."""

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.college = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="College", name_ar="كلية", code="college",
        )
        self.department = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type, parent=self.college,
            name_en="CS Dept", name_ar="قسم الحاسوب", code="cs",
        )
        self.dean_kind = make_position_kind(code="dean")
        self.head_kind = make_position_kind(code="department_head")
        self.actor = User.objects.create_user(username="tree_actor", password="pass12345")
        self.dean = services.create_position(
            kind=self.dean_kind, unit=self.college, code="dean-college", name_en="Dean", name_ar="عميد",
        )

    def test_create_position_with_kind_and_unit(self):
        self.assertEqual(self.dean.kind, self.dean_kind)
        self.assertEqual(self.dean.unit, self.college)
        self.assertIn(self.dean, self.college.positions.all())
        self.assertIn(self.dean, self.dean_kind.positions.all())

    def test_create_position_is_audited(self):
        position = services.create_position(
            kind=self.head_kind, unit=self.department, code="head-cs",
            name_en="Head", name_ar="رئيس", actor=self.actor,
        )
        ct = ContentType.objects.get_for_model(Position)
        self.assertTrue(
            AuditLog.objects.filter(
                target_content_type=ct, target_object_id=str(position.pk),
                action=AuditLog.Action.CREATE, actor=self.actor,
            ).exists()
        )

    def test_parent_may_sit_in_a_different_unit(self):
        head = services.create_position(
            kind=self.head_kind, unit=self.department, parent=self.dean,
            code="head-cs", name_en="Head", name_ar="رئيس",
        )
        self.assertEqual(head.parent, self.dean)
        self.assertIn(head, self.dean.children.all())
        # The position tree is independent of the unit tree: the dean's unit is not head's unit.
        self.assertNotEqual(head.unit, self.dean.unit)

    def test_position_cannot_be_its_own_parent(self):
        self.dean.parent = self.dean
        with self.assertRaises(ValidationError) as ctx:
            self.dean.full_clean()
        self.assertIn("parent", ctx.exception.message_dict)

    def test_self_parent_blocked_by_database_constraint(self):
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                Position.objects.filter(pk=self.dean.pk).update(parent_id=self.dean.pk)

    def test_cycle_is_rejected(self):
        head = services.create_position(
            kind=self.head_kind, unit=self.department, parent=self.dean,
            code="head-cs", name_en="Head", name_ar="رئيس",
        )
        self.dean.parent = head
        with self.assertRaises(ValidationError):
            services.update_position(position=self.dean)
        self.dean.refresh_from_db()
        self.assertIsNone(self.dean.parent)

    def test_parent_in_another_structure_version_is_rejected(self):
        other_version = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )
        other_unit = OrganisationUnit.objects.create(
            structure_version=other_version, unit_type=self.unit_type,
            name_en="New College", name_ar="كلية جديدة", code="college",
        )
        with self.assertRaises(ValidationError):
            services.create_position(
                unit=other_unit, parent=self.dean, code="head-v2", name_en="Head", name_ar="رئيس",
            )

    def test_active_position_cannot_be_placed_under_inactive_unit(self):
        services.deactivate_unit(unit=self.department)
        with self.assertRaises(ValidationError):
            services.create_position(unit=self.department, code="head-cs", name_en="Head", name_ar="رئيس")

    def test_active_position_cannot_be_placed_in_archived_structure_version(self):
        new_version = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )
        services.activate_structure_version(actor=system_actor("test setup"), version=new_version, effective_from=datetime.date(2027, 1, 1))
        with self.assertRaises(ValidationError):
            services.create_position(unit=self.college, code="dean-2", name_en="Dean 2", name_ar="عميد ٢")

    def test_no_stored_level_or_root_fields(self):
        field_names = {field.name for field in Position._meta.get_fields()}
        self.assertTrue({"kind", "unit", "parent", "authority_rank", "sort_order"} <= field_names)
        self.assertFalse({"level", "is_root", "depth"} & field_names)


class PositionAdminTests(TestCase):
    def setUp(self):
        self.superuser = User.objects.create_superuser(username="pos_admin_su", password="pass12345")
        self.client = Client()
        self.client.force_login(self.superuser)
        self.kind = make_position_kind()

    def test_position_kind_and_position_are_registered(self):
        self.assertIn(PositionKind, admin.site._registry)
        self.assertIn(Position, admin.site._registry)

    def test_admin_pages_render(self):
        position = Position.objects.create(code="dean-x", name_en="Dean X", name_ar="عميد", kind=self.kind)
        for url in (
            reverse("admin:organisation_positionkind_changelist"),
            reverse("admin:organisation_positionkind_add"),
            reverse("admin:organisation_positionkind_change", args=[self.kind.pk]),
            reverse("admin:organisation_position_changelist"),
            reverse("admin:organisation_position_add"),
            reverse("admin:organisation_position_change", args=[position.pk]),
        ):
            with self.subTest(url=url):
                self.assertEqual(self.client.get(url).status_code, 200)

    def test_admin_rejects_self_parent(self):
        position = Position.objects.create(code="dean-x", name_en="Dean X", name_ar="عميد", kind=self.kind)
        url = reverse("admin:organisation_position_change", args=[position.pk])
        response = self.client.post(url, data={
            "code": position.code, "name_en": position.name_en, "name_ar": position.name_ar,
            "kind": str(self.kind.pk), "parent": str(position.pk),
            "authority_rank": "0", "sort_order": "0", "is_active": "on",
        })
        self.assertEqual(response.status_code, 200)  # form re-rendered with an error, not a redirect
        position.refresh_from_db()
        self.assertIsNone(position.parent)


class ArchivedStructureVersionTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.position = make_position()
        self.profile = make_profile("sara")
        self.old_version = make_structure_version(self.org, is_active=False, code_suffix="v1")
        self.old_unit = OrganisationUnit.objects.create(
            structure_version=self.old_version, unit_type=self.unit_type,
            name_en="Old CS Dept", name_ar="قسم الحاسوب القديم", code="cs",
        )

    def test_archived_units_are_not_deleted_or_lost(self):
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.old_unit.pk).exists())
        self.assertFalse(self.old_unit.structure_version.is_active)

    def test_organisation_unit_delete_is_protected_when_it_has_children(self):
        child = OrganisationUnit.objects.create(
            structure_version=self.old_version, unit_type=self.unit_type,
            parent=self.old_unit, name_en="Child", name_ar="ابن", code="child",
        )
        with self.assertRaises(ProtectedError):
            self.old_unit.delete()
        self.assertTrue(OrganisationUnit.objects.filter(pk=child.pk).exists())


class ConcurrencySafetyTests(TestCase):
    """
    Full multi-threaded race testing isn't practical inside Django's
    transaction-wrapped TestCase, but the DB constraints that make
    concurrent writes safe (rather than the app-level clean() checks) are
    exercised directly here, bypassing services/clean() entirely.
    """

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.unit = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="CS Dept", name_ar="قسم الحاسوب", code="cs",
        )
        self.position = make_position()
        self.profile = make_profile("ahmad")
        self.other_profile = make_profile("ali")

    def test_db_constraint_alone_rejects_second_root_in_same_structure_version(self):
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                OrganisationUnit.objects.create(
                    structure_version=self.version, unit_type=self.unit_type,
                    name_en="Second Root", name_ar="جذر ثانٍ", code="root2",
                )


# ---------------------------------------------------------------------------
# Security hardening tests (F1, F2, F3, F4, F5, F6, F8, F9)
# ---------------------------------------------------------------------------


class SelfParentDatabaseConstraintTests(TestCase):
    """
    Self-parenting is now rejected at the DATABASE level too, not just in
    clean() — proven here by bypassing clean() entirely via QuerySet.update()
    (see README §7 on why .update()/bulk/raw SQL must never be used for
    these fields, and why this specific rule got a real CheckConstraint).
    """

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.unit = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Unit", name_ar="وحدة", code="u1",
        )

    def test_self_parent_via_bare_update_is_rejected_by_db_constraint(self):
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                OrganisationUnit.objects.filter(pk=self.unit.pk).update(parent_id=self.unit.pk)

    def test_self_predecessor_via_bare_update_is_rejected_by_db_constraint(self):
        with self.assertRaises(IntegrityError):
            with transaction.atomic():
                OrganisationUnit.objects.filter(pk=self.unit.pk).update(predecessor_id=self.unit.pk)


class ArchivedStructureVersionImmutabilityTests(TestCase):
    """F1 — nothing may edit/move/deactivate a unit, or edit a structure
    version, once that version has actually been archived."""

    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.old_version = make_structure_version(self.org, is_active=True, code_suffix="old")
        self.old_root = OrganisationUnit.objects.create(
            structure_version=self.old_version, unit_type=self.unit_type,
            name_en="Old Root", name_ar="جذر قديم", code="old_root",
        )
        self.old_child = OrganisationUnit.objects.create(
            structure_version=self.old_version, unit_type=self.unit_type, parent=self.old_root,
            name_en="Old Child", name_ar="ابن قديم", code="old_child",
        )
        self.new_version = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="new"
        )
        services.activate_structure_version(actor=system_actor("test setup"), version=self.new_version, effective_from=datetime.date(2027, 1, 1))
        self.old_version.refresh_from_db()

    def test_activation_archived_the_old_version(self):
        self.assertFalse(self.old_version.is_active)
        self.assertEqual(self.old_version.effective_to, datetime.date(2027, 1, 1))

    def test_cannot_edit_unit_in_archived_version(self):
        fresh = OrganisationUnit.objects.get(pk=self.old_root.pk)
        fresh.name_en = "Renamed"
        with self.assertRaises(ValidationError):
            services.update_unit(unit=fresh)

    def test_cannot_move_unit_in_archived_version(self):
        fresh = OrganisationUnit.objects.get(pk=self.old_child.pk)
        with self.assertRaises(ValidationError):
            services.move_unit(unit=fresh, new_parent=self.old_root, actor=SYSTEM)

    def test_cannot_deactivate_unit_in_archived_version(self):
        fresh = OrganisationUnit.objects.get(pk=self.old_root.pk)
        with self.assertRaises(ValidationError):
            services.deactivate_unit(unit=fresh)

    def test_cannot_edit_archived_structure_version_fields(self):
        self.old_version.name_en = "TAMPERED"
        with self.assertRaises(ValidationError):
            self.old_version.full_clean()

    def test_cannot_reactivate_archived_structure_version_directly(self):
        self.old_version.is_active = True
        with self.assertRaises(ValidationError):
            self.old_version.full_clean()

    def test_draft_not_yet_activated_version_stays_freely_editable(self):
        draft = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2028, 1, 1), code_suffix="draft"
        )
        draft.name_en = "Renamed draft"
        draft.full_clean()
        draft.save()
        self.assertEqual(draft.name_en, "Renamed draft")


class AncestorInactiveConsistencyTests(TestCase):
    """F4 — an active unit/assignment can never be newly placed under an
    inactive one (checked up the whole ancestor chain), but deactivating a
    parent never auto-cascades to its existing children."""

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.parent_unit = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Parent", name_ar="أب", code="parent",
        )
        self.child_unit = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type, parent=self.parent_unit,
            name_en="Child", name_ar="ابن", code="child",
        )
        services.deactivate_unit(unit=self.parent_unit)
        self.child_unit.refresh_from_db()
        self.position = make_position()
        self.profile = make_profile("ancestor_test_user")

    def test_deactivating_parent_does_not_cascade_to_existing_child(self):
        self.assertTrue(self.child_unit.is_active)

    def test_cannot_create_unit_under_active_child_of_inactive_grandparent(self):
        # child_unit itself is active, but ITS parent is inactive — the
        # whole ancestor chain is checked, not just the immediate parent.
        with self.assertRaises(ValidationError):
            services.create_unit(
                structure_version=self.version, unit_type=self.unit_type,
                name_en="New Grandchild", name_ar="حفيد جديد", code="new_grandchild",
                parent=self.child_unit,
            )

    def test_cannot_move_unit_under_inactive_parent(self):
        # bypass clean() only for test-fixture setup, mirroring how such a
        # unit could already legitimately exist from before its ancestor
        # was deactivated.
        grandchild = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type, parent=self.child_unit,
            name_en="Grandchild", name_ar="حفيد", code="grandchild",
        )
        with self.assertRaises(ValidationError):
            services.move_unit(unit=grandchild, new_parent=self.parent_unit, actor=SYSTEM)


class AdminSecurityHardeningTests(TestCase):
    """
    Real Django Admin requests via the test Client — not direct services
    calls — proving Admin itself (not just the model layer) enforces F1, F3,
    and F6.
    """

    def setUp(self):
        self.superuser = User.objects.create_superuser(username="admin_su", password="pass12345")
        self.client = Client()
        self.client.force_login(self.superuser)

        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.old_version = make_structure_version(self.org, is_active=True, code_suffix="old")
        self.new_version = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="new"
        )
        services.activate_structure_version(actor=system_actor("test setup"), version=self.new_version, effective_from=datetime.date(2027, 1, 1))
        self.old_version.refresh_from_db()
        self.new_version.refresh_from_db()

        self.new_unit = OrganisationUnit.objects.create(
            structure_version=self.new_version, unit_type=self.unit_type,
            name_en="Root", name_ar="جذر", code="root",
        )
        self.position = make_position()
        self.profile = make_profile("admin_target_user")

    def test_admin_cannot_edit_archived_structure_version(self):
        original_name = self.old_version.name_en
        url = reverse("admin:organisation_organisationstructureversion_change", args=[self.old_version.pk])
        response = self.client.post(url, data={
            "organisation": str(self.org.pk),
            "name_en": "TAMPERED VIA ADMIN",
            "name_ar": self.old_version.name_ar,
            "effective_from": self.old_version.effective_from.isoformat(),
            "effective_to": self.old_version.effective_to.isoformat(),
        })
        self.assertEqual(response.status_code, 200)  # form re-rendered with an error, not a redirect
        self.old_version.refresh_from_db()
        self.assertEqual(self.old_version.name_en, original_name)

    def test_admin_cannot_directly_deactivate_an_active_structure_version(self):
        url = reverse("admin:organisation_organisationstructureversion_change", args=[self.new_version.pk])
        response = self.client.post(url, data={
            "organisation": str(self.org.pk),
            "name_en": self.new_version.name_en,
            "name_ar": self.new_version.name_ar,
            "effective_from": self.new_version.effective_from.isoformat(),
            "effective_to": "",
            # "is_active" omitted -> unchecked -> attempting an is_active True->False edit directly
        })
        # is_active is not a form field at all, so the attempt is ignored rather than rejected
        self.assertEqual(response.status_code, 302)
        form = self.client.get(url).context["adminform"].form
        self.assertNotIn("is_active", form.fields)
        self.new_version.refresh_from_db()
        self.assertTrue(self.new_version.is_active)

    def test_unit_admin_change_form_shows_only_per_language_name_fields(self):
        """
        Regression test for the redundant-fields gap: without
        TabbedTranslationAdmin, the change form showed `name`, `name_en`,
        and `name_ar` simultaneously — three fields for one value, with
        whichever was processed last on save silently overwriting the
        others. TabbedTranslationAdmin must hide the generic `name` and
        expose only the two real per-language fields.
        """
        url = reverse("admin:organisation_organisationunit_change", args=[self.new_unit.pk])
        response = self.client.get(url)
        self.assertEqual(response.status_code, 200)
        self.assertIn('name="name_en"', response.content.decode())
        self.assertIn('name="name_ar"', response.content.decode())
        self.assertNotIn('name="name"', response.content.decode())


class AuditCoverageTests(TestCase):
    """F1/F6 audit requirements — sensitive operations record AuditLog events."""

    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.actor = User.objects.create_user(username="audit_actor", password="pass12345")
        self.old_version = make_structure_version(self.org, is_active=True, code_suffix="old")
        self.unit = OrganisationUnit.objects.create(
            structure_version=self.old_version, unit_type=self.unit_type,
            name_en="Unit", name_ar="وحدة", code="u1",
        )
        self.position = make_position()
        self.profile = make_profile("audit_test_user")

    def test_deactivate_unit_is_audited(self):
        count_before = AuditLog.objects.filter(actor=self.actor).count()
        services.deactivate_unit(unit=self.unit, actor=self.actor)
        self.assertEqual(AuditLog.objects.filter(actor=self.actor).count(), count_before + 1)

    def test_activate_structure_version_audits_both_archival_and_activation(self):
        new_version = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="new"
        )
        # Activating is an active superuser's: the audited actor is one
        activator = User.objects.create_superuser(username="audit_activator", password="pass12345")
        services.activate_structure_version(
            version=new_version, effective_from=datetime.date(2027, 1, 1), actor=activator
        )
        self.assertEqual(AuditLog.objects.filter(actor=activator, action=AuditLog.Action.UPDATE).count(), 2)


class I18nSmokeTests(TestCase):
    """
    Confirms the project is correctly wired for Arabic/English i18n
    (settings.LANGUAGES) and that gettext_lazy-wrapped ValidationError
    messages keep working correctly — still raising, still non-empty —
    under a non-default active language.

    This deliberately does NOT assert that the actual Arabic *text* comes
    back: that requires compiled locale/*/LC_MESSAGES/django.mo files
    (built from the .po sources via `django-admin compilemessages`), which
    needs the GNU gettext system package — not installed in this
    environment (see the final report). Once compiled, these same
    ValidationErrors will surface the Arabic msgstr under "ar" without any
    code change here.
    """

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type,
            name_en="Root", name_ar="جذر", code="root",
        )

    def tearDown(self):
        translation.deactivate_all()

    def test_arabic_and_english_are_configured_languages(self):
        from django.conf import settings

        codes = {code for code, _label in settings.LANGUAGES}
        self.assertIn("ar", codes)
        self.assertIn("en", codes)

    def test_self_parent_validation_still_raises_under_arabic_locale(self):
        self.root.parent = self.root
        with translation.override("ar"):
            with self.assertRaises(ValidationError):
                self.root.full_clean()

    def test_validation_error_message_is_non_empty_under_both_locales(self):
        self.root.parent = self.root
        for lang in ("en", "ar"):
            with translation.override(lang):
                with self.assertRaises(ValidationError) as ctx:
                    self.root.full_clean()
                messages = ctx.exception.message_dict.get("parent", [])
                self.assertTrue(messages)
                self.assertTrue(str(messages[0]))


class AdminSaveFixesTests(TestCase):
    """The three Admin save paths that used to drop the user's input: edits made alongside a move or a
    deactivation, the new pk after adding a unit, and activating a version while another one is active."""

    def setUp(self):
        self.superuser = User.objects.create_superuser(username="admin_fix_su", password="pass12345")
        make_move_unit_code()
        self.client = Client()
        self.client.force_login(self.superuser)
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type, name_en="Root", name_ar="جذر", code="root",
        )
        self.deputy = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type, parent=self.root,
            name_en="Deputy", name_ar="معاونية", code="deputy",
        )
        self.cs = OrganisationUnit.objects.create(
            structure_version=self.version, unit_type=self.unit_type, parent=self.root,
            name_en="CS", name_ar="حاسوب", code="cs",
        )

    def _unit_form(self, unit, **changes):
        data = {
            "structure_version": str(unit.structure_version_id),
            "unit_type": str(unit.unit_type_id),
            "parent": str(unit.parent_id or ""),
            "predecessor": str(unit.predecessor_id or ""),
            "name_en": unit.name_en,
            "name_ar": unit.name_ar,
            "code": unit.code,
            "is_active": "on",
        }
        data.update(changes)
        return {key: value for key, value in data.items() if value is not None}

    def _change_unit(self, unit, **changes):
        url = reverse("admin:organisation_organisationunit_change", args=[unit.pk])
        return self.client.post(url, data=self._unit_form(unit, **changes))

    def _version_form(self, version, **changes):
        data = {
            "organisation": str(self.org.pk),
            "name_en": version.name_en,
            "name_ar": version.name_ar,
            "effective_from": version.effective_from.isoformat(),
        }
        data.update(changes)
        return data

    # 1. Edits are kept when the save also moves or deactivates the unit
    def test_moving_and_renaming_together_keeps_both(self):
        response = self._change_unit(self.cs, parent=str(self.deputy.pk), name_en="Computing")
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.name_en), (self.deputy, "Computing"))

    def test_deactivating_and_renaming_together_keeps_both(self):
        response = self._change_unit(self.cs, name_en="Closed CS", is_active=None)
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.is_active, self.cs.name_en), (False, "Closed CS"))

    def test_moving_and_deactivating_together_does_both(self):
        response = self._change_unit(self.cs, parent=str(self.deputy.pk), is_active=None)
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.is_active), (self.deputy, False))

    def test_moving_and_reactivating_together_does_both(self):
        services.deactivate_unit(unit=self.cs)
        self.cs.refresh_from_db()
        response = self._change_unit(self.cs, parent=str(self.deputy.pk), is_active="on")
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.is_active), (self.deputy, True))

    # One audit event per service operation: a move (move_unit()), the other edits (update_unit()) — never a second
    # event for a move alone. One admin log entry per save either way.
    def _unit_events(self, unit):
        updates = AuditLog.objects.filter(
            action=AuditLog.Action.UPDATE, target_content_type=ContentType.objects.get_for_model(OrganisationUnit),
            target_object_id=unit.pk,
        ).count()
        entries = LogEntry.objects.filter(
            content_type=ContentType.objects.get_for_model(OrganisationUnit), object_id=str(unit.pk),
            action_flag=CHANGE,
        ).count()
        return updates, entries

    def test_a_move_alone_is_audited_once(self):
        response = self._change_unit(self.cs, parent=str(self.deputy.pk))
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.name_en), (self.deputy, "CS"))
        self.assertEqual(self._unit_events(self.cs), (1, 1))

    def test_a_move_with_a_rename_keeps_both_and_audits_each_operation(self):
        response = self._change_unit(self.cs, parent=str(self.deputy.pk), name_en="Computing")
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.name_en), (self.deputy, "Computing"))
        self.assertEqual(self._unit_events(self.cs), (2, 1))  # the move, then the rename

    def test_a_rename_alone_is_audited_once(self):
        response = self._change_unit(self.cs, name_en="Computing")
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.name_en), (self.root, "Computing"))
        self.assertEqual(self._unit_events(self.cs), (1, 1))

    def _change_unit_tracking_services(self, unit, **changes):
        """Posts the change form and returns the response with the services Admin called, in order."""
        calls = []

        def track(name):
            original = getattr(services, name)

            def tracked(**kwargs):
                calls.append(name)
                return original(**kwargs)

            return mock.patch.object(services, name, tracked)

        with track("move_unit"), track("update_unit"), track("deactivate_unit"):
            response = self._change_unit(unit, **changes)
        return response, calls

    def test_a_move_with_a_deactivation_audits_the_move_and_the_deactivation_once_each(self):
        response, calls = self._change_unit_tracking_services(self.cs, parent=str(self.deputy.pk), is_active=None)
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.is_active), (self.deputy, False))
        self.assertEqual(calls, ["move_unit", "deactivate_unit"])  # no update_unit(): nothing else changed
        self.assertEqual(self._unit_events(self.cs), (2, 1))

    def test_a_move_with_a_reactivation_audits_the_move_and_the_reactivation_once_each(self):
        services.deactivate_unit(unit=self.cs)
        before = self._unit_events(self.cs)
        self.cs.refresh_from_db()
        response, calls = self._change_unit_tracking_services(self.cs, parent=str(self.deputy.pk), is_active="on")
        self.assertEqual(response.status_code, 302)
        self.cs.refresh_from_db()
        self.assertEqual((self.cs.parent, self.cs.is_active), (self.deputy, True))
        self.assertEqual(calls, ["move_unit", "update_unit"])  # update_unit() carries the re-activation
        after = self._unit_events(self.cs)
        self.assertEqual((after[0] - before[0], after[1] - before[1]), (2, 1))

    # 2. Adding sets the form object's pk
    def test_adding_a_unit_points_the_admin_at_the_new_row(self):
        response = self.client.post(
            reverse("admin:organisation_organisationunit_add"),
            data=self._unit_form(self.cs, parent=str(self.root.pk), code="math", name_en="Math", name_ar="رياضيات"),
        )
        created = OrganisationUnit.objects.get(code="math")
        self.assertEqual(response.status_code, 302)
        log = LogEntry.objects.get(content_type=ContentType.objects.get_for_model(OrganisationUnit), action_flag=ADDITION)
        self.assertEqual(log.object_id, str(created.pk))
        self.assertTrue(AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_object_id=created.pk).exists())

    def test_adding_a_position_points_the_admin_at_the_new_row(self):
        response = self.client.post(reverse("admin:organisation_position_add"), data={
            "code": "dean-new", "name_en": "Dean", "name_ar": "عميد", "unit": str(self.root.pk),
            "authority_rank": "0", "sort_order": "0", "is_active": "on",
        })
        created = Position.objects.get(code="dean-new")
        self.assertEqual(response.status_code, 302)
        log = LogEntry.objects.get(content_type=ContentType.objects.get_for_model(Position), action_flag=ADDITION)
        self.assertEqual(log.object_id, str(created.pk))

    # 3. Activation goes through activate_structure_version(), even with another version active
    def test_activating_a_draft_while_another_version_is_active(self):
        draft = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )
        url = reverse("admin:organisation_organisationstructureversion_change", args=[draft.pk])
        response = self.client.post(url, data=self._version_form(draft, name_en="Renamed", activate="on"))
        self.assertEqual(response.status_code, 302)
        draft.refresh_from_db()
        self.version.refresh_from_db()
        self.assertEqual((draft.is_active, draft.name_en), (True, "Renamed"))
        self.assertFalse(self.version.is_active)
        self.assertIsNotNone(self.version.effective_to)
        self.assertEqual(OrganisationStructureVersion.objects.filter(organisation=self.org, is_active=True).count(), 1)
        # The draft's own edit (its name), then the archiving and the activation
        self.assertEqual(AuditLog.objects.filter(actor=self.superuser, action=AuditLog.Action.UPDATE).count(), 3)

    def test_a_version_added_with_activate_replaces_the_active_one(self):
        response = self.client.post(
            reverse("admin:organisation_organisationstructureversion_add"),
            data={
                "organisation": str(self.org.pk), "name_en": "New", "name_ar": "جديد",
                "effective_from": "2027-01-01", "activate": "on",
            },
        )
        self.assertEqual(response.status_code, 302)
        self.assertTrue(OrganisationStructureVersion.objects.get(name_en="New").is_active)
        self.version.refresh_from_db()
        self.assertFalse(self.version.is_active)

    def test_saving_without_activate_leaves_a_draft(self):
        response = self.client.post(
            reverse("admin:organisation_organisationstructureversion_add"),
            data={"organisation": str(self.org.pk), "name_en": "Draft", "name_ar": "مسودة", "effective_from": "2027-01-01"},
        )
        self.assertEqual(response.status_code, 302)
        self.assertFalse(OrganisationStructureVersion.objects.get(name_en="Draft").is_active)
        self.version.refresh_from_db()
        self.assertTrue(self.version.is_active)

    def test_is_active_and_effective_to_are_never_form_fields(self):
        draft = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )
        for version, offers_activate in ((self.version, False), (draft, True)):
            url = reverse("admin:organisation_organisationstructureversion_change", args=[version.pk])
            fields = set(self.client.get(url).context["adminform"].form.fields)
            with self.subTest(version=version.name_en):
                self.assertFalse({"is_active", "effective_to"} & fields)
                self.assertEqual("activate" in fields, offers_activate)

    def test_activate_on_an_archived_version_is_not_offered_or_applied(self):
        draft = make_structure_version(
            self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2"
        )
        services.activate_structure_version(actor=system_actor("test setup"), version=draft, effective_from=datetime.date(2027, 1, 1))
        self.version.refresh_from_db()
        url = reverse("admin:organisation_organisationstructureversion_change", args=[self.version.pk])
        self.assertNotIn("activate", self.client.get(url).context["adminform"].form.fields)
        self.client.post(url, data=self._version_form(self.version, activate="on"))
        self.version.refresh_from_db()
        draft.refresh_from_db()
        self.assertEqual((self.version.is_active, draft.is_active), (False, True))


# ---------------------------------------------------------------------------------------------------------------------
# Parent–child structure: derived paths, the fixed integrity rules (D1–D3, G1–G3), the Admin tree views, and audited
# superuser-only deletion (D4, D5).


def unit(version, unit_type, code, name_en, name_ar, parent=None, **extra):
    return services.create_unit(
        structure_version=version, unit_type=unit_type, code=code, name_en=name_en, name_ar=name_ar,
        parent=parent, **extra,
    )


def delete_audits(model, pk):
    return AuditLog.objects.filter(
        action=AuditLog.Action.DELETE,
        target_content_type=ContentType.objects.get_for_model(model),
        target_object_id=pk,
    )


class UnitTreeTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = unit(self.version, self.unit_type, "alasbat", "Alasbat College", "كلية الأسباط")
        self.college = unit(self.version, self.unit_type, "computing", "Computing College", "كلية الحاسوب", self.root)
        self.department = unit(self.version, self.unit_type, "cs", "CS Department", "قسم الحاسوب", self.college)

    def test_ancestors_path_and_children(self):
        self.assertEqual(self.department.ancestors(), [self.root, self.college])
        self.assertEqual(self.department.path(), [self.root, self.college, self.department])
        self.assertEqual(self.root.ancestors(), [])
        self.assertEqual(list(self.root.children.all()), [self.college])
        self.assertEqual(list(self.college.children.all()), [self.department])

    def test_path_label_follows_the_language(self):
        with translation.override("en"):
            self.assertEqual(self.department.path_label(), "Alasbat College → Computing College → CS Department")
        with translation.override("ar"):
            self.assertEqual(self.department.path_label(), "كلية الأسباط ← كلية الحاسوب ← قسم الحاسوب")

    def test_a_map_of_the_tree_needs_no_queries(self):
        units_by_id = {item.pk: item for item in OrganisationUnit.objects.all()}
        department = units_by_id[self.department.pk]
        with self.assertNumQueries(0), translation.override("en"):
            self.assertEqual(department.path_label(units_by_id), "Alasbat College → Computing College → CS Department")

    def test_a_cycle_written_past_clean_ends_the_walk_and_is_marked(self):
        OrganisationUnit.objects.filter(pk=self.college.pk).update(parent_id=self.department.pk)
        department = OrganisationUnit.objects.get(pk=self.department.pk)
        with translation.override("en"):
            self.assertEqual(department.path_label(), "… → Computing College → CS Department")
        self.assertEqual(department.ancestors(), [OrganisationUnit.objects.get(pk=self.college.pk)])

    def test_a_second_root_in_the_same_version_is_rejected(self):
        with self.assertRaises(ValidationError):
            unit(self.version, self.unit_type, "other-root", "Other", "أخرى")

    def test_a_unit_cannot_be_its_own_parent(self):
        with self.assertRaises(ValidationError):
            services.move_unit(unit=self.college, new_parent=self.college, actor=SYSTEM)

    def test_direct_and_indirect_cycles_are_rejected(self):
        with self.assertRaises(ValidationError):
            services.move_unit(unit=self.college, new_parent=self.department, actor=SYSTEM)
        lab = unit(self.version, self.unit_type, "lab", "Lab", "مختبر", self.department)
        with self.assertRaises(ValidationError):
            services.move_unit(unit=self.college, new_parent=lab, actor=SYSTEM)
        self.college.refresh_from_db()
        self.assertEqual(self.college.parent, self.root)

    def test_a_parent_from_another_version_is_rejected(self):
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        with self.assertRaises(ValidationError):
            unit(draft, self.unit_type, "new-cs", "New CS", "حاسوب جديد", self.college)


class UnitVersionAndActivityRuleTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.version = make_structure_version(self.org)
        self.draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        self.root = unit(self.version, self.unit_type, "root", "Root", "جذر")
        self.college = unit(self.version, self.unit_type, "college", "College", "كلية", self.root)
        self.department = unit(self.version, self.unit_type, "cs", "CS", "حاسوب", self.college)

    # D1
    def test_a_unit_cannot_move_to_another_version(self):
        self.department.structure_version = self.draft
        with self.assertRaises(ValidationError) as refused:
            services.update_unit(unit=self.department)
        self.assertIn("structure_version", refused.exception.message_dict)
        self.assertEqual(OrganisationUnit.objects.get(pk=self.department.pk).structure_version, self.version)

    def test_a_root_cannot_move_to_another_version_either(self):
        # No parent check gets in the way here: the version rule itself refuses it
        self.root.structure_version = self.draft
        with self.assertRaises(ValidationError) as refused:
            self.root.full_clean()
        self.assertIn("structure_version", refused.exception.message_dict)

    # D2
    def test_an_archived_unit_cannot_be_lifted_out_of_its_version(self):
        services.activate_structure_version(actor=system_actor("test setup"), version=self.draft, effective_from=datetime.date(2027, 1, 1))
        later = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2028, 1, 1), code_suffix="v3")
        archived_root = OrganisationUnit.objects.get(pk=self.root.pk)
        archived_root.structure_version = later
        with self.assertRaises(ValidationError) as refused:
            services.update_unit(unit=archived_root)
        with translation.override("en"):
            self.assertIn("archived", " ".join(refused.exception.messages))
        self.assertEqual(OrganisationUnit.objects.get(pk=self.root.pk).structure_version_id, self.version.pk)

    # D3
    def test_reactivating_under_an_inactive_parent_is_rejected(self):
        services.deactivate_unit(unit=self.department)
        services.deactivate_unit(unit=self.college)
        department = OrganisationUnit.objects.get(pk=self.department.pk)
        department.is_active = True
        with self.assertRaises(ValidationError) as refused:
            services.update_unit(unit=department)
        self.assertIn("parent", refused.exception.message_dict)
        self.assertFalse(OrganisationUnit.objects.get(pk=self.department.pk).is_active)

    def test_reactivating_once_the_parent_is_active_again_works(self):
        services.deactivate_unit(unit=self.department)
        services.deactivate_unit(unit=self.college)
        for pk in (self.college.pk, self.department.pk):
            reactivated = OrganisationUnit.objects.get(pk=pk)
            reactivated.is_active = True
            services.update_unit(unit=reactivated)
        self.assertTrue(OrganisationUnit.objects.get(pk=self.department.pk).is_active)

    def test_an_unrelated_edit_under_a_parent_deactivated_later_still_works(self):
        services.deactivate_unit(unit=self.college)
        department = OrganisationUnit.objects.get(pk=self.department.pk)
        department.name_en = "Computer Science"
        services.update_unit(unit=department)
        self.assertEqual(OrganisationUnit.objects.get(pk=self.department.pk).name_en, "Computer Science")


class PredecessorRuleTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.old = make_structure_version(self.org, is_active=False, code_suffix="v1")
        self.new = make_structure_version(self.org, is_active=True, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        self.old_cs = unit(self.old, self.unit_type, "cs", "CS (old)", "حاسوب قديم")

    def test_a_unit_of_an_older_version_of_the_same_organisation_is_accepted(self):
        new_cs = unit(self.new, self.unit_type, "cs", "CS", "حاسوب", predecessor=self.old_cs)
        self.assertEqual(new_cs.predecessor, self.old_cs)

    def test_a_unit_of_another_organisation_is_rejected(self):
        other_org = make_organisation(code="other")
        other_old = make_structure_version(other_org, is_active=False, code_suffix="o1")
        foreign = unit(other_old, self.unit_type, "x", "X", "س")
        with self.assertRaises(ValidationError) as refused:
            unit(self.new, self.unit_type, "cs", "CS", "حاسوب", predecessor=foreign)
        self.assertIn("predecessor", refused.exception.message_dict)

    def test_a_unit_of_a_newer_or_same_dated_version_is_rejected(self):
        newer = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2028, 1, 1), code_suffix="v3")
        same_day = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2b")
        for version in (newer, same_day):
            with self.subTest(version=version.name_en):
                later_unit = unit(version, self.unit_type, "cs", "CS", "حاسوب")
                with self.assertRaises(ValidationError) as refused:
                    unit(self.new, self.unit_type, f"cs-{version.pk}", "CS", "حاسوب", predecessor=later_unit)
                self.assertIn("predecessor", refused.exception.message_dict)


class PositionTreeRuleTests(TestCase):
    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.version = make_structure_version(self.org)
        self.draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        self.root = unit(self.version, self.unit_type, "root", "Root", "جذر")
        self.department = unit(self.version, self.unit_type, "cs", "CS", "حاسوب", self.root)
        self.draft_root = unit(self.draft, self.unit_type, "root", "Root v2", "جذر ٢")
        self.dean = services.create_position(code="dean", name_en="Dean", name_ar="العميد", unit=self.root)
        self.head = services.create_position(
            code="head", name_en="Head", name_ar="رئيس القسم", unit=self.department, parent=self.dean,
        )
        self.clerk = services.create_position(
            code="clerk", name_en="Clerk", name_ar="منصب إداري تابع", unit=self.department, parent=self.head,
        )

    def refreshed(self, position):
        return Position.objects.get(pk=position.pk)

    def test_reporting_chain_ancestors_and_children(self):
        self.assertEqual(self.clerk.ancestors(), [self.dean, self.head])
        self.assertEqual(self.clerk.path(), [self.dean, self.head, self.clerk])
        self.assertEqual(list(self.dean.children.all()), [self.head])
        with translation.override("ar"):
            self.assertEqual(self.clerk.path_label(), "العميد ← رئيس القسم ← منصب إداري تابع")
        with translation.override("en"):
            self.assertEqual(self.clerk.path_label(), "Dean → Head → Clerk")

    def test_a_position_cannot_be_its_own_parent(self):
        dean = self.refreshed(self.dean)
        dean.parent = dean
        with self.assertRaises(ValidationError):
            services.update_position(position=dean)

    def test_direct_and_indirect_cycles_are_rejected(self):
        for new_parent in (self.head, self.clerk):
            with self.subTest(parent=new_parent.code):
                dean = self.refreshed(self.dean)
                dean.parent = new_parent
                with self.assertRaises(ValidationError):
                    services.update_position(position=dean)
        self.assertIsNone(self.refreshed(self.dean).parent)

    # G2
    def test_an_active_position_cannot_be_placed_under_an_inactive_one(self):
        head = self.refreshed(self.head)
        head.is_active = False
        services.update_position(position=head)
        with self.assertRaises(ValidationError) as refused:
            services.create_position(code="clerk2", name_en="Clerk 2", name_ar="كاتب ٢", unit=self.department, parent=head)
        self.assertIn("parent", refused.exception.message_dict)
        clerk = self.refreshed(self.clerk)
        clerk.parent = self.refreshed(self.dean)
        services.update_position(position=clerk)  # moving under an active position is fine
        clerk.parent = head
        with self.assertRaises(ValidationError):
            services.update_position(position=clerk)

    def test_reactivating_under_an_inactive_parent_is_rejected(self):
        for position in (self.clerk, self.head):
            stored = self.refreshed(position)
            stored.is_active = False
            services.update_position(position=stored)
        clerk = self.refreshed(self.clerk)
        clerk.is_active = True
        with self.assertRaises(ValidationError) as refused:
            services.update_position(position=clerk)
        self.assertIn("parent", refused.exception.message_dict)

    def test_an_unrelated_edit_under_a_parent_deactivated_later_still_works(self):
        head = self.refreshed(self.head)
        head.is_active = False
        services.update_position(position=head)
        clerk = self.refreshed(self.clerk)
        clerk.name_en = "Senior clerk"
        services.update_position(position=clerk)
        self.assertEqual(self.refreshed(self.clerk).name_en, "Senior clerk")

    # G3
    def test_a_parent_in_another_version_is_rejected(self):
        with self.assertRaises(ValidationError):
            services.create_position(code="v2-head", name_en="V2", name_ar="٢", unit=self.draft_root, parent=self.dean)

    def test_a_position_without_a_unit_cannot_join_two_versions(self):
        general = services.create_position(code="general", name_en="General", name_ar="عام", parent=self.dean)
        # Below a version-1 line, a version-2 position is refused even though the position between has no unit
        with self.assertRaises(ValidationError) as refused:
            services.create_position(code="v2-head", name_en="V2", name_ar="٢", unit=self.draft_root, parent=general)
        self.assertIn("parent", refused.exception.message_dict)

    def test_moving_an_unplaced_position_with_subordinates_checks_their_version(self):
        general = services.create_position(code="general", name_en="General", name_ar="عام")
        services.create_position(code="v2-head", name_en="V2", name_ar="٢", unit=self.draft_root, parent=general)
        general.parent = self.dean
        with self.assertRaises(ValidationError) as refused:
            services.update_position(position=general)
        self.assertIn("parent", refused.exception.message_dict)

    def test_changing_a_unit_away_from_the_version_of_its_subordinates_is_rejected(self):
        dean = self.refreshed(self.dean)
        dean.unit = self.draft_root
        with self.assertRaises(ValidationError) as refused:
            services.update_position(position=dean)
        self.assertIn("unit", refused.exception.message_dict)

    def test_unplaced_positions_alone_and_with_one_version_are_valid(self):
        top = services.create_position(code="top", name_en="Top", name_ar="أعلى")
        services.create_position(code="under-top", name_en="Under", name_ar="تحت", parent=top)
        services.create_position(code="v1-under", name_en="V1", name_ar="١", unit=self.department, parent=top)
        general = services.create_position(code="general", name_en="General", name_ar="عام", parent=self.head)
        self.assertEqual(general.ancestors(), [self.dean, self.head])


class DeletionTests(TestCase):
    def setUp(self):
        self.superuser = User.objects.create_superuser(username="delete_su", password="pass12345")
        self.staff = User.objects.create_user(username="delete_staff", password="pass12345", is_staff=True)
        self.staff.user_permissions.add(*Permission.objects.filter(
            content_type__app_label="organisation",
            codename__in=["view_organisationunit", "delete_organisationunit", "view_position", "delete_position"],
        ))
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.version = make_structure_version(self.org)
        self.root = unit(self.version, self.unit_type, "root", "Root", "جذر")
        self.leaf = unit(self.version, self.unit_type, "leaf", "Leaf", "فرع", self.root)
        self.dean = services.create_position(code="dean", name_en="Dean", name_ar="عميد", unit=self.root)
        self.head = services.create_position(code="head", name_en="Head", name_ar="رئيس", parent=self.dean)

    def delete_url(self, obj):
        return reverse(f"admin:organisation_{obj._meta.model_name}_delete", args=[obj.pk])

    def client_for(self, user):
        client = Client()
        client.force_login(user)
        return client

    def test_a_non_superuser_cannot_delete_even_with_the_permission(self):
        client = self.client_for(self.staff)
        for obj in (self.leaf, self.head):
            with self.subTest(obj=obj):
                self.assertEqual(client.post(self.delete_url(obj), {"post": "yes"}).status_code, 403)
        with self.assertRaises(PermissionDenied):
            services.delete_unit(unit=self.leaf, actor=self.staff)
        with self.assertRaises(PermissionDenied):
            services.delete_position(position=self.head, actor=self.staff)
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.leaf.pk).exists())
        self.assertTrue(Position.objects.filter(pk=self.head.pk).exists())

    def test_an_inactive_superuser_or_no_actor_cannot_delete(self):
        self.superuser.is_active = False
        for actor in (self.superuser, None):
            with self.subTest(actor=actor), self.assertRaises(PermissionDenied):
                services.delete_unit(unit=self.leaf, actor=actor)

    def test_a_superuser_deletes_a_free_unit_and_it_is_audited(self):
        response = self.client_for(self.superuser).post(self.delete_url(self.leaf), {"post": "yes"})
        self.assertEqual(response.status_code, 302)
        self.assertFalse(OrganisationUnit.objects.filter(pk=self.leaf.pk).exists())
        event = delete_audits(OrganisationUnit, self.leaf.pk).get()
        self.assertEqual(event.actor, self.superuser)
        self.assertEqual(event.changes["code"], "leaf")
        self.assertEqual(event.changes["parent"], self.root.pk)

    def test_a_superuser_deletes_a_free_position_and_it_is_audited(self):
        services.delete_position(position=self.head, actor=self.superuser)
        self.assertFalse(Position.objects.filter(pk=self.head.pk).exists())
        self.assertEqual(delete_audits(Position, self.head.pk).get().changes["parent"], self.dean.pk)

    def test_a_unit_still_referenced_is_refused_and_nothing_is_recorded(self):
        # The root has a child unit and a position in it — both PROTECT
        with self.assertRaises(ValidationError):
            services.delete_unit(unit=self.root, actor=self.superuser)
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.root.pk).exists())
        self.assertFalse(delete_audits(OrganisationUnit, self.root.pk).exists())
        # Admin's own confirmation page lists what protects it and deletes nothing
        response = self.client_for(self.superuser).post(self.delete_url(self.root), {"post": "yes"})
        self.assertEqual(response.status_code, 200)
        self.assertTrue(response.context["protected"])
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.root.pk).exists())

    def test_a_unit_whose_only_reference_is_a_position_is_refused(self):
        clinic = unit(self.version, self.unit_type, "clinic", "Clinic", "عيادة", self.root)
        services.create_position(code="nurse", name_en="Nurse", name_ar="ممرض", unit=clinic)
        with self.assertRaises(ValidationError):
            services.delete_unit(unit=clinic, actor=self.superuser)
        self.assertTrue(OrganisationUnit.objects.filter(pk=clinic.pk).exists())

    def test_a_position_others_report_to_is_refused(self):
        with self.assertRaises(ValidationError):
            services.delete_position(position=self.dean, actor=self.superuser)
        self.assertTrue(Position.objects.filter(pk=self.dean.pk).exists())
        self.assertFalse(delete_audits(Position, self.dean.pk).exists())

    def test_nothing_in_an_archived_version_can_be_deleted(self):
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        services.activate_structure_version(actor=system_actor("test setup"), version=draft, effective_from=datetime.date(2027, 1, 1))
        lone = Position.objects.create(code="lone", name_en="Lone", name_ar="منفرد", unit=self.leaf, is_active=False)
        client = self.client_for(self.superuser)
        self.assertEqual(client.post(self.delete_url(self.leaf), {"post": "yes"}).status_code, 403)
        self.assertEqual(client.post(self.delete_url(lone), {"post": "yes"}).status_code, 403)
        with self.assertRaises(ValidationError):
            services.delete_position(position=lone, actor=self.superuser)
        Position.objects.filter(pk=lone.pk).delete()  # test cleanup of the fixture only, to leave the unit free
        with self.assertRaises(ValidationError):
            services.delete_unit(unit=self.leaf, actor=self.superuser)
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.leaf.pk).exists())

    def test_the_bulk_delete_action_is_not_offered(self):
        client = self.client_for(self.superuser)
        for name in ("organisationunit", "position"):
            response = client.get(reverse(f"admin:organisation_{name}_changelist"))
            self.assertEqual(response.status_code, 200)
            self.assertNotContains(response, 'value="delete_selected"')


class StructureAdminViewTests(TestCase):
    def setUp(self):
        self.superuser = User.objects.create_superuser(username="tree_su", password="pass12345")
        self.client = Client()
        self.client.force_login(self.superuser)
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.version = make_structure_version(self.org)
        self.draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        self.root = unit(self.version, self.unit_type, "root", "Alasbat", "الأسباط")
        self.college = unit(self.version, self.unit_type, "college", "Computing", "الحاسوب", self.root)
        self.department = unit(self.version, self.unit_type, "cs", "Computer Science", "علوم الحاسوب", self.college)
        self.closed = unit(self.version, self.unit_type, "closed", "Closed", "مغلقة", self.root)
        services.deactivate_unit(unit=self.closed)
        self.draft_root = unit(self.draft, self.unit_type, "root", "Alasbat 2", "الأسباط ٢")
        self.dean = services.create_position(code="dean", name_en="Dean", name_ar="العميد", unit=self.college)
        self.head = services.create_position(
            code="head", name_en="Head", name_ar="رئيس القسم", unit=self.department, parent=self.dean,
        )

    def unit_url(self, obj):
        return reverse("admin:organisation_organisationunit_change", args=[obj.pk])

    def position_url(self, obj):
        return reverse("admin:organisation_position_change", args=[obj.pk])

    def choices(self, response, name):
        return set(response.context["adminform"].form.fields[name].queryset)

    def test_unit_list_shows_organisation_parent_children_and_path(self):
        response = self.client.get(reverse("admin:organisation_organisationunit_changelist"))
        self.assertEqual(response.status_code, 200)
        self.assertContains(response, "الأسباط ← الحاسوب ← علوم الحاسوب")
        rows = {row.pk: row for row in response.context["cl"].result_list}
        self.assertEqual(rows[self.root.pk].children_count, 2)
        self.assertEqual(rows[self.department.pk].children_count, 0)

    def test_the_unit_list_query_count_does_not_grow_with_rows(self):
        from django.db import connection
        from django.test.utils import CaptureQueriesContext

        url = reverse("admin:organisation_organisationunit_changelist")
        with CaptureQueriesContext(connection) as before:
            self.client.get(url)
        for index in range(5):
            unit(self.version, self.unit_type, f"extra-{index}", f"Extra {index}", f"إضافي {index}", self.department)
        with CaptureQueriesContext(connection) as after:
            self.client.get(url)
        self.assertEqual(len(before), len(after))

    def test_unit_page_shows_path_children_and_organisation(self):
        response = self.client.get(self.unit_url(self.college))
        self.assertContains(response, f'<a href="{self.unit_url(self.root)}">الأسباط</a>')
        self.assertContains(response, f'<a href="{self.unit_url(self.department)}">علوم الحاسوب</a>')
        self.assertNotIn("structure_version", response.context["adminform"].form.fields)

    def test_parent_choices_on_change_exclude_itself_descendants_and_other_versions(self):
        response = self.client.get(self.unit_url(self.college))
        self.assertEqual(self.choices(response, "parent"), {self.root})

    def test_parent_choices_on_add_skip_inactive_units_and_can_follow_a_version(self):
        url = reverse("admin:organisation_organisationunit_add")
        response = self.client.get(url)
        self.assertNotIn("is_active", response.context["adminform"].form.fields)
        self.assertEqual(
            self.choices(response, "parent"), {self.root, self.college, self.department, self.draft_root}
        )
        response = self.client.get(f"{url}?structure_version={self.draft.pk}&parent={self.draft_root.pk}")
        self.assertEqual(self.choices(response, "parent"), {self.draft_root})
        self.assertEqual(response.context["adminform"].form.initial["parent"], str(self.draft_root.pk))

    def test_parent_labels_carry_version_and_path(self):
        response = self.client.get(reverse("admin:organisation_organisationunit_add"))
        field = response.context["adminform"].form.fields["parent"]
        # The unit's path first (so the unit itself shows), then its version's name in brackets
        with translation.override("ar"):
            expected = f"الأسباط ← الحاسوب ← علوم الحاسوب ({self.version.name})"
        self.assertEqual(field.label_from_instance(self.department), expected)
        self.assertTrue(field.label_from_instance(self.department).startswith("الأسباط ← "))

    def test_adding_a_unit_without_the_active_box_still_creates_an_active_unit(self):
        response = self.client.post(reverse("admin:organisation_organisationunit_add"), data={
            "structure_version": str(self.version.pk), "unit_type": str(self.unit_type.pk),
            "parent": str(self.department.pk), "predecessor": "", "name_en": "AI", "name_ar": "الذكاء", "code": "ai",
        })
        self.assertEqual(response.status_code, 302)
        self.assertTrue(OrganisationUnit.objects.get(code="ai", structure_version=self.version).is_active)

    def test_deactivating_from_the_change_form_goes_through_the_service_and_is_audited(self):
        response = self.client.post(self.unit_url(self.department), data={
            "unit_type": str(self.unit_type.pk), "parent": str(self.college.pk), "predecessor": "",
            "name_en": self.department.name_en, "name_ar": self.department.name_ar, "code": self.department.code,
        })
        self.assertEqual(response.status_code, 302)
        self.assertFalse(OrganisationUnit.objects.get(pk=self.department.pk).is_active)
        self.assertTrue(AuditLog.objects.filter(
            action=AuditLog.Action.UPDATE, target_object_id=self.department.pk, actor=self.superuser,
        ).exists())

    def test_version_page_shows_the_tree_with_links_and_nesting(self):
        response = self.client.get(reverse("admin:organisation_organisationstructureversion_change", args=[self.version.pk]))
        tree = response.content.decode()
        root_at = tree.index(f'<a href="{self.unit_url(self.root)}">الأسباط</a>')
        college_at = tree.index(f'<a href="{self.unit_url(self.college)}">الحاسوب</a>')
        department_at = tree.index(f'<a href="{self.unit_url(self.department)}">علوم الحاسوب</a>')
        self.assertLess(root_at, college_at)
        self.assertLess(college_at, department_at)
        # each level opens a nested list
        self.assertGreaterEqual(tree[root_at:department_at].count("<ul"), 2)
        self.assertContains(response, f"structure_version={self.version.pk}&amp;parent={self.college.pk}")
        self.assertNotContains(response, f'<a href="{self.unit_url(self.draft_root)}">')

    def test_position_list_and_page_show_chain_unit_path_and_tree(self):
        response = self.client.get(reverse("admin:organisation_position_changelist"))
        self.assertContains(response, "العميد ← رئيس القسم")
        self.assertContains(response, "الأسباط ← الحاسوب ← علوم الحاسوب")
        response = self.client.get(self.position_url(self.head))
        self.assertContains(response, f'<a href="{self.position_url(self.dean)}">العميد</a>')
        self.assertContains(response, f'<strong><a href="{self.position_url(self.head)}">رئيس القسم</a>')
        self.assertContains(response, f'<a href="{self.unit_url(self.department)}">علوم الحاسوب</a>')

    def test_position_parent_choices_exclude_itself_descendants_inactive_and_other_versions(self):
        clerk = services.create_position(code="clerk", name_en="Clerk", name_ar="كاتب", unit=self.department, parent=self.head)
        retired = services.create_position(code="retired", name_en="Retired", name_ar="متقاعد", unit=self.college, is_active=False)
        other = services.create_position(code="v2", name_en="V2", name_ar="٢", unit=self.draft_root)
        general = services.create_position(code="general", name_en="General", name_ar="عام")
        response = self.client.get(self.position_url(self.head))
        choices = self.choices(response, "parent")
        self.assertEqual(choices, {self.dean, general})
        self.assertFalse({self.head, clerk, retired, other} & choices)


# ---------------------------------------------------------------------------------------------------------------------
# Review follow-up: a version's date can no longer reverse a predecessor link (G1), units cut off from the root are shown
# apart, and the remaining deletion cases (D5) including a refusal that comes after the confirmation page.


def admin_client(username):
    client = Client()
    client.force_login(User.objects.create_superuser(username=username, password="pass12345"))
    return client


class VersionDateChronologyTests(TestCase):
    """Old version A (2027, active) and draft B (2028); B's root has A's root as its predecessor."""

    def setUp(self):
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.old = make_structure_version(self.org, effective_from=datetime.date(2027, 1, 1), code_suffix="A")
        self.new = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2028, 1, 1), code_suffix="B")
        self.old_root = unit(self.old, self.unit_type, "root", "Old root", "جذر قديم")
        self.new_root = unit(self.new, self.unit_type, "root", "New root", "جذر جديد", predecessor=self.old_root)
        self.client = admin_client("chronology_su")

    def stored(self, version):
        return OrganisationStructureVersion.objects.get(pk=version.pk)

    def version_form(self, version, effective_from):
        return {
            "organisation": str(self.org.pk), "name_en": version.name_en, "name_ar": version.name_ar,
            "effective_from": effective_from.isoformat(),
        }

    def post_date(self, version, effective_from):
        url = reverse("admin:organisation_organisationstructureversion_change", args=[version.pk])
        return self.client.post(url, data=self.version_form(version, effective_from))

    # Report case 1: activation with an earlier date
    def test_activating_with_a_date_before_the_predecessors_version_is_refused(self):
        with self.assertRaises(ValidationError) as refused:
            services.activate_structure_version(actor=system_actor("test setup"), version=self.new, effective_from=datetime.date(2026, 1, 1))
        self.assertIn("effective_from", refused.exception.message_dict)
        # Nothing of the activation is kept: the old version is still the active one, the draft untouched
        old, new = self.stored(self.old), self.stored(self.new)
        self.assertEqual((old.is_active, old.effective_to), (True, None))
        self.assertEqual((new.is_active, new.effective_from), (False, datetime.date(2028, 1, 1)))
        self.new_root.refresh_from_db()
        self.new_root.full_clean()

    # Report case 2: the draft's own date moved before its predecessor's version
    def test_moving_a_draft_before_its_predecessors_version_is_refused(self):
        for date in (datetime.date(2026, 6, 1), datetime.date(2027, 1, 1)):  # earlier, and the same day
            with self.subTest(date=date):
                response = self.post_date(self.new, date)
                self.assertEqual(response.status_code, 200)
                self.assertIn("effective_from", response.context["adminform"].form.errors)
                self.assertEqual(self.stored(self.new).effective_from, datetime.date(2028, 1, 1))

    # Report case 3: the predecessor's version moved after the version that points to it
    def test_moving_a_predecessors_version_after_its_successors_is_refused(self):
        for date in (datetime.date(2029, 1, 1), datetime.date(2028, 1, 1)):  # later, and the same day
            with self.subTest(date=date):
                response = self.post_date(self.old, date)
                self.assertEqual(response.status_code, 200)
                self.assertIn("effective_from", response.context["adminform"].form.errors)
                self.assertEqual(self.stored(self.old).effective_from, datetime.date(2027, 1, 1))
        old = self.stored(self.old)
        old.effective_from = datetime.date(2029, 1, 1)
        with self.assertRaises(ValidationError):
            old.full_clean()

    def test_date_changes_that_keep_the_order_are_accepted(self):
        self.assertEqual(self.post_date(self.new, datetime.date(2028, 6, 1)).status_code, 302)
        self.assertEqual(self.stored(self.new).effective_from, datetime.date(2028, 6, 1))
        self.assertEqual(self.post_date(self.old, datetime.date(2026, 1, 1)).status_code, 302)
        self.assertEqual(self.stored(self.old).effective_from, datetime.date(2026, 1, 1))
        activated = services.activate_structure_version(actor=system_actor("test setup"), version=self.new, effective_from=datetime.date(2027, 6, 1))
        self.assertEqual((activated.is_active, activated.effective_from), (True, datetime.date(2027, 6, 1)))
        self.new_root.refresh_from_db()
        self.new_root.full_clean()

    def test_versions_without_predecessor_links_keep_any_date(self):
        other = make_structure_version(make_organisation(code="other"), effective_from=datetime.date(2027, 1, 1), code_suffix="C")
        unit(other, self.unit_type, "root", "Root", "جذر")
        other.effective_from = datetime.date(2020, 1, 1)
        other.full_clean()
        other.save()
        self.assertEqual(self.stored(other).effective_from, datetime.date(2020, 1, 1))


class VersionTreeIntegrityTests(TestCase):
    WARNING = "cannot be reached from the root"

    def setUp(self):
        self.client = admin_client("tree_integrity_su")
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.version = make_structure_version(self.org)
        self.root = unit(self.version, self.unit_type, "root", "Root", "الجذر")
        self.child = unit(self.version, self.unit_type, "child", "Child", "الابن", self.root)
        self.x = unit(self.version, self.unit_type, "x", "X", "سين", self.child)
        self.y = unit(self.version, self.unit_type, "y", "Y", "صاد", self.child)

    def page(self, version=None):
        url = reverse("admin:organisation_organisationstructureversion_change", args=[(version or self.version).pk])
        response = self.client.get(url)
        self.assertEqual(response.status_code, 200)
        return response.content.decode()

    def link(self, obj):
        return f'<a href="{reverse("admin:organisation_organisationunit_change", args=[obj.pk])}">{obj.name_ar}</a>'

    def test_a_sound_tree_shows_every_unit_and_no_warning(self):
        html = self.page()
        for obj in (self.root, self.child, self.x, self.y):
            self.assertIn(self.link(obj), html)
        self.assertNotIn(self.WARNING, html)
        self.assertNotIn("Add the root unit", html)

    def test_units_cut_off_by_a_cycle_are_listed_apart_with_a_warning(self):
        OrganisationUnit.objects.filter(pk=self.x.pk).update(parent_id=self.y.pk)
        OrganisationUnit.objects.filter(pk=self.y.pk).update(parent_id=self.x.pk)
        html = self.page()
        warning_at = html.index(self.WARNING)
        self.assertLess(html.index(self.link(self.root)), warning_at)
        self.assertLess(html.index(self.link(self.child)), warning_at)
        self.assertGreater(html.index(self.link(self.x)), warning_at)
        self.assertGreater(html.index(self.link(self.y)), warning_at)
        self.assertNotIn("Add the root unit", html)
        # Shown, never repaired
        self.assertEqual(
            dict(OrganisationUnit.objects.filter(pk__in=[self.x.pk, self.y.pk]).values_list("pk", "parent_id")),
            {self.x.pk: self.y.pk, self.y.pk: self.x.pk},
        )

    def test_a_version_whose_root_is_caught_in_a_cycle_lists_every_unit(self):
        OrganisationUnit.objects.filter(pk=self.root.pk).update(parent_id=self.child.pk)
        html = self.page()
        warning_at = html.index(self.WARNING)
        for obj in (self.root, self.child, self.x, self.y):
            self.assertGreater(html.index(self.link(obj)), warning_at)
        self.assertNotIn("Add the root unit", html)

    def test_only_an_empty_open_version_offers_to_add_the_root(self):
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        html = self.page(draft)
        self.assertIn("Add the root unit", html)
        self.assertNotIn(self.WARNING, html)


class DeletionCompletionTests(TestCase):
    def setUp(self):
        self.superuser = User.objects.create_superuser(username="delete2_su", password="pass12345")
        self.staff = User.objects.create_user(username="delete2_staff", password="pass12345", is_staff=True)
        self.staff.user_permissions.add(*Permission.objects.filter(
            content_type__app_label="organisation",
            codename__in=["view_organisationunit", "delete_organisationunit", "view_position", "delete_position"],
        ))
        self.org = make_organisation()
        self.unit_type = make_unit_type()
        self.version = make_structure_version(self.org)
        self.root = unit(self.version, self.unit_type, "root", "Root", "جذر")
        self.leaf = unit(self.version, self.unit_type, "leaf", "Leaf", "فرع", self.root)
        self.dean = services.create_position(code="dean", name_en="Dean", name_ar="عميد", unit=self.root)
        self.head = services.create_position(code="head", name_en="Head", name_ar="رئيس", unit=self.root, parent=self.dean)

    def client_for(self, user):
        client = Client()
        client.force_login(user)
        return client

    def delete_url(self, obj):
        return reverse(f"admin:organisation_{obj._meta.model_name}_delete", args=[obj.pk])

    def deletion_log_entries(self, obj):
        from django.contrib.admin.models import DELETION

        return LogEntry.objects.filter(
            content_type=ContentType.objects.get_for_model(obj), object_id=str(obj.pk), action_flag=DELETION,
        )

    def test_a_superuser_deletes_a_position_through_the_admin_page(self):
        response = self.client_for(self.superuser).post(self.delete_url(self.head), {"post": "yes"})
        self.assertEqual(response.status_code, 302)
        self.assertFalse(Position.objects.filter(pk=self.head.pk).exists())
        event = delete_audits(Position, self.head.pk).get()
        self.assertEqual(event.actor, self.superuser)
        self.assertEqual(
            {key: event.changes[key] for key in ("code", "unit", "parent")},
            {"code": "head", "unit": self.root.pk, "parent": self.dean.pk},
        )
        self.assertTrue(self.deletion_log_entries(self.head).exists())

    def test_a_unit_with_a_successor_cannot_be_deleted(self):
        later = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        unit(later, self.unit_type, "leaf", "Leaf v2", "فرع ٢", predecessor=self.leaf)
        with self.assertRaises(ValidationError):
            services.delete_unit(unit=self.leaf, actor=self.superuser)
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.leaf.pk).exists())
        self.assertFalse(delete_audits(OrganisationUnit, self.leaf.pk).exists())
        response = self.client_for(self.superuser).post(self.delete_url(self.leaf), {"post": "yes"})
        self.assertEqual(response.status_code, 200)
        self.assertTrue(response.context["protected"])
        self.assertTrue(OrganisationUnit.objects.filter(pk=self.leaf.pk).exists())

    def test_a_non_superuser_cannot_even_open_the_confirmation_page(self):
        client = self.client_for(self.staff)
        for obj in (self.leaf, self.head):
            with self.subTest(obj=obj):
                self.assertEqual(client.get(self.delete_url(obj)).status_code, 403)
        self.assertEqual(self.client_for(self.superuser).get(self.delete_url(self.leaf)).status_code, 200)

    def test_a_refusal_after_the_confirmation_page_is_a_message_and_rolls_back(self):
        from unittest import mock

        from django.contrib.messages import get_messages

        from .admin import OrganisationUnitAdmin, PositionAdmin

        # The version is archived after the admin's own checks passed: simulated by letting those checks through, so
        # only the service's re-check (under its row locks) stands in the way
        lone = services.create_position(code="lone", name_en="Lone", name_ar="منفرد", unit=self.leaf)
        free = unit(self.version, self.unit_type, "free", "Free", "حرة", self.root)  # nothing refers to it
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        services.activate_structure_version(actor=system_actor("test setup"), version=draft, effective_from=datetime.date(2027, 1, 1))
        for admin_class, obj, model in ((PositionAdmin, lone, Position), (OrganisationUnitAdmin, free, OrganisationUnit)):
            with self.subTest(model=model.__name__), mock.patch.object(admin_class, "has_delete_permission", return_value=True):
                # A fresh session each time, so only this request's messages are counted
                response = self.client_for(self.superuser).post(self.delete_url(obj), {"post": "yes"})
                self.assertRedirects(
                    response, reverse(f"admin:organisation_{model._meta.model_name}_change", args=[obj.pk]),
                    fetch_redirect_response=False,
                )
                errors = [m for m in get_messages(response.wsgi_request) if m.level_tag == "error"]
                self.assertEqual(len(errors), 1)
                self.assertTrue(model.objects.filter(pk=obj.pk).exists())
                self.assertFalse(delete_audits(model, obj.pk).exists())
                self.assertFalse(self.deletion_log_entries(obj).exists())


# ---------------------------------------------------------------------------------------------------------------------
# Position parent hardening: a subordinate posted as the parent through Admin, the top position whose only other
# positions all report to it, and the path/tree helpers on a cycle written past clean().


@contextmanager
def finishes_within(seconds):
    """Fails the test instead of hanging it if the block loops endlessly (the main thread only, which tests run in)."""

    def give_up(signum, frame):
        raise AssertionError(f"did not finish within {seconds}s — endless loop?")

    previous = signal.signal(signal.SIGALRM, give_up)
    signal.alarm(seconds)
    try:
        yield
    finally:
        signal.alarm(0)
        signal.signal(signal.SIGALRM, previous)


class PositionParentAdminTests(TestCase):
    """Dean at the top; the vice-dean and the department head report to the dean, the clerk to the head."""

    def setUp(self):
        self.client = admin_client("position_parent_su")
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.college = unit(self.version, self.unit_type, "college", "College", "الكلية")
        self.department = unit(self.version, self.unit_type, "cs", "CS", "الحاسوب", self.college)
        self.kind = make_position_kind()
        self.dean = services.create_position(code="dean", name_en="Dean", name_ar="العميد", kind=self.kind, unit=self.college)
        self.vice = services.create_position(code="vice", name_en="Vice", name_ar="المعاون", unit=self.college, parent=self.dean)
        self.head = services.create_position(code="head", name_en="Head", name_ar="رئيس القسم", unit=self.department, parent=self.dean)
        self.clerk = services.create_position(code="clerk", name_en="Clerk", name_ar="الكاتب", unit=self.department, parent=self.head)

    def url(self, position):
        return reverse("admin:organisation_position_change", args=[position.pk])

    def form_data(self, position, **changes):
        data = {
            "code": position.code, "name_en": position.name_en, "name_ar": position.name_ar,
            "kind": str(position.kind_id or ""), "unit": str(position.unit_id or ""),
            "parent": str(position.parent_id or ""), "authority_rank": "0", "sort_order": "0", "is_active": "on",
        }
        data.update(changes)
        return data

    def updates_of(self, position):
        return AuditLog.objects.filter(
            action=AuditLog.Action.UPDATE, target_content_type=ContentType.objects.get_for_model(Position),
            target_object_id=position.pk,
        ).count()

    # 1. A subordinate posted as the parent
    def test_posting_a_subordinate_as_the_parent_is_refused_and_nothing_is_saved(self):
        for subordinate in (self.head, self.clerk):  # a direct report, and one two levels down
            with self.subTest(parent=subordinate.code):
                audits_before = self.updates_of(self.dean)
                response = self.client.post(self.url(self.dean), self.form_data(self.dean, parent=str(subordinate.pk)))
                self.assertEqual(response.status_code, 200)  # the form comes back with an error, no redirect
                self.assertIn("parent", response.context["adminform"].form.errors)
                self.assertIsNone(Position.objects.get(pk=self.dean.pk).parent_id)
                self.assertEqual(self.updates_of(self.dean), audits_before)

    def test_the_model_refuses_the_cycle_even_when_the_list_would_offer_it(self):
        # Second line of defence: with the parent list left unfiltered, Position.clean() still refuses the cycle
        from unittest import mock

        from .admin import PositionAdmin

        with mock.patch.object(PositionAdmin, "_limit_parent", lambda *args, **kwargs: None):
            response = self.client.post(self.url(self.dean), self.form_data(self.dean, parent=str(self.clerk.pk)))
        self.assertEqual(response.status_code, 200)
        errors = response.context["adminform"].form.errors["parent"]
        with translation.override("en"):
            self.assertIn("This move would create a circular reference.", [str(error) for error in errors])
        self.assertIsNone(Position.objects.get(pk=self.dean.pk).parent_id)

    # 2. The top position: every other position reports to it
    def test_the_top_position_is_offered_only_the_empty_choice(self):
        field = self.client.get(self.url(self.dean)).context["adminform"].form.fields["parent"]
        self.assertEqual([(str(value), str(label)) for value, label in field.choices], [("", "---------")])

    def test_the_top_position_can_still_be_edited(self):
        response = self.client.post(self.url(self.dean), self.form_data(self.dean, name_en="Dean of the College"))
        self.assertEqual(response.status_code, 302)
        dean = Position.objects.get(pk=self.dean.pk)
        self.assertEqual((dean.name_en, dean.parent_id), ("Dean of the College", None))

    def test_positions_below_it_can_still_be_created_and_moved(self):
        response = self.client.post(
            reverse("admin:organisation_position_add"),
            self.form_data(Position(code="secretary", name_en="Secretary", name_ar="السكرتير", unit=self.college),
                           parent=str(self.dean.pk)),
        )
        self.assertEqual(response.status_code, 302)
        self.assertEqual(Position.objects.get(code="secretary").parent_id, self.dean.pk)
        # The clerk moves from the head to the vice-dean: a valid parent change
        response = self.client.post(self.url(self.clerk), self.form_data(self.clerk, parent=str(self.vice.pk)))
        self.assertEqual(response.status_code, 302)
        self.assertEqual(Position.objects.get(pk=self.clerk.pk).parent_id, self.vice.pk)


class PositionCyclicDataTests(TestCase):
    """A → B → C, then the bad write C ← A (A.parent = C) made with QuerySet.update(), which skips clean()."""

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.college = unit(self.version, make_unit_type(), "college", "College", "الكلية")
        self.a = services.create_position(code="a", name_en="A", name_ar="أ", unit=self.college)
        self.b = services.create_position(code="b", name_en="B", name_ar="ب", unit=self.college, parent=self.a)
        self.c = services.create_position(code="c", name_en="C", name_ar="ج", unit=self.college, parent=self.b)
        Position.objects.filter(pk=self.a.pk).update(parent_id=self.c.pk)

    def fresh(self, position):
        return Position.objects.get(pk=position.pk)

    def test_ancestors_path_and_label_end_and_mark_the_cycle(self):
        with finishes_within(5):
            c = self.fresh(self.c)
            self.assertEqual([p.code for p in c.ancestors()], ["a", "b"])
            self.assertEqual([p.code for p in c.path()], ["a", "b", "c"])
            with translation.override("en"):
                self.assertEqual(c.path_label(), "… → A → B → C")
            self.assertTrue(ancestor_chain(c)[1])  # reported as cut short

    def test_a_map_of_the_cyclic_rows_ends_too(self):
        positions_by_id = {p.pk: p for p in Position.objects.all()}
        with finishes_within(5), self.assertNumQueries(0):
            chain, cut_short = ancestor_chain(positions_by_id[self.b.pk], positions_by_id)
        self.assertEqual(([p.code for p in chain], cut_short), (["c", "a"], True))

    def test_validation_of_positions_on_the_cycle_ends(self):
        with finishes_within(5):
            c = self.fresh(self.c)
            self.assertEqual(c._version_above(), self.version.pk)
            self.assertEqual(c._versions_below(), {self.version.pk})
            # A new position under the cycle validates without looping: nothing in the cycle can include it
            newcomer = Position(code="d", name_en="D", name_ar="د", unit=self.college, parent=c)
            newcomer.full_clean()
            # An existing member re-checked: clean() walks the cycle, stops at the repeat, and does not hang
            b = self.fresh(self.b)
            b.name_en = "B renamed"
            try:
                b.full_clean()
            except ValidationError:
                pass  # refusing is acceptable; only finishing matters here

    def test_admin_pages_render_with_the_cycle(self):
        client = admin_client("cycle_su")
        with finishes_within(10):
            self.assertEqual(client.get(reverse("admin:organisation_position_changelist")).status_code, 200)
            for position in (self.a, self.b, self.c):
                with self.subTest(position=position.code):
                    response = client.get(reverse("admin:organisation_position_change", args=[position.pk]))
                    self.assertEqual(response.status_code, 200)


class PositionReportingTreeDisplayTests(TestCase):
    """A → B → C → D (D reports to C). The bad write A.parent = C (QuerySet.update(), past clean()) closes the cycle
    A → B → C → A, with D hanging off it."""

    WARNING = "cannot be reached from a top position"

    def setUp(self):
        self.client = admin_client("reporting_tree_su")
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.college = unit(self.version, make_unit_type(), "college", "College", "الكلية")
        self.a = services.create_position(code="a", name_en="A", name_ar="أ", unit=self.college)
        self.b = services.create_position(code="b", name_en="B", name_ar="ب", unit=self.college, parent=self.a)
        self.c = services.create_position(code="c", name_en="C", name_ar="ج", unit=self.college, parent=self.b)
        self.d = services.create_position(code="d", name_en="D", name_ar="د", unit=self.college, parent=self.c)

    def page(self, position):
        response = self.client.get(reverse("admin:organisation_position_change", args=[position.pk]))
        self.assertEqual(response.status_code, 200)
        return response.content.decode()

    def link(self, position):
        return f'<a href="{reverse("admin:organisation_position_change", args=[position.pk])}">{position.name_ar}</a>'

    def test_a_sound_reporting_tree_is_shown_as_before(self):
        html = self.page(self.c)
        positions = [self.link(p) for p in (self.a, self.b, self.c, self.d)]
        at = [html.index(link) for link in positions]
        self.assertEqual(at, sorted(at))  # A, then B under it, C, D — nested in that order
        self.assertIn(f"<strong>{self.link(self.c)}", html)
        self.assertNotIn(self.WARNING, html)

    def test_a_cycle_lists_its_positions_and_those_reporting_into_it_under_a_warning(self):
        Position.objects.filter(pk=self.a.pk).update(parent_id=self.c.pk)
        for current in (self.a, self.c, self.d):  # on the cycle, and outside it but reporting into it
            with self.subTest(page=current.code), finishes_within(10):
                html = self.page(current)
                # The separate list: from the warning to the end of its own <ul> (the same links also appear
                # earlier on the page, in the reporting-chain field)
                warning_at = html.index(self.WARNING)
                stranded_list = html[warning_at:html.index("</ul>", warning_at)]
                for position in (self.a, self.b, self.c, self.d):
                    self.assertIn(self.link(position), stranded_list, position.code)
                # The page's own position is marked in the list: its whole path line is bold, ending with it
                self.assertIn(f"{self.link(current)}</strong></li>", stranded_list)
                self.assertEqual(stranded_list.count("<strong>"), 1)
        # Shown, never repaired
        self.assertEqual(Position.objects.get(pk=self.a.pk).parent_id, self.c.pk)


# ---------------------------------------------------------------------------------------------------------------------
# Tree locks against concurrent parent changes. The races need real commits between two independent connections, so
# these are TransactionTestCase (still the isolated test database; Django runs them after the TestCase classes).
# Synchronisation is deterministic: the first request is held inside its save (holding the tree lock) until the
# database itself shows the second one waiting for that lock — a condition polled against pg_locks with a deadline,
# not a sleep — then released. Every wait has a timeout, and each connection a lock_timeout, so nothing can hang.

RACE_TIMEOUT = 10  # seconds


def tree_lock_waiters(tree):
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted "
            "AND classid = %s AND objid = %s AND objsubid = 2",
            [services.TREE_LOCK_NAMESPACE, tree],
        )
        return cursor.fetchone()[0]


def wait_until(condition, timeout=5.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if condition():
            return True
        threading.Event().wait(0.02)  # the polling interval only; what is awaited is the condition
    return condition()


class RaceWorker(threading.Thread):
    """Runs `work` on this thread's own database connection and keeps its result or exception."""

    def __init__(self, name, work):
        super().__init__(name=name, daemon=True)
        self.work, self.result, self.error = work, None, None

    def run(self):
        try:
            with connection.cursor() as cursor:
                cursor.execute("SET lock_timeout = '10s'")  # backstop: a stuck lock wait errors instead of hanging
            self.result = self.work()
        except BaseException as error:  # noqa: BLE001 — reported by the test, never swallowed
            self.error = error
        finally:
            connections.close_all()


@contextmanager
def held_at_save(model, thread_name):
    """Makes `model.save()` pause, in the named thread only and only once, until released — the tree lock is held."""
    holding, release = threading.Event(), threading.Event()
    original = model.save

    def save(instance, *args, **kwargs):
        if threading.current_thread().name == thread_name and not holding.is_set():
            holding.set()
            if not release.wait(RACE_TIMEOUT):
                raise AssertionError("the held save was never released")
        return original(instance, *args, **kwargs)

    with mock.patch.object(model, "save", save):
        try:
            yield holding, release
        finally:
            release.set()


class RaceMixin:
    def race(self, model, tree, first, second):
        """`first` reaches its save holding the lock; `second` starts; the test waits until PostgreSQL shows `second`
        waiting for the same tree lock; then `first` is released and commits, and `second` goes on."""
        with held_at_save(model, "first") as (holding, release):
            one = RaceWorker("first", first)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the first request never reached its save: {one.error!r}")
            two = RaceWorker("second", second)
            two.start()
            waited = wait_until(lambda: tree_lock_waiters(tree) > 0)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertTrue(waited, "the second request did not wait for the tree lock")
        return one, two

    def assert_refused_as_a_cycle(self, error):
        self.assertIsInstance(error, ValidationError)
        self.assertIn("parent", error.message_dict)
        with translation.override("en"):
            self.assertIn("This move would create a circular reference.", error.message_dict["parent"])

    def audits(self, action, obj):
        return AuditLog.objects.filter(
            action=action, target_content_type=ContentType.objects.get_for_model(obj), target_object_id=obj.pk,
        ).count()


class ConcurrentServiceTreeTests(RaceMixin, TransactionTestCase):
    # Restore the migrated rows (content types included) before each test: a serialized class that ran earlier
    # (accounts.UserTypesMigrationTests) flushes without post_migrate, and the audit rows need those content types.
    serialized_rollback = True

    def setUp(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = unit(self.version, self.unit_type, "root", "Root", "الجذر")

    def test_update_position_two_requests_cannot_close_a_cycle(self):
        a = services.create_position(code="a", name_en="A", name_ar="أ", unit=self.root)
        b = services.create_position(code="b", name_en="B", name_ar="ب", unit=self.root)

        def a_under_b():
            position = Position.objects.get(pk=a.pk)
            position.parent_id = b.pk
            return services.update_position(position=position)

        def b_under_a():
            position = Position.objects.get(pk=b.pk)
            position.parent_id = a.pk
            return services.update_position(position=position)

        one, two = self.race(Position, services.POSITION_TREE, a_under_b, b_under_a)
        self.assertIsNone(one.error)
        self.assert_refused_as_a_cycle(two.error)  # it saw the first request's committed change
        self.assertEqual(
            dict(Position.objects.filter(pk__in=[a.pk, b.pk]).values_list("pk", "parent_id")), {a.pk: b.pk, b.pk: None}
        )
        self.assertEqual((self.audits(AuditLog.Action.UPDATE, a), self.audits(AuditLog.Action.UPDATE, b)), (1, 0))

    def test_move_unit_four_units_cannot_close_a_cycle(self):
        # P → Q and S → T under the root; moving P under T and S under Q at once would close P → T → S → Q → P, and the
        # two moves lock disjoint rows ({P, T} and {S, Q}) — only the tree lock serialises them
        p = unit(self.version, self.unit_type, "p", "P", "ب", self.root)
        q = unit(self.version, self.unit_type, "q", "Q", "ق", p)
        s = unit(self.version, self.unit_type, "s", "S", "س", self.root)
        t = unit(self.version, self.unit_type, "t", "T", "ت", s)

        one, two = self.race(
            OrganisationUnit, services.UNIT_TREE,
            lambda: services.move_unit(unit=p, new_parent=t, actor=SYSTEM),
            lambda: services.move_unit(unit=s, new_parent=q, actor=SYSTEM),
        )
        self.assertIsNone(one.error)
        self.assert_refused_as_a_cycle(two.error)
        parents = dict(OrganisationUnit.objects.values_list("pk", "parent_id"))
        self.assertEqual((parents[p.pk], parents[s.pk]), (t.pk, self.root.pk))
        for node in (p, q, s, t):  # every unit still reaches the root
            self.assertEqual(OrganisationUnit.objects.get(pk=node.pk).path()[0], self.root)
        self.assertEqual(self.audits(AuditLog.Action.UPDATE, s), 0)

    def test_a_move_with_a_stale_parent_waits_for_the_tree_lock_and_sees_the_committed_move(self):
        # Same four units; the second request moves S under a copy of Q whose ancestor chain (Q → P → Root) was cached
        # before the first request's move of P under T committed. (update_unit() moves nothing any more: a parent
        # change there is refused — test_update_unit_never_moves_a_unit)
        p = unit(self.version, self.unit_type, "p", "P", "ب", self.root)
        q = unit(self.version, self.unit_type, "q", "Q", "ق", p)
        s = unit(self.version, self.unit_type, "s", "S", "س", self.root)
        t = unit(self.version, self.unit_type, "t", "T", "ت", s)

        def s_under_q():
            stale_q = OrganisationUnit.objects.get(pk=q.pk)
            stale_q.path()  # caches Q → P → Root
            fresh_s = OrganisationUnit.objects.get(pk=s.pk)
            return services.move_unit(unit=fresh_s, new_parent=stale_q, actor=SYSTEM)

        one, two = self.race(
            OrganisationUnit, services.UNIT_TREE, lambda: services.move_unit(unit=p, new_parent=t, actor=SYSTEM), s_under_q,
        )
        self.assertIsNone(one.error)
        self.assert_refused_as_a_cycle(two.error)
        parents = dict(OrganisationUnit.objects.values_list("pk", "parent_id"))
        self.assertEqual((parents[p.pk], parents[s.pk]), (t.pk, self.root.pk))
        self.assertEqual(self.audits(AuditLog.Action.UPDATE, s), 0)


class ConcurrentAdminTreeTests(RaceMixin, TransactionTestCase):
    serialized_rollback = True  # see ConcurrentServiceTreeTests

    def setUp(self):
        self.superuser = User.objects.create_superuser(username="race_su", password=None)  # force_login() needs none
        make_move_unit_code()
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = unit(self.version, self.unit_type, "root", "Root", "الجذر")
        self.a = services.create_position(code="a", name_en="A", name_ar="أ", unit=self.root)
        self.b = services.create_position(code="b", name_en="B", name_ar="ب", unit=self.root)
        self.clients = []
        for _ in range(2):
            client = Client()
            client.force_login(self.superuser)
            self.clients.append(client)

    def post_parent(self, client, position, parent):
        return client.post(reverse("admin:organisation_position_change", args=[position.pk]), {
            "code": position.code, "name_en": position.name_en, "name_ar": position.name_ar, "kind": "",
            "unit": str(self.root.pk), "parent": str(parent.pk), "authority_rank": "0", "sort_order": "0",
            "is_active": "on",
        })

    def test_two_admin_saves_one_succeeds_the_other_gets_a_form_error(self):
        one, two = self.race(
            Position, services.POSITION_TREE,
            lambda: self.post_parent(self.clients[0], self.a, self.b),
            lambda: self.post_parent(self.clients[1], self.b, self.a),
        )
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)  # no server error
        self.assertEqual(one.result.status_code, 302)
        self.assertEqual(two.result.status_code, 200)  # the change form again, with the error
        self.assertIn(b"This move would create a circular reference.", two.result.content)
        self.assertEqual(
            dict(Position.objects.filter(pk__in=[self.a.pk, self.b.pk]).values_list("pk", "parent_id")),
            {self.a.pk: self.b.pk, self.b.pk: None},
        )
        # One audit event and one admin log entry, for the saved change only
        self.assertEqual(
            (self.audits(AuditLog.Action.UPDATE, self.a), self.audits(AuditLog.Action.UPDATE, self.b)), (1, 0)
        )
        changes = LogEntry.objects.filter(content_type=ContentType.objects.get_for_model(Position), action_flag=CHANGE)
        self.assertEqual(list(changes.values_list("object_id", flat=True)), [str(self.a.pk)])

    def post_unit_parent(self, client, node, parent):
        return client.post(reverse("admin:organisation_organisationunit_change", args=[node.pk]), {
            "unit_type": str(node.unit_type_id), "parent": str(parent.pk), "predecessor": "",
            "name_en": node.name_en, "name_ar": node.name_ar, "code": node.code, "is_active": "on",
        })

    def test_two_admin_unit_moves_one_succeeds_the_other_gets_a_form_error(self):
        # P → Q and S → T under the root; the two moves (P under T, S under Q) would close P → T → S → Q → P
        p = unit(self.version, self.unit_type, "p", "P", "ب", self.root)
        q = unit(self.version, self.unit_type, "q", "Q", "ق", p)
        s = unit(self.version, self.unit_type, "s", "S", "س", self.root)
        t = unit(self.version, self.unit_type, "t", "T", "ت", s)

        one, two = self.race(
            OrganisationUnit, services.UNIT_TREE,
            lambda: self.post_unit_parent(self.clients[0], p, t),
            lambda: self.post_unit_parent(self.clients[1], s, q),
        )
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)  # no server error
        self.assertEqual(one.result.status_code, 302)
        self.assertEqual(two.result.status_code, 200)  # the change form again, with the error
        self.assertIn(b"This move would create a circular reference.", two.result.content)
        parents = dict(OrganisationUnit.objects.values_list("pk", "parent_id"))
        self.assertEqual((parents[p.pk], parents[s.pk]), (t.pk, self.root.pk))
        for node in (p, q, s, t):  # every unit still reaches the root
            self.assertEqual(OrganisationUnit.objects.get(pk=node.pk).path()[0], self.root)


class TreeLockGuardTests(TransactionTestCase):
    # Like every TransactionTestCase here: a serialized class following one that is not would restore content
    # types over the ones its flush re-created under new ids
    serialized_rollback = True

    def own_tree_locks(self):
        with connection.cursor() as cursor:
            cursor.execute(
                "SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid() AND granted "
                "AND classid = %s",
                [services.TREE_LOCK_NAMESPACE],
            )
            return cursor.fetchone()[0]

    def test_outside_a_transaction_is_refused(self):
        with self.assertRaises(RuntimeError):
            services.lock_tree(services.POSITION_TREE)
        self.assertEqual(self.own_tree_locks(), 0)

    def test_an_isolation_level_other_than_read_committed_is_refused(self):
        for level in ("REPEATABLE READ", "SERIALIZABLE"):
            with self.subTest(level=level):
                with transaction.atomic():
                    with connection.cursor() as cursor:
                        cursor.execute(f"SET TRANSACTION ISOLATION LEVEL {level}")
                    with self.assertRaises(ImproperlyConfigured):
                        services.lock_tree(services.UNIT_TREE)
                    self.assertEqual(self.own_tree_locks(), 0)

    def test_the_lock_is_held_until_the_transaction_ends(self):
        with transaction.atomic():
            services.lock_tree(services.POSITION_TREE)
            services.lock_tree(services.POSITION_TREE)  # re-entrant within the same transaction
            self.assertGreaterEqual(self.own_tree_locks(), 1)
        self.assertEqual(self.own_tree_locks(), 0)

    def test_the_two_trees_have_separate_keys(self):
        self.assertNotEqual(services.POSITION_TREE, services.UNIT_TREE)
        with transaction.atomic():
            services.lock_tree(services.POSITION_TREE)
            services.lock_tree(services.UNIT_TREE)
            with connection.cursor() as cursor:
                cursor.execute(
                    "SELECT objid FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid() "
                    "AND classid = %s ORDER BY objid",
                    [services.TREE_LOCK_NAMESPACE],
                )
                self.assertEqual([row[0] for row in cursor.fetchall()], [services.POSITION_TREE, services.UNIT_TREE])


class PositionAdminSaveThroughServiceTests(TestCase):
    """Admin saves go through services.save_position(): one audit event and one admin log entry each, other fields as
    the form left them."""

    def setUp(self):
        self.client = admin_client("save_service_su")
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.root = unit(self.version, make_unit_type(), "root", "Root", "الجذر")
        self.kind = make_position_kind()

    def events(self, action, position):
        return AuditLog.objects.filter(
            action=action, target_content_type=ContentType.objects.get_for_model(Position), target_object_id=position.pk,
        ).count()

    def entries(self, flag, position):
        return LogEntry.objects.filter(
            content_type=ContentType.objects.get_for_model(Position), object_id=str(position.pk), action_flag=flag,
        ).count()

    def test_add_and_change_record_one_event_and_one_log_entry_each(self):
        data = {
            "code": "dean", "name_en": "Dean", "name_ar": "العميد", "kind": str(self.kind.pk), "unit": str(self.root.pk),
            "parent": "", "authority_rank": "5", "sort_order": "3", "is_leadership": "on", "is_active": "on",
        }
        response = self.client.post(reverse("admin:organisation_position_add"), data)
        self.assertEqual(response.status_code, 302)
        dean = Position.objects.get(code="dean")
        self.assertEqual(
            (dean.kind_id, dean.unit_id, dean.authority_rank, dean.sort_order, dean.is_leadership),
            (self.kind.pk, self.root.pk, 5, 3, True),
        )
        self.assertEqual((self.events(AuditLog.Action.CREATE, dean), self.entries(ADDITION, dean)), (1, 1))

        response = self.client.post(
            reverse("admin:organisation_position_change", args=[dean.pk]), {**data, "name_en": "Dean of the College"}
        )
        self.assertEqual(response.status_code, 302)
        self.assertEqual(Position.objects.get(pk=dean.pk).name_en, "Dean of the College")
        self.assertEqual((self.events(AuditLog.Action.UPDATE, dean), self.entries(CHANGE, dean)), (1, 1))
        self.assertEqual(self.events(AuditLog.Action.CREATE, dean), 1)
