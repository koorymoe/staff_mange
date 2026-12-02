"""إصدار رموز JWT مربوطة بكلمة المرور الحالية.

كل رمز يحمل بصمة "pwd" مشتقة من تجزئة كلمة المرور (get_session_auth_hash، نفس آلية Django لجلسات المتصفح).
عند تغيير كلمة المرور تتغيّر البصمة، فيرفض PolicyGateJWTAuthentication كل access token قديم فوراً،
ويُدرج User.save كل refresh token قائم في القائمة السوداء فلا يُصدر رموزاً جديدة.
"""

from django.utils.crypto import constant_time_compare
from rest_framework_simplejwt.tokens import RefreshToken

PASSWORD_CLAIM = "pwd"


def password_fingerprint(user):
    # جزء من HMAC (مفتاحه SECRET_KEY) لا يكشف شيئاً عن كلمة المرور، ويكفي للمقارنة
    return user.get_session_auth_hash()[:32]


def refresh_token_for(user):
    refresh = RefreshToken.for_user(user)
    refresh[PASSWORD_CLAIM] = password_fingerprint(user)  # ينتقل تلقائياً إلى access token المشتق منه
    return refresh


def token_matches_password(token, user):
    claim = token.get(PASSWORD_CLAIM)
    return isinstance(claim, str) and constant_time_compare(claim, password_fingerprint(user))


def revoke_all_refresh_tokens(user):
    from rest_framework_simplejwt.token_blacklist.models import (
        BlacklistedToken,
        OutstandingToken,
    )

    outstanding = OutstandingToken.objects.filter(user=user).exclude(blacklistedtoken__isnull=False)
    BlacklistedToken.objects.bulk_create([BlacklistedToken(token=token) for token in outstanding], ignore_conflicts=True)
