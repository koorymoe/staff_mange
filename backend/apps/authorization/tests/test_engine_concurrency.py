from django.core.exceptions import ImproperlyConfigured
from django.db import transaction
from django.test import TransactionTestCase

from apps.accounts.models import User
from apps.accounts.services.privileges import set_account_flags
from apps.organisation.tests import RACE_TIMEOUT, RaceWorker, held_at_save, wait_until
from core.system_actor import system_actor

from .. import engine, services
from ..engine import Reason
from ..models import RoleAssignment
from .fixtures import AuthorizationFixture, administrator
from .test_concurrency import lock_waiters

SETUP = system_actor("test setup")
MOVE = "organisation.move_unit"


def decide_locked(user_id, resource):
    with transaction.atomic():
        return engine.authorize(User.objects.get(pk=user_id), MOVE, resource, lock=True)


class EngineLockTests(AuthorizationFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_world()

    def race(self, model, first, second):
        with held_at_save(model, "first") as (holding, release):
            one = RaceWorker("first", first)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the first request never reached its save: {one.error!r}")
            two = RaceWorker("second", second)
            two.start()
            waited = wait_until(lambda: lock_waiters() > 0)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)
        return two.result, waited

    def test_a_lock_needs_the_callers_transaction(self):
        with self.assertRaises(ImproperlyConfigured):
            engine.authorize(self.root_user, MOVE, self.college, lock=True)
        with transaction.atomic():
            self.assertTrue(engine.authorize(self.root_user, MOVE, self.college, lock=True).allowed)

    def test_a_decision_waits_for_a_demotion_and_then_sees_it(self):
        acting, other = administrator("acting.root"), administrator("other.root")

        def demote():
            return set_account_flags(actor=User.objects.get(pk=other.pk), user=User.objects.get(pk=acting.pk), is_superuser=False)

        decision, waited = self.race(User, demote, lambda: decide_locked(acting.pk, self.college))
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.NO_GRANT))
        self.assertTrue(waited, "the decision did not wait for the first request's locks")

    def test_a_decision_waits_for_a_revocation_and_then_sees_it(self):
        role = services.create_role(actor=SETUP, code="mover", name_en="Mover")
        services.grant_role_permission(actor=SETUP, role=role, permission=self.permission)
        assignment = services.assign_role(actor=SETUP, profile=self.ali, role=role, scope=self.scope())
        self.assertTrue(engine.authorize(self.ali.user, MOVE, self.college).allowed)

        def revoke():
            return services.revoke_role(actor=system_actor("race"), assignment=assignment, reason="left")

        decision, waited = self.race(RoleAssignment, revoke, lambda: decide_locked(self.ali.user_id, self.college))
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.NO_GRANT))
        self.assertTrue(waited, "the decision did not wait for the first request's locks")
