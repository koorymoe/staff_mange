from django.contrib.auth import get_user_model
from django.contrib.auth.backends import ModelBackend


class _LookupBackend(ModelBackend):
    def check_candidate(self, lookup, password):
        User = get_user_model()
        user = User._default_manager.filter(**lookup).first()
        if user is None:
            User().set_password(password)
            return None
        if user.check_password(password) and self.user_can_authenticate(user):
            return user
        return None


class IdentifierBackend(_LookupBackend):
    """الدخول بالرقم (الوظيفي أو الطلابي) أو بالبريد، ومع الرمز السري دائماً.

    البريد مجرد اسم دخول بديل لنفس الحساب ونفس النوع؛ لا دخول برمز يصل للبريد هنا.
    """

    def authenticate(self, request, user_type=None, identifier=None, password=None, **kwargs):
        field = get_user_model().LOGIN_IDENTIFIER_FIELDS.get(user_type)
        identifier = (identifier or "").strip()
        if not field or not identifier or password is None:
            return None
        if "@" in identifier:  # البريد فريد بلا تمييز لحالة الأحرف (قيد unique_email_ci)
            lookup = {"user_types__code": user_type, "email__iexact": identifier}
        elif get_user_model().objects.filter(user_types__code=user_type, **{f"{field}__iexact": identifier}).exists():
            lookup = {"user_types__code": user_type, f"{field}__iexact": identifier}
        else:  # من ليس له رقم ولا بريد يدخل باسم المستخدم (يُعطى له في ملف الاستيراد)
            lookup = {"user_types__code": user_type, "username__iexact": identifier}
        return self.check_candidate(lookup, password)
