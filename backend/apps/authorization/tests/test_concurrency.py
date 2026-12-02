from django.core.exceptions import PermissionDenied, ValidationError
from django.db import connection
from django.test import TransactionTestCase

from apps.accounts.models import User
from apps.accounts.services.privileges import set_account_flags
from apps.organisation.tests import RACE_TIMEOUT, RaceWorker, held_at_save, wait_until
from core.system_actor import system_actor

from .. import services
from ..models import RoleAssignment, Scope
from .fixtures import AuthorizationFixture, administrator


def lock_waiters():
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() "
            "AND wait_event_type = 'Lock' AND pid <> pg_backend_pid()"
        )
        return cursor.fetchone()[0]


class AuthorizationRaceTests(AuthorizationFixture, TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.make_world()
        self.global_scope = self.scope()

    def race(self, model, first, second, expect_wait=True):
        with held_at_save(model, "first") as (holding, release):
            one = RaceWorker("first", first)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the first request never reached its save: {one.error!r}")
            two = RaceWorker("second", second)
            two.start()
            waited = wait_until(lambda: lock_waiters() > 0) if expect_wait else two.join(RACE_TIMEOUT)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        if expect_wait:
            self.assertTrue(waited, "the second request did not wait for the first one's locks")
        return one, two

    def test_two_requests_giving_the_same_role_leave_one_active_assignment(self):
        def give():
            return services.assign_role(actor=system_actor("race"), profile=self.ali, role=self.role, scope=self.global_scope)

        one, two = self.race(RoleAssignment, give, give)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, ValidationError)
        self.assertEqual(RoleAssignment.objects.filter(is_active=True).count(), 1)

    def test_a_superuser_being_demoted_gives_no_role(self):
        acting, other = administrator("acting.root"), administrator("other.root")

        def demote():
            return set_account_flags(actor=User.objects.get(pk=other.pk), user=User.objects.get(pk=acting.pk), is_superuser=False)

        def give():
            return services.assign_role(actor=User.objects.get(pk=acting.pk), profile=self.ali, role=self.role, scope=self.global_scope)

        one, two = self.race(User, demote, give)
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertFalse(RoleAssignment.objects.exists())

    def test_two_requests_creating_one_scope_share_its_row(self):
        def create():
            return services.get_or_create_scope(actor=system_actor("race"), scope_type="UNIT", organisation_unit=self.college)

        one, two = self.race(Scope, create, create, expect_wait=False)
        self.assertIsNone(one.error)
        self.assertIsNone(two.error)
        self.assertEqual((one.result[0].pk, one.result[1], two.result[1]), (two.result[0].pk, False, True))
        self.assertEqual(Scope.objects.filter(scope_type="UNIT").count(), 1)
