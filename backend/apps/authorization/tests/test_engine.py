import datetime
from unittest import mock

from django.contrib.auth.models import AnonymousUser, Group
from django.contrib.auth.models import Permission as DjangoPermission
from django.core.exceptions import PermissionDenied
from django.db import transaction
from django.test import TestCase
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.organisation import services as organisation_services
from apps.organisation.tests import member_of, seated  # بيانات تجهيز: انتماء قبل التكليف
from apps.organisation.models import OrganisationUnit, Position, PositionAssignment, PositionKind
from apps.organisation.tests import make_organisation, make_structure_version, unit

from .. import engine, services
from ..engine import Reason
from ..models import Condition, Permission, Role
from .fixtures import SETUP, AuthorizationFixture, administrator
from core.system_actor import system_actor

MOVE = "organisation.move_unit"
CHANGE_ASSIGNMENT = "organisation.change_positionassignment"
VIEW_UNIT = "organisation.view_organisationunit"
CHANGE_UNIT = "organisation.change_organisationunit"
ASSIGN = engine.ASSIGN_POSITION
TODAY = timezone.localdate
PINNED_GRANT_START = datetime.date(2026, 1, 1)


def at(year, month, day, hour=12, minute=0):
    return timezone.make_aware(datetime.datetime(year, month, day, hour, minute))


class EngineFixture(AuthorizationFixture):

    def setUp(self):
        self.make_world()
        self.unit_type = self.college.unit_type
        self.department = unit(self.version, self.unit_type, "dept", "Department", "القسم", self.college)
        self.faculty = unit(self.version, self.unit_type, "faculty", "Faculty", "الكلية الأخرى", self.root_unit)
        self.user = self.ali.user
        self.roles = 0

    def code(self, code):
        permission = Permission.objects.filter(code=code).first()
        return permission or services.create_permission(actor=SETUP, code=code, name_en=code)

    def make_role(self, *codes, conditions=()):
        self.roles += 1
        role = services.create_role(actor=SETUP, code=f"role-{self.roles}", name_en=f"Role {self.roles}")
        for code in codes:
            link = services.grant_role_permission(actor=SETUP, role=role, permission=self.code(code))
            for condition in conditions:
                services.attach_condition(actor=SETUP, role_permission=link, condition=condition)
        return role

    def give(self, codes, scope_type="GLOBAL", profile=None, conditions=(), valid_from=None, **anchor):
        codes = (codes,) if isinstance(codes, str) else codes
        role = self.make_role(*codes, conditions=conditions)
        scope = self.scope(scope_type, **anchor)
        return services.assign_role(actor=SETUP, profile=profile or self.ali, role=role, scope=scope, valid_from=valid_from)

    def condition(self, condition_type, **params):
        return services.create_condition(actor=SETUP, condition_type=condition_type, params=params)

    def allowed(self, code, resource=None, user=None):
        return engine.authorize(user or self.user, code, resource).allowed

    def seat(self, code="dean", unit=None, rank=0, kind=None, multiple=False):
        position = organisation_services.create_position(
            code=code, name_en=code.title(), unit=unit or self.college, authority_rank=rank, kind=kind,
        )
        if multiple:
            position.allows_multiple_holders = True
            organisation_services.save_position(position=position)
        return position

    def hold(self, position, profile=None, **extra):
        return seated(
            actor=SETUP, profile=profile or self.ali, position=position, start_date=extra.pop("start_date", TODAY()),
            **extra,
        )

    def confer(self, position, codes, scope_type="UNIT", conditions=(), by_kind=False):
        codes = (codes,) if isinstance(codes, str) else codes
        role = self.make_role(*codes, conditions=conditions)
        target = {"position_kind": position.kind} if by_kind else {"position": position}
        return services.create_position_role(actor=SETUP, role=role, scope_type=scope_type, **target)


class RequesterTests(EngineFixture, TestCase):
    def test_nobody_signed_in_is_refused(self):
        self.code(MOVE)
        for user in (None, AnonymousUser(), SETUP):
            with self.subTest(user=user):
                decision = engine.authorize(user, MOVE, self.college)
                self.assertEqual((decision.allowed, decision.reason), (False, Reason.NOT_AUTHENTICATED))

    def test_an_account_inactive_in_the_database_is_refused_whatever_its_copy_says(self):
        self.give(MOVE)
        self.assertTrue(self.allowed(MOVE, self.college))
        type(self.user).objects.filter(pk=self.user.pk).update(is_active=False)
        decision = engine.authorize(self.user, MOVE, self.college)
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.INACTIVE_ACCOUNT))

    def test_an_active_superuser_passes_any_active_code_without_a_grant(self):
        self.code(MOVE)
        decision = engine.authorize(self.root_user, MOVE, self.college)
        self.assertEqual((decision.allowed, decision.reason, decision.grant), (True, Reason.ALLOWED_SUPERUSER, {"source": "SUPERUSER"}))

    def test_an_unknown_or_inactive_code_is_refused_even_to_a_superuser(self):
        self.assertEqual(engine.authorize(self.root_user, "organisation.no_such_thing").reason, Reason.UNKNOWN_PERMISSION)
        self.assertEqual(engine.authorize(self.root_user, None).reason, Reason.UNKNOWN_PERMISSION)
        services.set_permission_active(actor=SETUP, permission=self.code(MOVE), is_active=False)
        decision = engine.authorize(self.root_user, MOVE, self.college)
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.INACTIVE_PERMISSION))

    def test_a_superuser_demoted_in_the_database_loses_the_bypass_at_once(self):
        self.code(MOVE)
        type(self.root_user).objects.filter(pk=self.root_user.pk).update(is_superuser=False)
        self.assertTrue(self.root_user.is_superuser)
        self.assertEqual(engine.authorize(self.root_user, MOVE, self.college).reason, Reason.NO_GRANT)

    def test_staff_groups_direct_permissions_and_system_administration_are_no_source(self):
        clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        everything = DjangoPermission.objects.all()
        clerk.user_permissions.add(*everything)
        group = Group.objects.create(name="all")
        group.permissions.add(*everything)
        clerk.groups.add(group)
        self.code(MOVE)
        self.give("system.administration", profile=clerk.profile)
        self.assertTrue(clerk.has_perm("organisation.change_organisationunit"))
        decision = engine.authorize(clerk, MOVE, self.college)
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.NO_GRANT))
        self.assertTrue(engine.authorize(clerk, "system.administration").allowed)


class GrantSourceTests(EngineFixture, TestCase):
    def test_a_direct_role_grants_and_its_record_says_which(self):
        assignment = self.give(MOVE)
        decision = engine.authorize(self.user, MOVE, self.college)
        self.assertEqual(decision.reason, Reason.ALLOWED_GRANT)
        self.assertEqual(decision.grant, {"source": "ROLE_ASSIGNMENT", "origin_id": assignment.pk, "role": "role-1", "scope": "GLOBAL"})

    def test_inactive_role_withdrawn_permission_revoked_future_or_expired_assignments_grant_nothing(self):
        assignment = self.give(MOVE)
        role = assignment.role
        services.set_role_active(actor=SETUP, role=role, is_active=False)
        self.assertEqual(engine.authorize(self.user, MOVE, self.college).reason, Reason.NO_GRANT)
        services.set_role_active(actor=SETUP, role=role, is_active=True)
        self.assertTrue(self.allowed(MOVE, self.college))
        link = role.role_permissions.get()
        services.withdraw_role_permission(actor=SETUP, role_permission=link)
        self.assertFalse(self.allowed(MOVE, self.college))
        services.grant_role_permission(actor=SETUP, role=role, permission=link.permission)
        self.assertTrue(self.allowed(MOVE, self.college))
        services.update_role_assignment(actor=SETUP, assignment=assignment, valid_from=TODAY() + datetime.timedelta(days=1))
        self.assertFalse(self.allowed(MOVE, self.college))
        services.update_role_assignment(
            actor=SETUP, assignment=assignment, valid_from=TODAY() - datetime.timedelta(days=9),
            valid_until=TODAY() - datetime.timedelta(days=1),
        )
        self.assertFalse(self.allowed(MOVE, self.college))
        services.update_role_assignment(actor=SETUP, assignment=assignment, valid_until=TODAY())
        self.assertTrue(self.allowed(MOVE, self.college))
        services.revoke_role(actor=SETUP, assignment=assignment, reason="left")
        self.assertFalse(self.allowed(MOVE, self.college))

    def test_a_role_without_the_code_grants_nothing_for_it(self):
        self.give("organisation.reactivate_unit")
        self.code(MOVE)
        self.assertEqual(engine.authorize(self.user, MOVE, self.college).reason, Reason.NO_GRANT)

    def test_a_position_confers_its_role_on_its_holder_at_the_seat(self):
        dean = self.seat()
        self.confer(dean, MOVE, "UNIT")
        self.assertFalse(self.allowed(MOVE, self.college))
        held = self.hold(dean)
        decision = engine.authorize(self.user, MOVE, self.college)
        self.assertEqual(decision.grant, {"source": "POSITION", "origin_id": held.pk, "role": "role-1", "scope": f"UNIT:{self.college.pk}"})
        self.assertFalse(self.allowed(MOVE, self.department))
        self.assertFalse(engine.authorize(self.sara.user, MOVE, self.college).allowed)

    def test_a_position_kind_confers_on_every_position_of_the_kind_until_the_kind_is_inactive(self):
        kind = PositionKind.objects.create(code="head", name_en="Head")
        head = self.seat("head", unit=self.department, kind=kind)
        self.confer(head, MOVE, "SUBTREE", by_kind=True)
        self.hold(head)
        decision = engine.authorize(self.user, MOVE, self.department)
        self.assertEqual(decision.grant["source"], "POSITION_KIND")
        self.assertFalse(self.allowed(MOVE, self.college))
        PositionKind.objects.filter(pk=kind.pk).update(is_active=False)
        decision = engine.explain(self.user, MOVE, self.department)
        self.assertEqual([attempt["result"] for attempt in decision.attempts], [Reason.INACTIVE_POSITION_KIND])

    def test_an_organisation_type_position_role_anchors_on_the_seats_organisation(self):
        dean = self.seat()
        self.confer(dean, MOVE, "ORGANISATION")
        self.hold(dean)
        self.assertTrue(self.allowed(MOVE, self.faculty))
        other_org = make_organisation("other")
        other_unit = unit(make_structure_version(other_org), self.unit_type, "o-root", "Other", "أخرى")
        self.assertFalse(self.allowed(MOVE, other_unit))

    def test_an_assignment_grants_only_in_its_period(self):
        dean = self.seat()
        self.confer(dean, MOVE)
        member_of(self.ali, dean.unit, TODAY() - datetime.timedelta(days=5))  # بيانات تجهيز: انتماء يغطي البداية المقدَّمة لاحقاً
        held = self.hold(dean, start_date=TODAY() + datetime.timedelta(days=2))
        self.assertFalse(self.allowed(MOVE, self.college))
        organisation_services.update_assignment(actor=SETUP, assignment=held, start_date=TODAY() - datetime.timedelta(days=5))
        self.assertTrue(self.allowed(MOVE, self.college))
        organisation_services.end_assignment(actor=SETUP, assignment=held, end_date=TODAY() - datetime.timedelta(days=1))
        self.assertFalse(self.allowed(MOVE, self.college))

    def test_an_acting_holder_suspends_the_regular_holders_grants_on_that_seat_only(self):
        dean = self.seat()
        self.confer(dean, MOVE)
        self.hold(dean)
        self.give(MOVE, "UNIT", organisation_unit=self.faculty)
        self.hold(dean, profile=self.sara, assignment_type=PositionAssignment.Type.ACTING)
        self.assertFalse(self.allowed(MOVE, self.college))
        self.assertTrue(engine.authorize(self.sara.user, MOVE, self.college).allowed)
        self.assertTrue(self.allowed(MOVE, self.faculty))

    def test_an_inactive_position_or_a_dead_seat_grants_nothing(self):
        dean = self.seat()
        self.confer(dean, MOVE, "SUBTREE")
        self.hold(dean)
        self.assertTrue(self.allowed(MOVE, self.department))
        Position.objects.filter(pk=dean.pk).update(is_active=False)
        self.assertEqual(engine.explain(self.user, MOVE, self.department).attempts[0]["result"], Reason.INACTIVE_POSITION)
        Position.objects.filter(pk=dean.pk).update(is_active=True)
        OrganisationUnit.objects.filter(pk=self.root_unit.pk).update(is_active=False)
        self.assertEqual(engine.explain(self.user, MOVE, self.department).attempts[0]["result"], Reason.INACTIVE_UNIT)

    def test_a_seat_in_a_draft_version_grants_nothing_until_it_is_active(self):
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2026, 6, 1), code_suffix="v2")
        draft_root = unit(draft, self.unit_type, "d-root", "Draft root", "مسودة")
        dean = self.seat("draft-dean", unit=draft_root)
        self.confer(dean, MOVE, "SUBTREE")
        self.hold(dean)
        self.assertEqual(engine.explain(self.user, MOVE, draft_root).attempts[0]["result"], Reason.INACTIVE_STRUCTURE_VERSION)

    def test_nothing_held_and_no_profile_mean_no_grant(self):
        self.code(MOVE)
        self.assertEqual(engine.authorize(self.user, MOVE, self.college).reason, Reason.NO_GRANT)


class ScopeTests(EngineFixture, TestCase):
    def test_global_covers_everything_and_the_request_without_a_resource(self):
        self.give(MOVE)
        for resource in (None, self.root_unit, self.department, self.faculty):
            self.assertTrue(self.allowed(MOVE, resource))

    def test_without_a_resource_only_a_global_grant_passes(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.root_unit)
        self.assertEqual(engine.authorize(self.user, MOVE).reason, Reason.NOT_COVERED)

    def test_organisation_covers_its_own_organisation_only(self):
        self.give(MOVE, "ORGANISATION", organisation=self.org)
        self.assertTrue(self.allowed(MOVE, self.department))
        self.assertTrue(self.allowed(MOVE, self.version))
        self.assertTrue(self.allowed(MOVE, self.org))
        other_org = make_organisation("other")
        other_unit = unit(make_structure_version(other_org), self.unit_type, "o-root", "Other", "أخرى")
        self.assertFalse(self.allowed(MOVE, other_unit))
        self.assertFalse(self.allowed(MOVE, other_org))

    def test_an_inactive_organisation_grants_nothing(self):
        self.give(MOVE, "ORGANISATION", organisation=self.org)
        type(self.org).objects.filter(pk=self.org.pk).update(is_active=False)
        self.assertEqual(engine.explain(self.user, MOVE, self.college).attempts[0]["result"], Reason.INACTIVE_ORGANISATION)

    def test_unit_covers_that_unit_only(self):
        self.give(MOVE, "UNIT", organisation_unit=self.college)
        self.assertTrue(self.allowed(MOVE, self.college))
        for other in (self.root_unit, self.department, self.faculty, self.org):
            self.assertFalse(self.allowed(MOVE, other))

    def test_subtree_covers_the_unit_and_everything_under_it_only(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        self.assertTrue(self.allowed(MOVE, self.college))
        self.assertTrue(self.allowed(MOVE, self.department))
        self.assertFalse(self.allowed(MOVE, self.root_unit))
        self.assertFalse(self.allowed(MOVE, self.faculty))

    def test_a_new_unit_is_placed_by_its_parent(self):
        self.give(CHANGE_UNIT, "SUBTREE", organisation_unit=self.college)
        self.give(CHANGE_UNIT, "UNIT", organisation_unit=self.department)
        new_under_department = OrganisationUnit(structure_version=self.version, parent=self.department, unit_type=self.unit_type, code="n")
        decision = engine.authorize(self.user, CHANGE_UNIT, new_under_department)
        self.assertEqual(decision.grant["scope"], f"SUBTREE:{self.college.pk}")
        self.assertFalse(self.allowed(CHANGE_UNIT, OrganisationUnit(structure_version=self.version, parent=self.faculty, unit_type=self.unit_type, code="m")))

    def test_self_covers_what_is_the_persons_own(self):
        self.give(CHANGE_ASSIGNMENT, "SELF")
        dean = self.seat(multiple=True)
        own, other = self.hold(dean), self.hold(dean, profile=self.sara)
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, own))
        self.assertFalse(self.allowed(CHANGE_ASSIGNMENT, other))
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, self.ali))
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, self.user))
        self.assertFalse(self.allowed(CHANGE_ASSIGNMENT, self.sara.user))
        self.assertFalse(self.allowed(CHANGE_ASSIGNMENT, self.college))
        self.assertFalse(self.allowed(CHANGE_ASSIGNMENT, None))

    def test_a_scope_whose_unit_or_an_ancestor_becomes_inactive_grants_nothing(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        organisation_services.deactivate_unit(unit=self.root_unit)
        self.assertEqual(engine.explain(self.user, MOVE, self.department).attempts[0]["result"], Reason.INACTIVE_UNIT)

    def test_a_position_with_no_unit_is_reached_by_a_global_grant_only(self):
        general = organisation_services.create_position(code="general", name_en="General")
        self.give(MOVE, "ORGANISATION", organisation=self.org)
        self.assertFalse(self.allowed(MOVE, general))
        self.give(MOVE)
        self.assertTrue(self.allowed(MOVE, general))

    def test_a_resource_the_engine_cannot_place_is_refused_but_not_to_a_superuser(self):
        self.give(MOVE)
        decision = engine.authorize(self.user, MOVE, self.role)
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.UNSUPPORTED_RESOURCE))
        self.assertTrue(engine.authorize(self.root_user, MOVE, self.role).allowed)

    def test_a_cycle_written_past_validation_is_unresolvable(self):
        self.give(MOVE)
        OrganisationUnit.objects.filter(pk=self.root_unit.pk).update(parent=self.department)
        decision = engine.authorize(self.user, MOVE, self.college)
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.UNRESOLVABLE_RESOURCE))


class StructureVersionTests(EngineFixture, TestCase):
    def setUp(self):
        super().setUp()
        self.draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2026, 6, 1), code_suffix="v2")
        self.draft_root = unit(self.draft, self.unit_type, "d-root", "Draft root", "مسودة")
        self.draft_college = unit(self.draft, self.unit_type, "d-college", "Draft college", "مسودة كلية", self.draft_root)

    def test_organisation_scope_reaches_a_draft_only_for_structure_building(self):
        self.give([MOVE, CHANGE_UNIT, "organisation.deactivate_unit_report"], "ORGANISATION", organisation=self.org)
        self.assertTrue(self.allowed(MOVE, self.draft_college))
        self.assertTrue(self.allowed(CHANGE_UNIT, self.draft_college))
        decision = engine.explain(self.user, "organisation.deactivate_unit_report", self.draft_college)
        self.assertEqual(decision.attempts[0]["result"], Reason.VERSION_NOT_COVERED)
        self.assertTrue(self.allowed("organisation.deactivate_unit_report", self.college))

    def test_a_global_grant_reaches_a_draft_only_for_structure_building_too(self):
        self.give([MOVE, CHANGE_ASSIGNMENT])
        self.assertTrue(self.allowed(MOVE, self.draft_college))
        dean = self.seat("d-dean", unit=self.draft_college)
        assignment = self.hold(dean, profile=self.sara)
        self.assertFalse(self.allowed(CHANGE_ASSIGNMENT, assignment))

    def test_activating_the_draft_archives_the_old_version_and_what_was_anchored_there(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        self.give([MOVE, VIEW_UNIT], "ORGANISATION", organisation=self.org)
        self.give([VIEW_UNIT, CHANGE_UNIT])
        organisation_services.activate_structure_version(actor=system_actor("test setup"), version=self.draft)
        decision = engine.explain(self.user, MOVE, self.department)
        results = [attempt["result"] for attempt in decision.attempts]
        self.assertEqual(results, [Reason.INACTIVE_STRUCTURE_VERSION, Reason.VERSION_NOT_COVERED])
        self.assertTrue(self.allowed(MOVE, self.draft_college))
        self.assertTrue(self.allowed(VIEW_UNIT, self.department))
        self.assertEqual(
            [attempt["result"] for attempt in engine.explain(self.user, VIEW_UNIT, self.department).attempts],
            [Reason.VERSION_NOT_COVERED, Reason.PASSED],
        )
        self.assertFalse(self.allowed(CHANGE_UNIT, self.department))

    def test_activating_a_version_is_judged_on_the_draft_and_on_its_activated_state(self):
        self.give("organisation.activate_structureversion", "ORGANISATION", organisation=self.org)
        activated = type(self.draft).objects.get(pk=self.draft.pk)
        activated.is_active = True
        self.assertTrue(engine.authorize_transition(self.user, "organisation.activate_structureversion", self.draft, activated).allowed)


class ConditionTests(EngineFixture, TestCase):
    def window(self, **params):
        return self.give(MOVE, conditions=[self.condition("TIME_WINDOW", **params)], valid_from=PINNED_GRANT_START)

    def allowed_at(self, moment, resource=None):
        with mock.patch.object(engine, "_now", return_value=moment):
            return self.allowed(MOVE, resource or self.college)

    def test_time_window_hours_start_inclusive_end_exclusive(self):
        self.window(start_time="08:00", end_time="14:00")
        self.assertFalse(self.allowed_at(at(2026, 10, 12, 7, 59)))
        self.assertTrue(self.allowed_at(at(2026, 10, 12, 8, 0)))
        self.assertTrue(self.allowed_at(at(2026, 10, 12, 13, 59)))
        self.assertFalse(self.allowed_at(at(2026, 10, 12, 14, 0)))

    def test_time_window_over_midnight(self):
        self.window(start_time="22:00", end_time="02:00")
        self.assertTrue(self.allowed_at(at(2026, 10, 12, 23, 0)))
        self.assertTrue(self.allowed_at(at(2026, 10, 12, 1, 0)))
        self.assertFalse(self.allowed_at(at(2026, 10, 12, 12, 0)))

    def test_time_window_days_and_dates_inclusive(self):
        self.window(weekdays=[0, 1], start_date="2026-10-12", end_date="2026-10-20")
        self.assertTrue(self.allowed_at(at(2026, 10, 12)))
        self.assertFalse(self.allowed_at(at(2026, 10, 14)))
        self.assertTrue(self.allowed_at(at(2026, 10, 20)))
        self.assertFalse(self.allowed_at(at(2026, 10, 11)))
        self.assertFalse(self.allowed_at(at(2026, 10, 26)))

    def test_ownership_on_the_profile_or_the_account(self):
        dean = self.seat(multiple=True)
        own, other = self.hold(dean), self.hold(dean, profile=self.sara)
        self.give(CHANGE_ASSIGNMENT, conditions=[self.condition("OWNERSHIP", field="profile")])
        self.assertTrue(self.allowed(CHANGE_ASSIGNMENT, own))
        self.assertFalse(self.allowed(CHANGE_ASSIGNMENT, other))
        self.give("organisation.end_positionassignment", conditions=[self.condition("OWNERSHIP", field="profile__user", owner="user")])
        self.assertTrue(self.allowed("organisation.end_positionassignment", own))
        self.assertFalse(self.allowed("organisation.end_positionassignment", other))

    def test_ownership_without_a_resource_or_on_an_unsupported_field_refuses(self):
        self.give(CHANGE_ASSIGNMENT, conditions=[self.condition("OWNERSHIP", field="role_assignments")])
        own = self.hold(self.seat())
        self.assertEqual(engine.explain(self.user, CHANGE_ASSIGNMENT, own).attempts[0]["result"], "CONDITION_UNAVAILABLE:OWNERSHIP")
        self.give(MOVE, conditions=[self.condition("OWNERSHIP", field="profile")])
        self.assertEqual(engine.explain(self.user, MOVE, self.college).attempts[0]["result"], "CONDITION_UNAVAILABLE:OWNERSHIP")
        self.assertEqual(engine.explain(self.user, MOVE).attempts[0]["result"], "CONDITION_UNAVAILABLE:OWNERSHIP")

    def test_resource_state(self):
        self.give(CHANGE_UNIT, conditions=[self.condition("RESOURCE_STATE", field="is_active", allowed=[True])])
        self.assertTrue(self.allowed(CHANGE_UNIT, self.college))
        organisation_services.deactivate_unit(unit=self.faculty)
        self.faculty.refresh_from_db()
        self.assertEqual(engine.explain(self.user, CHANGE_UNIT, self.faculty).attempts[0]["result"], "CONDITION_FAILED:RESOURCE_STATE")

    def test_resource_state_on_a_relation_or_a_missing_field_or_a_type_mismatch_refuses(self):
        self.give(CHANGE_UNIT, conditions=[self.condition("RESOURCE_STATE", field="parent", allowed=[self.root_unit.pk])])
        self.give(CHANGE_UNIT, conditions=[self.condition("RESOURCE_STATE", field="no_such_field", allowed=["x"])])
        self.give(CHANGE_UNIT, conditions=[self.condition("RESOURCE_STATE", field="is_active", allowed=[1])])
        self.assertEqual(
            [attempt["result"] for attempt in engine.explain(self.user, CHANGE_UNIT, self.college).attempts],
            ["CONDITION_UNAVAILABLE:RESOURCE_STATE", "CONDITION_UNAVAILABLE:RESOURCE_STATE", "CONDITION_FAILED:RESOURCE_STATE"],
        )

    def test_org_relation_on_a_positions_grant(self):
        dean = self.seat()
        self.confer(dean, MOVE, "ORGANISATION", conditions=[self.condition("ORG_RELATION", relation="subtree")])
        self.confer(dean, CHANGE_UNIT, "ORGANISATION", conditions=[self.condition("ORG_RELATION", relation="same_unit")])
        self.hold(dean)
        self.assertTrue(self.allowed(MOVE, self.department))
        self.assertFalse(self.allowed(MOVE, self.faculty))
        self.assertTrue(self.allowed(CHANGE_UNIT, self.college))
        self.assertFalse(self.allowed(CHANGE_UNIT, self.department))

    def test_org_relation_on_a_direct_grant_or_a_placeless_resource_refuses(self):
        self.give(MOVE, conditions=[self.condition("ORG_RELATION", relation="subtree")])
        self.assertEqual(engine.explain(self.user, MOVE, self.college).attempts[0]["result"], "CONDITION_UNAVAILABLE:ORG_RELATION")
        dean = self.seat()
        self.confer(dean, CHANGE_ASSIGNMENT, "SELF", conditions=[self.condition("ORG_RELATION", relation="same_unit")])
        self.hold(dean)
        self.assertEqual(engine.explain(self.user, CHANGE_ASSIGNMENT, self.ali).attempts[0]["result"], "CONDITION_UNAVAILABLE:ORG_RELATION")

    def test_every_condition_applies(self):
        self.give(CHANGE_UNIT, conditions=[
            self.condition("RESOURCE_STATE", field="is_active", allowed=[True]),
            self.condition("RESOURCE_STATE", field="code", allowed=["college"]),
        ])
        self.assertTrue(self.allowed(CHANGE_UNIT, self.college))
        self.assertFalse(self.allowed(CHANGE_UNIT, self.department))

    def test_an_inactive_condition_still_attached_refuses_and_a_detached_one_no_longer_applies(self):
        condition = self.condition("RESOURCE_STATE", field="is_active", allowed=[True])
        assignment = self.give(CHANGE_UNIT, conditions=[condition])
        services.set_condition_active(actor=SETUP, condition=condition, is_active=False)
        self.assertEqual(engine.explain(self.user, CHANGE_UNIT, self.college).attempts[0]["result"], Reason.CONDITION_INACTIVE)
        link = assignment.role.role_permissions.get().conditions.get()
        services.detach_condition(actor=SETUP, link=link)
        self.assertTrue(self.allowed(CHANGE_UNIT, self.college))

    def test_a_condition_written_past_validation_refuses(self):
        condition = self.condition("RESOURCE_STATE", field="is_active", allowed=[True])
        self.give(CHANGE_UNIT, conditions=[condition])
        for condition_type, params in (
            ("RESOURCE_STATE", {"field": "is_active"}),
            ("RESOURCE_STATE", {"field": "is_active; drop", "allowed": [True]}),
            ("RESOURCE_STATE", "not an object"),
            ("SCRIPT", {"code": "__import__('os')"}),
        ):
            with self.subTest(condition_type=condition_type, params=params):
                Condition.objects.filter(pk=condition.pk).update(condition_type=condition_type, params=params)
                decision = engine.explain(self.user, CHANGE_UNIT, self.college)
                self.assertFalse(decision.allowed)
                self.assertTrue(decision.attempts[0]["result"].startswith(Reason.CONDITION_UNAVAILABLE))


class TransitionTests(EngineFixture, TestCase):
    def moved(self, unit, new_parent):
        after = OrganisationUnit.objects.get(pk=unit.pk)
        after.parent = new_parent
        return after

    def test_one_grant_covering_both_states_passes(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.root_unit)
        self.assertTrue(engine.authorize_transition(self.user, MOVE, self.department, self.moved(self.department, self.faculty)).allowed)

    def test_the_old_state_only_or_the_new_state_only_refuses(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        decision = engine.authorize_transition(self.user, MOVE, self.department, self.moved(self.department, self.faculty))
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.NOT_COVERED))
        decision = engine.authorize_transition(self.user, MOVE, self.moved(self.department, self.faculty), self.department)
        self.assertFalse(decision.allowed)

    def test_two_grants_each_covering_one_side_refuse(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        self.give(MOVE, "SUBTREE", organisation_unit=self.faculty)
        before, after = self.department, self.moved(self.department, self.faculty)
        self.assertTrue(self.allowed(MOVE, before))
        self.assertTrue(self.allowed(MOVE, after))
        decision = engine.explain(self.user, MOVE, before, after=after)
        self.assertFalse(decision.allowed)
        self.assertEqual([attempt["result"] for attempt in decision.attempts], [Reason.OUT_OF_SCOPE, Reason.OUT_OF_SCOPE])
        with self.assertRaises(PermissionDenied):
            engine.require(self.user, MOVE, before, after=after)

    def test_a_direct_grant_and_a_positions_grant_are_not_combined_either(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        dean = self.seat("faculty-dean", unit=self.faculty)
        self.confer(dean, MOVE, "SUBTREE")
        self.hold(dean)
        decision = engine.authorize_transition(self.user, MOVE, self.department, self.moved(self.department, self.faculty))
        self.assertFalse(decision.allowed)

    def test_conditions_are_read_on_both_states(self):
        self.give(CHANGE_UNIT, conditions=[self.condition("RESOURCE_STATE", field="is_active", allowed=[True])])
        after = OrganisationUnit.objects.get(pk=self.college.pk)
        after.is_active = False
        self.assertFalse(engine.authorize_transition(self.user, CHANGE_UNIT, self.college, after).allowed)
        self.assertFalse(engine.authorize_transition(self.user, CHANGE_UNIT, after, self.college).allowed)
        self.assertTrue(engine.authorize_transition(self.user, CHANGE_UNIT, self.college, self.college).allowed)

    def test_a_missing_state_refuses(self):
        self.give(MOVE)
        self.assertEqual(engine.authorize_transition(self.user, MOVE, self.college, None).reason, Reason.MISSING_STATE)
        self.assertEqual(engine.authorize_transition(self.user, MOVE, None, self.college).reason, Reason.MISSING_STATE)
        self.assertEqual(engine.explain(self.user, MOVE, None, after=self.college).reason, Reason.MISSING_STATE)


class NoCombinationTests(EngineFixture, TestCase):
    def test_one_grants_scope_never_lends_another_grants_conditions(self):
        self.give(CHANGE_UNIT, "SUBTREE", organisation_unit=self.college,
                  conditions=[self.condition("RESOURCE_STATE", field="code", allowed=["nothing"])])
        self.give(CHANGE_UNIT, "UNIT", organisation_unit=self.faculty)
        decision = engine.explain(self.user, CHANGE_UNIT, self.college)
        self.assertEqual([attempt["result"] for attempt in decision.attempts], ["CONDITION_FAILED:RESOURCE_STATE", Reason.OUT_OF_SCOPE])

    def test_a_role_held_in_one_scope_and_a_code_held_in_another_do_not_meet(self):
        self.give("organisation.reactivate_unit", "SUBTREE", organisation_unit=self.root_unit)
        self.give(MOVE, "UNIT", organisation_unit=self.faculty)
        self.assertFalse(self.allowed(MOVE, self.college))


class GrantingTests(EngineFixture, TestCase):
    def test_a_superuser_may_give_a_role_but_never_to_themselves(self):
        scope = self.scope()
        decision = engine.can_grant_role(self.root_user, self.ali, self.role, scope)
        self.assertEqual((decision.allowed, decision.reason), (True, Reason.ALLOWED_SUPERUSER))
        decision = engine.can_grant_role(self.root_user, self.root_user.profile, self.role, scope)
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.SELF_GRANT))

    def test_holding_every_code_is_not_the_right_to_give_roles(self):
        self.give([MOVE, "system.administration", ASSIGN])
        decision = engine.can_grant_role(self.user, self.sara, self.role, self.scope())
        self.assertEqual((decision.allowed, decision.reason), (False, Reason.GRANTING_RESERVED))
        self.assertEqual(engine.can_grant_permission(self.user, self.role, self.permission).reason, Reason.GRANTING_RESERVED)
        self.assertEqual(engine.can_confer_position_role(self.user, self.role, "UNIT", position=self.seat()).reason, Reason.GRANTING_RESERVED)

    def test_inactive_roles_permissions_and_dead_scopes_cannot_be_given(self):
        scope = self.scope("SUBTREE", organisation_unit=self.department)
        services.set_role_active(actor=SETUP, role=self.role, is_active=False)
        self.assertEqual(engine.can_grant_role(self.root_user, self.ali, self.role, scope).reason, Reason.INACTIVE_ROLE)
        self.assertEqual(engine.can_grant_permission(self.root_user, self.role, self.permission).reason, Reason.INACTIVE_ROLE)
        services.set_role_active(actor=SETUP, role=self.role, is_active=True)
        organisation_services.deactivate_unit(unit=self.college)
        self.assertEqual(engine.can_grant_role(self.root_user, self.ali, self.role, scope).reason, Reason.INACTIVE_UNIT)
        services.set_permission_active(actor=SETUP, permission=self.permission, is_active=False)
        self.assertEqual(engine.can_grant_permission(self.root_user, self.role, self.permission).reason, Reason.INACTIVE_PERMISSION)
        self.assertEqual(engine.can_grant_role(self.root_user, self.ali, Role(pk=999999), self.scope()).reason, Reason.UNKNOWN_ROLE)

    def test_a_scope_in_an_archived_version_cannot_be_given(self):
        scope = self.scope("UNIT", organisation_unit=self.college)
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2026, 6, 1), code_suffix="v2")
        organisation_services.activate_structure_version(actor=system_actor("test setup"), version=draft)
        self.assertEqual(engine.can_grant_role(self.root_user, self.ali, self.role, scope).reason, Reason.INACTIVE_STRUCTURE_VERSION)

    def test_a_position_confers_no_global_scope_and_only_when_active(self):
        dean = self.seat()
        self.assertEqual(engine.can_confer_position_role(self.root_user, self.role, "GLOBAL", position=dean).reason, Reason.GLOBAL_NOT_CONFERRABLE)
        self.assertTrue(engine.can_confer_position_role(self.root_user, self.role, "SUBTREE", position=dean).allowed)
        Position.objects.filter(pk=dean.pk).update(is_active=False)
        self.assertEqual(engine.can_confer_position_role(self.root_user, self.role, "UNIT", position=dean).reason, Reason.INACTIVE_POSITION)
        self.assertEqual(engine.can_confer_position_role(self.root_user, self.role, "UNIT").reason, Reason.INVALID_REQUEST)

    def test_granting_needs_a_live_account(self):
        type(self.root_user).objects.filter(pk=self.root_user.pk).update(is_active=False)
        self.assertEqual(engine.can_grant_role(self.root_user, self.ali, self.role, self.scope()).reason, Reason.INACTIVE_ACCOUNT)
        self.assertEqual(engine.can_grant_role(None, self.ali, self.role, self.scope()).reason, Reason.NOT_AUTHENTICATED)


class AssignPositionTests(EngineFixture, TestCase):
    def setUp(self):
        super().setUp()
        self.code(ASSIGN)
        self.head = self.seat("head", unit=self.department, rank=3)

    def can(self, position=None, profile=None, user=None, unit=None):
        return engine.can_assign_position(user or self.user, profile or self.sara, position or self.head, unit)

    def test_nobody_assigns_themselves_a_superuser_included(self):
        self.assertTrue(self.can(user=self.root_user).allowed)
        self.assertEqual(self.can(user=self.root_user, profile=self.root_user.profile).reason, Reason.SELF_GRANT)
        self.give(ASSIGN)
        self.assertEqual(self.can(profile=self.ali).reason, Reason.SELF_GRANT)

    def test_one_grant_must_cover_the_seat(self):
        self.give(ASSIGN, "SUBTREE", organisation_unit=self.faculty)
        self.assertEqual(self.can().reason, Reason.NOT_COVERED)
        self.give(ASSIGN, "SUBTREE", organisation_unit=self.college)
        self.assertTrue(self.can().allowed)

    def test_the_grant_must_reach_as_far_as_every_scope_the_position_confers(self):
        self.confer(self.head, MOVE, "SUBTREE")
        self.give(ASSIGN, "UNIT", organisation_unit=self.department)
        decision = engine.can_assign_position(self.user, self.sara, self.head)
        self.assertEqual(decision.reason, Reason.NOT_COVERED)
        self.assertEqual(decision.attempts[0]["result"], Reason.CONFERRED_SCOPE_NOT_COVERED)
        self.give(ASSIGN, "SUBTREE", organisation_unit=self.department)
        self.assertTrue(self.can().allowed)
        self.confer(self.head, CHANGE_UNIT, "ORGANISATION")
        self.assertFalse(self.can().allowed)
        self.give(ASSIGN, "ORGANISATION", organisation=self.org)
        self.assertTrue(self.can().allowed)

    def test_a_grant_held_through_a_position_needs_a_rank_at_least_as_high(self):
        for rank, allowed in ((2, False), (3, True)):
            with self.subTest(rank=rank):
                registrar = self.seat(f"registrar-{rank}", unit=self.college, rank=rank)
                self.confer(registrar, ASSIGN, "SUBTREE")
                held = self.hold(registrar)
                decision = self.can()
                self.assertEqual(decision.allowed, allowed)
                if not allowed:
                    self.assertEqual(decision.attempts[0]["result"], Reason.RANK_TOO_LOW)
                organisation_services.cancel_assignment(actor=SETUP, assignment=held, reason="next case")

    def test_a_direct_role_has_no_rank(self):
        self.give(ASSIGN, "SUBTREE", organisation_unit=self.college)
        self.assertTrue(self.can().allowed)

    def test_the_seat_must_be_live_and_consistent(self):
        self.give(ASSIGN)
        self.assertEqual(self.can(unit=self.faculty).reason, Reason.SEAT_MISMATCH)
        general = organisation_services.create_position(code="general", name_en="General")
        self.assertEqual(self.can(position=general).reason, Reason.UNRESOLVABLE_RESOURCE)
        self.assertTrue(self.can(position=general, unit=self.faculty).allowed)
        organisation_services.deactivate_unit(unit=self.college)
        self.assertEqual(self.can().reason, Reason.INACTIVE_UNIT)
        Position.objects.filter(pk=self.head.pk).update(is_active=False)
        self.assertEqual(self.can(user=self.root_user).reason, Reason.INACTIVE_POSITION)

    def test_an_inactive_assign_code_refuses_even_a_superuser(self):
        services.set_permission_active(actor=SETUP, permission=Permission.objects.get(code=ASSIGN), is_active=False)
        self.assertEqual(self.can(user=self.root_user).reason, Reason.INACTIVE_PERMISSION)


class ScopeQuerysetTests(EngineFixture, TestCase):
    def units(self, code=MOVE, user=None):
        return set(engine.scope_queryset(user or self.user, code, OrganisationUnit.objects.all()).values_list("code", flat=True))

    def test_the_superuser_sees_everything_and_nobody_or_an_unknown_code_sees_nothing(self):
        self.code(MOVE)
        self.assertEqual(self.units(user=self.root_user), set(OrganisationUnit.objects.values_list("code", flat=True)))
        self.assertEqual(self.units(user=AnonymousUser()), set())
        self.assertEqual(self.units(code="organisation.nothing", user=self.root_user), set())
        self.assertEqual(self.units(), set())

    def test_each_scope_type(self):
        self.give(MOVE, "UNIT", organisation_unit=self.college)
        self.assertEqual(self.units(), {"college"})
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        self.assertEqual(self.units(), {"college", "dept"})
        self.give(MOVE, "ORGANISATION", organisation=self.org)
        self.assertEqual(self.units(), {"root", "college", "dept", "faculty"})

    def test_the_union_of_grants_is_never_more_than_each_one_covers(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.department)
        self.give(MOVE, "UNIT", organisation_unit=self.faculty)
        self.assertEqual(self.units(), {"dept", "faculty"})

    def test_versions_are_filtered_as_decisions_are(self):
        draft = make_structure_version(self.org, is_active=False, effective_from=datetime.date(2026, 6, 1), code_suffix="v2")
        unit(draft, self.unit_type, "d-root", "Draft root", "مسودة")
        self.give([MOVE, "organisation.report_units"], "ORGANISATION", organisation=self.org)
        self.assertIn("d-root", self.units())
        self.assertNotIn("d-root", self.units("organisation.report_units"))
        self.give(VIEW_UNIT)
        organisation_services.activate_structure_version(actor=system_actor("test setup"), version=draft)
        self.assertEqual(self.units(), {"d-root"})
        self.assertEqual(self.units(VIEW_UNIT), {"root", "college", "dept", "faculty", "d-root"})

    def test_self_and_conditions_narrow_rows(self):
        dean = self.seat(multiple=True)
        own, _other = self.hold(dean), self.hold(dean, profile=self.sara)
        self.give(CHANGE_ASSIGNMENT, "SELF")
        assignments = engine.scope_queryset(self.user, CHANGE_ASSIGNMENT, PositionAssignment.objects.all())
        self.assertEqual(list(assignments), [own])
        self.give(CHANGE_UNIT, conditions=[self.condition("RESOURCE_STATE", field="code", allowed=["dept", "faculty"])])
        self.assertEqual(self.units(CHANGE_UNIT), {"dept", "faculty"})

    def test_org_relation_and_a_time_window_in_lists(self):
        dean = self.seat()
        self.confer(dean, MOVE, "ORGANISATION", conditions=[self.condition("ORG_RELATION", relation="subtree")])
        self.hold(dean)
        self.assertEqual(self.units(), {"college", "dept"})
        self.give(CHANGE_UNIT, conditions=[self.condition("TIME_WINDOW", start_time="08:00", end_time="09:00")],
                  valid_from=PINNED_GRANT_START)
        with mock.patch.object(engine, "_now", return_value=at(2026, 10, 12, 8, 30)):
            self.assertEqual(len(self.units(CHANGE_UNIT)), 4)
        with mock.patch.object(engine, "_now", return_value=at(2026, 10, 12, 10, 0)):
            self.assertEqual(self.units(CHANGE_UNIT), set())

    def test_a_list_holds_exactly_what_single_decisions_allow(self):
        dean = self.seat("faculty-dean", unit=self.faculty)
        self.confer(dean, MOVE, "UNIT")
        self.hold(dean)
        self.give(MOVE, "SUBTREE", organisation_unit=self.college,
                  conditions=[self.condition("RESOURCE_STATE", field="code", allowed=["dept", "root"])])
        listed = self.units()
        for each in OrganisationUnit.objects.all():
            with self.subTest(unit=each.code):
                self.assertEqual(each.code in listed, self.allowed(MOVE, each))
        self.assertEqual(listed, {"dept", "faculty"})

    def test_placeless_rows_and_unsupported_models(self):
        general = organisation_services.create_position(code="general", name_en="General")
        placed = self.seat()
        self.give("organisation.view_position", "ORGANISATION", organisation=self.org)
        self.assertEqual(list(engine.scope_queryset(self.user, "organisation.view_position", Position.objects.all())), [placed])
        self.give("organisation.view_position")
        self.assertEqual(set(engine.scope_queryset(self.user, "organisation.view_position", Position.objects.all())), {general, placed})
        self.assertFalse(engine.scope_queryset(self.user, "organisation.view_position", Role.objects.all()).exists())

    def test_users_and_profiles_through_self(self):
        self.give("accounts.view_user", "SELF")
        users = engine.scope_queryset(self.user, "accounts.view_user", type(self.user).objects.all())
        self.assertEqual(list(users), [self.user])


class FailClosedTests(EngineFixture, TestCase):
    def test_an_error_while_deciding_refuses_and_leaves_the_transaction_usable(self):
        self.give(MOVE)
        with transaction.atomic(), self.assertLogs(engine.logger, "ERROR") as logged:
            with mock.patch.object(engine, "_grants", side_effect=RuntimeError("boom")):
                decision = engine.authorize(self.user, MOVE, self.college)
                self.assertEqual((decision.allowed, decision.reason), (False, Reason.EVALUATION_ERROR))
                self.assertFalse(engine.scope_queryset(self.user, MOVE, OrganisationUnit.objects.all()).exists())
                self.assertEqual(engine.held_codes(self.user), [])
            with mock.patch.object(engine.targets, "resolve", side_effect=KeyError("x")):
                self.assertEqual(engine.authorize_transition(self.user, MOVE, self.college, self.college).reason, Reason.EVALUATION_ERROR)
            with mock.patch.object(engine, "_requester", side_effect=RuntimeError("boom")):
                self.assertEqual(engine.can_assign_position(self.root_user, self.sara, self.seat()).reason, Reason.EVALUATION_ERROR)
                self.assertEqual(engine.can_grant_role(self.root_user, self.sara, self.role, self.scope()).reason, Reason.EVALUATION_ERROR)
            self.assertTrue(self.allowed(MOVE, self.college))
        self.assertEqual(len(logged.records), 6)


class HeldCodesAndExplainTests(EngineFixture, TestCase):
    def test_held_codes_lists_live_grants_only(self):
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        self.give(CHANGE_UNIT, "UNIT", organisation_unit=self.department)
        organisation_services.deactivate_unit(unit=self.department)
        self.code("organisation.unheld")
        self.assertEqual(engine.held_codes(self.user), [MOVE])
        self.assertIn("organisation.unheld", engine.held_codes(self.root_user))
        self.assertEqual(engine.held_codes(AnonymousUser()), [])

    def test_explain_tells_every_grant_and_nothing_personal(self):
        self.give(MOVE, "UNIT", organisation_unit=self.faculty)
        self.give(MOVE, "SUBTREE", organisation_unit=self.college)
        decision = engine.explain(self.user, MOVE, self.department)
        self.assertTrue(decision.allowed)
        self.assertEqual([attempt["result"] for attempt in decision.attempts], [Reason.OUT_OF_SCOPE, Reason.PASSED])
        for attempt in decision.attempts:
            self.assertEqual(set(attempt), {"source", "origin_id", "role", "scope", "result"})
        self.assertNotIn("ali", repr(decision))
        self.assertNotIn("Department", repr(decision))
        self.assertEqual(len(engine.authorize(self.user, MOVE, self.department).attempts), 2)


class RequireAndAuditTests(EngineFixture, TestCase):
    def denials(self):
        return AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION)

    def test_a_refusal_raises_and_is_recorded_without_detail(self):
        self.code(MOVE)
        with self.assertRaises(PermissionDenied):
            engine.require(self.user, MOVE, self.college)
        record = self.denials().get()
        self.assertEqual((record.actor, record.target), (self.user, self.college))
        self.assertEqual(record.changes, {"code": MOVE, "outcome": "DENY", "reason": Reason.NO_GRANT})

    def test_an_allowance_returns_the_decision_and_records_nothing(self):
        self.give(MOVE)
        self.assertEqual(engine.require(self.user, MOVE, self.college).reason, Reason.ALLOWED_GRANT)
        self.assertFalse(self.denials().exists())

    def test_the_record_of_a_refusal_goes_with_its_rolled_back_transaction(self):
        self.code(MOVE)
        with self.assertRaises(PermissionDenied):
            with transaction.atomic():
                engine.require(self.user, MOVE, self.college)
        self.assertFalse(self.denials().exists())

    def test_an_anonymous_refusal_is_recorded_without_an_actor(self):
        self.code(MOVE)
        with self.assertRaises(PermissionDenied):
            engine.require(AnonymousUser(), MOVE)
        record = self.denials().get()
        self.assertEqual((record.actor, record.target, record.changes["reason"]), (None, None, Reason.NOT_AUTHENTICATED))

    def test_deciding_writes_nothing(self):
        self.give(MOVE)
        before = AuditLog.objects.count()
        engine.authorize(self.user, MOVE, self.college)
        engine.explain(self.sara.user, MOVE, self.college)
        engine.scope_queryset(self.user, MOVE, OrganisationUnit.objects.all()).count()
        self.assertEqual(AuditLog.objects.count(), before)


class PhaseThreeRulesStayTests(EngineFixture, TestCase):
    def test_the_engine_reads_the_same_rules_the_services_enforce(self):
        self.assertNotIn("GLOBAL", engine.POSITION_SCOPE_TYPES)
        superuser = administrator("second.root")
        self.assertFalse(engine.can_grant_role(superuser, superuser.profile, self.role, self.scope()).allowed)
        with self.assertRaises(PermissionDenied):
            services.assign_role(actor=superuser, profile=superuser.profile, role=self.role, scope=self.scope())
