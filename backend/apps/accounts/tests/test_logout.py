import logging
from datetime import timedelta

from django.contrib import admin
from django.core.cache import cache
from django.test import TestCase
from rest_framework.test import APIClient
from rest_framework_simplejwt.token_blacklist.models import BlacklistedToken, OutstandingToken
from rest_framework_simplejwt.tokens import RefreshToken

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account
from apps.audit.models import AuditLog
from core.system_actor import system_actor

PASSWORD = "Asbat-Logout-Check-2026"
CHROME_ON_WINDOWS = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36"
TOKEN_URL = "/api/auth/token/"
REFRESH_URL = "/api/auth/token/refresh/"
LOGOUT_URL = "/api/auth/logout/"


class LogoutTests(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient(HTTP_USER_AGENT=CHROME_ON_WINDOWS, REMOTE_ADDR="198.51.100.7")
        self.user = create_account(
            username="logout.user",
            password=PASSWORD,
            user_types=[UserType.objects.get(code="employee")],
            employee_number="EMP-LOGOUT",
        )
        self.tokens = self.sign_in()

    def sign_in(self):
        response = self.client.post(
            TOKEN_URL,
            {"login_method": "identifier", "user_type": "employee", "identifier": "EMP-LOGOUT", "password": PASSWORD},
            format="json",
        )
        self.assertEqual(response.status_code, 200)
        return response.data

    def logout(self, data):
        return self.client.post(LOGOUT_URL, data, format="json")

    def logouts(self):
        return AuditLog.objects.filter(action=AuditLog.Action.LOGOUT)

    def test_sign_out_revokes_the_refresh_token_and_records_one_logout(self):
        self.assertEqual(self.logout({"refresh": self.tokens["refresh"]}).status_code, 204)

        log = self.logouts().get()
        self.assertEqual((log.actor, log.ip_address, log.browser), (self.user, "198.51.100.7", "Chrome"))
        self.assertEqual(self.client.post(REFRESH_URL, {"refresh": self.tokens["refresh"]}, format="json").status_code, 401)

    def test_signing_out_again_is_answered_the_same_and_recorded_once(self):
        for _ in range(3):
            self.assertEqual(self.logout({"refresh": self.tokens["refresh"]}).status_code, 204)
        self.assertEqual(self.logouts().count(), 1)
        self.assertEqual(BlacklistedToken.objects.count(), 1)

    def test_other_sessions_of_the_account_stay_signed_in(self):
        other = self.sign_in()
        self.logout({"refresh": self.tokens["refresh"]})
        self.assertEqual(self.client.post(REFRESH_URL, {"refresh": other["refresh"]}, format="json").status_code, 200)

    def test_works_without_an_access_token(self):
        self.client.credentials(HTTP_AUTHORIZATION="Bearer expired-or-garbage")
        self.assertEqual(self.logout({"refresh": self.tokens["refresh"]}).status_code, 204)
        self.assertEqual(self.logouts().count(), 1)

    def test_unusable_tokens_are_rejected_without_an_event(self):
        expired = RefreshToken.for_user(self.user)
        expired.set_exp(lifetime=-timedelta(seconds=1))
        cases = {
            "malformed": {"refresh": "not-a-token"},
            "expired": {"refresh": str(expired)},
            "access token": {"refresh": self.tokens["access"]},
            "tampered": {"refresh": self.tokens["refresh"][:-2] + "xx"},
        }
        for name, data in cases.items():
            with self.subTest(name):
                response = self.logout(data)
                self.assertEqual(response.status_code, 400)
                self.assertEqual(response.data["code"], "token_not_valid")
        self.assertFalse(self.logouts().exists())
        self.assertFalse(BlacklistedToken.objects.exists())
        self.assertEqual(self.client.post(REFRESH_URL, {"refresh": self.tokens["refresh"]}, format="json").status_code, 200)

    def test_missing_refresh_is_a_validation_error(self):
        for data in ({}, {"refresh": ""}):
            with self.subTest(data=data):
                self.assertEqual(self.logout(data).status_code, 400)
        self.assertFalse(self.logouts().exists())

    def test_tokens_never_reach_the_audit_log_or_the_application_logs(self):
        with self.assertLogs(level="DEBUG") as captured:
            self.logout({"refresh": self.tokens["refresh"]})
            self.logout({"refresh": self.tokens["access"]})
            logging.getLogger(__name__).debug("end of sign-out requests")
        output = "\n".join(captured.output)
        for token in (self.tokens["refresh"], self.tokens["access"]):
            self.assertNotIn(token, output)
            for log in AuditLog.objects.all():
                self.assertNotIn(token, f"{log.changes} {log.user_agent}")

    def test_sign_in_registers_the_refresh_token_for_revocation(self):
        self.assertTrue(OutstandingToken.objects.filter(user=self.user).exists())


class TokenAdminTests(TestCase):
    def test_token_pages_are_not_in_the_admin(self):
        for model in (OutstandingToken, BlacklistedToken):
            with self.subTest(model=model.__name__):
                self.assertFalse(admin.site.is_registered(model))

    def test_token_admin_urls_do_not_exist(self):
        superuser = create_account(username="root", password=PASSWORD, is_staff=True, is_superuser=True, actor=system_actor("test setup"))
        self.client.force_login(superuser)
        self.assertEqual(self.client.get("/admin/token_blacklist/outstandingtoken/").status_code, 404)
