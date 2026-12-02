from unittest import mock

from django.conf import settings
from django.core.cache import cache
from django.test import TestCase, override_settings
from rest_framework.test import APIClient
from rest_framework.throttling import ScopedRateThrottle

from apps.accounts.models import UserType
from apps.accounts.services.account import create_account

PASSWORD = "Asbat-Throttle-Check-2026"
TOKEN_URL = "/api/auth/token/"
REFRESH_URL = "/api/auth/token/refresh/"
LOGOUT_URL = "/api/auth/logout/"
EMAIL_CODE_URL = "/api/auth/email-code/"
PHONE_CODE_URL = "/api/auth/phone-code/"
RATES = {"login": "3/min", "email_code": "100/min", "phone_code": "100/min"}


def login_data(password=PASSWORD):
    return {"login_method": "identifier", "user_type": "student", "identifier": "S-2026-500", "password": password}


@mock.patch.object(ScopedRateThrottle, "THROTTLE_RATES", RATES)
class LoginThrottleTests(TestCase):
    def setUp(self):
        cache.clear()
        create_account(
            username="throttled.student", password=PASSWORD,
            user_types=[UserType.objects.get(code="student")], student_number="S-2026-500",
        )

    def post(self, data, client=None, **extra):
        return (client or APIClient()).post(TOKEN_URL, data, format="json", **extra)

    def test_the_default_rate_is_configured(self):
        self.assertEqual(settings.REST_FRAMEWORK["DEFAULT_THROTTLE_RATES"]["login"], "10/min")

    def test_sign_in_within_the_limit_succeeds(self):
        response = self.post(login_data())
        self.assertEqual(response.status_code, 200)
        self.assertEqual(set(response.data), {"access", "refresh"})

    def test_the_limit_counts_failed_and_successful_attempts_then_answers_429(self):
        self.assertEqual(self.post(login_data("wrong")).status_code, 401)
        self.assertEqual(self.post(login_data("wrong")).status_code, 401)
        self.assertEqual(self.post(login_data()).status_code, 200)
        blocked = self.post(login_data())
        self.assertEqual(blocked.status_code, 429)
        self.assertIn("Retry-After", blocked)

    def test_the_limit_is_per_client_address(self):
        for _ in range(3):
            self.post(login_data("wrong"), REMOTE_ADDR="198.51.100.1")
        self.assertEqual(self.post(login_data("wrong"), REMOTE_ADDR="198.51.100.1").status_code, 429)
        self.assertEqual(self.post(login_data(), REMOTE_ADDR="198.51.100.2").status_code, 200)

    def test_a_forged_forwarded_for_header_opens_no_fresh_allowance(self):
        for index in range(3):
            self.post(login_data("wrong"), REMOTE_ADDR="198.51.100.1", HTTP_X_FORWARDED_FOR=f"203.0.113.{index}")
        forged = self.post(login_data(), REMOTE_ADDR="198.51.100.1", HTTP_X_FORWARDED_FOR="203.0.113.99")
        self.assertEqual(forged.status_code, 429)

    @override_settings(TRUSTED_PROXIES=["10.0.0.0/8"])
    def test_behind_a_trusted_proxy_each_forwarded_client_has_its_own_limit(self):
        for _ in range(3):
            self.post(login_data("wrong"), REMOTE_ADDR="10.0.0.5", HTTP_X_FORWARDED_FOR="203.0.113.1")
        self.assertEqual(
            self.post(login_data(), REMOTE_ADDR="10.0.0.5", HTTP_X_FORWARDED_FOR="203.0.113.1").status_code, 429
        )
        self.assertEqual(
            self.post(login_data(), REMOTE_ADDR="10.0.0.5", HTTP_X_FORWARDED_FOR="203.0.113.2").status_code, 200
        )

    def test_refresh_and_logout_are_not_limited_by_the_sign_in_limit(self):
        tokens = self.post(login_data()).data
        for _ in range(3):
            self.post(login_data("wrong"))
        self.assertEqual(self.post(login_data()).status_code, 429)
        client = APIClient()
        refresh = tokens["refresh"]
        for _ in range(5):  # كل تجديد يعطي refresh جديداً (ROTATE_REFRESH_TOKENS) فنستعمله في المرة التالية
            response = client.post(REFRESH_URL, {"refresh": refresh}, format="json")
            self.assertEqual(response.status_code, 200)
            refresh = response.data["refresh"]
        self.assertEqual(client.post(LOGOUT_URL, {"refresh": refresh}, format="json").status_code, 204)

    @override_settings(EMAIL_LOGIN_ENABLED=True, PHONE_LOGIN_ENABLED=True)
    def test_the_code_endpoints_keep_their_own_limits(self):
        for _ in range(4):
            self.post(login_data("wrong"))
        self.assertNotEqual(APIClient().post(EMAIL_CODE_URL, {"email": "nobody@example.com"}, format="json").status_code, 429)
        self.assertNotEqual(APIClient().post(PHONE_CODE_URL, {"phone": "07801234567"}, format="json").status_code, 429)
        cache.clear()
        with mock.patch.object(ScopedRateThrottle, "THROTTLE_RATES", {**RATES, "email_code": "1/min"}):
            APIClient().post(EMAIL_CODE_URL, {"email": "nobody@example.com"}, format="json")
            self.assertEqual(APIClient().post(EMAIL_CODE_URL, {"email": "nobody@example.com"}, format="json").status_code, 429)
            self.assertEqual(self.post(login_data()).status_code, 200)
