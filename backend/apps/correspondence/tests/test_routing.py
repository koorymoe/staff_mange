import datetime

from django.core.exceptions import ValidationError

from apps.organisation import services as organisation_services
from apps.organisation.tests import seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import Organisation, OrganisationStructureVersion, OrganisationUnit, Position

from .. import routing
from .base import SETUP, START, CorrespondenceFixture


class RoutingTests(CorrespondenceFixture):
    def assert_refused(self, code, function, *args):
        with self.assertRaises(ValidationError) as caught:
            function(*args)
        self.assertEqual(caught.exception.code, code)

    def route(self, current, target):
        return routing.next_recipient(routing.fresh(current), routing.fresh(target))

    def test_same_position_has_no_next_recipient(self):
        self.assertIsNone(self.route(self.cs_head, self.cs_head))

    def test_an_ancestor_target_is_reached_directly(self):
        self.assertEqual(self.route(self.lab_staff, self.cs_head), self.cs_head)
        self.assertEqual(self.route(self.lab_staff, self.dean), self.dean)

    def test_downwards_goes_through_the_head_of_the_targets_branch(self):
        self.assertEqual(self.route(self.dean, self.lab_staff), self.cs_head)
        self.assertEqual(self.route(self.cs_head, self.lab_staff), self.lab_head)
        self.assertEqual(self.route(self.lab_head, self.lab_staff), self.lab_staff)

    def test_sibling_branches_meet_at_the_lowest_common_ancestor(self):
        self.assertEqual(self.route(self.civil_staff, self.lab_staff), self.cs_head)
        self.assertEqual(self.route(self.media_head, self.civil_staff), self.civil_head)
        self.assertEqual(self.route(self.cs_staff, self.lab_staff), self.lab_head)

    def test_a_target_that_is_itself_the_branch_head_is_reached_directly(self):
        self.assertEqual(self.route(self.civil_staff, self.cs_head), self.cs_head)

    def test_no_common_ancestor_is_refused(self):
        orphan = self.new_position("orphan", self.cs)
        self.assert_refused("no_common_ancestor", self.route, orphan, self.civil_staff)

    def test_a_cycle_is_refused(self):
        first = self.new_position("loop-a", self.cs)
        second = self.new_position("loop-b", self.cs, parent=first)
        Position.objects.filter(pk=first.pk).update(parent=second)
        self.assert_refused("invalid_hierarchy", self.route, first, self.civil_staff)

    def test_inactive_positions_are_refused(self):
        Position.objects.filter(pk=self.civil_staff.pk).update(is_active=False)
        self.assert_refused("inactive_position", self.route, self.cs_staff, self.civil_staff)

    def test_an_inactive_branch_head_is_refused_with_no_escalation(self):
        Position.objects.filter(pk=self.civil_head.pk).update(is_active=False)
        self.assert_refused("inactive_position", self.route, self.media_head, self.civil_staff)

    def test_an_inactive_unit_is_refused(self):
        OrganisationUnit.objects.filter(pk=self.civil.pk).update(is_active=False)
        self.assert_refused("unit_unavailable", self.route, self.cs_staff, self.civil_staff)

    def test_an_inactive_ancestor_unit_is_refused(self):
        OrganisationUnit.objects.filter(pk=self.cs.pk).update(is_active=False)
        self.assert_refused("unit_unavailable", self.route, self.civil_staff, self.lab_staff)

    def test_an_inactive_structure_version_is_refused(self):
        draft = OrganisationStructureVersion.objects.create(
            organisation=self.org, name_en="draft", name_ar="draft", effective_from=datetime.date(2030, 1, 1)
        )
        draft_position = self.new_position("draft-pos", self.unit_factory("draft-root", version=draft))
        self.assert_refused("unit_unavailable", self.route, self.cs_staff, draft_position)

    def test_different_structure_versions_are_refused(self):
        other = Organisation.objects.create(name_en="Other", name_ar="أخرى", code="other")
        other_version = OrganisationStructureVersion.objects.create(
            organisation=other, name_en="v1", name_ar="v1", effective_from=START, is_active=True
        )
        foreign = self.new_position("foreign", self.unit_factory("other-root", version=other_version))
        self.assert_refused("different_structure_version", self.route, self.cs_staff, foreign)

    def test_a_position_without_unit_is_refused(self):
        general = organisation_services.create_position(code="general", name_en="General", name_ar="عام", actor=SETUP)
        self.assert_refused("position_without_unit", self.route, self.cs_staff, general)
        self.assert_refused("position_without_unit", self.route, general, self.cs_staff)

    def test_routing_is_deterministic(self):
        self.assertEqual({self.route(self.civil_staff, self.lab_staff).pk for _ in range(5)}, {self.cs_head.pk})


class HolderTests(CorrespondenceFixture):
    def test_regular_holder(self):
        holder = routing.position_holder(self.cs_head)
        self.assertEqual((holder.profile.user.username, holder.assignment_type), ("cs-head", "REGULAR"))
        self.assertEqual(routing.held_assignment(self.user_of(self.cs_head), self.cs_head), holder)

    def test_acting_overrides_regular(self):
        stand_in = self.new_user("stand-in")
        acting = self.acting(self.cs_head, stand_in)
        self.assertEqual(routing.position_holder(self.cs_head), acting)
        self.assertEqual(routing.held_assignment(stand_in, self.cs_head), acting)
        self.assertIsNone(routing.held_assignment(self.user_of(self.cs_head), self.cs_head))
        self.assertNotIn(self.cs_head.pk, [position.pk for position in routing.held_positions(self.user_of(self.cs_head))])

    def test_regular_holds_again_once_acting_ends(self):
        stand_in = self.new_user("stand-in")
        self.acting(self.cs_head, stand_in, end=datetime.date(2099, 1, 31))
        later = datetime.date(2099, 2, 1)
        self.assertEqual(routing.position_holder(self.cs_head, later).profile.user.username, "cs-head")
        self.assertIsNotNone(routing.held_assignment(self.user_of(self.cs_head), self.cs_head, later))

    def test_vacant_position_is_refused(self):
        vacant = self.new_position("vacant", self.cs, self.cs_head)
        with self.assertRaises(ValidationError) as caught:
            routing.position_holder(vacant)
        self.assertEqual(caught.exception.code, "vacant_position")

    def test_more_than_one_holder_is_refused(self):
        shared = self.new_position("shared", self.cs, self.cs_head)
        shared.allows_multiple_holders = True
        organisation_services.save_position(position=shared, actor=SETUP)
        for name in ("first", "second"):
            seated(actor=SETUP, profile=self.new_user(name).profile, position=shared, start_date=START)
        with self.assertRaises(ValidationError) as caught:
            routing.position_holder(shared)
        self.assertEqual(caught.exception.code, "conflicting_holders")

    def test_an_inactive_position_holds_nothing(self):
        Position.objects.filter(pk=self.cs_head.pk).update(is_active=False)
        with self.assertRaises(ValidationError) as caught:
            routing.position_holder(self.cs_head)
        self.assertEqual(caught.exception.code, "inactive_position")
        self.assertIsNone(routing.held_assignment(self.user_of(self.cs_head), self.cs_head))

    def test_a_user_without_the_position_holds_nothing(self):
        self.assertIsNone(routing.held_assignment(self.user_of(self.lab_staff), self.cs_head))
        self.assertIsNone(routing.held_assignment(self.new_user("nobody"), self.cs_head))
