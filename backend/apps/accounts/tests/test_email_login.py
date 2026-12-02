import logging
import os
import re
import subprocess
import sys
from datetime import timedelta
from unittest import mock

from django.conf import settings
from django.core import mail
from django.core.cache import cache
from django.test import TestCase, override_settings
from django.utils import timezone
from rest_framework.test import APIClient
from rest_framework.throttling import ScopedRateThrottle

from apps.accounts.admin import AccountChangeForm
from apps.accounts.models import EmailLoginCode, User
from apps.accounts.services import email_login
from apps.accounts.services.account import create_account, deactivate_account
from core.system_actor import system_actor

REQUEST_URL = "/api/auth/email-code/"
VERIFY_URL = "/api/auth/email-code/verify/"
ME_URL = "/api/auth/me/"
EMAIL = "sara.ali@example.com"


class CapturedLogs(logging.Handler):
    def __init__(self):
        super().__init__(level=logging.DEBUG)
        self.messages = []

    def emit(self, record):
        self.messages.append(record.getMessage())


@override_settings(EMAIL_LOGIN_ENABLED=True)
class EmailLoginTestCase(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.user = create_account(username="sara.ali", email=EMAIL)

    def request_code(self, email=EMAIL):
        return self.client.post(REQUEST_URL, {"email": email}, format="json")

    def verify(self, code, email=EMAIL):
        return self.client.post(VERIFY_URL, {"email": email, "code": code}, format="json")

    def sent_code(self, index=-1):
        return re.search(r"\b(\d{6})\b", mail.outbox[index].body).group(1)

    def wrong(self, code):
        return f"{(int(code) + 1) % 10**6:06d}"

    def allow_resend(self):
        EmailLoginCode.objects.update(created_at=timezone.now() - email_login.RESEND_INTERVAL)


class RequestCodeTests(EmailLoginTestCase):
    def test_existing_email_receives_a_six_digit_code(self):
        response = self.request_code()
        self.assertEqual(response.status_code, 202)
        self.assertEqual(len(mail.outbox), 1)
        self.assertEqual(mail.outbox[0].to, [EMAIL])
        self.assertRegex(self.sent_code(), r"^\d{6}$")

    def test_email_is_matched_case_insensitively(self):
        self.assertEqual(self.request_code("  SARA.Ali@Example.com ").status_code, 202)
        self.assertEqual(mail.outbox[0].to, [EMAIL])

    def test_unknown_email_gets_the_same_answer_and_no_email(self):
        known = self.request_code()
        unknown = self.request_code("nobody@example.com")
        self.assertEqual((unknown.status_code, unknown.data), (known.status_code, known.data))
        self.assertEqual(len(mail.outbox), 1)

    def test_unknown_email_behaves_like_a_wrong_code_on_verify(self):
        self.request_code("nobody@example.com")
        response = self.verify("123456", "nobody@example.com")
        self.assertEqual(response.status_code, 401)
        self.assertEqual(response.data["code"], "invalid_code")

    def test_inactive_and_superuser_accounts_receive_nothing(self):
        deactivate_account(create_account(username="old.user", email="old@example.com"), actor=system_actor("test setup"))
        admin = create_account(username="root.admin", email="root@example.com")
        admin.is_superuser = True
        admin.save()
        self.request_code("old@example.com")
        self.request_code("root@example.com")
        self.assertEqual(len(mail.outbox), 0)

    def test_invalid_email_format_is_rejected(self):
        self.assertEqual(self.request_code("not-an-email").status_code, 400)

    def test_code_is_stored_only_as_a_hash(self):
        self.request_code()
        code = self.sent_code()
        entry = EmailLoginCode.objects.get()
        self.assertNotIn(code, entry.code_hash)
        self.assertEqual(len(entry.code_hash), 64)
        self.assertAlmostEqual(entry.expires_at - entry.created_at, email_login.CODE_TTL, delta=timedelta(seconds=1))

    def test_resend_inside_interval_is_ignored(self):
        self.request_code()
        self.assertEqual(self.request_code().status_code, 202)
        self.assertEqual(len(mail.outbox), 1)

    def test_resend_after_interval_sends_a_new_code(self):
        self.request_code()
        self.allow_resend()
        self.request_code()
        self.assertEqual(len(mail.outbox), 2)

    def test_new_code_invalidates_the_previous_one(self):
        self.request_code()
        old_code = self.sent_code()
        self.allow_resend()
        self.request_code()
        new_code = self.sent_code()
        if new_code != old_code:
            self.assertEqual(self.verify(old_code).data["code"], "invalid_code")
        self.assertEqual(self.verify(new_code).status_code, 200)

    def test_hourly_cap_stops_further_codes(self):
        for _ in range(email_login.MAX_CODES_PER_HOUR + 1):
            self.request_code()
            self.allow_resend()
        self.assertEqual(len(mail.outbox), email_login.MAX_CODES_PER_HOUR)

    def test_failed_delivery_expires_the_code_without_logging_it(self):
        logs = CapturedLogs()
        logging.getLogger().addHandler(logs)
        try:
            with mock.patch("apps.accounts.services.email_login.send_mail", side_effect=OSError("smtp down")):
                self.assertEqual(self.request_code().status_code, 202)
        finally:
            logging.getLogger().removeHandler(logs)
        self.assertFalse(EmailLoginCode.objects.filter(expires_at__gt=timezone.now()).exists())
        self.assertTrue(any("could not be sent" in message for message in logs.messages))

    def test_requests_are_rate_limited_per_client(self):
        with mock.patch.object(ScopedRateThrottle, "THROTTLE_RATES", {"email_code": "2/min"}):
            self.request_code()
            self.request_code()
            self.assertEqual(self.request_code().status_code, 429)


class VerifyCodeTests(EmailLoginTestCase):
    def setUp(self):
        super().setUp()
        self.request_code()
        self.code = self.sent_code()

    def test_correct_code_signs_in(self):
        response = self.verify(self.code)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(set(response.data), {"access", "refresh"})

        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {response.data['access']}")
        me = self.client.get(ME_URL)
        self.assertEqual(me.status_code, 200)
        self.assertEqual(me.data["email"], EMAIL)
        self.user.refresh_from_db()
        self.assertIsNotNone(self.user.last_login)

    def test_wrong_code_is_rejected_without_tokens(self):
        response = self.verify(self.wrong(self.code))
        self.assertEqual(response.status_code, 401)
        self.assertEqual(response.data["code"], "invalid_code")
        self.assertNotIn("access", response.data)

    def test_malformed_code_is_rejected(self):
        self.assertEqual(self.verify("12ab56").status_code, 400)

    def test_expired_code_is_rejected(self):
        EmailLoginCode.objects.update(expires_at=timezone.now() - timedelta(seconds=1))
        response = self.verify(self.code)
        self.assertEqual(response.status_code, 401)
        self.assertEqual(response.data["code"], "code_expired")

    def test_code_cannot_be_reused(self):
        self.assertEqual(self.verify(self.code).status_code, 200)
        response = self.verify(self.code)
        self.assertEqual(response.status_code, 401)
        self.assertEqual(response.data["code"], "code_expired")

    def test_too_many_attempts_locks_the_code(self):
        wrong = self.wrong(self.code)
        for _ in range(email_login.MAX_ATTEMPTS - 1):
            self.assertEqual(self.verify(wrong).data["code"], "invalid_code")
        self.assertEqual(self.verify(wrong).data["code"], "too_many_attempts")
        self.assertEqual(self.verify(self.code).data["code"], "code_expired")

    def test_deactivated_account_cannot_sign_in(self):
        deactivate_account(self.user, actor=system_actor("test setup"))
        self.assertEqual(self.verify(self.code).status_code, 401)


class CodeSecrecyTests(EmailLoginTestCase):
    def test_code_never_appears_in_responses_or_logs(self):
        logs = CapturedLogs()
        root = logging.getLogger()
        previous_level = root.level
        root.addHandler(logs)
        root.setLevel(logging.DEBUG)
        try:
            request = self.request_code()
            code = self.sent_code()
            wrong = self.verify(self.wrong(code))
            success = self.verify(code)
            reused = self.verify(code)
        finally:
            root.removeHandler(logs)
            root.setLevel(previous_level)

        for response in (request, wrong, reused):
            self.assertNotIn(code, response.content.decode())
        self.assertNotIn("code", request.data)
        self.assertEqual(set(success.data), {"access", "refresh"})
        self.assertFalse([message for message in logs.messages if code in message])


class EmailVerifiedTests(EmailLoginTestCase):
    def setUp(self):
        super().setUp()
        self.request_code()
        self.code = self.sent_code()

    def verified(self):
        self.user.refresh_from_db()
        return self.user.email_verified

    def test_new_account_with_email_is_not_verified(self):
        self.assertFalse(self.verified())

    def test_correct_code_marks_email_verified(self):
        self.assertEqual(self.verify(self.code).status_code, 200)
        self.assertTrue(self.verified())

    def test_wrong_code_does_not_verify(self):
        self.verify(self.wrong(self.code))
        self.assertFalse(self.verified())

    def test_expired_code_does_not_verify(self):
        EmailLoginCode.objects.update(expires_at=timezone.now() - timedelta(seconds=1))
        self.verify(self.code)
        self.assertFalse(self.verified())

    def test_reused_code_does_not_verify(self):
        self.verify(self.code)
        User.objects.filter(pk=self.user.pk).update(email_verified=False)
        self.assertEqual(self.verify(self.code).status_code, 401)
        self.assertFalse(self.verified())

    def test_changing_email_clears_verification(self):
        self.verify(self.code)
        user = User.objects.get(pk=self.user.pk)
        user.email = "new.address@example.com"
        user.save(update_fields=["email"])
        self.assertFalse(self.verified())

    def test_case_only_change_keeps_verification(self):
        self.verify(self.code)
        user = User.objects.get(pk=self.user.pk)
        user.email = EMAIL.upper()
        user.save()
        self.assertTrue(self.verified())

    def test_other_changes_keep_verification(self):
        self.verify(self.code)
        user = User.objects.get(pk=self.user.pk)
        user.employee_number = "EMP-NEW"
        user.save()
        self.assertTrue(self.verified())

    def test_flag_is_not_editable_through_forms_or_api(self):
        self.assertNotIn("email_verified", AccountChangeForm().fields)
        tokens = self.verify(self.code).data
        self.client.credentials(HTTP_AUTHORIZATION=f"Bearer {tokens['access']}")
        self.assertEqual(self.client.patch(ME_URL, {"email_verified": False}, format="json").status_code, 405)
        self.assertTrue(self.verified())

    def test_admin_email_change_clears_verification(self):
        self.verify(self.code)
        admin = User.objects.create_superuser(username="root", email="root@example.com", password="Asbat-Admin-2026")
        self.client.force_login(admin)
        url = f"/admin/accounts/user/{self.user.pk}/change/"
        page = self.client.get(url)
        form = page.context["adminform"].form
        data = {name: value for name, value in form.initial.items() if value is not None and name != "password"}
        data.update(
            {
                "email": "moved@example.com",
                "types": [],
                "groups": [],
                "user_permissions": [],
                "profile-TOTAL_FORMS": "1",
                "profile-INITIAL_FORMS": "1",
                "profile-MIN_NUM_FORMS": "0",
                "profile-MAX_NUM_FORMS": "1",
                "profile-0-id": self.user.profile.pk,
                "profile-0-user": self.user.pk,
            }
        )
        response = self.client.post(url, data)
        self.assertEqual(response.status_code, 302)
        self.user.refresh_from_db()
        self.assertEqual(self.user.email, "moved@example.com")
        self.assertFalse(self.user.email_verified)


@override_settings(EMAIL_LOGIN_ENABLED=False)
class EmailLoginDisabledTests(TestCase):
    def setUp(self):
        cache.clear()
        create_account(username="sara.ali", email=EMAIL)

    def test_request_endpoint_is_off_and_sends_nothing(self):
        response = APIClient().post(REQUEST_URL, {"email": EMAIL}, format="json")
        self.assertEqual(response.status_code, 404)
        self.assertEqual(len(mail.outbox), 0)
        self.assertFalse(EmailLoginCode.objects.exists())

    def test_verify_endpoint_is_off(self):
        response = APIClient().post(VERIFY_URL, {"email": EMAIL, "code": "123456"}, format="json")
        self.assertEqual(response.status_code, 404)


class EmailLoginSettingsTests(TestCase):
    def run_check(self, **overrides):
        environment = {
            **os.environ,
            "EMAIL_LOGIN_ENABLED": "true",
            "EMAIL_BACKEND": "django.core.mail.backends.smtp.EmailBackend",
            "EMAIL_HOST": "smtp.example.com",
            "DEFAULT_FROM_EMAIL": "portal@example.com",
            "EMAIL_HOST_USER": "",
            "EMAIL_HOST_PASSWORD": "",
            **overrides,
        }
        return subprocess.run(
            [sys.executable, "manage.py", "check"],
            cwd=settings.BASE_DIR, env=environment, capture_output=True, text=True, timeout=120,
        )

    def test_complete_smtp_settings_start(self):
        self.assertEqual(self.run_check().returncode, 0)

    def test_incomplete_smtp_settings_refuse_to_start(self):
        cases = {
            "EMAIL_HOST is empty": {"EMAIL_HOST": ""},
            "EMAIL_BACKEND must be the SMTP backend": {"EMAIL_BACKEND": "django.core.mail.backends.dummy.EmailBackend"},
            "DEFAULT_FROM_EMAIL is not set": {"DEFAULT_FROM_EMAIL": "webmaster@localhost"},
            "must be set together": {"EMAIL_HOST_PASSWORD": "not-printed-secret-value"},
            "cannot both be true": {"EMAIL_USE_TLS": "true", "EMAIL_USE_SSL": "true"},
        }
        for expected, overrides in cases.items():
            with self.subTest(expected):
                result = self.run_check(**overrides)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(expected, result.stderr)
                self.assertNotIn("not-printed-secret-value", result.stdout + result.stderr)
