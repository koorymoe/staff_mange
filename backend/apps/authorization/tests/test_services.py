import datetime
from unittest import mock

from django.core.exceptions import ImproperlyConfigured, PermissionDenied, ValidationError
from django.test import TestCase
from django.utils import timezone

from apps.accounts.services.account import create_account
from apps.accounts.services.privileges import set_account_flags
from apps.audit.models import SYSTEM_KEY, AuditLog
from apps.organisation import services as organisation_services
from apps.organisation.models import PositionKind
from apps.organisation.tests import make_structure_version
from core.system_actor import system_actor

from .. import services
from ..codes import BUSINESS_CODES
from ..models import Condition, Permission, PositionRole, RoleAssignment, RolePermission, RolePermissionCondition, Scope
from .fixtures import SETUP, AuthorizationFixture, administrator

D = datetime.date


def events(instance):
    return list(
        AuditLog.objects.filter(target_object_id=instance.pk, target_content_type__model=instance._meta.model_name)
        .order_by("id").values_list("action", "changes")
    )


class ManagerTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_only_an_active_superuser_or_the_system_manages(self):
        with self.assertRaises(ImproperlyConfigured):
            services.create_role(actor=None, code="x", name_en="X")
        clerk = create_account(username="clerk", is_staff=True, actor=SETUP)
        former = administrator("former")
        stale = type(former).objects.get(pk=former.pk)
        set_account_flags(actor=self.root_user, user=former, is_superuser=False)
        self.assertTrue(stale.is_superuser)
        for actor in (clerk, stale):
            with self.subTest(actor=actor.username), self.assertRaises(PermissionDenied):
                services.create_role(actor=actor, code="x", name_en="X")
        role = services.create_role(actor=system_actor("import"), code="x", name_en="X")
        self.assertEqual(events(role)[0][1][SYSTEM_KEY], {"operation": "import"})

    def test_a_failed_audit_write_undoes_the_change(self):
        with mock.patch.object(services, "record_event", side_effect=RuntimeError("audit down")), self.assertRaises(RuntimeError):
            services.create_role(actor=self.root_user, code="doomed", name_en="Doomed")
        self.assertFalse(type(self.role).objects.filter(code="doomed").exists())


class DefinitionTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_codes_are_checked_fixed_and_definitions_audited(self):
        with self.assertRaises(ValidationError):
            services.create_permission(actor=self.root_user, code="no dots", name_en="x")
        with self.assertRaises(ValidationError):
            services.update_permission(actor=self.root_user, permission=self.permission, code="organisation.other")
        services.update_permission(actor=self.root_user, permission=self.permission, name_ar="نقل وحدة")
        self.assertEqual([action for action, _changes in events(self.permission)], ["CREATE", "UPDATE"])
        self.assertEqual(events(self.permission)[1][1], {"name_ar": {"old": "", "new": "نقل وحدة"}})

    def test_deactivating_keeps_the_row(self):
        services.set_permission_active(actor=self.root_user, permission=self.permission, is_active=False)
        services.set_role_active(actor=self.root_user, role=self.role, is_active=False)
        self.permission.refresh_from_db()
        self.role.refresh_from_db()
        self.assertEqual((self.permission.is_active, self.role.is_active), (False, False))
        self.assertEqual(events(self.role)[-1], ("SOFT_DELETE", {"is_active": {"old": True, "new": False}}))

    def test_the_catalogue_sync_writes_missing_codes_once_and_grants_nothing(self):
        created = services.sync_catalog(actor=self.root_user)
        self.assertEqual(len(created), len(BUSINESS_CODES) - 1)
        self.assertEqual(Permission.objects.get(code="organisation.move_unit").name_en, "Move a unit")
        self.assertEqual(services.sync_catalog(actor=self.root_user), [])
        self.assertFalse(RolePermission.objects.exists())


class RolePermissionTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_granting_withdrawing_and_granting_again_keep_one_row(self):
        link = services.grant_role_permission(actor=self.root_user, role=self.role, permission=self.permission)
        with self.assertRaises(ValidationError):
            services.grant_role_permission(actor=self.root_user, role=self.role, permission=self.permission)
        services.withdraw_role_permission(actor=self.root_user, role_permission=link)
        link.refresh_from_db()
        self.assertFalse(link.is_active)
        again = services.grant_role_permission(actor=self.root_user, role=self.role, permission=self.permission)
        self.assertEqual((again.pk, RolePermission.objects.count()), (link.pk, 1))
        self.assertEqual([action for action, _changes in events(link)], ["CREATE", "SOFT_DELETE", "UPDATE"])

    def test_an_inactive_permission_is_not_granted(self):
        services.set_permission_active(actor=self.root_user, permission=self.permission, is_active=False)
        with self.assertRaises(ValidationError):
            services.grant_role_permission(actor=self.root_user, role=self.role, permission=self.permission)


class ScopeTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()

    def test_one_row_per_scope(self):
        first, created = services.get_or_create_scope(actor=self.root_user, scope_type="SUBTREE", organisation_unit=self.college)
        second, again = services.get_or_create_scope(actor=self.root_user, scope_type="SUBTREE", organisation_unit=self.college)
        self.assertEqual((first.pk, created, again), (second.pk, True, False))

    def test_wrong_and_dead_anchors_are_refused(self):
        for scope_type, anchor in (("UNIT", {}), ("GLOBAL", {"organisation": self.org}), ("ORGANISATION", {"organisation_unit": self.college})):
            with self.subTest(scope_type=scope_type), self.assertRaises(ValidationError):
                services.get_or_create_scope(actor=self.root_user, scope_type=scope_type, **anchor)
        organisation_services.deactivate_unit(unit=self.college)
        with self.assertRaises(ValidationError):
            services.get_or_create_scope(actor=self.root_user, scope_type="UNIT", organisation_unit=self.college)
        organisation_services.activate_structure_version(actor=system_actor("test setup"), version=make_structure_version(self.org, is_active=False, code_suffix="v2"))
        with self.assertRaises(ValidationError):
            services.get_or_create_scope(actor=self.root_user, scope_type="SUBTREE", organisation_unit=self.root_unit)


class RoleAssignmentTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.global_scope = self.scope()
        self.college_scope = self.scope("UNIT", organisation_unit=self.college)

    def assign(self, scope=None, profile=None, **dates):
        return services.assign_role(actor=self.root_user, profile=profile or self.ali, role=self.role, scope=scope or self.global_scope, **dates)

    def test_a_role_is_given_within_its_scope_and_audited(self):
        assignment = self.assign(valid_from=D(2026, 1, 1))
        self.assertEqual(events(assignment), [("CREATE", {
            "profile": self.ali.pk, "role": "registrar", "scope": "GLOBAL", "valid_from": "2026-01-01", "valid_until": None,
        })])

    def test_several_direct_roles_and_one_role_in_several_scopes(self):
        other_role = services.create_role(actor=SETUP, code="auditor", name_en="Auditor")
        self.assign()
        self.assign(scope=self.college_scope)
        services.assign_role(actor=self.root_user, profile=self.ali, role=other_role, scope=self.college_scope)
        self.assertEqual(RoleAssignment.objects.filter(profile=self.ali, is_active=True).count(), 3)
        with self.assertRaises(ValidationError):
            self.assign(scope=self.college_scope)

    def test_nobody_gives_themselves_a_role_a_superuser_included(self):
        with self.assertRaises(PermissionDenied):
            services.assign_role(actor=self.root_user, profile=self.root_user.profile, role=self.role, scope=self.global_scope)
        services.assign_role(actor=SETUP, profile=self.root_user.profile, role=self.role, scope=self.global_scope)

    def test_an_inactive_role_or_a_dead_scope_is_not_given(self):
        services.set_role_active(actor=self.root_user, role=self.role, is_active=False)
        with self.assertRaises(ValidationError):
            self.assign()
        services.set_role_active(actor=self.root_user, role=self.role, is_active=True)
        organisation_services.deactivate_unit(unit=self.college)
        with self.assertRaises(ValidationError):
            self.assign(scope=self.college_scope)

    def test_an_expired_assignment_is_closed_when_the_role_is_given_again(self):
        old = self.assign(valid_from=D(2020, 1, 1), valid_until=D(2020, 12, 31))
        new = self.assign(valid_from=D(2026, 1, 1))
        old.refresh_from_db()
        self.assertEqual((old.is_active, old.revoke_reason, new.is_active), (False, "expired", True))

    def test_dates_change_revocation_needs_a_reason_and_is_final(self):
        assignment = self.assign(valid_from=D(2026, 1, 1))
        services.update_role_assignment(actor=self.root_user, assignment=assignment, valid_until=D(2026, 12, 31))
        with self.assertRaises(ValidationError):
            services.update_role_assignment(actor=self.root_user, assignment=assignment, valid_until=D(2025, 1, 1))
        with self.assertRaises(ValidationError):
            services.revoke_role(actor=self.root_user, assignment=assignment, reason=" ")
        services.revoke_role(actor=self.root_user, assignment=assignment, reason="left the post")
        assignment.refresh_from_db()
        self.assertEqual((assignment.is_active, assignment.revoke_reason), (False, "left the post"))
        self.assertIsNotNone(assignment.revoked_at)
        with self.assertRaises(ValidationError):
            services.update_role_assignment(actor=self.root_user, assignment=assignment, valid_until=None)
        self.assertEqual([action for action, _changes in events(assignment)], ["CREATE", "UPDATE", "SOFT_DELETE"])

    def test_nobody_extends_a_role_they_hold(self):
        mine = services.assign_role(actor=SETUP, profile=self.root_user.profile, role=self.role, scope=self.global_scope,
                                    valid_until=timezone.localdate())
        with self.assertRaises(PermissionDenied):
            services.update_role_assignment(actor=self.root_user, assignment=mine, valid_until=None)


class PositionRoleTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.dean = organisation_services.create_position(code="dean", name_en="Dean", unit=self.college)
        self.kind = PositionKind.objects.create(code="dean", name_en="Dean")

    def test_a_position_or_a_kind_confers_a_role_never_globally(self):
        services.create_position_role(actor=self.root_user, role=self.role, scope_type="SUBTREE", position=self.dean)
        services.create_position_role(actor=self.root_user, role=self.role, scope_type="UNIT", position_kind=self.kind)
        for kwargs in ({"scope_type": "GLOBAL", "position": self.dean}, {"scope_type": "UNIT"},
                       {"scope_type": "UNIT", "position": self.dean, "position_kind": self.kind},
                       {"scope_type": "UNIT", "position": self.dean}):
            with self.subTest(kwargs=kwargs), self.assertRaises(ValidationError):
                services.create_position_role(actor=self.root_user, role=self.role, **kwargs)

    def test_deactivating_and_reactivating_keep_one_active_row(self):
        first = services.create_position_role(actor=self.root_user, role=self.role, scope_type="UNIT", position=self.dean)
        services.set_position_role_active(actor=self.root_user, position_role=first, is_active=False)
        second = services.create_position_role(actor=self.root_user, role=self.role, scope_type="SUBTREE", position=self.dean)
        with self.assertRaises(ValidationError):
            services.set_position_role_active(actor=self.root_user, position_role=first, is_active=True)
        services.set_position_role_active(actor=self.root_user, position_role=second, is_active=False)
        services.set_position_role_active(actor=self.root_user, position_role=first, is_active=True)
        self.assertEqual(list(PositionRole.objects.filter(is_active=True)), [first])


class ConditionTests(AuthorizationFixture, TestCase):
    def setUp(self):
        self.make_world()
        self.link = services.grant_role_permission(actor=self.root_user, role=self.role, permission=self.permission)

    def test_conditions_are_validated_attached_detached_and_reattached(self):
        with self.assertRaises(ValidationError):
            services.create_condition(actor=self.root_user, condition_type="ORG_RELATION", params={"relation": "x"})
        condition = services.create_condition(actor=self.root_user, condition_type="ORG_RELATION", params={"relation": "subtree"})
        attached = services.attach_condition(actor=self.root_user, role_permission=self.link, condition=condition)
        services.detach_condition(actor=self.root_user, link=attached)
        again = services.attach_condition(actor=self.root_user, role_permission=self.link, condition=condition)
        self.assertEqual((again.pk, RolePermissionCondition.objects.count(), again.is_active), (attached.pk, 1, True))
        services.set_condition_active(actor=self.root_user, condition=condition, is_active=False)
        other = services.create_condition(actor=self.root_user, condition_type="TIME_WINDOW", params={"start_time": "08:00"})
        services.set_condition_active(actor=self.root_user, condition=other, is_active=False)
        with self.assertRaises(ValidationError):
            services.attach_condition(actor=self.root_user, role_permission=self.link, condition=other)
        self.assertEqual(Condition.objects.count(), 2)
