from django.contrib.auth import authenticate
from django.contrib.auth.signals import user_logged_in
from rest_framework import exceptions, serializers
from rest_framework_simplejwt.exceptions import InvalidToken
from rest_framework_simplejwt.serializers import PasswordField, TokenRefreshSerializer
from rest_framework_simplejwt.settings import api_settings

from apps.authorization import engine

from .tokens import refresh_token_for, token_matches_password
from .models import Policy, User, UserType
from .services.policy import get_current_policies, has_pending_policies, policy_gate_applies


class LoginSerializer(serializers.Serializer):
    IDENTIFIER = "identifier"

    login_method = serializers.ChoiceField(choices=[IDENTIFIER], write_only=True)
    identifier = serializers.CharField(max_length=254, write_only=True)
    user_type = serializers.CharField(max_length=50, required=False, write_only=True)
    password = PasswordField()
    access = serializers.CharField(read_only=True)
    refresh = serializers.CharField(read_only=True)

    default_error_messages = {"no_active_account": "No active account found with the given credentials"}

    def credentials(self, attrs):
        user_type = attrs.get("user_type")
        if user_type not in User.LOGIN_IDENTIFIER_FIELDS:
            raise serializers.ValidationError({"user_type": "Unsupported user type for identifier login."})
        return {"user_type": user_type, "identifier": attrs["identifier"]}

    def validate(self, attrs):
        user = authenticate(self.context.get("request"), password=attrs["password"], **self.credentials(attrs))
        if not api_settings.USER_AUTHENTICATION_RULE(user):
            raise exceptions.AuthenticationFailed(self.error_messages["no_active_account"], "no_active_account")

        refresh = refresh_token_for(user)
        user_logged_in.send(sender=user.__class__, request=self.context.get("request"), user=user)
        return {"access": str(refresh.access_token), "refresh": str(refresh)}


class UserTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = UserType
        fields = ["code", "name"]


class CurrentUserSerializer(serializers.ModelSerializer):
    display_name = serializers.CharField(source="profile.name", read_only=True)
    user_types = UserTypeSerializer(many=True, read_only=True)
    has_pending_policies = serializers.SerializerMethodField()
    permissions = serializers.SerializerMethodField()

    class Meta:
        model = User
        fields = [
            "id", "username", "email", "display_name", "user_types", "date_joined", "last_login", "has_pending_policies",
            "permissions", "is_superuser", "must_change_password",
        ]
        read_only_fields = fields

    def get_has_pending_policies(self, user) -> bool:
        return policy_gate_applies(user) and has_pending_policies(user)

    def get_permissions(self, user) -> list[str]:
        return engine.held_codes(user)


class PendingPolicySerializer(serializers.ModelSerializer):
    class Meta:
        model = Policy
        fields = ["id", "code", "title", "version", "content"]
        read_only_fields = fields


class PolicyAcceptSerializer(serializers.Serializer):
    policies = serializers.ListField(child=serializers.IntegerField(min_value=1), allow_empty=False)

    def validate_policies(self, ids):
        ids = list(dict.fromkeys(ids))
        current = {policy.pk: policy for policy in get_current_policies().filter(is_required=True, pk__in=ids)}
        unknown = [policy_id for policy_id in ids if policy_id not in current]
        if unknown:
            raise serializers.ValidationError(f"Not current required policies: {unknown}.")
        return [current[policy_id] for policy_id in ids]


class EmailCodeRequestSerializer(serializers.Serializer):
    email = serializers.EmailField(max_length=254)


class EmailCodeVerifySerializer(serializers.Serializer):
    email = serializers.EmailField(max_length=254, write_only=True)
    code = serializers.RegexField(r"^\d{6}$", write_only=True)
    access = serializers.CharField(read_only=True)
    refresh = serializers.CharField(read_only=True)


class LogoutSerializer(serializers.Serializer):
    refresh = serializers.CharField(write_only=True)


class PhoneCodeRequestSerializer(serializers.Serializer):
    phone = serializers.CharField(max_length=32)


class PhoneCodeVerifySerializer(serializers.Serializer):
    phone = serializers.CharField(max_length=32, write_only=True)
    code = serializers.RegexField(r"^\d{6}$", write_only=True)
    access = serializers.CharField(read_only=True)
    refresh = serializers.CharField(read_only=True)


class ManagedUserTypeSerializer(serializers.ModelSerializer):
    class Meta:
        model = UserType
        fields = ["id", "code", "name"]
        read_only_fields = fields


class ManagedUserSerializer(serializers.ModelSerializer):
    display_name = serializers.CharField(source="profile.name", read_only=True)
    first_name = serializers.CharField(source="profile.first_name", read_only=True)
    last_name = serializers.CharField(source="profile.last_name", read_only=True)
    user_types = ManagedUserTypeSerializer(many=True, read_only=True)

    class Meta:
        model = User
        fields = [
            "id", "username", "display_name", "first_name", "last_name", "email", "student_number", "employee_number",
            "user_types", "is_active", "is_staff", "is_superuser", "date_joined", "last_login",
            "last_seen", "last_device", "last_browser",
        ]
        read_only_fields = fields

    last_seen = serializers.DateTimeField(read_only=True, default=None)
    last_device = serializers.CharField(read_only=True, default="")
    last_browser = serializers.CharField(read_only=True, default="")


class UserCreateSerializer(serializers.Serializer):

    username = serializers.CharField(max_length=150)
    password = serializers.CharField(required=False, allow_blank=False, write_only=True, trim_whitespace=False,
                                     style={"input_type": "password"})
    email = serializers.EmailField(required=False, allow_blank=True, default="")
    first_name = serializers.CharField(required=False, allow_blank=True, default="", max_length=100)
    last_name = serializers.CharField(required=False, allow_blank=True, default="", max_length=100)
    display_name = serializers.CharField(required=False, allow_blank=True, default="", max_length=150)
    student_number = serializers.CharField(required=False, allow_blank=True, default="", max_length=32)
    employee_number = serializers.CharField(required=False, allow_blank=True, default="", max_length=32)
    user_types = serializers.ListField(child=serializers.SlugField(), allow_empty=False,
                                       error_messages={"empty": "اختر نوع مستخدم واحداً على الأقل."})
    phone = serializers.CharField(max_length=32, error_messages={"required": "رقم الموبايل مطلوب.", "blank": "رقم الموبايل مطلوب."})
    phone_country = serializers.IntegerField(required=False, allow_null=True)


class UserPasswordSerializer(serializers.Serializer):
    password = serializers.CharField(write_only=True, trim_whitespace=False, style={"input_type": "password"})


class PasswordBoundTokenRefreshSerializer(TokenRefreshSerializer):
    """التجديد يقبل فقط رمزاً يحمل بصمة كلمة المرور الحالية لصاحبه.

    رمز بلا بصمة (من قبل إضافتها) أو ببصمة قديمة (تغيّرت كلمة المرور) يُرفض بـ 401،
    فلا يصدر رموزاً جديدة وتنتهي الجلسة القديمة فعلاً.
    """

    def validate(self, attrs):
        token = self.token_class(attrs["refresh"])  # يرفض المنتهي والمزوّر والمدرج بالقائمة السوداء
        user = User.objects.filter(pk=token.payload.get(api_settings.USER_ID_CLAIM)).first()
        if user is None or not token_matches_password(token, user):
            raise InvalidToken("Refresh token no longer matches the account's password.")
        return super().validate(attrs)


class ChangeOwnPasswordSerializer(serializers.Serializer):
    current_password = serializers.CharField(write_only=True, trim_whitespace=False)
    new_password = serializers.CharField(write_only=True, trim_whitespace=False)
