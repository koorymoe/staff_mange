"""التحقق من الدخول + بوابة السياسات: الحساب العادي الذي لم يوافق على السياسات الإلزامية المنشورة لا يصل إلى أي خدمة
إلا الدخول والخروج وعرض السياسات والموافقة عليها. الواجهة تحوّله لصفحة السياسات؛ وهذا يمنع تجاوزها بطلب مباشر للخادم.
المدير العام معفى (يدير السياسات نفسها). يُطفأ في الاختبارات العامة بـ ENFORCE_POLICY_ACCEPTANCE=False.
"""

from django.conf import settings
from rest_framework.exceptions import PermissionDenied
from rest_framework_simplejwt.authentication import JWTAuthentication
from rest_framework_simplejwt.exceptions import AuthenticationFailed

from .tokens import token_matches_password

OPEN_PATHS = ("/api/auth/",)


class PoliciesPending(PermissionDenied):
    default_detail = "يجب الموافقة على سياسات الاستخدام أولاً."
    default_code = "policies_pending"


class PasswordChangeRequired(PermissionDenied):
    default_detail = "يجب تغيير كلمة المرور أولاً."
    default_code = "password_change_required"


class PolicyGateJWTAuthentication(JWTAuthentication):
    def get_user(self, validated_token):
        user = super().get_user(validated_token)
        # رمز صدر قبل آخر تغيير لكلمة المرور (أو بلا بصمة) لا يُقبل
        if not token_matches_password(validated_token, user):
            raise AuthenticationFailed("انتهت صلاحية الجلسة، سجّل الدخول من جديد.", code="password_changed")
        return user

    def authenticate(self, request):
        result = super().authenticate(request)
        if result is None:
            return result
        user = result[0]
        if request.path.startswith(OPEN_PATHS):
            return result
        if user.must_change_password:
            # كلمة مرور أعطاها المدير: لا خدمة قبل تغييرها (الواجهة تحوّله لصفحة التغيير)
            raise PasswordChangeRequired({"detail": PasswordChangeRequired.default_detail, "code": "password_change_required"})
        if user.is_superuser:
            return result
        if not getattr(settings, "ENFORCE_POLICY_ACCEPTANCE", True):
            return result
        from .services.policy import has_pending_policies

        if has_pending_policies(user):
            # code في الرد: الواجهة تعرفه فتحوّل لصفحة السياسات بدل عرض خطأ
            raise PoliciesPending({"detail": PoliciesPending.default_detail, "code": "policies_pending"})
        return result
