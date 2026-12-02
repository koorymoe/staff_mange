import datetime

from django.core.exceptions import PermissionDenied, ValidationError
from django.test import TestCase
from django.utils import timezone

from apps.organisation import services as organisation_services
from apps.organisation.models import OrganisationUnit, Position, PositionAssignment

from .. import engine, services
from ..engine import Reason
from .fixtures import SETUP
from .test_engine import ASSIGN, CHANGE_ASSIGNMENT, CHANGE_UNIT, EngineFixture

STATE = "RESOURCE_STATE"


class ResourceStateKindTests(EngineFixture, TestCase):

    def state(self, code, field, allowed):
        return self.give(code, conditions=[self.condition(STATE, field=field, allowed=allowed)])

    def result(self, code, resource):
        return engine.explain(self.user, code, resource).attempts[0]["result"]

    def test_a_choices_default_on_an_unsaved_object_is_its_value(self):
        dean = self.seat()
        unsaved = PositionAssignment(profile=self.sara, position=dean, organisation_unit=self.college)
        self.assertIsInstance(unsaved.assignment_type, PositionAssignment.Type)
        self.state(CHANGE_ASSIGNMENT, "assignment_type", ["REGULAR"])
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, unsaved))
        unsaved.assignment_type = PositionAssignment.Type.ACTING
        self.assertEqual(self.result(CHANGE_ASSIGNMENT, unsaved), "CONDITION_FAILED:RESOURCE_STATE")

    def test_a_saved_value_read_back_as_text_compares_the_same(self):
        dean = self.seat()
        held = self.hold(dean, profile=self.sara)
        self.state(CHANGE_ASSIGNMENT, "assignment_type", ["REGULAR"])
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, PositionAssignment.objects.get(pk=held.pk)))

    def test_a_boolean_takes_only_booleans_on_both_paths(self):
        self.state(CHANGE_UNIT, "is_active", [1, "True"])
        self.assertEqual(self.result(CHANGE_UNIT, self.college), "CONDITION_FAILED:RESOURCE_STATE")
        self.assertFalse(engine.scope_queryset(self.user, CHANGE_UNIT, OrganisationUnit.objects.all()).exists())

    def test_an_integer_takes_only_integers_never_a_boolean_or_text(self):
        ranked = organisation_services.create_position(code="ranked", name_en="Ranked", unit=self.college, authority_rank=1)
        code = "organisation.change_position"
        self.state(code, "authority_rank", [True, "1"])
        self.assertEqual(self.result(code, ranked), "CONDITION_FAILED:RESOURCE_STATE")
        self.assertFalse(engine.scope_queryset(self.user, code, Position.objects.all()).exists())
        self.state(code, "authority_rank", [1])
        self.assertTrue(self.allowed(code, ranked))
        self.assertEqual(list(engine.scope_queryset(self.user, code, Position.objects.all())), [ranked])

    def test_text_and_an_empty_value(self):
        self.state(CHANGE_UNIT, "name_ar", ["القسم"])
        self.assertTrue(self.allowed(CHANGE_UNIT, self.department))
        OrganisationUnit.objects.filter(pk=self.faculty.pk).update(name_ar=None)
        self.assertEqual(self.result(CHANGE_UNIT, OrganisationUnit.objects.get(pk=self.faculty.pk)), "CONDITION_FAILED:RESOURCE_STATE")
        listed = set(engine.scope_queryset(self.user, CHANGE_UNIT, OrganisationUnit.objects.all()).values_list("code", flat=True))
        self.assertEqual(listed, {"dept"})

    def test_an_unsupported_kind_of_field_is_unavailable_on_both_paths(self):
        dean = self.seat()
        held = self.hold(dean, profile=self.sara)
        self.state(CHANGE_ASSIGNMENT, "start_date", [str(timezone.localdate())])
        self.assertEqual(self.result(CHANGE_ASSIGNMENT, held), "CONDITION_UNAVAILABLE:RESOURCE_STATE")
        self.assertFalse(engine.scope_queryset(self.user, CHANGE_ASSIGNMENT, PositionAssignment.objects.all()).exists())

    def test_a_list_holds_exactly_what_single_decisions_allow(self):
        OrganisationUnit.objects.filter(pk=self.faculty.pk).update(is_active=False)
        self.state(CHANGE_UNIT, "is_active", [True, 1])
        listed = set(engine.scope_queryset(self.user, CHANGE_UNIT, OrganisationUnit.objects.all()).values_list("pk", flat=True))
        for each in OrganisationUnit.objects.all():
            with self.subTest(unit=each.code):
                self.assertEqual(each.pk in listed, self.allowed(CHANGE_UNIT, each))
        self.assertNotIn(self.faculty.pk, listed)


class AssignmentConditionTests(EngineFixture, TestCase):

    def setUp(self):
        super().setUp()
        self.dean = self.seat()

    def assign(self):
        return organisation_services.assign_position(actor=self.user, profile=self.sara, position=self.dean,
                                                     start_date=timezone.localdate(), assignment_type=PositionAssignment.Type.ACTING)

    def test_a_condition_on_the_assignment_type_cannot_pass_even_for_an_acting_request_a_default_would_hide(self):
        self.give(ASSIGN, conditions=[self.condition(STATE, field="assignment_type", allowed=["REGULAR"])])
        decision = engine.can_assign_position(self.user, self.sara, self.dean)
        self.assertEqual((decision.reason, decision.attempts[0]["result"]), (Reason.NOT_COVERED, "CONDITION_UNAVAILABLE:RESOURCE_STATE"))
        with self.assertRaises(PermissionDenied):
            self.assign()
        self.assertFalse(PositionAssignment.objects.exists())

    def test_conditions_on_dates_or_state_cannot_pass_either(self):
        for field, allowed in (("is_active", [True]), ("single_holder", [True]), ("cancellation_reason", [""])):
            with self.subTest(field=field):
                held = self.give(ASSIGN, conditions=[self.condition(STATE, field=field, allowed=allowed)])
                decision = engine.can_assign_position(self.user, self.sara, self.dean)
                self.assertEqual((decision.allowed, decision.attempts[-1]["result"]), (False, "CONDITION_UNAVAILABLE:RESOURCE_STATE"))
                services.revoke_role(actor=SETUP, assignment=held, reason="next case")

    def test_a_condition_on_what_is_known_still_passes(self):
        self.give(ASSIGN, conditions=[self.condition(STATE, field="position__is_active", allowed=[True])])
        self.assertTrue(engine.can_assign_position(self.user, self.sara, self.dean).allowed)

    def test_a_condition_on_what_is_known_still_refuses(self):
        Position.objects.filter(pk=self.dean.pk).update(is_leadership=True)
        self.give(ASSIGN, conditions=[self.condition(STATE, field="position__is_leadership", allowed=[False])])
        decision = engine.can_assign_position(self.user, self.sara, self.dean)
        self.assertEqual((decision.allowed, decision.attempts[0]["result"]), (False, "CONDITION_FAILED:RESOURCE_STATE"))

    def test_the_marker_is_the_engines_own_seat_only(self):
        self.give(CHANGE_ASSIGNMENT, conditions=[self.condition(STATE, field="assignment_type", allowed=["REGULAR"])])
        held = self.hold(self.dean, profile=self.sara)
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, held))


class AssignmentInputTests(EngineFixture, TestCase):

    def setUp(self):
        super().setUp()
        self.dean = self.seat()
        self.start = timezone.localdate()

    def only(self, *types):
        return self.give(ASSIGN, conditions=[self.condition(STATE, field="assignment_type", allowed=list(types))])

    def can(self, **inputs):
        return engine.can_assign_position(self.user, self.sara, self.dean, **inputs)

    def assign(self, assignment_type, **dates):
        return organisation_services.assign_position(
            actor=self.user, profile=self.sara, position=self.dean, assignment_type=assignment_type,
            start_date=dates.pop("start_date", self.start), **dates,
        )

    def test_regular_only(self):
        self.only("REGULAR")
        self.assertTrue(self.can(assignment_type="REGULAR", start_date=self.start).allowed)
        self.assertTrue(self.can(assignment_type=PositionAssignment.Type.REGULAR, start_date=self.start).allowed)
        self.assertEqual(self.can(assignment_type="ACTING", start_date=self.start).attempts[0]["result"], "CONDITION_FAILED:RESOURCE_STATE")
        with self.assertRaises(PermissionDenied):
            self.assign(PositionAssignment.Type.ACTING, end_date=self.start)
        self.assertEqual(self.assign(PositionAssignment.Type.REGULAR).assignment_type, "REGULAR")

    def test_acting_only(self):
        self.only("ACTING")
        with self.assertRaises(PermissionDenied):
            self.assign(PositionAssignment.Type.REGULAR)
        acting = self.assign(PositionAssignment.Type.ACTING, end_date=self.start)
        self.assertEqual(PositionAssignment.objects.get().pk, acting.pk)
        self.assertEqual(PositionAssignment.objects.get().assignment_type, "ACTING")

    def test_not_given_stays_unknown_and_a_default_never_answers(self):
        self.only("REGULAR")
        self.assertEqual(self.can().attempts[0]["result"], "CONDITION_UNAVAILABLE:RESOURCE_STATE")
        self.assertEqual(self.can(start_date=self.start).attempts[0]["result"], "CONDITION_UNAVAILABLE:RESOURCE_STATE")

    def test_values_no_assignment_can_hold_refuse(self):
        self.give(ASSIGN)
        for inputs in (
            {"assignment_type": "BOSS"},
            {"assignment_type": None},
            {"start_date": None},
            {"start_date": str(self.start)},
            {"start_date": timezone.now()},
            {"start_date": self.start, "end_date": self.start - datetime.timedelta(days=1)},
            {"end_date": "never"},
        ):
            with self.subTest(**{key: repr(value) for key, value in inputs.items()}):
                decision = self.can(**inputs)
                self.assertEqual((decision.allowed, decision.reason), (False, Reason.INVALID_ASSIGNMENT))

    def test_period_bounds(self):
        self.give(ASSIGN)
        self.assertTrue(self.can(assignment_type="REGULAR", start_date=self.start, end_date=self.start).allowed)
        self.assertTrue(self.can(assignment_type="REGULAR", start_date=self.start, end_date=None).allowed)

    def test_an_invalid_request_reveals_nothing_to_a_person_without_a_grant_and_everything_to_one_with(self):
        for assignment_type, dates in (("BOSS", {}), ("REGULAR", {"end_date": self.start - datetime.timedelta(days=1)})):
            with self.subTest(assignment_type=assignment_type), self.assertRaises(PermissionDenied):
                self.assign(assignment_type, **dates)
        self.give(ASSIGN)
        for assignment_type, dates in (("BOSS", {}), ("REGULAR", {"end_date": self.start - datetime.timedelta(days=1)})):
            with self.subTest(assignment_type=assignment_type, granted=True), self.assertRaises(ValidationError):
                self.assign(assignment_type, **dates)
        self.assertFalse(PositionAssignment.objects.exists())

    def test_dates_are_known_but_no_condition_type_compares_dates_yet(self):
        self.give(ASSIGN, conditions=[self.condition(STATE, field="start_date", allowed=[str(self.start)])])
        self.assertEqual(self.can(assignment_type="REGULAR", start_date=self.start).attempts[0]["result"],
                         "CONDITION_UNAVAILABLE:RESOURCE_STATE")

    def test_the_seat_and_the_saved_row_and_the_list_agree(self):
        condition = self.condition(STATE, field="assignment_type", allowed=["ACTING"])
        self.give([ASSIGN, CHANGE_ASSIGNMENT], conditions=[condition])
        acting = self.assign(PositionAssignment.Type.ACTING, end_date=self.start)
        regular = organisation_services.assign_position(actor=SETUP, profile=self.ali, position=self.dean, start_date=self.start + datetime.timedelta(days=1))
        listed = set(engine.scope_queryset(self.user, CHANGE_ASSIGNMENT, PositionAssignment.objects.all()))
        for row, requested in ((acting, "ACTING"), (regular, "REGULAR")):
            with self.subTest(row=requested):
                single = engine.authorize(self.user, CHANGE_ASSIGNMENT, PositionAssignment.objects.get(pk=row.pk)).allowed
                seat = self.can(assignment_type=requested, start_date=self.start).allowed
                self.assertEqual((single, seat, row in listed), (requested == "ACTING",) * 3)
