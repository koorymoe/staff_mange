import datetime
from unittest import mock

from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import transaction
from django.test import TestCase, TransactionTestCase
from django.utils import timezone

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.audit.models import SYSTEM_KEY, AuditLog
from apps.authorization import engine
from apps.authorization import services as authorization_services
from apps.authorization.models import RoleAssignment
from apps.authorization.tests.test_concurrency import lock_waiters
from core.system_actor import system_actor

from . import services
from .models import OrganisationUnit
from .tests import RACE_TIMEOUT, RaceWorker, held_at_save, make_organisation, make_structure_version, make_unit_type, unit, wait_until

SETUP = system_actor("test setup")
MOVE = services.MOVE_UNIT


class MoveFixture:
    """root → college → department, root → faculty; ali asks."""

    def make_tree(self):
        self.org = make_organisation()
        self.version = make_structure_version(self.org)
        self.unit_type = make_unit_type()
        self.root = unit(self.version, self.unit_type, "root", "Root", "الجذر")
        self.college = unit(self.version, self.unit_type, "college", "College", "الكلية", self.root)
        self.department = unit(self.version, self.unit_type, "dept", "Department", "القسم", self.college)
        self.faculty = unit(self.version, self.unit_type, "faculty", "Faculty", "الكلية الأخرى", self.root)
        self.superuser = create_account(username="root", is_staff=True, is_superuser=True, actor=SETUP)
        self.ali = create_account(username="ali", actor=SETUP)
        self.roles = 0

    def make_code(self):
        self.code = authorization_services.create_permission(actor=SETUP, code=MOVE, name_en="Move a unit")
        return self.code

    def grant(self, scope_type, conditions=(), valid_from=None, **anchor):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"mover-{self.roles}", name_en="Mover")
        link = authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.code)
        for condition in conditions:
            authorization_services.attach_condition(actor=SETUP, role_permission=link, condition=condition)
        scope, _created = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)
        return authorization_services.assign_role(actor=SETUP, profile=self.ali.profile, role=role, scope=scope,
                                                  valid_from=valid_from)

    def parent_of(self, node):
        return OrganisationUnit.objects.values_list("parent_id", flat=True).get(pk=node.pk)

    def move_department_to_faculty(self, actor=None):
        return services.move_unit(unit=self.department, new_parent=self.faculty, actor=actor or self.ali)

    def moves_audited(self):
        return AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_object_id=self.department.pk,
                                       target_content_type__model="organisationunit")


class UpdateUnitNeverMovesTests(MoveFixture, TestCase):
    def setUp(self):
        self.make_tree()

    def test_update_unit_never_moves_a_unit(self):
        for actor in (self.superuser, SETUP, None):
            for new_parent in (self.faculty, None):
                with self.subTest(actor=actor, new_parent=new_parent):
                    department = OrganisationUnit.objects.get(pk=self.department.pk)
                    department.parent = new_parent
                    department.name_en = "Renamed"
                    with self.assertRaises(ValidationError) as refused:
                        services.update_unit(unit=department, actor=actor)
                    self.assertIn("parent", refused.exception.message_dict)
        department = OrganisationUnit.objects.get(pk=self.department.pk)
        self.assertEqual((department.parent_id, department.name_en), (self.college.pk, "Department"))

    def test_update_unit_still_saves_the_other_edits(self):
        department = OrganisationUnit.objects.get(pk=self.department.pk)
        department.name_en = "Computer Science"
        services.update_unit(unit=department, actor=self.superuser)
        self.assertEqual(OrganisationUnit.objects.get(pk=self.department.pk).name_en, "Computer Science")


class MoveUnitActorTests(MoveFixture, TestCase):
    def setUp(self):
        self.make_tree()

    def test_no_actor_is_a_programming_error_and_moves_nothing(self):
        self.make_code()
        with self.assertRaises(ImproperlyConfigured):
            services.move_unit(unit=self.department, new_parent=self.faculty, actor=None)
        self.assertEqual(self.parent_of(self.department), self.college.pk)

    def test_a_system_operation_moves_without_the_code_and_is_audited_as_one(self):
        moved = self.move_department_to_faculty(actor=SETUP)
        self.assertEqual(moved.parent_id, self.faculty.pk)
        event = self.moves_audited().get()
        self.assertEqual((event.actor, event.changes[SYSTEM_KEY]), (None, {"operation": "test setup"}))

    def test_without_the_code_even_a_superuser_is_refused(self):
        with self.assertRaises(PermissionDenied):
            self.move_department_to_faculty(actor=self.superuser)
        self.assertEqual(self.parent_of(self.department), self.college.pk)
        self.assertFalse(self.moves_audited().exists())

    def test_with_the_code_inactive_even_a_superuser_is_refused(self):
        authorization_services.set_permission_active(actor=SETUP, permission=self.make_code(), is_active=False)
        with self.assertRaises(PermissionDenied):
            self.move_department_to_faculty(actor=self.superuser)
        self.assertEqual(self.parent_of(self.department), self.college.pk)

    def test_an_active_superuser_moves_once_the_code_exists(self):
        self.make_code()
        self.move_department_to_faculty(actor=self.superuser)
        self.assertEqual(self.parent_of(self.department), self.faculty.pk)
        self.assertEqual(self.moves_audited().get().actor, self.superuser)

    def test_a_superuser_demoted_in_the_database_is_refused(self):
        self.make_code()
        User.objects.filter(pk=self.superuser.pk).update(is_superuser=False)
        with self.assertRaises(PermissionDenied):
            self.move_department_to_faculty(actor=self.superuser)  # its copy still says superuser
        self.assertEqual(self.parent_of(self.department), self.college.pk)


class MoveUnitGrantTests(MoveFixture, TestCase):
    def setUp(self):
        self.make_tree()
        self.make_code()

    def assert_refused(self):
        with self.assertRaises(PermissionDenied):
            self.move_department_to_faculty()
        self.assertEqual(self.parent_of(self.department), self.college.pk)
        self.assertFalse(self.moves_audited().exists())

    def test_no_grant_is_refused(self):
        self.assert_refused()

    def test_one_grant_covering_where_it_is_and_where_it_goes_moves_it(self):
        assignment = self.grant("SUBTREE", organisation_unit=self.root)
        self.move_department_to_faculty()
        self.assertEqual(self.parent_of(self.department), self.faculty.pk)
        self.assertEqual(self.moves_audited().get().actor, self.ali)
        self.assertEqual(engine.authorize(self.ali, MOVE, self.department).grant["origin_id"], assignment.pk)

    def test_covering_only_where_it_is_is_refused(self):
        self.grant("SUBTREE", organisation_unit=self.college)
        self.assert_refused()

    def test_covering_only_where_it_goes_is_refused(self):
        self.grant("SUBTREE", organisation_unit=self.faculty)
        self.assert_refused()

    def test_two_grants_each_covering_one_side_are_refused(self):
        self.grant("SUBTREE", organisation_unit=self.college)
        self.grant("SUBTREE", organisation_unit=self.faculty)
        self.assert_refused()

    def test_a_grant_on_the_moved_unit_alone_does_not_move_it(self):
        # The places are the old parent and the new one, not the unit: a grant on the department covers neither
        self.grant("UNIT", organisation_unit=self.department)
        self.grant("SUBTREE", organisation_unit=self.department)
        self.assert_refused()

    def test_a_subtree_grant_cannot_carry_its_own_top_unit_elsewhere(self):
        self.grant("SUBTREE", organisation_unit=self.college)
        with self.assertRaises(PermissionDenied):
            services.move_unit(unit=self.college, new_parent=self.faculty, actor=self.ali)
        self.assertEqual(self.parent_of(self.college), self.root.pk)

    def test_a_subtree_grant_moves_units_within_its_subtree(self):
        lab = unit(self.version, self.unit_type, "lab", "Lab", "مختبر", self.college)
        self.grant("SUBTREE", organisation_unit=self.college)
        services.move_unit(unit=lab, new_parent=self.department, actor=self.ali)
        self.assertEqual(self.parent_of(lab), self.department.pk)

    def test_the_root_place_is_the_version_which_only_an_organisation_grant_covers(self):
        # Moving the root under one of its own units is a cycle; the place check comes first and the tree rule refuses
        self.grant("SUBTREE", organisation_unit=self.root)
        with self.assertRaises(PermissionDenied):
            services.move_unit(unit=self.root, new_parent=self.faculty, actor=self.ali)
        self.grant("ORGANISATION", organisation=self.org)
        with self.assertRaises(ValidationError):
            services.move_unit(unit=self.root, new_parent=self.faculty, actor=self.ali)
        self.assertIsNone(self.parent_of(self.root))

    def test_an_inactive_account_is_refused(self):
        self.grant("ORGANISATION", organisation=self.org)
        User.objects.filter(pk=self.ali.pk).update(is_active=False)
        self.assert_refused()

    def test_a_revoked_or_expired_grant_is_refused(self):
        assignment = self.grant("ORGANISATION", organisation=self.org)
        authorization_services.update_role_assignment(
            actor=SETUP, assignment=assignment, valid_from=timezone.localdate() - datetime.timedelta(days=9),
            valid_until=timezone.localdate() - datetime.timedelta(days=1),
        )
        self.assert_refused()

    def test_a_condition_failing_refuses(self):
        window = authorization_services.create_condition(actor=SETUP, condition_type="TIME_WINDOW",
                                                         params={"start_time": "08:00", "end_time": "09:00"})
        # Started before the pinned moments below: the refusal at 10:00 is the window's, not a grant not yet started
        self.grant("ORGANISATION", conditions=[window], valid_from=datetime.date(2026, 1, 1), organisation=self.org)
        with mock.patch.object(engine, "_now", return_value=timezone.make_aware(datetime.datetime(2026, 10, 12, 10, 0))):
            self.assert_refused()
        with mock.patch.object(engine, "_now", return_value=timezone.make_aware(datetime.datetime(2026, 10, 12, 8, 30))):
            self.move_department_to_faculty()
        self.assertEqual(self.parent_of(self.department), self.faculty.pk)

    def test_a_draft_version_is_built_with_an_organisation_scope(self):
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        draft_root = unit(draft, self.unit_type, "d-root", "Draft root", "مسودة")
        draft_a = unit(draft, self.unit_type, "d-a", "A", "أ", draft_root)
        draft_b = unit(draft, self.unit_type, "d-b", "B", "ب", draft_root)
        draft_c = unit(draft, self.unit_type, "d-c", "C", "ج", draft_a)
        self.grant("ORGANISATION", organisation=self.org)
        services.move_unit(unit=draft_c, new_parent=draft_b, actor=self.ali)
        self.assertEqual(self.parent_of(draft_c), draft_b.pk)

    def test_an_archived_version_is_refused(self):
        self.grant("ORGANISATION", organisation=self.org)
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2027, 1, 1), code_suffix="v2")
        services.activate_structure_version(actor=system_actor("test setup"), version=draft, effective_from=datetime.date(2027, 1, 1))
        self.assert_refused()

    def test_a_refusal_inside_the_callers_transaction_leaves_no_trace(self):
        # The refusal's AUTHZ_DECISION record is written in the same transaction and goes with its rollback (by design)
        with self.assertRaises(PermissionDenied):
            with transaction.atomic():
                self.move_department_to_faculty()
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).exists())
        self.assertEqual(self.parent_of(self.department), self.college.pk)


class MoveUnitLockTests(MoveFixture, TransactionTestCase):
    """Two real connections: the first request is held inside its save, holding its locks; every wait has a timeout."""

    serialized_rollback = True

    def setUp(self):
        self.make_tree()
        self.make_code()

    def test_a_move_waits_for_a_revocation_and_then_is_refused(self):
        assignment = self.grant("SUBTREE", organisation_unit=self.root)

        def revoke():
            return authorization_services.revoke_role(actor=system_actor("race"), assignment=assignment, reason="left")

        def move():
            return self.move_department_to_faculty(actor=User.objects.get(pk=self.ali.pk))

        with held_at_save(RoleAssignment, "first") as (holding, release):
            one = RaceWorker("first", revoke)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the revocation never reached its save: {one.error!r}")
            two = RaceWorker("second", move)
            two.start()
            waited = wait_until(lambda: lock_waiters() > 0)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertEqual(self.parent_of(self.department), self.college.pk)
        self.assertTrue(waited, "the move did not wait for the revocation's locks")
