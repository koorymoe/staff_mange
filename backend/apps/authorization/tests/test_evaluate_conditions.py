from django.db import transaction
from django.test import TestCase

from apps.accounts.services.account import create_account

from .. import engine, services
from ..models import Condition
from .fixtures import SETUP, AuthorizationFixture

CODE = "organisation.move_unit"


class EvaluateConditionsTests(AuthorizationFixture, TestCase):

    def setUp(self):
        self.make_world()
        self.person = create_account(username="person")

    def condition(self, condition_type, params):
        return services.create_condition(actor=SETUP, condition_type=condition_type, params=params)

    def decide(self, conditions, user=None, resource=None):
        return engine.evaluate_conditions(user or self.person, CODE, resource or self.college, [c.pk for c in conditions])

    def test_every_condition_must_hold(self):
        active = self.condition("RESOURCE_STATE", {"field": "is_active", "allowed": [True]})
        coded = self.condition("RESOURCE_STATE", {"field": "code", "allowed": ["college"]})
        other = self.condition("RESOURCE_STATE", {"field": "code", "allowed": ["root"]})
        self.assertTrue(self.decide([]))
        self.assertTrue(self.decide([active, coded]))
        refused = self.decide([active, other])
        self.assertEqual((refused.allowed, refused.code, refused.reason), (False, CODE, "CONDITION_FAILED:RESOURCE_STATE"))

    def test_the_person_and_the_resource_are_the_ones_given(self):
        own = self.condition("OWNERSHIP", {"field": "id"})
        other = create_account(username="other")
        self.assertTrue(engine.evaluate_conditions(self.person, CODE, self.person.profile, [own.pk]))
        self.assertFalse(engine.evaluate_conditions(other, CODE, self.person.profile, [own.pk]))
        named = self.condition("RESOURCE_STATE", {"field": "code", "allowed": ["college"]})
        self.assertTrue(self.decide([named], resource=self.college))
        self.assertFalse(self.decide([named], resource=self.root_unit))

    def test_missing_inactive_unreadable_or_grant_bound_conditions_refuse(self):
        held = self.condition("RESOURCE_STATE", {"field": "is_active", "allowed": [True]})
        services.set_condition_active(actor=SETUP, condition=held, is_active=False)
        self.assertEqual(self.decide([held]).reason, "CONDITION_INACTIVE")
        self.assertEqual(engine.evaluate_conditions(self.person, CODE, self.college, [987654]).reason, "CONDITION_UNAVAILABLE")
        relation = self.condition("ORG_RELATION", {"relation": "same_unit"})
        self.assertEqual(self.decide([relation]).reason, "CONDITION_UNAVAILABLE:ORG_RELATION")
        broken = self.condition("RESOURCE_STATE", {"field": "is_active", "allowed": [True]})
        Condition.objects.filter(pk=broken.pk).update(params={"field": "is_active"})
        self.assertEqual(self.decide([broken]).reason, "CONDITION_UNAVAILABLE:RESOURCE_STATE")

    def test_no_bypass_and_no_place_no_decision(self):
        failing = self.condition("RESOURCE_STATE", {"field": "code", "allowed": ["root"]})
        self.assertFalse(self.decide([failing], user=self.root_user))
        self.assertEqual(engine.evaluate_conditions(None, CODE, self.college, []).reason, "NOT_AUTHENTICATED")
        self.person.is_active = False
        self.person.save(update_fields=["is_active"])
        self.assertEqual(self.decide([]).reason, "INACTIVE_ACCOUNT")
        self.assertEqual(engine.evaluate_conditions(self.root_user, CODE, failing, []).reason, "UNSUPPORTED_RESOURCE")

    def test_it_locks_and_decides_inside_the_callers_transaction(self):
        condition = self.condition("RESOURCE_STATE", {"field": "is_active", "allowed": [True]})
        with transaction.atomic():
            self.assertTrue(engine.evaluate_conditions(self.person, CODE, self.college, [condition.pk], lock=True))
