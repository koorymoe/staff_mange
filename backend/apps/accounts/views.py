from django.conf import settings
from django.contrib.auth.signals import user_logged_in, user_logged_out
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db import transaction
from django.http import Http404
from drf_spectacular.utils import OpenApiResponse, extend_schema, inline_serializer
from rest_framework import serializers, status
from rest_framework.generics import GenericAPIView, ListAPIView, RetrieveAPIView
from rest_framework.permissions import AllowAny
from rest_framework.response import Response
from rest_framework.throttling import ScopedRateThrottle
from rest_framework_simplejwt.exceptions import TokenError
from rest_framework_simplejwt.settings import api_settings as jwt_settings
from rest_framework_simplejwt.tokens import RefreshToken
from rest_framework_simplejwt.views import TokenObtainPairView

from .tokens import refresh_token_for
from .models import Policy, PolicyAcceptance, User
from .serializers import (
    CurrentUserSerializer,
    EmailCodeRequestSerializer,
    EmailCodeVerifySerializer,
    LogoutSerializer,
    PendingPolicySerializer,
    PhoneCodeRequestSerializer,
    PhoneCodeVerifySerializer,
    PolicyAcceptSerializer,
)
from .services.email_login import CODE_TTL, RESEND_INTERVAL, EmailCodeError, request_code, verify_code
from .services import phone_login
from .throttling import LoginRateThrottle
from .services.policy import accept_policies, get_current_policies, get_pending_policies, has_pending_policies, policy_gate_applies

TOKENS = inline_serializer("Tokens", {"access": serializers.CharField(), "refresh": serializers.CharField()})
DETAIL = inline_serializer("ErrorDetail", {"detail": serializers.CharField()})
CODE_SENT = inline_serializer(
    "EmailCodeSent", {"expires_in": serializers.IntegerField(), "resend_in": serializers.IntegerField()}
)
CODE_REJECTED = inline_serializer(
    "EmailCodeRejected",
    {
        "code": serializers.ChoiceField(choices=["invalid_code", "too_many_attempts", "code_expired"]),
        "detail": serializers.CharField(),
    },
)
TOKEN_REJECTED = inline_serializer(
    "RefreshTokenRejected",
    {"code": serializers.ChoiceField(choices=["token_not_valid"]), "detail": serializers.CharField()},
)
VALIDATION_ERROR = OpenApiResponse(description="Invalid or missing fields.")
EMAIL_LOGIN_OFF = OpenApiResponse(description="Email sign-in is disabled (EMAIL_LOGIN_ENABLED is false).")
PHONE_LOGIN_OFF = OpenApiResponse(description="Phone sign-in is disabled (PHONE_LOGIN_ENABLED is false).")
THROTTLED = OpenApiResponse(DETAIL, description="Too many requests from this client.")
UNAUTHENTICATED = OpenApiResponse(DETAIL, description="Missing or invalid token.")
POLICIES_ACCEPTED = inline_serializer(
    "PoliciesAccepted",
    {"accepted": serializers.ListField(child=serializers.IntegerField()), "has_pending_policies": serializers.BooleanField()},
)


@extend_schema(
    summary="Sign in with a user-type identifier",
    description="Student number for `student`, employee number for `employee`. "
    "The account must hold the chosen user type. Email + password is not accepted.",
    responses={
        200: TOKENS,
        400: VALIDATION_ERROR,
        401: OpenApiResponse(DETAIL, description="Wrong credentials or inactive account; the same answer for both."),
        429: THROTTLED,
    },
)
class TokenObtainView(TokenObtainPairView):
    throttle_classes = (LoginRateThrottle,)
    throttle_scope = "login"


class _SignOutRefreshToken(RefreshToken):
    def check_blacklist(self):
        pass


@extend_schema(
    summary="Sign out",
    description="Revokes the given refresh token so it can no longer issue access tokens; the access token "
    "already issued stays valid until it expires. Signing out twice with the same token is answered the same "
    "way and recorded once.",
    request=LogoutSerializer,
    responses={
        204: OpenApiResponse(description="Signed out, or the token was already revoked."),
        400: OpenApiResponse(TOKEN_REJECTED, description="Missing, malformed, expired or non-refresh token."),
    },
)
class LogoutView(GenericAPIView):
    authentication_classes = ()
    permission_classes = (AllowAny,)
    serializer_class = LogoutSerializer

    def post(self, request):
        serializer = self.get_serializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        try:
            refresh = _SignOutRefreshToken(serializer.validated_data["refresh"])
        except TokenError:
            return Response(
                {"code": "token_not_valid", "detail": "Invalid or expired refresh token."},
                status=status.HTTP_400_BAD_REQUEST,
            )

        with transaction.atomic():
            _, revoked_now = refresh.blacklist()
            user = User.objects.filter(pk=refresh.payload.get(jwt_settings.USER_ID_CLAIM)).first()
            if revoked_now and user is not None:
                user_logged_out.send(sender=user.__class__, request=request, user=user)
        return Response(status=status.HTTP_204_NO_CONTENT)


@extend_schema(
    summary="Current account",
    description="The signed-in account with all of its user types, ordered by name. "
    "`has_pending_policies` is true while a current required policy is not accepted (never for superusers).",
    responses={200: CurrentUserSerializer, 401: UNAUTHENTICATED},
)
class CurrentUserView(RetrieveAPIView):
    serializer_class = CurrentUserSerializer

    def get_object(self):
        return User.objects.select_related("profile").prefetch_related("user_types").get(pk=self.request.user.pk)


class EmailCodeView(GenericAPIView):
    authentication_classes = ()
    permission_classes = (AllowAny,)
    throttle_classes = (ScopedRateThrottle,)
    throttle_scope = "email_code"
    enabled_setting = "EMAIL_LOGIN_ENABLED"

    def initial(self, request, *args, **kwargs):
        if not getattr(settings, self.enabled_setting):
            raise Http404
        super().initial(request, *args, **kwargs)

    def get_authenticate_header(self, request):
        return 'Bearer realm="api"'


@extend_schema(
    summary="Request an email sign-in code",
    description="Sends a 6-digit code valid for 5 minutes. The answer is the same whether or not "
    "the email belongs to an account; repeated requests inside the resend interval are ignored.",
    responses={202: CODE_SENT, 400: VALIDATION_ERROR, 404: EMAIL_LOGIN_OFF, 429: THROTTLED},
)
class EmailCodeRequestView(EmailCodeView):
    serializer_class = EmailCodeRequestSerializer

    def post(self, request):
        serializer = self.get_serializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        request_code(serializer.validated_data["email"])
        return Response(
            {"expires_in": int(CODE_TTL.total_seconds()), "resend_in": int(RESEND_INTERVAL.total_seconds())},
            status=status.HTTP_202_ACCEPTED,
        )


@extend_schema(
    summary="Sign in with an email code",
    description="Exchanges a valid code for tokens; each code works once.",
    responses={
        200: TOKENS,
        400: VALIDATION_ERROR,
        401: OpenApiResponse(CODE_REJECTED, description="Wrong, expired, used or locked code."),
        404: EMAIL_LOGIN_OFF,
        429: THROTTLED,
    },
)
class EmailCodeVerifyView(EmailCodeView):
    serializer_class = EmailCodeVerifySerializer

    def post(self, request):
        serializer = self.get_serializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        try:
            user = verify_code(serializer.validated_data["email"], serializer.validated_data["code"])
        except EmailCodeError as error:
            return Response(
                {"code": error.code, "detail": "Invalid or expired sign-in code."},
                status=status.HTTP_401_UNAUTHORIZED,
                headers={"WWW-Authenticate": self.get_authenticate_header(request)},
            )
        refresh = refresh_token_for(user)
        user_logged_in.send(sender=user.__class__, request=request, user=user)
        return Response({"access": str(refresh.access_token), "refresh": str(refresh)})


class PhoneCodeView(EmailCodeView):
    throttle_scope = "phone_code"
    enabled_setting = "PHONE_LOGIN_ENABLED"


@extend_schema(
    summary="Request a phone sign-in code",
    description="Sends a 6-digit code by SMS, valid for 5 minutes, to a verified number only. The answer is the same "
    "whether or not the number belongs to an account; repeated requests inside the resend interval are ignored.",
    responses={202: CODE_SENT, 400: VALIDATION_ERROR, 404: PHONE_LOGIN_OFF, 429: THROTTLED},
)
class PhoneCodeRequestView(PhoneCodeView):
    serializer_class = PhoneCodeRequestSerializer

    def post(self, request):
        serializer = self.get_serializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        try:
            phone_login.request_code(serializer.validated_data["phone"])
        except DjangoValidationError as error:
            raise serializers.ValidationError({"phone": error.messages}) from error
        return Response(
            {"expires_in": int(CODE_TTL.total_seconds()), "resend_in": int(RESEND_INTERVAL.total_seconds())},
            status=status.HTTP_202_ACCEPTED,
        )


@extend_schema(
    summary="Sign in with a phone code",
    description="Exchanges a valid SMS code for tokens; each code works once.",
    responses={
        200: TOKENS,
        400: VALIDATION_ERROR,
        401: OpenApiResponse(CODE_REJECTED, description="Wrong, expired, used or locked code."),
        404: PHONE_LOGIN_OFF,
        429: THROTTLED,
    },
)
class PhoneCodeVerifyView(PhoneCodeView):
    serializer_class = PhoneCodeVerifySerializer

    def post(self, request):
        serializer = self.get_serializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        try:
            user = phone_login.verify_code(serializer.validated_data["phone"], serializer.validated_data["code"])
        except DjangoValidationError as error:
            raise serializers.ValidationError({"phone": error.messages}) from error
        except EmailCodeError as error:
            return Response(
                {"code": error.code, "detail": "Invalid or expired sign-in code."},
                status=status.HTTP_401_UNAUTHORIZED,
                headers={"WWW-Authenticate": self.get_authenticate_header(request)},
            )
        refresh = refresh_token_for(user)
        user_logged_in.send(sender=user.__class__, request=request, user=user)
        return Response({"access": str(refresh.access_token), "refresh": str(refresh)})


@extend_schema(
    summary="Pending policies",
    description="Current required policy versions the signed-in account has not accepted. Empty for superusers.",
    responses={200: PendingPolicySerializer(many=True), 401: UNAUTHENTICATED},
)
class PendingPoliciesView(ListAPIView):
    serializer_class = PendingPolicySerializer
    pagination_class = None

    def get_queryset(self):
        user = self.request.user
        if not policy_gate_applies(user):
            return Policy.objects.none()
        return get_pending_policies(user).order_by("code")


@extend_schema(
    summary="My current policies",
    description="Current published policies with the date the signed-in account accepted each (null if not yet).",
    responses={200: inline_serializer("MyPolicy", {
        "id": serializers.IntegerField(), "code": serializers.CharField(), "title": serializers.CharField(),
        "version": serializers.IntegerField(), "content": serializers.CharField(),
        "accepted_at": serializers.DateTimeField(allow_null=True),
    }, many=True), 401: UNAUTHENTICATED},
)
class MyPoliciesView(GenericAPIView):
    """السياسات النافذة للقراءة، وجنب كل وحدة تاريخ موافقة الحساب عليها."""

    def get(self, request):
        policies = list(get_current_policies().order_by("code"))
        accepted = dict(PolicyAcceptance.objects.filter(user=request.user, policy__in=policies)
                        .values_list("policy_id", "accepted_at"))
        return Response([
            {"id": p.pk, "code": p.code, "title": p.title, "version": p.version, "content": p.content,
             "accepted_at": accepted.get(p.pk)}
            for p in policies
        ])


@extend_schema(
    summary="Accept policies",
    description="Accepts the given current required policy versions together: either all are recorded or none.",
    request=PolicyAcceptSerializer,
    responses={
        200: POLICIES_ACCEPTED,
        400: OpenApiResponse(description="Empty list, or an id that is not a current required policy."),
        401: UNAUTHENTICATED,
    },
)
class AcceptPoliciesView(GenericAPIView):
    serializer_class = PolicyAcceptSerializer

    def post(self, request):
        serializer = self.get_serializer(data=request.data)
        serializer.is_valid(raise_exception=True)
        policies = serializer.validated_data["policies"]
        try:
            accept_policies(request.user, policies)
        except DjangoValidationError as error:
            return Response({"policies": error.messages}, status=status.HTTP_400_BAD_REQUEST)
        return Response(
            {
                "accepted": [policy.pk for policy in policies],
                "has_pending_policies": policy_gate_applies(request.user) and has_pending_policies(request.user),
            }
        )


class ChangeOwnPasswordView(GenericAPIView):
    """POST {current_password, new_password}: يغيّر صاحب الحساب كلمة مروره، ويعيد رموز دخول جديدة
    (القديمة تسقط لأنها مربوطة بكلمة المرور السابقة)."""

    def get_serializer_class(self):
        from .serializers import ChangeOwnPasswordSerializer

        return ChangeOwnPasswordSerializer

    def post(self, request):
        from django.core.exceptions import ValidationError as DjangoValidationError
        from rest_framework.exceptions import ValidationError as ApiValidationError

        from .services.management import change_own_password
        from .tokens import refresh_token_for

        data = self.get_serializer(data=request.data)
        data.is_valid(raise_exception=True)
        try:
            user = change_own_password(user=request.user, request=request._request, **data.validated_data)
        except DjangoValidationError as error:
            raise ApiValidationError(error.message_dict if hasattr(error, "error_dict") else {"new_password": error.messages}) from error
        refresh = refresh_token_for(user)
        return Response({"access": str(refresh.access_token), "refresh": str(refresh)})
