import datetime
import threading

from django.core.exceptions import PermissionDenied
from django.db import transaction
from django.test import TransactionTestCase

from apps.accounts.models import User
from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import OrganisationUnit, PositionAssignment
from apps.organisation.tests import RACE_TIMEOUT, RaceWorker, held_at_save, wait_until
from apps.organisation.tests_assign_authorization import AssignAuthorizationFixture
from core.system_actor import system_actor

from .. import engine, services
from ..models import Condition, Permission, PositionRole, Role, RolePermission, RolePermissionCondition
from .test_concurrency import lock_waiters

SETUP = system_actor("test setup")
RACE = system_actor("race")
D = datetime.date


class GrantLockTests(AssignAuthorizationFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def race(self, model, disable, act):
        with held_at_save(model, "first") as (holding, release):
            one = RaceWorker("first", disable)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the change never reached its save: {one.error!r}")
            two = RaceWorker("second", act)
            two.start()
            try:
                waited = wait_until(lambda: lock_waiters() > 0)
            finally:
                release.set()
                one.join(RACE_TIMEOUT)
                two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertIsNone(one.error)
        return two, waited

    def assign(self, actor=None):
        def act():
            return seated(
                actor=User.objects.get(pk=(actor or self.clerk).pk), profile=self.ali, position=self.dean, start_date=D(2026, 1, 1),
            )
        return act

    def assert_refused_after_waiting(self, model, disable, act=None, actor=None):
        decision = engine.can_assign_position(actor or self.clerk, self.ali, self.dean)
        self.assertTrue(decision.allowed, decision)
        two, waited = self.race(model, disable, act or self.assign(actor))
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertFalse(PositionAssignment.objects.filter(profile=self.ali).exists())
        self.assertTrue(waited, "the decision did not wait for the change under way")

    def direct_link(self, conditions=()):
        assignment = self.grant("SUBTREE", organisation_unit=self.root)
        link = RolePermission.objects.get(role=assignment.role)
        for condition in conditions:
            services.attach_condition(actor=SETUP, role_permission=link, condition=condition)
        return link

    def test_a_role_permission_being_withdrawn(self):
        link = self.direct_link()
        self.assert_refused_after_waiting(
            RolePermission, lambda: services.withdraw_role_permission(actor=RACE, role_permission=link))

    def test_a_role_being_disabled(self):
        link = self.direct_link()
        self.assert_refused_after_waiting(
            Role, lambda: services.set_role_active(actor=RACE, role=Role.objects.get(pk=link.role_id), is_active=False))

    def test_a_permission_being_disabled_for_a_person_and_for_a_superuser(self):
        self.direct_link()
        disable = lambda: services.set_permission_active(actor=RACE, permission=Permission.objects.get(pk=self.assign_code.pk), is_active=False)
        self.assert_refused_after_waiting(Permission, disable)
        services.set_permission_active(actor=SETUP, permission=self.assign_code, is_active=True)
        self.assert_refused_after_waiting(Permission, disable, actor=self.root_user)

    def test_a_position_role_being_disabled(self):
        registrar = organisation_services.create_position(code="registrar", name_en="Registrar", unit=self.root, authority_rank=5)
        role = services.create_role(actor=SETUP, code="registrar-role", name_en="Registrar")
        services.grant_role_permission(actor=SETUP, role=role, permission=self.assign_code)
        conferring = services.create_position_role(actor=SETUP, role=role, scope_type="SUBTREE", position=registrar)
        seated(actor=SETUP, profile=self.omar, position=registrar, start_date=D(2026, 1, 1))
        self.assert_refused_after_waiting(
            PositionRole, lambda: services.set_position_role_active(
                actor=RACE, position_role=PositionRole.objects.get(pk=conferring.pk), is_active=False))

    def test_an_attached_condition_being_disabled(self):
        condition = services.create_condition(actor=SETUP, condition_type="RESOURCE_STATE",
                                              params={"field": "position__is_active", "allowed": [True]})
        self.direct_link(conditions=[condition])
        self.assert_refused_after_waiting(
            Condition, lambda: services.set_condition_active(actor=RACE, condition=Condition.objects.get(pk=condition.pk), is_active=False))

    def test_a_failing_condition_being_attached(self):
        link = self.direct_link()
        acting_only = services.create_condition(actor=SETUP, condition_type="RESOURCE_STATE",
                                                params={"field": "assignment_type", "allowed": ["ACTING"]})
        self.assert_refused_after_waiting(
            RolePermissionCondition, lambda: services.attach_condition(actor=RACE, role_permission=link, condition=acting_only))

    def test_a_move_is_protected_the_same_way(self):
        move_code = services.create_permission(actor=SETUP, code="organisation.move_unit", name_en="Move a unit")
        role = services.create_role(actor=SETUP, code="mover", name_en="Mover")
        link = services.grant_role_permission(actor=SETUP, role=role, permission=move_code)
        scope, _created = services.get_or_create_scope(actor=SETUP, scope_type="SUBTREE", organisation_unit=self.root)
        services.assign_role(actor=SETUP, profile=self.omar, role=role, scope=scope)

        def move():
            return organisation_services.move_unit(
                unit=OrganisationUnit.objects.get(pk=self.faculty.pk), new_parent=self.college, actor=User.objects.get(pk=self.clerk.pk))

        two, waited = self.race(RolePermission, lambda: services.withdraw_role_permission(actor=RACE, role_permission=link), move)
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertEqual(OrganisationUnit.objects.get(pk=self.faculty.pk).parent_id, self.root.pk)
        self.assertTrue(waited, "the move did not wait for the withdrawal under way")

    def test_when_the_first_winner_goes_the_next_grant_is_locked_and_decides(self):
        first = self.direct_link()
        second = self.grant("SUBTREE", organisation_unit=self.college)
        two, waited = self.race(
            RolePermission, lambda: services.withdraw_role_permission(actor=RACE, role_permission=first), self.assign())
        self.assertIsNone(two.error)
        self.assertTrue(waited, "the decision did not wait for the withdrawal under way")
        self.assertEqual(PositionAssignment.objects.get().profile, self.ali)
        self.assertEqual(engine.authorize(self.clerk, engine.ASSIGN_POSITION, PositionAssignment.objects.get()).grant["origin_id"], second.pk)

    def test_two_decisions_on_the_same_grant_do_not_wait_for_each_other(self):
        assignment = self.grant("SUBTREE", organisation_unit=self.root)
        services.assign_role(actor=SETUP, profile=self.sara, role=assignment.role, scope=assignment.scope)
        holding, release, results = threading.Event(), threading.Event(), {}

        def hold_a_decision():
            with transaction.atomic():
                results["first"] = engine.authorize(User.objects.get(pk=self.sara.user_id), engine.ASSIGN_POSITION, self.college, lock=True)
                holding.set()
                release.wait(RACE_TIMEOUT)

        one = RaceWorker("first", hold_a_decision)
        one.start()
        try:
            self.assertTrue(holding.wait(RACE_TIMEOUT))
            second = RaceWorker("second", lambda: _locked_decision(self.clerk.pk, self.college))
            second.start()
            second.join(RACE_TIMEOUT)
            self.assertFalse(second.is_alive(), "the second decision waited for the first one's locks")
            self.assertTrue(results["first"].allowed and second.result.allowed)
        finally:
            release.set()
            one.join(RACE_TIMEOUT)


def _locked_decision(user_id, resource):
    with transaction.atomic():
        return engine.authorize(User.objects.get(pk=user_id), engine.ASSIGN_POSITION, resource, lock=True)
