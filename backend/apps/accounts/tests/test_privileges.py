import pathlib
import threading
import time
from contextlib import contextmanager
from unittest import mock

from django.conf import settings
from django.contrib.auth.models import Group, Permission
from django.core.exceptions import ImproperlyConfigured, PermissionDenied
from django.db import connection, connections, transaction
from django.test import TestCase, TransactionTestCase
from django.urls import reverse

from apps.accounts.models import User
from apps.accounts.services import privileges
from apps.accounts.services.account import create_account, deactivate_account
from apps.accounts.services.privileges import set_account_flags, set_account_relations
from apps.audit.admin import AuditLogAdmin
from apps.audit.models import SYSTEM_KEY, AuditLog
from apps.audit.services import record_event
from core.system_actor import SystemActor, system_actor

PASSWORD = "Asbat-Strong-Pass-2026"
SETUP = system_actor("test setup")


def administrator(username):
    return create_account(username=username, is_staff=True, is_superuser=True, actor=SETUP)


def staff(username, *codenames):
    user = create_account(username=username, is_staff=True, actor=SETUP)
    user.user_permissions.add(*Permission.objects.filter(content_type__app_label__in=("accounts", "auth"), codename__in=codenames))
    return user


def engine_grant(user, *codes):
    from apps.authorization import services as authorization_services
    from apps.authorization.models import Permission as Code, Role, Scope

    role = authorization_services.create_role(actor=SETUP, code=f"test-role-{Role.objects.count() + 1}", name_en="Test role")
    for code in codes:
        permission = Code.objects.filter(code=code).first() or authorization_services.create_permission(actor=SETUP, code=code, name_en=code)
        authorization_services.grant_role_permission(actor=SETUP, role=role, permission=permission)
    scope = authorization_services.get_or_create_scope(actor=SETUP, scope_type=Scope.Type.GLOBAL)[0]
    return authorization_services.assign_role(actor=SETUP, profile=user.profile, role=role, scope=scope)


def refusals(code=None):
    entries = AuditLog.objects.filter(action=AuditLog.Action.AUTHZ_DECISION).order_by("id")
    return entries.filter(changes__code=code) if code else entries


def events(user, action=AuditLog.Action.UPDATE):
    return list(
        AuditLog.objects.filter(action=action, target_content_type__model="user", target_object_id=user.pk)
        .order_by("id").values_list("changes", flat=True)
    )


def flags(user):
    user.refresh_from_db()
    return user.is_active, user.is_staff, user.is_superuser


class PrivilegeServiceTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.member = create_account(username="member", password=PASSWORD)

    def test_an_active_superuser_changes_another_account_and_it_is_audited(self):
        set_account_flags(actor=self.root, user=self.member, is_staff=True, is_superuser=True)
        self.assertEqual(flags(self.member), (True, True, True))
        [changes] = events(self.member)
        self.assertEqual(changes, {"is_staff": {"old": False, "new": True}, "is_superuser": {"old": False, "new": True}})
        self.assertEqual(AuditLog.objects.filter(target_object_id=self.member.pk, action=AuditLog.Action.UPDATE).get().actor, self.root)

    def test_a_staff_account_holding_change_user_may_not(self):
        clerk = staff("clerk", "change_user", "view_user")
        for change in ({"is_staff": True}, {"is_superuser": True}, {"is_active": False}):
            with self.subTest(change=change), self.assertRaises(PermissionDenied):
                set_account_flags(actor=clerk, user=self.member, **change)
        self.assertEqual(flags(self.member), (True, False, False))
        self.assertEqual(events(self.member), [])

    def test_nobody_changes_their_own_access(self):
        other = administrator("other.root")
        for change in ({"is_superuser": False}, {"is_staff": False}, {"is_active": False}):
            with self.subTest(change=change), self.assertRaises(PermissionDenied) as refused:
                set_account_flags(actor=self.root, user=self.root, **change)
            self.assertEqual(str(refused.exception), privileges.SELF_MESSAGE)
        self.assertEqual(flags(self.root), (True, True, True))
        self.assertTrue(other.is_superuser)

    def test_an_inactive_or_demoted_superuser_acts_no_more(self):
        former = administrator("former")
        set_account_flags(actor=self.root, user=former, is_active=False)
        with self.assertRaises(PermissionDenied):
            set_account_flags(actor=former, user=self.member, is_staff=True)
        self.assertEqual(flags(self.member), (True, False, False))

    def test_the_last_administrator_is_never_removed(self):
        for change in ({"is_superuser": False}, {"is_staff": False}, {"is_active": False}):
            with self.subTest(change=change), self.assertRaises(PermissionDenied) as refused:
                set_account_flags(actor=SETUP, user=self.root, **change)
            self.assertEqual(str(refused.exception), privileges.LAST_ADMINISTRATOR_MESSAGE)
        self.assertEqual(flags(self.root), (True, True, True))
        self.assertEqual(events(self.root), [])

    def test_with_another_administrator_one_may_be_removed(self):
        second = administrator("second")
        set_account_flags(actor=self.root, user=second, is_superuser=False)
        self.assertEqual(flags(second), (True, True, False))

    def test_an_inactive_or_non_staff_superuser_does_not_count_as_an_administrator(self):
        administrator("dormant")
        set_account_flags(actor=self.root, user=User.objects.get(username="dormant"), is_active=False)
        create_account(username="no.staff", is_superuser=True, actor=SETUP)
        with self.assertRaises(PermissionDenied):
            set_account_flags(actor=SETUP, user=self.root, is_active=False)

    def test_no_change_changes_and_records_nothing(self):
        updated_at = User.objects.get(pk=self.member.pk).updated_at
        set_account_flags(actor=self.root, user=self.member, is_active=True, is_staff=False)
        self.assertEqual(User.objects.get(pk=self.member.pk).updated_at, updated_at)
        self.assertEqual(events(self.member), [])

    def test_an_actor_is_required(self):
        with self.assertRaises(ImproperlyConfigured):
            set_account_flags(actor=None, user=self.member, is_active=False)
        with self.assertRaises(ImproperlyConfigured):
            deactivate_account(self.member, actor=None)
        with self.assertRaises(TypeError):
            deactivate_account(self.member)
        with self.assertRaises(TypeError):
            set_account_flags(actor=self.root, user=self.member, is_verified=True)

    def test_a_failed_audit_write_undoes_the_change(self):
        with mock.patch.object(privileges, "record_event", side_effect=RuntimeError("audit down")), self.assertRaises(RuntimeError):
            set_account_flags(actor=self.root, user=self.member, is_staff=True)
        self.assertEqual(flags(self.member), (True, False, False))
        self.assertEqual(events(self.member), [])

    def test_groups_and_direct_permissions_are_set_by_a_superuser_and_audited(self):
        group = Group.objects.create(name="registry")
        permission = Permission.objects.get(content_type__app_label="accounts", codename="view_user")
        set_account_relations(actor=self.root, user=self.member, groups=[group], user_permissions=[permission])
        self.assertEqual(list(self.member.groups.all()), [group])
        self.assertEqual(list(self.member.user_permissions.all()), [permission])
        self.assertEqual(
            events(self.member),
            [{"groups": {"old": [], "new": ["registry"]}, "user_permissions": {"old": [], "new": ["accounts.view_user"]}}],
        )
        set_account_relations(actor=self.root, user=self.member, groups=[group], user_permissions=[permission])
        self.assertEqual(len(events(self.member)), 1)

    def test_groups_and_direct_permissions_are_refused_to_anyone_else_and_on_ones_own_account(self):
        group = Group.objects.create(name="registry")
        clerk = staff("clerk", "change_user")
        for actor, target in ((clerk, self.member), (clerk, clerk), (self.root, self.root)):
            with self.subTest(actor=actor.username, target=target.username), self.assertRaises(PermissionDenied):
                set_account_relations(actor=actor, user=target, groups=[group])
        self.assertFalse(Group.objects.filter(user__isnull=False).exists())

    def test_a_privileged_account_needs_an_allowed_actor_and_is_audited(self):
        with self.assertRaises(ImproperlyConfigured):
            create_account(username="nope", is_superuser=True)
        with self.assertRaises(PermissionDenied):
            create_account(username="nope", is_staff=True, actor=staff("clerk", "add_user", "change_user"))
        self.assertFalse(User.objects.filter(username="nope").exists())
        created = create_account(username="made", is_staff=True, actor=self.root)
        [changes] = events(created, AuditLog.Action.CREATE)
        self.assertEqual(changes, {"is_staff": {"old": None, "new": True}})

    def test_an_ordinary_account_is_created_with_no_actor_and_no_event(self):
        created = create_account(username="plain.one", is_active=False)
        self.assertFalse(created.is_active)
        self.assertEqual(events(created, AuditLog.Action.CREATE), [])

    def test_deactivation_goes_through_the_same_rules_and_audit(self):
        deactivate_account(self.member, actor=self.root)
        self.assertEqual(flags(self.member), (False, False, False))
        self.assertEqual(events(self.member), [{"is_active": {"old": True, "new": False}}])
        with self.assertRaises(PermissionDenied):
            deactivate_account(self.root, actor=self.root)


class SystemActorAuditTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.member = create_account(username="member")

    def test_a_system_operation_is_recorded_without_an_actor_and_named(self):
        deactivate_account(self.member, actor=system_actor("nightly cleanup"))
        log = AuditLog.objects.get(action=AuditLog.Action.UPDATE, target_object_id=self.member.pk)
        self.assertIsNone(log.actor)
        self.assertEqual(log.changes, {"is_active": {"old": True, "new": False}, SYSTEM_KEY: {"operation": "nightly cleanup"}})
        self.assertEqual(log.actor_label(), "النظام: nightly cleanup")
        self.assertEqual(AuditLogAdmin.actor_display(None, log), "النظام: nightly cleanup")

    def test_a_callers_own_system_key_is_dropped(self):
        forged = record_event(AuditLog.Action.UPDATE, actor=self.root, target=self.member, changes={SYSTEM_KEY: {"operation": "x"}, "name": 1})
        self.assertEqual(forged.changes, {"name": 1})
        self.assertEqual(forged.actor_label(), str(self.root))
        anonymous = record_event(AuditLog.Action.UPDATE, target=self.member, changes={SYSTEM_KEY: {"operation": "x"}})
        self.assertEqual((anonymous.changes, anonymous.actor_label()), ({}, "—"))

    def test_a_system_actor_needs_an_operation_name(self):
        for value in ("", "   ", None):
            with self.subTest(value=value), self.assertRaises(ValueError):
                SystemActor(value)

    def test_no_code_serving_a_request_builds_a_system_actor(self):
        backend = pathlib.Path(settings.BASE_DIR)
        modules = [
            path for pattern in ("apps/*/views.py", "apps/*/admin.py", "apps/*/serializers.py", "apps/*/urls.py", "config/urls.py", "core/views.py")
            for path in backend.glob(pattern)
        ]
        self.assertTrue(modules)
        for path in modules:
            with self.subTest(module=str(path.relative_to(backend))):
                source = path.read_text(encoding="utf-8")
                self.assertNotIn("system_actor", source)
                self.assertNotIn("SystemActor", source)


class AccountAdminTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.member = create_account(username="member", password=PASSWORD)

    def url(self, view, *args):
        return reverse(f"admin:accounts_user_{view}", args=args)

    def form(self, client, user):
        response = client.get(self.url("change", user.pk))
        return response, response.context["adminform"].form if response.status_code == 200 else None

    def post_change(self, client, user, **data):
        _response, form = self.form(client, user)
        payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
        payload.update({
            "profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
            "profile-MAX_NUM_FORMS": "1", "profile-0-id": user.profile.pk, "profile-0-user": user.pk, **data,
        })
        return client.post(self.url("change", user.pk), payload)

    def logged_in(self, user):
        client = self.client_class()
        client.force_login(user)
        return client

    def test_privileged_fields_are_read_only_to_a_staff_account_and_a_forged_post_changes_nothing(self):
        clerk = self.logged_in(staff("clerk", "change_user", "view_user"))
        _response, form = self.form(clerk, self.member)
        for name in (*privileges.FLAGS, *privileges.RELATIONS):
            self.assertNotIn(name, form.fields)
        group = Group.objects.create(name="registry")
        response = self.post_change(clerk, self.member, student_number="S-55", is_staff="on", is_superuser="on", groups=[group.pk])
        self.assertEqual(response.status_code, 302)
        self.assertEqual(flags(self.member), (True, False, False))
        self.assertEqual((self.member.student_number, list(self.member.groups.all())), ("", []))
        self.assertEqual(events(self.member), [])

    def test_a_staff_account_cannot_change_a_superuser_account_or_its_password(self):
        clerk = self.logged_in(staff("clerk", "change_user", "view_user"))
        other_root = administrator("other.root")
        response = clerk.post(self.url("change", other_root.pk), {"username": "taken.over", "email": "x@asbat.edu"})
        self.assertEqual(response.status_code, 403)
        response = clerk.post(reverse("admin:auth_user_password_change", args=[other_root.pk]), {"password1": "New-Pass-4417", "password2": "New-Pass-4417", "usable_password": "true"})
        self.assertEqual(response.status_code, 403)
        other_root.refresh_from_db()
        self.assertEqual(other_root.username, "other.root")
        self.assertFalse(other_root.check_password("New-Pass-4417"))

    def test_a_superuser_cannot_change_their_own_access_through_the_form(self):
        admin_client = self.logged_in(self.root)
        _response, form = self.form(admin_client, self.root)
        for name in (*privileges.FLAGS, *privileges.RELATIONS):
            self.assertNotIn(name, form.fields)
        response = self.post_change(admin_client, self.root, is_superuser="", is_staff="", is_active="")
        self.assertEqual(response.status_code, 302)
        self.assertEqual(flags(self.root), (True, True, True))

    def test_a_superuser_grants_access_through_the_service_with_one_event(self):
        admin_client = self.logged_in(self.root)
        group = Group.objects.create(name="registry")
        response = self.post_change(admin_client, self.member, is_staff="on", groups=[group.pk], email="m@asbat.edu")
        self.assertEqual(response.status_code, 302)
        self.assertEqual(flags(self.member), (True, True, False))
        self.assertEqual((self.member.email, list(self.member.groups.all())), ("m@asbat.edu", [group]))
        self.assertEqual(
            events(self.member),
            [{"is_staff": {"old": False, "new": True}}, {"groups": {"old": [], "new": ["registry"]}}],
        )

    def test_the_bulk_action_deactivates_others_and_refuses_ones_own_account(self):
        admin_client = self.logged_in(self.root)
        second = create_account(username="second")
        response = admin_client.post(
            self.url("changelist"),
            {"action": "deactivate_selected", "_selected_action": [self.root.pk, self.member.pk, second.pk]},
            follow=True,
        )
        self.assertEqual(response.status_code, 200)
        self.assertEqual((flags(self.root)[0], flags(self.member)[0], flags(second)[0]), (True, False, False))
        messages = [str(message) for message in response.context["messages"]]
        self.assertIn(f"{self.root}: {privileges.SELF_MESSAGE}", messages)
        self.assertIn("تم تعطيل 2 حساب.", messages)
        self.assertEqual((len(events(self.member)), len(events(second)), len(events(self.root))), (1, 1, 0))

    def test_a_password_change_is_audited_and_undone_with_a_failed_audit(self):
        admin_client = self.logged_in(self.root)
        data = {"password1": "New-Pass-4417", "password2": "New-Pass-4417", "usable_password": "true", "set-password": "1"}
        with mock.patch("apps.accounts.admin.record_event", side_effect=RuntimeError("audit down")), self.assertRaises(RuntimeError):
            admin_client.post(reverse("admin:auth_user_password_change", args=[self.member.pk]), data)
        self.member.refresh_from_db()
        self.assertTrue(self.member.check_password(PASSWORD))
        response = admin_client.post(reverse("admin:auth_user_password_change", args=[self.member.pk]), data)
        self.assertEqual(response.status_code, 302)
        self.member.refresh_from_db()
        self.assertTrue(self.member.check_password("New-Pass-4417"))
        self.assertEqual(events(self.member), [{"event": "password_set"}])

    def test_django_groups_are_managed_by_a_superuser_only_and_audited(self):
        clerk = self.logged_in(staff("clerk", "view_group", "add_group", "change_group", "delete_group"))
        self.assertEqual(clerk.get(reverse("admin:auth_group_changelist")).status_code, 403)
        self.assertEqual(clerk.post(reverse("admin:auth_group_add"), {"name": "self-made"}).status_code, 403)
        self.assertFalse(Group.objects.filter(name="self-made").exists())

        admin_client = self.logged_in(self.root)
        permission = Permission.objects.get(content_type__app_label="accounts", codename="view_user")
        response = admin_client.post(reverse("admin:auth_group_add"), {"name": "readers", "permissions": [permission.pk]})
        self.assertEqual(response.status_code, 302)
        group = Group.objects.get(name="readers")
        log = AuditLog.objects.get(target_content_type__model="group", target_object_id=group.pk)
        self.assertEqual((log.action, log.actor), (AuditLog.Action.CREATE, self.root))
        self.assertEqual(log.changes, {"name": "readers", "permissions": {"old": [], "new": ["accounts.view_user"]}})


RACE_TIMEOUT = 10


def privileges_lock_waiters():
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted "
            "AND classid = %s AND objid = %s AND objsubid = 2",
            [privileges.LOCK_NAMESPACE, privileges.PRIVILEGES_LOCK],
        )
        return cursor.fetchone()[0]


def wait_until(condition, timeout=5.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if condition():
            return True
        threading.Event().wait(0.02)
    return condition()


class Worker(threading.Thread):
    def __init__(self, name, work):
        super().__init__(name=name, daemon=True)
        self.work, self.result, self.error = work, None, None

    def run(self):
        try:
            with connection.cursor() as cursor:
                cursor.execute("SET lock_timeout = '10s'")
            self.result = self.work()
        except BaseException as error:
            self.error = error
        finally:
            connections.close_all()


@contextmanager
def first_save_held():
    holding, release = threading.Event(), threading.Event()
    original = User.save

    def save(instance, *args, **kwargs):
        if threading.current_thread().name == "first" and not holding.is_set():
            holding.set()
            if not release.wait(RACE_TIMEOUT):
                raise AssertionError("the held save was never released")
        return original(instance, *args, **kwargs)

    with mock.patch.object(User, "save", save):
        try:
            yield holding, release
        finally:
            release.set()


class LastAdministratorRaceTests(TransactionTestCase):
    serialized_rollback = True

    def race(self, first, second):
        with first_save_held() as (holding, release):
            one = Worker("first", first)
            one.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the first request never reached its save: {one.error!r}")
            two = Worker("second", second)
            two.start()
            waited = wait_until(lambda: privileges_lock_waiters() > 0)
            release.set()
            one.join(RACE_TIMEOUT)
            two.join(RACE_TIMEOUT)
        self.assertFalse(one.is_alive() or two.is_alive(), "a request did not finish")
        self.assertTrue(waited, "the second request did not wait for the privileges lock")
        return one, two

    def test_the_lock_is_refused_outside_a_transaction_and_under_another_isolation(self):
        with self.assertRaises(RuntimeError):
            privileges._lock_privileges()
        for level in ("REPEATABLE READ", "SERIALIZABLE"):
            with self.subTest(level=level), transaction.atomic():
                with connection.cursor() as cursor:
                    cursor.execute(f"SET TRANSACTION ISOLATION LEVEL {level}")
                with self.assertRaises(ImproperlyConfigured):
                    privileges._lock_privileges()

    def test_two_deactivations_cannot_remove_both_remaining_administrators(self):
        a, b = administrator("admin.a"), administrator("admin.b")
        one, two = self.race(
            lambda: deactivate_account(User.objects.get(pk=a.pk), actor=system_actor("race")),
            lambda: deactivate_account(User.objects.get(pk=b.pk), actor=system_actor("race")),
        )
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertEqual(str(two.error), privileges.LAST_ADMINISTRATOR_MESSAGE)
        self.assertEqual(sorted(User.objects.filter(is_active=True, is_superuser=True).values_list("username", flat=True)), ["admin.b"])
        self.assertEqual(AuditLog.objects.filter(action=AuditLog.Action.UPDATE, target_content_type__model="user").count(), 1)

    def test_two_administrators_demoting_each_other_leave_one(self):
        a, b = administrator("admin.a"), administrator("admin.b")
        one, two = self.race(
            lambda: set_account_flags(actor=User.objects.get(pk=a.pk), user=User.objects.get(pk=b.pk), is_superuser=False),
            lambda: set_account_flags(actor=User.objects.get(pk=b.pk), user=User.objects.get(pk=a.pk), is_superuser=False),
        )
        self.assertIsNone(one.error)
        self.assertIsInstance(two.error, PermissionDenied)
        self.assertEqual(str(two.error), privileges.NOT_ALLOWED_MESSAGE)
        self.assertEqual(list(User.objects.filter(is_superuser=True).values_list("username", flat=True)), ["admin.a"])


from apps.accounts.models import PhoneCountry, PhoneNumber, PhonePrefix, UserType
from apps.accounts.services.phone import add_phone_number
from apps.accounts.services.privileges import credentials_refusal, may_manage_credentials

CLERK_PERMISSIONS = ("add_user", "change_user", "view_user", "add_phonenumber", "change_phonenumber", "view_phonenumber")
IDENTITY = privileges.IDENTITY_FIELDS


def phone_prefix():
    iraq = PhoneCountry.objects.get(code="IQ")
    PhonePrefix.objects.get_or_create(country=iraq, prefix="78", defaults={"operator": iraq.operators.first()})


def password_url(user):
    return reverse("admin:auth_user_password_change", args=[user.pk])


def set_password(client, user, new, unset=False):
    if unset:
        return client.post(password_url(user), {"usable_password": "false", "unset-password": "1"})
    return client.post(password_url(user), {"password1": new, "password2": new, "usable_password": "true", "set-password": "1"})


def change_payload(form, user, **data):
    payload = {name: value for name, value in form.initial.items() if value is not None and name not in ("password", "types")}
    payload.update({
        "profile-TOTAL_FORMS": "1", "profile-INITIAL_FORMS": "1", "profile-MIN_NUM_FORMS": "0",
        "profile-MAX_NUM_FORMS": "1", "profile-0-id": user.profile.pk, "profile-0-user": user.pk, **data,
    })
    return payload


class CredentialsRuleTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.clerk = staff("clerk", *CLERK_PERMISSIONS)
        self.member = create_account(username="member")

    def test_owner_superuser_and_system_may_and_ordinary_accounts_stay_open(self):
        other_staff = staff("other.staff")
        self.assertTrue(may_manage_credentials(self.clerk, self.clerk))
        self.assertTrue(may_manage_credentials(self.root, other_staff))
        self.assertTrue(may_manage_credentials(SETUP, other_staff))
        self.assertTrue(may_manage_credentials(self.clerk, self.member))
        self.assertFalse(may_manage_credentials(self.clerk, other_staff))
        self.assertFalse(may_manage_credentials(self.clerk, self.root))
        with self.assertRaises(ImproperlyConfigured):
            credentials_refusal(None, self.member)

    def test_the_decision_reads_both_accounts_from_the_database(self):
        stale_member = User.objects.get(pk=self.member.pk)
        set_account_flags(actor=self.root, user=self.member, is_staff=True)
        self.assertFalse(stale_member.is_staff)
        self.assertFalse(may_manage_credentials(self.clerk, stale_member))

        stale_root = User.objects.get(pk=self.root.pk)
        second = administrator("second")
        set_account_flags(actor=second, user=self.root, is_superuser=False)
        self.assertTrue(stale_root.is_superuser)
        self.assertFalse(may_manage_credentials(stale_root, User.objects.get(pk=self.member.pk)))


class StaffCredentialsAdminTests(TestCase):
    FORGED = {"username": "taken", "email": "attacker@example.com", "student_number": "S-1", "employee_number": "E-999"}

    def setUp(self):
        phone_prefix()
        self.root = administrator("root")
        self.clerk_user = staff("clerk", *CLERK_PERMISSIONS)
        self.colleague = create_account(
            username="colleague", password="Colleague-Pass-3391", email="colleague@asbat.edu", employee_number="E-7",
            user_types=[UserType.objects.get(code="employee")], is_staff=True, actor=SETUP,
        )
        self.member = create_account(username="member", password=PASSWORD, email="member@asbat.edu")
        self.clerk = self.client_class()
        self.clerk.force_login(self.clerk_user)
        self.root_client = self.client_class()
        self.root_client.force_login(self.root)

    def form(self, client, user):
        return client.get(reverse("admin:accounts_user_change", args=[user.pk])).context["adminform"].form

    def post_change(self, client, user, **data):
        return client.post(reverse("admin:accounts_user_change", args=[user.pk]), change_payload(self.form(client, user), user, **data))

    def identity(self, user):
        user = User.objects.get(pk=user.pk)
        return user.username, user.email, user.student_number, user.employee_number, sorted(user.user_types.values_list("code", flat=True))

    def test_another_staff_accounts_password_page_is_refused_and_nothing_changes(self):
        self.assertEqual(self.clerk.get(password_url(self.colleague)).status_code, 403)
        self.assertEqual(set_password(self.clerk, self.colleague, "Taken-Over-5531").status_code, 403)
        self.assertEqual(set_password(self.clerk, self.colleague, None, unset=True).status_code, 403)
        colleague = User.objects.get(pk=self.colleague.pk)
        self.assertTrue(colleague.check_password("Colleague-Pass-3391"))
        self.assertEqual(events(colleague), [])

    def test_an_ordinary_accounts_password_is_still_set_and_audited(self):
        engine_grant(self.clerk_user, "accounts.set_user_password")
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 302)
        self.assertTrue(User.objects.get(pk=self.member.pk).check_password("New-Pass-4417"))
        self.assertEqual(events(self.member), [{"event": "password_set"}])

    def test_a_staff_member_sets_their_own_password_from_their_account_page(self):
        self.assertEqual(set_password(self.clerk, self.clerk_user, "Own-New-7712").status_code, 302)
        self.assertTrue(User.objects.get(pk=self.clerk_user.pk).check_password("Own-New-7712"))

    def test_another_staff_accounts_identifiers_are_read_only_and_a_forged_post_changes_nothing(self):
        form = self.form(self.clerk, self.colleague)
        for name in IDENTITY:
            self.assertNotIn(name, form.fields)
        before = self.identity(self.colleague)
        response = self.post_change(self.clerk, self.colleague, types=[UserType.objects.get(code="student").pk], **self.FORGED)
        self.assertEqual(response.status_code, 302)
        self.assertEqual(self.identity(self.colleague), before)

    def test_an_ordinary_accounts_identifiers_other_than_its_email_stay_editable(self):
        engine_grant(self.clerk_user, "accounts.change_user_types", "accounts.change_user_identity")
        response = self.post_change(self.clerk, self.member, types=[UserType.objects.get(code="student").pk], **self.FORGED)
        self.assertEqual(response.status_code, 302)
        self.assertEqual(self.identity(self.member), ("taken", "member@asbat.edu", "S-1", "E-999", ["student"]))

    def test_a_staff_member_edits_their_own_email_but_not_their_identifiers_or_types(self):
        form = self.form(self.clerk, self.clerk_user)
        self.assertIn("email", form.fields)
        for name in ("username", "student_number", "employee_number", "types"):
            self.assertNotIn(name, form.fields)
        response = self.post_change(self.clerk, self.clerk_user, email="clerk@asbat.edu", username="clerk.renamed", employee_number="E-1")
        self.assertEqual(response.status_code, 302)
        stored = User.objects.get(pk=self.clerk_user.pk)
        self.assertEqual((stored.email, stored.username, stored.employee_number), ("clerk@asbat.edu", "clerk", ""))

    def test_a_superuser_changes_a_staff_accounts_identity_and_password(self):
        response = self.post_change(self.root_client, self.colleague, email="new@asbat.edu", employee_number="E-8")
        self.assertEqual(response.status_code, 302)
        self.assertEqual(self.identity(self.colleague)[1:4], ("new@asbat.edu", "", "E-8"))
        self.assertEqual(set_password(self.root_client, self.colleague, "Reset-By-Root-6620").status_code, 302)
        self.assertTrue(User.objects.get(pk=self.colleague.pk).check_password("Reset-By-Root-6620"))

    def test_adding_a_number_to_another_staff_account_is_refused(self):
        add = reverse("admin:accounts_phonenumber_add")
        self.assertEqual(self.clerk.post(add, {"user": self.colleague.pk, "number": "07801234570", "country": ""}).status_code, 403)
        self.assertFalse(PhoneNumber.objects.filter(user=self.colleague).exists())
        self.assertEqual(self.clerk.post(add, {"user": self.member.pk, "number": "07801234571", "country": ""}).status_code, 302)
        self.assertTrue(PhoneNumber.objects.filter(user=self.member).exists())

    def test_another_staff_accounts_numbers_cannot_be_changed_made_primary_or_deactivated(self):
        first = add_phone_number(self.colleague, "07801234572")
        second = add_phone_number(self.colleague, "07801234573")
        self.assertEqual(self.clerk.post(reverse("admin:accounts_phonenumber_change", args=[first.pk]), {}).status_code, 403)
        changelist = reverse("admin:accounts_phonenumber_changelist")
        response = self.clerk.post(changelist, {"action": "make_primary", "_selected_action": [second.pk]}, follow=True)
        self.assertIn(privileges.CREDENTIALS_MESSAGE, [str(message) for message in response.context["messages"]])
        response = self.clerk.post(changelist, {"action": "deactivate", "_selected_action": [first.pk, second.pk]}, follow=True)
        self.assertEqual(sum(privileges.CREDENTIALS_MESSAGE in str(message) for message in response.context["messages"]), 2)
        first.refresh_from_db()
        second.refresh_from_db()
        self.assertEqual((first.is_primary, first.is_active, second.is_primary, second.is_active), (True, True, False, True))

    def test_an_ordinary_accounts_numbers_and_a_superusers_actions_still_work(self):
        mine = add_phone_number(self.member, "07801234574")
        changelist = reverse("admin:accounts_phonenumber_changelist")
        self.clerk.post(changelist, {"action": "deactivate", "_selected_action": [mine.pk]})
        mine.refresh_from_db()
        self.assertFalse(mine.is_active)
        theirs = add_phone_number(self.colleague, "07801234575")
        self.root_client.post(changelist, {"action": "deactivate", "_selected_action": [theirs.pk]})
        theirs.refresh_from_db()
        self.assertFalse(theirs.is_active)


def lock_waiters():
    with connection.cursor() as cursor:
        cursor.execute(
            "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() "
            "AND wait_event_type = 'Lock' AND pid <> pg_backend_pid()"
        )
        return cursor.fetchone()[0]


class PromotionRaceTests(TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.root = administrator("root")
        self.clerk_user = staff("clerk", *CLERK_PERMISSIONS)
        self.member = create_account(username="member", password=PASSWORD, email="member@asbat.edu")
        self.clerk = self.client_class()
        self.clerk.force_login(self.clerk_user)

    def race(self, change):
        def promote():
            return set_account_flags(actor=self.root, user=User.objects.get(pk=self.member.pk), is_staff=True)

        with first_save_held() as (holding, release):
            promotion = Worker("first", promote)
            promotion.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the promotion never reached its save: {promotion.error!r}")
            attempt = Worker("second", change)
            attempt.start()
            waited = wait_until(lambda: lock_waiters() > 0)
            release.set()
            promotion.join(RACE_TIMEOUT)
            attempt.join(RACE_TIMEOUT)
        self.assertFalse(promotion.is_alive() or attempt.is_alive(), "a request did not finish")
        self.assertTrue(waited, "the change did not wait for the account row")
        self.assertIsNone(promotion.error)
        self.assertIsNone(attempt.error)
        self.assertTrue(User.objects.get(pk=self.member.pk).is_staff)
        return attempt.result

    def test_a_password_change_racing_a_promotion_is_refused(self):
        engine_grant(self.clerk_user, "accounts.set_user_password")
        response = self.race(lambda: set_password(self.clerk, self.member, "Taken-Over-5531"))
        self.assertEqual(response.status_code, 403)
        self.assertTrue(User.objects.get(pk=self.member.pk).check_password(PASSWORD))

    def test_an_identifier_change_racing_a_promotion_is_refused(self):
        engine_grant(self.clerk_user, "accounts.change_user_identity")
        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        form = self.clerk.get(url).context["adminform"].form
        self.assertIn("employee_number", form.fields)
        payload = change_payload(form, self.member, employee_number="E-999")
        response = self.race(lambda: self.clerk.post(url, payload))
        self.assertEqual(response.status_code, 403)
        self.assertEqual(User.objects.get(pk=self.member.pk).employee_number, "")

    def test_the_credentials_lock_is_refused_outside_a_transaction(self):
        with self.assertRaises(RuntimeError):
            privileges.lock_credentials(self.root, self.member)


from django.contrib import admin as django_admin
from django.core import mail
from django.test import RequestFactory, override_settings


def admin_request(user):
    request = RequestFactory().post("/admin/")
    request.user = user
    return request


class EmailProtectionTests(TestCase):
    def setUp(self):
        self.root = administrator("root")
        self.clerk_user = staff("clerk", *CLERK_PERMISSIONS)
        self.member = create_account(username="member", password=PASSWORD, email="member@asbat.edu")
        self.clerk = self.client_class()
        self.clerk.force_login(self.clerk_user)
        self.root_client = self.client_class()
        self.root_client.force_login(self.root)
        self.model_admin = django_admin.site._registry[User]

    def form(self, client, user):
        return client.get(reverse("admin:accounts_user_change", args=[user.pk])).context["adminform"].form

    def test_change_user_cannot_change_an_ordinary_accounts_email_but_its_other_edits_stay(self):
        engine_grant(self.clerk_user, "accounts.change_user_identity")
        form = self.form(self.clerk, self.member)
        self.assertNotIn("email", form.fields)
        response = self.clerk.post(
            reverse("admin:accounts_user_change", args=[self.member.pk]),
            change_payload(form, self.member, email="attacker@example.com", student_number="S-77"),
        )
        self.assertEqual(response.status_code, 302)
        member = User.objects.get(pk=self.member.pk)
        self.assertEqual((member.email, member.student_number), ("member@asbat.edu", "S-77"))
        self.assertEqual(set_password(self.clerk, self.member, "New-Pass-4417").status_code, 403)
        self.assertTrue(User.objects.get(pk=self.member.pk).check_password(PASSWORD))
        self.assertEqual(refusals("accounts.set_user_password").count(), 1)

    def test_the_form_refuses_an_email_change_even_when_the_field_is_offered(self):
        form_class = self.model_admin.get_form(admin_request(self.root), self.member)
        form_class = type(form_class.__name__, (form_class,), {"privilege_actor": self.clerk_user})
        initial = change_payload(form_class(instance=self.member), self.member)
        form = form_class({**initial, "email": "attacker@example.com"}, instance=self.member)
        self.assertFalse(form.is_valid())
        self.assertIn(privileges.EMAIL_MESSAGE, form.non_field_errors())

    def test_the_save_refuses_an_email_change_whatever_the_form_did(self):
        form_class = self.model_admin.get_form(admin_request(self.root), self.member)
        form_class = type(form_class.__name__, (form_class,), {"privilege_actor": self.root})
        initial = change_payload(form_class(instance=self.member), self.member)
        form = form_class({**initial, "email": "attacker@example.com"}, instance=self.member)
        self.assertTrue(form.is_valid(), form.errors)
        obj = form.save(commit=False)
        with self.assertRaises(PermissionDenied) as refused, transaction.atomic():
            self.model_admin.save_model(admin_request(self.clerk_user), obj, form, change=True)
        self.assertEqual(str(refused.exception), privileges.EMAIL_MESSAGE)
        self.assertEqual(User.objects.get(pk=self.member.pk).email, "member@asbat.edu")

    @override_settings(EMAIL_LOGIN_ENABLED=True)
    def test_a_forged_email_change_gives_no_way_in_through_email_sign_in(self):
        form = self.form(self.clerk, self.member)
        self.clerk.post(
            reverse("admin:accounts_user_change", args=[self.member.pk]),
            change_payload(form, self.member, email="attacker@example.com"),
        )
        api = self.client_class()
        self.assertEqual(api.post("/api/auth/email-code/", {"email": "attacker@example.com"}).status_code, 202)
        self.assertEqual(mail.outbox, [])
        response = api.post("/api/auth/email-code/verify/", {"email": "attacker@example.com", "code": "000000"})
        self.assertEqual(response.status_code, 401)
        self.assertNotIn("access", response.json())

    def test_an_active_superuser_changes_an_ordinary_accounts_email_and_verification_is_cleared(self):
        User.objects.filter(pk=self.member.pk).update(email_verified=True)
        form = self.form(self.root_client, self.member)
        self.assertIn("email", form.fields)
        response = self.root_client.post(
            reverse("admin:accounts_user_change", args=[self.member.pk]),
            change_payload(form, self.member, email="moved@asbat.edu"),
        )
        self.assertEqual(response.status_code, 302)
        member = User.objects.get(pk=self.member.pk)
        self.assertEqual((member.email, member.email_verified), ("moved@asbat.edu", False))

    def test_a_demoted_superuser_may_no_longer_change_it(self):
        stale_root = User.objects.get(pk=self.root.pk)
        second = administrator("second")
        set_account_flags(actor=second, user=self.root, is_superuser=False)
        self.assertTrue(stale_root.is_superuser)
        self.assertFalse(may_manage_credentials(stale_root, self.member, ["email"]))
        with self.assertRaises(PermissionDenied), transaction.atomic():
            privileges.lock_credentials(stale_root, self.member, ["email"])

    def test_the_owner_and_a_system_operation_may_and_other_fields_keep_their_rule(self):
        self.assertTrue(may_manage_credentials(self.member, self.member, ["email"]))
        self.assertTrue(may_manage_credentials(SETUP, self.member, ["email"]))
        self.assertFalse(may_manage_credentials(self.clerk_user, self.member, ["email"]))
        for name in ("username", "student_number", "employee_number"):
            self.assertFalse(may_manage_credentials(self.clerk_user, self.member, [name]))
        self.assertFalse(may_manage_credentials(self.clerk_user, self.member, ["types"]))
        self.assertFalse(may_manage_credentials(self.clerk_user, self.member, [privileges.PASSWORD]))
        self.assertTrue(may_manage_credentials(self.clerk_user, self.member))


def account_row_waiters():
    return lock_waiters()


class DemotionRaceTests(TransactionTestCase):

    serialized_rollback = True

    def setUp(self):
        self.acting = administrator("acting.root")
        self.other = administrator("other.root")
        self.member = create_account(username="member", password=PASSWORD, email="member@asbat.edu")
        self.client.force_login(self.acting)

    def test_an_email_change_by_a_superuser_being_demoted_is_refused(self):
        url = reverse("admin:accounts_user_change", args=[self.member.pk])
        form = self.client.get(url).context["adminform"].form
        self.assertIn("email", form.fields)
        payload = change_payload(form, self.member, email="attacker@example.com")

        def demote():
            return set_account_flags(actor=User.objects.get(pk=self.other.pk), user=User.objects.get(pk=self.acting.pk), is_superuser=False)

        with first_save_held() as (holding, release):
            demotion = Worker("first", demote)
            demotion.start()
            self.assertTrue(holding.wait(RACE_TIMEOUT), f"the demotion never reached its save: {demotion.error!r}")
            attempt = Worker("second", lambda: self.client.post(url, payload))
            attempt.start()
            waited = wait_until(lambda: account_row_waiters() > 0)
            release.set()
            demotion.join(RACE_TIMEOUT)
            attempt.join(RACE_TIMEOUT)
        self.assertFalse(demotion.is_alive() or attempt.is_alive(), "a request did not finish")
        self.assertTrue(waited, "the email change did not wait for the actor's row")
        self.assertIsNone(demotion.error)
        self.assertIsNone(attempt.error)
        self.assertFalse(User.objects.get(pk=self.acting.pk).is_superuser)
        self.assertEqual(attempt.result.status_code, 403)
        self.assertEqual(User.objects.get(pk=self.member.pk).email, "member@asbat.edu")
