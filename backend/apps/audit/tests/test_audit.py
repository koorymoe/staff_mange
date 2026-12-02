import re

from django.contrib.auth import login as auth_login
from django.contrib.auth import logout as auth_logout
from django.contrib.auth.models import AnonymousUser
from django.contrib.auth.signals import user_logged_in, user_logged_out
from django.contrib.contenttypes.models import ContentType
from django.contrib.sessions.middleware import SessionMiddleware
from django.core import mail
from django.core.cache import cache
from django.db import IntegrityError, connection, transaction
from django.test import RequestFactory, TestCase, override_settings
from django.test.utils import CaptureQueriesContext
from django.urls import reverse
from rest_framework.test import APIClient

from apps.accounts.models import Extension, User, UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from apps.audit.services import MASK, record_event, sanitize_changes

PASSWORD = "Asbat-Audit-Check-2026"
CHROME_ON_WINDOWS = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36"


def make_request(user_agent="", remote_addr="127.0.0.1", forwarded_for=None):
    extra = {"HTTP_X_FORWARDED_FOR": forwarded_for} if forwarded_for is not None else {}
    request = RequestFactory().get("/", HTTP_USER_AGENT=user_agent, REMOTE_ADDR=remote_addr, **extra)
    SessionMiddleware(lambda r: None).process_request(request)
    request.session.save()
    request.user = AnonymousUser()
    return request


class RecordEventTests(TestCase):
    def setUp(self):
        self.user = create_account(username="auditor")
        self.target = UserType.objects.get(code="student")

    def test_event_with_actor_and_target(self):
        log = record_event(AuditLog.Action.CREATE, actor=self.user, target=self.target)
        self.assertEqual((log.action, log.actor, log.target), (AuditLog.Action.CREATE, self.user, self.target))
        self.assertEqual(log.target_content_type, ContentType.objects.get_for_model(UserType))
        self.assertEqual(log.target_object_id, self.target.pk)

    def test_every_generic_action_is_accepted(self):
        for action in (AuditLog.Action.UPDATE, AuditLog.Action.SOFT_DELETE, AuditLog.Action.DELETE, AuditLog.Action.RESTORE):
            with self.subTest(action=action):
                self.assertEqual(record_event(action, actor=self.user, target=self.target).action, action)

    def test_event_without_actor_or_target(self):
        log = record_event(AuditLog.Action.LOGIN)
        self.assertIsNone(log.actor)
        self.assertIsNone(log.target)

    def test_request_context_is_captured(self):
        log = record_event(
            AuditLog.Action.CREATE, actor=self.user, request=make_request(CHROME_ON_WINDOWS, "198.51.100.7")
        )
        self.assertEqual(
            (log.ip_address, log.device_type, log.device_name, log.browser), ("198.51.100.7", "desktop", "Windows", "Chrome")
        )
        self.assertEqual(log.user_agent, CHROME_ON_WINDOWS)

    def test_no_request_means_no_context(self):
        log = record_event(AuditLog.Action.CREATE, actor=self.user)
        self.assertEqual((log.ip_address, log.user_agent, log.browser), (None, "", ""))

    def test_changes_are_stored(self):
        changes = {"name_ar": {"old": "أ", "new": "ب"}}
        self.assertEqual(record_event(AuditLog.Action.UPDATE, actor=self.user, changes=changes).changes, changes)

    @override_settings(TRUSTED_PROXIES=["10.0.0.5"])
    def test_forwarded_for_is_believed_only_from_a_trusted_proxy(self):
        via_proxy = make_request(remote_addr="10.0.0.5", forwarded_for="203.0.113.9")
        direct = make_request(remote_addr="198.51.100.7", forwarded_for="203.0.113.9")
        self.assertEqual(record_event(AuditLog.Action.LOGIN, request=via_proxy).ip_address, "203.0.113.9")
        self.assertEqual(record_event(AuditLog.Action.LOGIN, request=direct).ip_address, "198.51.100.7")

    @override_settings(TRUSTED_PROXIES=["10.0.0.0/8"])
    def test_forwarded_for_uses_the_entry_the_proxy_wrote(self):
        request = make_request(remote_addr="10.0.0.5", forwarded_for="1.2.3.4, 203.0.113.9")
        self.assertEqual(record_event(AuditLog.Action.LOGIN, request=request).ip_address, "203.0.113.9")

    @override_settings(TRUSTED_PROXIES=["10.0.0.5", "not-a-network"])
    def test_malformed_addresses_never_fail_the_event(self):
        request = make_request(remote_addr="10.0.0.5", forwarded_for="not-an-ip")
        self.assertEqual(record_event(AuditLog.Action.LOGIN, request=request).ip_address, "10.0.0.5")
        self.assertIsNone(record_event(AuditLog.Action.LOGIN, request=make_request(remote_addr="garbage")).ip_address)


class SensitiveDataTests(TestCase):
    def test_secret_keys_are_masked_at_any_depth(self):
        changes = {
            "password": {"old": "a", "new": "b"},
            "name_ar": {"old": "أ", "new": "ب"},
            "nested": {"code_hash": "x", "items": [{"refresh_token": "t", "note": "ok"}]},
            "API_KEY": "k",
        }
        self.assertEqual(
            sanitize_changes(changes),
            {
                "password": MASK,
                "name_ar": {"old": "أ", "new": "ب"},
                "nested": {"code_hash": MASK, "items": [{"refresh_token": MASK, "note": "ok"}]},
                "API_KEY": MASK,
            },
        )

    def test_secrets_never_reach_the_database(self):
        log = record_event(AuditLog.Action.UPDATE, changes={"password": {"old": "a", "new": "b"}, "otp": "123456"})
        log.refresh_from_db()
        self.assertEqual(log.changes, {"password": MASK, "otp": MASK})

    def test_the_log_has_no_secret_columns(self):
        names = {field.name for field in AuditLog._meta.get_fields()}
        for forbidden in ("password", "token", "secret", "location"):
            self.assertNotIn(forbidden, names)


class ImmutabilityTests(TestCase):
    def setUp(self):
        self.user = create_account(username="auditor")
        self.log = record_event(AuditLog.Action.CREATE, actor=self.user)

    def assert_unchanged(self):
        self.assertEqual(AuditLog.objects.filter(pk=self.log.pk, action=AuditLog.Action.CREATE).count(), 1)

    def test_model_refuses_update_and_delete(self):
        self.log.action = AuditLog.Action.UPDATE
        with self.assertRaises(ValueError):
            self.log.save()
        with self.assertRaises(ValueError):
            self.log.delete()
        self.assert_unchanged()

    def test_queryset_refuses_bulk_changes(self):
        for operation in (
            lambda: AuditLog.objects.all().delete(),
            lambda: AuditLog.objects.filter(pk=self.log.pk).update(action=AuditLog.Action.UPDATE),
            lambda: AuditLog.objects.bulk_update([self.log], ["action"]),
        ):
            with self.assertRaises(ValueError):
                operation()
        self.assert_unchanged()

    def raw(self, sql, params=()):
        with transaction.atomic(), connection.cursor() as cursor:
            cursor.execute(sql, params)

    def test_database_refuses_raw_update_and_delete(self):
        for sql in (
            "UPDATE audit_auditlog SET action = 'UPDATE' WHERE id = %s",
            "UPDATE audit_auditlog SET changes = '{\"x\": 1}' WHERE id = %s",
            "DELETE FROM audit_auditlog WHERE id = %s",
        ):
            with self.subTest(sql=sql), self.assertRaises(IntegrityError):
                self.raw(sql, [self.log.pk])
        self.assert_unchanged()

    def test_database_refuses_reassigning_the_actor(self):
        other = create_account(username="someone.else")
        with self.assertRaises(IntegrityError):
            self.raw("UPDATE audit_auditlog SET actor_id = %s WHERE id = %s", [other.pk, self.log.pk])

    def test_database_allows_only_on_delete_set_null(self):
        self.raw("UPDATE audit_auditlog SET actor_id = NULL WHERE id = %s", [self.log.pk])
        self.assertIsNone(AuditLog.objects.get(pk=self.log.pk).actor_id)

    def test_removing_a_content_type_keeps_the_log(self):
        content_type = ContentType.objects.create(app_label="gone", model="removed")
        log = AuditLog.objects.create(action=AuditLog.Action.DELETE, target_content_type=content_type, target_object_id=7)
        content_type.delete()
        log = AuditLog.objects.get(pk=log.pk)
        self.assertEqual((log.target_content_type_id, log.target_object_id), (None, 7))


class SignalTests(TestCase):
    def setUp(self):
        self.user = create_account(username="auditor", password=PASSWORD)

    def test_receivers_are_connected_once(self):
        def count(signal, uid):
            return sum(1 for entry in signal.receivers if entry[0][0] == uid)

        import apps.audit.signals  # noqa: F401 — يعيد الاستيراد ليتأكد أن الربط لا يتكرر

        self.assertEqual(count(user_logged_in, "audit.login"), 1)
        self.assertEqual(count(user_logged_out, "audit.logout"), 1)

    def test_login_and_logout_are_recorded_once(self):
        request = make_request(CHROME_ON_WINDOWS)
        auth_login(request, self.user, backend="django.contrib.auth.backends.ModelBackend")
        auth_logout(request)
        actions = list(AuditLog.objects.filter(actor=self.user).values_list("action", flat=True))
        self.assertEqual(sorted(actions), [AuditLog.Action.LOGIN, AuditLog.Action.LOGOUT])

    def test_anonymous_logout_is_not_recorded(self):
        auth_logout(make_request())
        self.assertFalse(AuditLog.objects.exists())


class LoginEndpointTests(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient(HTTP_USER_AGENT=CHROME_ON_WINDOWS, REMOTE_ADDR="198.51.100.7")
        self.user = create_account(
            username="sara.ali",
            email="sara.ali@example.com",
            password=PASSWORD,
            user_types=[UserType.objects.get(code="employee")],
            employee_number="EMP-SARA",
        )

    def assert_one_login(self):
        log = AuditLog.objects.get(actor=self.user)
        self.assertEqual((log.action, log.ip_address, log.browser), (AuditLog.Action.LOGIN, "198.51.100.7", "Chrome"))
        self.user.refresh_from_db()
        self.assertIsNotNone(self.user.last_login)
        self.assertNotIn(PASSWORD, str(log.changes) + log.user_agent)

    def test_password_login(self):
        response = self.client.post(
            "/api/auth/token/",
            {"login_method": "identifier", "user_type": "employee", "identifier": "EMP-SARA", "password": PASSWORD},
            format="json",
        )
        self.assertEqual(response.status_code, 200)
        self.assert_one_login()

    def test_failed_password_login_records_nothing(self):
        response = self.client.post(
            "/api/auth/token/",
            {"login_method": "identifier", "user_type": "employee", "identifier": "EMP-SARA", "password": "wrong"},
            format="json",
        )
        self.assertEqual(response.status_code, 401)
        self.assertFalse(AuditLog.objects.exists())

    @override_settings(EMAIL_LOGIN_ENABLED=True, EMAIL_BACKEND="django.core.mail.backends.locmem.EmailBackend")
    def test_email_code_login(self):
        self.client.post("/api/auth/email-code/", {"email": "sara.ali@example.com"}, format="json")
        code = re.search(r"\b(\d{6})\b", mail.outbox[-1].body).group(1)
        response = self.client.post(
            "/api/auth/email-code/verify/", {"email": "sara.ali@example.com", "code": code}, format="json"
        )
        self.assertEqual(response.status_code, 200)
        self.assert_one_login()

    @override_settings(PHONE_LOGIN_ENABLED=True, SMS_BACKEND="apps.accounts.tests.test_phone_login.OutboxSMSBackend")
    def test_phone_code_login(self):
        from django.utils import timezone

        from apps.accounts.services.phone import add_phone_number
        from apps.accounts.tests.test_phone_login import OutboxSMSBackend

        phone = add_phone_number(self.user, "07801234567")
        phone.is_verified, phone.verified_at = True, timezone.now()
        phone.save(update_fields=["is_verified", "verified_at", "updated_at"])
        OutboxSMSBackend.outbox.clear()
        self.client.post("/api/auth/phone-code/", {"phone": "07801234567"}, format="json")
        code = re.search(r"\b(\d{6})\b", OutboxSMSBackend.outbox[-1][1]).group(1)
        response = self.client.post("/api/auth/phone-code/verify/", {"phone": "07801234567", "code": code}, format="json")
        self.assertEqual(response.status_code, 200)
        self.assert_one_login()


class AdminTests(TestCase):
    def setUp(self):
        self.admin = User.objects.create_superuser(username="root", password="Asbat-Admin-2026")
        self.client.force_login(self.admin)
        self.log = record_event(AuditLog.Action.CREATE, actor=self.admin)

    def test_list_and_detail_are_readable(self):
        self.assertEqual(self.client.get(reverse("admin:audit_auditlog_changelist")).status_code, 200)
        self.assertEqual(self.client.get(reverse("admin:audit_auditlog_change", args=[self.log.pk])).status_code, 200)

    def test_add_change_and_delete_are_refused(self):
        self.assertEqual(self.client.get(reverse("admin:audit_auditlog_add")).status_code, 403)
        self.assertEqual(self.client.get(reverse("admin:audit_auditlog_delete", args=[self.log.pk])).status_code, 403)
        self.client.post(reverse("admin:audit_auditlog_change", args=[self.log.pk]), {"action": "UPDATE"})
        self.client.post(
            reverse("admin:audit_auditlog_changelist"), {"action": "delete_selected", "_selected_action": [self.log.pk]}
        )
        self.assertEqual(AuditLog.objects.get(pk=self.log.pk).action, AuditLog.Action.CREATE)

    def test_admin_delete_hooks_raise_even_when_called_directly(self):
        from django.contrib.admin.sites import site
        from django.core.exceptions import PermissionDenied

        model_admin = site._registry[AuditLog]
        request = RequestFactory().post("/")
        request.user = self.admin
        with self.assertRaises(PermissionDenied):
            model_admin.delete_model(request, self.log)
        with self.assertRaises(PermissionDenied):
            model_admin.delete_queryset(request, AuditLog.objects.all())

    def test_login_through_admin_is_recorded(self):
        client = self.client_class()
        self.assertTrue(client.login(username="root", password="Asbat-Admin-2026"))
        self.assertTrue(AuditLog.objects.filter(actor=self.admin, action=AuditLog.Action.LOGIN).exists())


class StrTests(TestCase):
    def setUp(self):
        self.user = create_account(username="auditor")

    def test_existing_target_shows_its_own_name(self):
        target = UserType.objects.get(code="student")
        log = record_event(AuditLog.Action.UPDATE, actor=self.user, target=target)
        self.assertEqual(str(log), f"auditor UPDATE {target} @ {log.created_at}")

    def test_without_a_target(self):
        log = record_event(AuditLog.Action.LOGIN, actor=self.user)
        self.assertEqual(str(log), f"auditor LOGIN — @ {log.created_at}")
        orphan = AuditLog.objects.create(
            action=AuditLog.Action.DELETE, target_content_type=ContentType.objects.get_for_model(UserType)
        )
        self.assertIn(" DELETE — @ ", str(orphan))

    def test_deleted_target_keeps_its_type_and_id(self):
        extension = Extension.objects.create(extension_number="4321")
        log = record_event(AuditLog.Action.DELETE, actor=self.user, target=extension)
        extension_id = extension.pk
        extension.delete()
        self.assertEqual(str(log), f"auditor DELETE تحويلة داخلية #{extension_id} (محذوف) @ {log.created_at}")

    def test_content_type_without_a_model(self):
        content_type = ContentType.objects.create(app_label="gone", model="removed")
        log = AuditLog.objects.create(action=AuditLog.Action.DELETE, target_content_type=content_type, target_object_id=7)
        self.assertEqual(str(log), f"None DELETE gone.removed #7 @ {log.created_at}")


class StrAdminTests(TestCase):
    def setUp(self):
        self.admin = User.objects.create_superuser(username="root", password="Asbat-Admin-2026")
        self.client.force_login(self.admin)

    def test_detail_page_survives_a_stale_content_type(self):
        content_type = ContentType.objects.create(app_label="gone", model="removed")
        log = AuditLog.objects.create(action=AuditLog.Action.DELETE, target_content_type=content_type, target_object_id=7)
        response = self.client.get(reverse("admin:audit_auditlog_change", args=[log.pk]))
        self.assertEqual(response.status_code, 200)
        self.assertContains(response, "gone.removed #7")

    def test_detail_page_shows_a_deleted_target(self):
        extension = Extension.objects.create(extension_number="4322")
        log = record_event(AuditLog.Action.DELETE, actor=self.admin, target=extension)
        extension.delete()
        response = self.client.get(reverse("admin:audit_auditlog_change", args=[log.pk]))
        self.assertEqual(response.status_code, 200)
        self.assertContains(response, "(محذوف)")

    def test_list_queries_do_not_grow_with_rows(self):
        target = UserType.objects.get(code="student")
        url = reverse("admin:audit_auditlog_changelist")
        counts = []
        for _ in range(2):
            for _ in range(5):
                record_event(AuditLog.Action.UPDATE, actor=self.admin, target=target)
            with CaptureQueriesContext(connection) as queries:
                self.assertEqual(self.client.get(url).status_code, 200)
            counts.append(len(queries.captured_queries))
        self.assertEqual(counts[0], counts[1])
        self.assertLessEqual(counts[0], 10)
