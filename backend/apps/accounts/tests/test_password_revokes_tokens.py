"""الثغرة 1: تغيير كلمة المرور يجب أن يُبطل كل الرموز (access و refresh) الصادرة قبله، في كل الجلسات."""

from django.core.cache import cache
from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.models import User, UserType
from apps.accounts.services.account import create_account

OLD_PASSWORD = "Asbat-Old-Pass-2026"
NEW_PASSWORD = "Asbat-New-Pass-2026"
TOKEN_URL = "/api/auth/token/"
REFRESH_URL = "/api/auth/token/refresh/"
ME_URL = "/api/auth/me/"


class PasswordChangeRevokesTokensTests(TestCase):
    def setUp(self):
        cache.clear()
        self.client = APIClient()
        self.user = create_account(
            username="revoke.user",
            password=OLD_PASSWORD,
            user_types=[UserType.objects.get(code="employee")],
            employee_number="EMP-REVOKE",
        )

    def sign_in(self, password):
        return self.client.post(
            TOKEN_URL,
            {"login_method": "identifier", "user_type": "employee", "identifier": "EMP-REVOKE", "password": password},
            format="json",
        )

    def me(self, access):
        return APIClient(HTTP_AUTHORIZATION=f"Bearer {access}").get(ME_URL)

    def change_password(self):
        user = User.objects.get(pk=self.user.pk)
        user.set_password(NEW_PASSWORD)
        user.save()

    def test_old_access_and_refresh_tokens_stop_working(self):
        first, second = self.sign_in(OLD_PASSWORD).data, self.sign_in(OLD_PASSWORD).data
        self.assertEqual(self.me(first["access"]).status_code, 200)

        self.change_password()

        for tokens in (first, second):
            self.assertEqual(self.me(tokens["access"]).status_code, 401)
            self.assertEqual(self.client.post(REFRESH_URL, {"refresh": tokens["refresh"]}, format="json").status_code, 401)

    def test_new_sign_in_works_after_the_change(self):
        self.change_password()
        response = self.sign_in(NEW_PASSWORD)
        self.assertEqual(response.status_code, 200)
        self.assertEqual(self.me(response.data["access"]).status_code, 200)
        self.assertEqual(self.client.post(REFRESH_URL, {"refresh": response.data["refresh"]}, format="json").status_code, 200)

    def test_saving_without_a_password_change_keeps_sessions(self):
        tokens = self.sign_in(OLD_PASSWORD).data
        user = User.objects.get(pk=self.user.pk)
        user.email = "revoke@example.com"
        user.save()
        self.assertEqual(self.me(tokens["access"]).status_code, 200)
