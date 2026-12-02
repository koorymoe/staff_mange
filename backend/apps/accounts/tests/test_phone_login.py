import re

from django.core.cache import cache
from django.test import TestCase, override_settings
from django.utils import timezone
from rest_framework.test import APIClient

from apps.accounts.models import PhoneLoginCode, User
from apps.accounts.services import phone_login
from apps.accounts.services.account import create_account
from apps.accounts.services.phone import add_phone_number

REQUEST_URL = "/api/auth/phone-code/"
VERIFY_URL = "/api/auth/phone-code/verify/"
PHONE = "07801234567"
E164 = "+9647801234567"


class OutboxSMSBackend:
    outbox = []

    def send(self, to, message):
        self.outbox.append((to, message))


class FailingSMSBackend:
    def send(self, to, message):
        raise ConnectionError("provider down")


@override_settings(PHONE_LOGIN_ENABLED=True, SMS_BACKEND="apps.accounts.tests.test_phone_login.OutboxSMSBackend")
class PhoneLoginTestCase(TestCase):
    def setUp(self):
        cache.clear()
        OutboxSMSBackend.outbox.clear()
        self.client = APIClient()
        self.user = create_account(username="sara.ali")
        self.phone = add_phone_number(self.user, PHONE)
        self.verify_phone(self.phone)

    def verify_phone(self, phone):
        phone.is_verified, phone.verified_at = True, timezone.now()
        phone.save(update_fields=["is_verified", "verified_at", "updated_at"])

    def request_code(self, phone=PHONE):
        return self.client.post(REQUEST_URL, {"phone": phone}, format="json")

    def verify(self, code, phone=PHONE):
        return self.client.post(VERIFY_URL, {"phone": phone, "code": code}, format="json")

    def sent_code(self):
        return re.search(r"\b(\d{6})\b", OutboxSMSBackend.outbox[-1][1]).group(1)

    def allow_resend(self):
        PhoneLoginCode.objects.update(created_at=timezone.now() - phone_login.RESEND_INTERVAL)


class RequestCodeTests(PhoneLoginTestCase):
    def test_verified_number_receives_a_code(self):
        response = self.request_code()
        self.assertEqual(response.status_code, 202)
        self.assertEqual(response.json(), {"expires_in": 300, "resend_in": 60})
        self.assertEqual(OutboxSMSBackend.outbox[0][0], E164)

    def test_only_a_hash_is_stored(self):
        self.request_code()
        entry = PhoneLoginCode.objects.get()
        self.assertEqual(entry.phone, E164)
        self.assertNotIn(self.sent_code(), entry.code_hash)

    def test_unknown_unverified_and_blocked_numbers_get_the_same_answer_without_sms(self):
        expected = self.request_code().json()
        OutboxSMSBackend.outbox.clear()

        unverified = create_account(username="unverified")
        add_phone_number(unverified, "07701234567")
        inactive = create_account(username="inactive")
        self.verify_phone(add_phone_number(inactive, "07711234567"))
        User.objects.filter(pk=inactive.pk).update(is_active=False)
        admin = User.objects.create_superuser(username="root", password="Asbat-Admin-2026")
        self.verify_phone(add_phone_number(admin, "07721234567"))

        for number in ("07791234567", "07701234567", "07711234567", "07721234567"):
            response = self.request_code(number)
            self.assertEqual((response.status_code, response.json()), (202, expected))
        self.assertEqual(OutboxSMSBackend.outbox, [])

    def test_invalid_number_is_rejected(self):
        self.assertEqual(self.request_code("12ab").status_code, 400)
        self.assertEqual(self.request_code("123").status_code, 400)

    def test_resend_interval_and_replacement(self):
        self.request_code()
        first = self.sent_code()
        self.request_code()
        self.assertEqual(len(OutboxSMSBackend.outbox), 1)

        self.allow_resend()
        self.request_code("+964 780 123 4567")
        self.assertEqual(len(OutboxSMSBackend.outbox), 2)
        self.assertEqual(self.verify(first).status_code, 401)
        self.assertEqual(self.verify(self.sent_code()).status_code, 200)

    @override_settings(SMS_BACKEND="apps.accounts.tests.test_phone_login.FailingSMSBackend")
    def test_send_failure_voids_the_code(self):
        with self.assertLogs("apps.accounts.services.phone_login", "ERROR") as logs:
            self.assertEqual(self.request_code().status_code, 202)
        self.assertFalse(PhoneLoginCode.objects.filter(expires_at__gt=timezone.now()).exists())
        self.assertNotIn(E164, "".join(logs.output))


class VerifyCodeTests(PhoneLoginTestCase):
    def test_correct_code_signs_in_once(self):
        self.request_code()
        code = self.sent_code()
        response = self.verify(code)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(set(response.json()), {"access", "refresh"})
        self.assertEqual(self.verify(code).json()["code"], "code_expired")

    def test_wrong_codes_lock_the_code(self):
        self.request_code()
        code = self.sent_code()
        wrong = f"{(int(code) + 1) % 10**6:06d}"
        for _ in range(phone_login.MAX_ATTEMPTS - 1):
            self.assertEqual(self.verify(wrong).json()["code"], "invalid_code")
        self.assertEqual(self.verify(wrong).json()["code"], "too_many_attempts")
        self.assertEqual(self.verify(code).status_code, 401)

    def test_number_unverified_after_request_cannot_sign_in(self):
        self.request_code()
        self.phone.is_verified, self.phone.verified_at = False, None
        self.phone.save()
        self.assertEqual(self.verify(self.sent_code()).json()["code"], "code_expired")


class DisabledTests(TestCase):
    @override_settings(PHONE_LOGIN_ENABLED=False)
    def test_endpoints_are_hidden_when_disabled(self):
        client = APIClient()
        self.assertEqual(client.post(REQUEST_URL, {"phone": PHONE}, format="json").status_code, 404)
        self.assertEqual(client.post(VERIFY_URL, {"phone": PHONE, "code": "123456"}, format="json").status_code, 404)
