import datetime

from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.db import DatabaseError, transaction
from django.test import TestCase, TransactionTestCase

from apps.accounts.models import User
from apps.accounts.services.account import create_account
from apps.audit.models import SYSTEM_KEY, AuditLog
from apps.authorization import services as authorization_services
from apps.authorization.models import Permission, RoleAssignment
from apps.authorization.tests.test_concurrency import lock_waiters
from core.system_actor import system_actor

from . import services
from .models import OrganisationUnit, Position, PositionAssignment
from .tests import RACE_TIMEOUT, RaceWorker, held_at_save, make_structure_version, unit, wait_until
from .tests_assignments import SETUP, AssignmentFixture

D = datetime.date


class AssignAuthorizationFixture(AssignmentFixture):
    """The assignment fixture (root → college; dean and a multi-holder lecturer at the college, a general secretary),
    a faculty beside the college, and omar's account acting."""

    def make_world(self):
        self.make_structure()
        self.faculty = unit(self.version, self.unit_type, "faculty", "Faculty", "الكلية الأخرى", self.root)
        self.clerk = self.omar.user
        self.roles = 0

    def grant(self, scope_type, profile=None, **anchor):
        self.roles += 1
        role = authorization_services.create_role(actor=SETUP, code=f"assigner-{self.roles}", name_en="Assigner")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.assign_code)
        scope, _created = authorization_services.get_or_create_scope(actor=SETUP, scope_type=scope_type, **anchor)
        return authorization_services.assign_role(actor=SETUP, profile=profile or self.omar, role=role, scope=scope)

    def confer(self, position, scope_type):
        role = authorization_services.create_role(actor=SETUP, code=f"conferred-{position.code}", name_en="Conferred")
        return authorization_services.create_position_role(actor=SETUP, role=role, scope_type=scope_type, position=position)

    def give_dean(self, actor=..., profile=None):
        actor = self.clerk if actor is ... else actor
        return services.assign_position(actor=actor, profile=profile or self.ali, position=self.dean, start_date=D(2026, 1, 1))

    def created(self):
        return AuditLog.objects.filter(action=AuditLog.Action.CREATE, target_content_type__model="positionassignment")

    def assert_refused(self, call=None):
        # Nothing is added: no assignment, no CREATE event (whatever the test set up before)
        before = (PositionAssignment.objects.count(), self.created().count())
        with self.assertRaises(PermissionDenied):
            (call or self.give_dean)()
        self.assertEqual((PositionAssignment.objects.count(), self.created().count()), before)


class AssignAuthorizationTests(AssignAuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_a_person_with_a_grant_covering_the_seat_assigns_and_is_audited(self):
        self.grant("SUBTREE", organisation_unit=self.college)
        assignment = self.give_dean()
        self.assertEqual((assignment.profile, assignment.organisation_unit), (self.ali, self.college))
        self.assertEqual(self.created().get().actor, self.clerk)

    def test_without_a_grant_or_outside_its_scope_is_refused(self):
        self.assert_refused()
        self.grant("SUBTREE", organisation_unit=self.faculty)
        self.assert_refused()
        self.grant("UNIT", organisation_unit=self.root)  # the root unit only, not the college under it
        self.assert_refused()

    def test_the_code_missing_or_inactive_refuses_even_a_superuser(self):
        authorization_services.set_permission_active(actor=SETUP, permission=self.assign_code, is_active=False)
        self.assert_refused(lambda: self.give_dean(actor=self.root_user))
        Permission.objects.filter(pk=self.assign_code.pk).delete()  # test data only: no code at all
        self.assert_refused(lambda: self.give_dean(actor=self.root_user))

    def test_nobody_assigns_themselves_a_superuser_or_a_granted_person_included(self):
        self.assert_refused(lambda: self.give_dean(actor=self.root_user, profile=self.root_user.profile))
        self.grant("ORGANISATION", organisation=self.org)
        self.assert_refused(lambda: self.give_dean(profile=self.omar))

    def test_the_grant_must_reach_every_scope_the_position_confers(self):
        self.confer(self.dean, "SUBTREE")
        self.grant("UNIT", organisation_unit=self.college)
        self.assert_refused()
        self.grant("SUBTREE", organisation_unit=self.college)
        self.give_dean()

    def test_a_grant_held_through_a_position_needs_a_rank_at_least_as_high(self):
        self.dean.authority_rank = 5
        services.save_position(position=self.dean)
        registrar = services.create_position(code="registrar", name_en="Registrar", unit=self.root, authority_rank=4)
        role = authorization_services.create_role(actor=SETUP, code="registrar-role", name_en="Registrar")
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=self.assign_code)
        authorization_services.create_position_role(actor=SETUP, role=role, scope_type="SUBTREE", position=registrar)
        services.assign_position(actor=SETUP, profile=self.omar, position=registrar, start_date=D(2026, 1, 1))
        self.assert_refused()
        registrar.authority_rank = 5  # an equal rank is enough
        services.save_position(position=registrar)
        self.give_dean()

    def test_an_inactive_or_demoted_account_is_refused(self):
        self.grant("ORGANISATION", organisation=self.org)
        User.objects.filter(pk=self.clerk.pk).update(is_active=False)
        self.assert_refused()
        User.objects.filter(pk=self.root_user.pk).update(is_superuser=False)
        self.assert_refused(lambda: self.give_dean(actor=self.root_user))  # its copy still says superuser

    def test_a_system_operation_needs_no_code_and_no_actor_is_a_programming_error(self):
        Permission.objects.filter(pk=self.assign_code.pk).delete()
        assignment = self.give_dean(actor=system_actor("import"))
        self.assertEqual(self.created().get(target_object_id=assignment.pk).changes[SYSTEM_KEY], {"operation": "import"})
        with self.assertRaises(ImproperlyConfigured):
            self.give_dean(actor=None, profile=self.sara)
        self.assertEqual(PositionAssignment.objects.count(), 1)

    def test_a_refusal_leaves_nothing_behind_not_even_its_record(self):
        # The refusal is recorded in the service's own transaction, which its PermissionDenied rolls back (by design:
        # no separate connection) — so neither the assignment, its CREATE event nor the AUTHZ_DECISION row remains
        with self.assertRaises(PermissionDenied):
            with transaction.atomic():
                self.give_dean()
        self.assert_refused()
        self.assertFalse(PositionAssignment.objects.exists())
        self.assertFalse(AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).exists())

    def test_the_seats_own_rules_still_apply_to_a_granted_person(self):
        self.grant("ORGANISATION", organisation=self.org)
        self.give_dean()
        with self.assertRaises(ValidationError):  # the single-holder seat is taken for that period
            services.assign_position(actor=self.clerk, profile=self.sara, position=self.dean, start_date=D(2026, 6, 1))
        with self.assertRaises(ValidationError):  # no ACTING on a multi-holder seat
            services.assign_position(actor=self.clerk, profile=self.sara, position=self.lecturer, start_date=D(2026, 6, 1),
                                     end_date=D(2026, 6, 30), assignment_type=PositionAssignment.Type.ACTING)
        with self.assertRaises(ValidationError):  # a placed position only at its own unit
            services.assign_position(actor=self.clerk, profile=self.sara, position=self.dean, start_date=D(2027, 1, 1),
                                     organisation_unit=self.faculty)
        self.assertEqual(PositionAssignment.objects.count(), 1)

    def test_a_general_position_is_assigned_where_the_grant_covers(self):
        self.grant("SUBTREE", organisation_unit=self.faculty)
        services.assign_position(actor=self.clerk, profile=self.ali, position=self.secretary, start_date=D(2026, 1, 1),
                                 organisation_unit=self.faculty)
        with self.assertRaises(PermissionDenied):
            services.assign_position(actor=self.clerk, profile=self.sara, position=self.secretary, start_date=D(2026, 1, 1),
                                     organisation_unit=self.college)
        self.assertEqual(PositionAssignment.objects.count(), 1)


class AssignAuthorizationLockTests(AssignAuthorizationFixture, TransactionTestCase):
    """Two real connections: the first request is held inside its save, holding its locks; every wait has a timeout."""

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def test_an_assignment_waits_for_a_revocation_and_then_is_refused(self):
        granted = self.grant("SUBTREE", organisation_unit=self.college)

        def revoke():
            return authorization_services.revoke_role(actor=system_actor("race"), assignment=granted, reason="left")

        def assign():
            return self.give_dean(actor=User.objects.get(pk=self.clerk.pk))

        with held_at_save(RoleAssignment, "first") as (holding, release):
            one = RaceWorker("first", revoke)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the revocation never reached its save: {one.error!r}")
            two = RaceWorker("second", assign)
            two.start()
            waited = wait_until(lambda: lock_waiters() > 0)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertFalse(PositionAssignment.objects.exists())
        self.assertTrue(waited, "the assignment did not wait for the revocation's locks")

    def test_the_acting_account_is_locked_before_the_position(self):
        # While another request holds the position's row, the assignment already holds the acting account's row: a
        # demotion of that account waits for the assignment, never the other way round
        self.grant("SUBTREE", organisation_unit=self.college)

        def hold_position():
            with transaction.atomic():
                dean = Position.objects.select_for_update().get(pk=self.dean.pk)
                dean.name_en = "Dean of the college"
                return services.save_position(position=dean)

        def assign():
            return self.give_dean(actor=User.objects.get(pk=self.clerk.pk))

        with held_at_save(Position, "first") as (holding, release):
            one = RaceWorker("first", hold_position)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the position change never reached its save: {one.error!r}")
            two = RaceWorker("second", assign)
            two.start()
            try:
                self.assertTrue(wait_until(lambda: lock_waiters() > 0), "the assignment did not wait for the position")
                with transaction.atomic():
                    # The account's row is already the assignment's: taking it here must wait, so NOWAIT refuses
                    with self.assertRaises(DatabaseError):
                        list(User.objects.select_for_update(nowait=True).filter(pk=self.clerk.pk))
            finally:
                # Released whatever the assertions above say, so no request is left holding its locks
                release.set()
                one.join(RACE_TIMEOUT)
                two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)
        self.assertEqual(PositionAssignment.objects.get().profile, self.ali)


class AssignRefusalRevealsNothingTests(AssignAuthorizationFixture, TestCase):
    """The decision comes before the seat's own checks: a person it refuses learns nothing of the seat."""

    def setUp(self):
        self.make_world()
        self.ghost = OrganisationUnit(pk=987654)  # no such unit

    def attempts(self):
        # (label, call) for each seat whose own checks would say something specific
        return (
            ("an inactive unit chain", lambda actor: services.assign_position(
                actor=actor, profile=self.ali, position=self.lecturer, start_date=D(2026, 1, 1))),
            ("an inactive position", lambda actor: services.assign_position(
                actor=actor, profile=self.ali, position=self.inactive, start_date=D(2026, 1, 1))),
            ("wrong dates", lambda actor: services.assign_position(
                actor=actor, profile=self.ali, position=self.secretary, organisation_unit=self.root,
                start_date=D(2026, 1, 2), end_date=D(2026, 1, 1))),
            ("a unit that does not exist", lambda actor: services.assign_position(
                actor=actor, profile=self.ali, position=self.secretary, organisation_unit=self.ghost, start_date=D(2026, 1, 1))),
            ("a general position with no unit", lambda actor: services.assign_position(
                actor=actor, profile=self.ali, position=self.secretary, start_date=D(2026, 1, 1))),
            ("a placed position at another unit", lambda actor: services.assign_position(
                actor=actor, profile=self.ali, position=self.dean, organisation_unit=self.faculty, start_date=D(2026, 1, 1))),
        )

    def prepare_seats(self):
        self.inactive = services.create_position(code="inactive", name_en="Inactive", unit=self.faculty, is_active=False)
        services.deactivate_unit(unit=self.college)  # the lecturer's unit

    def test_a_person_without_a_grant_gets_the_same_bare_refusal_every_time(self):
        self.prepare_seats()
        for label, call in self.attempts():
            with self.subTest(seat=label):
                with self.assertRaises(PermissionDenied) as refused:
                    call(self.clerk)
                self.assertEqual(str(refused.exception), "You do not have permission to perform this operation.")
        self.assertFalse(PositionAssignment.objects.exists())

    def test_an_archived_version_is_no_different(self):
        services.activate_structure_version(actor=system_actor("test setup"), version=make_structure_version(self.org, is_active=False, code_suffix="v2"))
        with self.assertRaises(PermissionDenied):
            self.give_dean()

    def test_a_grant_elsewhere_reveals_nothing_either(self):
        self.prepare_seats()
        self.grant("UNIT", organisation_unit=self.department_elsewhere())
        for label, call in self.attempts():
            with self.subTest(seat=label), self.assertRaises(PermissionDenied):
                call(self.clerk)

    def department_elsewhere(self):
        return unit(self.version, self.unit_type, "elsewhere", "Elsewhere", "مكان آخر", self.root)

    def test_an_active_superuser_keeps_the_precise_errors(self):
        self.prepare_seats()
        for label, call in self.attempts():
            with self.subTest(seat=label), self.assertRaises(ValidationError):
                call(self.root_user)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_a_person_whose_grant_covers_the_unit_asked_for_gets_the_usual_errors(self):
        self.prepare_seats()
        self.grant("ORGANISATION", organisation=self.org)
        for label, call in self.attempts():
            if label in ("a unit that does not exist", "a general position with no unit"):
                continue  # no unit an organisation grant covers: refused bare (only GLOBAL reaches no place)
            with self.subTest(seat=label), self.assertRaises(ValidationError):
                call(self.clerk)
        for label, call in self.attempts():
            if label in ("a unit that does not exist", "a general position with no unit"):
                with self.subTest(seat=label), self.assertRaises(PermissionDenied):
                    call(self.clerk)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_a_demoted_superuser_gets_the_bare_refusal(self):
        self.prepare_seats()
        User.objects.filter(pk=self.root_user.pk).update(is_superuser=False)
        for label, call in self.attempts():
            with self.subTest(seat=label), self.assertRaises(PermissionDenied):
                call(self.root_user)
