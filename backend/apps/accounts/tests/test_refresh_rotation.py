from django.test import TestCase
from rest_framework.test import APIClient

from apps.accounts.services.account import create_account
from rest_framework_simplejwt.tokens import RefreshToken

from apps.accounts.tokens import PASSWORD_CLAIM, refresh_token_for

REFRESH_URL = "/api/auth/token/refresh/"


class RefreshRotationTests(TestCase):
    def setUp(self):
        self.user = create_account(username="ali", password="Asbat-Strong-Pass-2026")
        self.client = APIClient()

    def refresh(self, token):
        return self.client.post(REFRESH_URL, {"refresh": str(token)}, format="json")

    def test_each_refresh_hands_out_a_new_refresh_and_retires_the_old_one(self):
        first = refresh_token_for(self.user)
        response = self.refresh(first)
        self.assertEqual(response.status_code, 200)
        second = response.data["refresh"]
        self.assertNotEqual(second, str(first))

        self.assertEqual(self.refresh(first).status_code, 401)  # القديم لا يعمل بعد التجديد
        self.assertEqual(self.refresh(second).status_code, 200)  # الجديد يعمل

    def test_the_new_access_still_carries_the_password_fingerprint(self):
        response = self.refresh(refresh_token_for(self.user))
        me = self.client.get("/api/auth/me/", HTTP_AUTHORIZATION=f"Bearer {response.data['access']}")
        self.assertNotEqual(me.status_code, 401)


class RefreshNeedsCurrentPasswordTests(TestCase):
    """التجديد يرفض رمزاً لا يحمل بصمة كلمة المرور الحالية، فتنتهي الجلسات القديمة فعلاً."""

    def setUp(self):
        self.user = create_account(username="ali", password="Asbat-Strong-Pass-2026")
        self.client = APIClient()

    def refresh(self, token):
        return self.client.post(REFRESH_URL, {"refresh": str(token)}, format="json")

    def test_a_token_from_before_the_fingerprint_is_refused(self):
        old = RefreshToken.for_user(self.user)  # مثل رموز ما قبل البصمة: بلا pwd
        self.assertEqual(self.refresh(old).status_code, 401)

    def test_a_token_with_a_stale_fingerprint_is_refused(self):
        stale = RefreshToken.for_user(self.user)
        stale[PASSWORD_CLAIM] = "0" * 32
        self.assertEqual(self.refresh(stale).status_code, 401)
