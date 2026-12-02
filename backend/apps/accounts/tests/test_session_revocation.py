from django.test import TestCase
from rest_framework_simplejwt.exceptions import TokenError
from rest_framework_simplejwt.serializers import TokenRefreshSerializer
from rest_framework_simplejwt.tokens import RefreshToken

from apps.accounts.services.account import create_account

PASSWORD = "Asbat-Strong-Pass-2026"
NEW_PASSWORD = "Asbat-New-Pass-2026!"


def refresh_still_works(refresh):
    try:
        return TokenRefreshSerializer(data={"refresh": str(refresh)}).is_valid()
    except TokenError:  # رمز في القائمة السوداء يُرفض باستثناء (401 في الواجهة)
        return False


class PasswordChangeEndsSessionsTests(TestCase):
    def test_a_new_password_ends_every_old_session(self):
        user = create_account(username="ali", password=PASSWORD)
        stolen = RefreshToken.for_user(user)
        self.assertTrue(refresh_still_works(stolen))

        user.set_password(NEW_PASSWORD)
        user.save()

        self.assertFalse(refresh_still_works(stolen))
