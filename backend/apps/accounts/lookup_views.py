from django.core.exceptions import PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from django.db import IntegrityError, transaction
from django.db.models import Count, ProtectedError, Q
from rest_framework import serializers, status, viewsets
from rest_framework.decorators import action
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.permissions import IsAuthenticated
from rest_framework.response import Response
from rest_framework.views import APIView

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .models import Extension, PhoneCountry, PhoneNumber, PhoneOperator, PhonePrefix, User, UserType
from .services import phone as phones
from .services.management import visible_users

VIEW_SETTINGS = "accounts.view_settings"
MANAGE_SETTINGS = "accounts.manage_settings"
CHANGE_PHONE = "accounts.change_phone"
MANAGER_ONLY = "إعدادات الحسابات لمدير النظام أو لمن يملك صلاحيتها."
PHONE_EDIT_ONLY = "تعديل رقم الهاتف لمن يملك صلاحيته."


# --- مدير النظام دائماً، ومن يملك الصلاحية: العرض بـ view_settings أو manage_settings، والتعديل بـ manage_settings ---

def _require_manager(actor, write=False):
    if not (actor and actor.is_authenticated and actor.is_active):
        raise PermissionDenied(MANAGER_ONLY)
    if actor.is_superuser:
        return
    from apps.authorization import engine

    held = set(engine.held_codes(actor))
    wanted = {MANAGE_SETTINGS} if write else {VIEW_SETTINGS, MANAGE_SETTINGS}
    if not held & wanted:
        raise PermissionDenied(MANAGER_ONLY)


def _require_phone_edit(actor):
    # صلاحية مستقلة لتعديل أرقام الهاتف؛ يكفيها وحدها، وتشملها إدارة الحسابات العريضة.
    if not (actor and actor.is_authenticated and actor.is_active):
        raise PermissionDenied(PHONE_EDIT_ONLY)
    if actor.is_superuser:
        return
    from apps.authorization import engine

    if not set(engine.held_codes(actor)) & {CHANGE_PHONE, MANAGE_SETTINGS}:
        raise PermissionDenied(PHONE_EDIT_ONLY)


def _invalid(error):
    return ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages})


def _snap(item, fields):
    return {field: (getattr(item, f"{field}_id") if hasattr(item, f"{field}_id") else getattr(item, field)) for field in fields}


# --- جدول مرجعي عام: عرض وإضافة وتعديل وحذف، والحذف يُرفض إن كان مستخدماً ---

class LookupViewSet(viewsets.ModelViewSet):
    pagination_class = None
    audit_fields = ()

    def initial(self, request, *args, **kwargs):
        super().initial(request, *args, **kwargs)
        _require_manager(request.user, write=request.method not in ("GET", "HEAD", "OPTIONS"))

    def _save(self, serializer, created):
        before = {} if created else _snap(serializer.instance, self.audit_fields)
        try:
            with transaction.atomic():
                item = serializer.save()
                item.full_clean()
                item.save()
        except DjangoValidationError as error:
            raise _invalid(error)
        except IntegrityError:
            raise ValidationError({"detail": ["القيمة مكررة أو تتعارض مع سجل آخر."]})
        after = _snap(item, self.audit_fields)
        record_event(AuditLog.Action.CREATE if created else AuditLog.Action.UPDATE, actor=self.request.user, target=item,
                     request=self.request, changes={"event": "lookup_saved", "table": item._meta.model_name,
                                                    "changed": {k: {"old": before.get(k), "new": v} for k, v in after.items()
                                                                if before.get(k) != v}})

    def perform_create(self, serializer):
        self._save(serializer, True)

    def perform_update(self, serializer):
        self._save(serializer, False)

    def perform_destroy(self, instance):
        snapshot = _snap(instance, self.audit_fields)
        try:
            with transaction.atomic():
                record_event(AuditLog.Action.DELETE, actor=self.request.user, target=instance, request=self.request,
                             changes={"event": "lookup_deleted", "table": instance._meta.model_name, "was": snapshot})
                instance.delete()
        except ProtectedError:
            raise ValidationError({"detail": ["لا يمكن حذفه لأنه مستخدم في سجلات أخرى؛ عطّله بدلاً من ذلك."]})


class UserTypeLookupSerializer(serializers.ModelSerializer):
    users_count = serializers.IntegerField(read_only=True)

    class Meta:
        model = UserType
        fields = ["id", "code", "name", "description", "is_active", "users_count"]


class PhoneCountrySerializer(serializers.ModelSerializer):
    class Meta:
        model = PhoneCountry
        fields = ["id", "code", "name", "calling_code", "trunk_prefix", "min_length", "max_length", "require_known_prefix",
                  "is_default", "is_active"]


class PhoneOperatorSerializer(serializers.ModelSerializer):
    country_name = serializers.CharField(source="country.name", read_only=True)

    class Meta:
        model = PhoneOperator
        fields = ["id", "country", "country_name", "code", "name", "is_active"]


class PhonePrefixSerializer(serializers.ModelSerializer):
    operator_name = serializers.CharField(source="operator.name", read_only=True)
    country_name = serializers.CharField(source="country.name", read_only=True)

    class Meta:
        model = PhonePrefix
        fields = ["id", "country", "country_name", "operator", "operator_name", "prefix", "is_active", "notes"]


class ExtensionSerializer(serializers.ModelSerializer):
    class Meta:
        model = Extension
        fields = ["id", "extension_number", "name", "sort_order", "notes", "is_active"]


class UserTypeLookupViewSet(LookupViewSet):
    serializer_class = UserTypeLookupSerializer
    audit_fields = ("code", "name", "description", "is_active")

    def get_queryset(self):
        return UserType.objects.annotate(users_count=Count("assignments")).order_by("name")


class PhoneCountryViewSet(LookupViewSet):
    serializer_class = PhoneCountrySerializer
    queryset = PhoneCountry.objects.order_by("-is_default", "name")
    audit_fields = ("code", "name", "calling_code", "trunk_prefix", "min_length", "max_length", "require_known_prefix",
                    "is_default", "is_active")

    def _save(self, serializer, created):
        if serializer.validated_data.get("is_default"):
            PhoneCountry.objects.exclude(pk=getattr(serializer.instance, "pk", None)).filter(is_default=True).update(is_default=False)
        super()._save(serializer, created)


class PhoneOperatorViewSet(LookupViewSet):
    serializer_class = PhoneOperatorSerializer
    queryset = PhoneOperator.objects.select_related("country").order_by("country__name", "name")
    audit_fields = ("country", "code", "name", "is_active")


class PhonePrefixViewSet(LookupViewSet):
    serializer_class = PhonePrefixSerializer
    queryset = PhonePrefix.objects.select_related("country", "operator").order_by("country__name", "prefix")
    audit_fields = ("country", "operator", "prefix", "is_active", "notes")


class ExtensionViewSet(LookupViewSet):
    serializer_class = ExtensionSerializer
    queryset = Extension.objects.order_by("sort_order", "extension_number")
    audit_fields = ("extension_number", "name", "sort_order", "notes", "is_active")



# --- دليل التحويلات: لكل مستخدم مسجّل، المخصصة والفعّالة فقط ---

class ExtensionDirectoryView(APIView):
    permission_classes = [IsAuthenticated]

    def get(self, request):
        rows = Extension.objects.filter(is_active=True).exclude(name="").order_by("sort_order", "extension_number")
        return Response([{"id": row.pk, "number": row.extension_number, "name": row.name, "notes": row.notes} for row in rows])


# --- أرقام هواتف المستخدمين: إضافة، تعيين أساسي، تعطيل؛ لا حذف نهائي ---

class UserPhoneSerializer(serializers.ModelSerializer):
    country_name = serializers.CharField(source="country.name", read_only=True)
    operator_name = serializers.CharField(source="operator.name", read_only=True, default="")

    class Meta:
        model = PhoneNumber
        fields = ["id", "number", "normalized_number", "country", "country_name", "operator_name", "is_primary", "is_active",
                  "is_verified", "created_at"]


class UserPhoneInputSerializer(serializers.Serializer):
    number = serializers.CharField(max_length=32)
    country = serializers.PrimaryKeyRelatedField(queryset=PhoneCountry.objects.filter(is_active=True), required=False, allow_null=True)
    make_primary = serializers.BooleanField(required=False, default=False)


class UserPhoneViewSet(viewsets.ViewSet):
    def initial(self, request, *args, **kwargs):
        super().initial(request, *args, **kwargs)
        if getattr(self, "action", None) == "partial_update":
            _require_phone_edit(request.user)
        else:
            _require_manager(request.user, write=request.method not in ("GET", "HEAD", "OPTIONS"))

    def _user(self, user_id):
        user = visible_users(self.request.user, User.objects.all()).filter(pk=user_id).first()
        if user is None:
            raise NotFound("لا يوجد حساب بهذا المعرّف.")
        return user

    def list(self, request, user_id=None):
        user = self._user(user_id)
        rows = PhoneNumber.objects.filter(user=user).select_related("country", "operator")
        return Response(UserPhoneSerializer(rows, many=True).data)

    def create(self, request, user_id=None):
        user = self._user(user_id)
        data = UserPhoneInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        try:
            phone = phones.add_phone_number(user, data.validated_data["number"], country=data.validated_data.get("country"),
                                            make_primary=data.validated_data["make_primary"])
        except DjangoValidationError as error:
            raise _invalid(error)
        record_event(AuditLog.Action.CREATE, actor=request.user, target=phone, request=request,
                     changes={"event": "phone_added", "user": user.pk, "primary": phone.is_primary})
        return Response(UserPhoneSerializer(phone).data, status=status.HTTP_201_CREATED)

    def _phone(self, user_id, pk):
        phone = PhoneNumber.objects.filter(user=self._user(user_id), pk=pk).select_related("user").first()
        if phone is None:
            raise NotFound("الرقم غير موجود لهذا الحساب.")
        return phone

    def partial_update(self, request, user_id=None, pk=None):
        phone = self._phone(user_id, pk)
        data = UserPhoneInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        before = phone.normalized_number
        try:
            phone = phones.edit_phone_number(phone, data.validated_data["number"], country=data.validated_data.get("country"))
        except DjangoValidationError as error:
            raise _invalid(error)
        record_event(AuditLog.Action.UPDATE, actor=request.user, target=phone, request=request,
                     changes={"event": "phone_edited", "user": phone.user_id,
                              "number": {"old": before, "new": phone.normalized_number}})
        return Response(UserPhoneSerializer(phone).data)

    @action(detail=True, methods=["post"])
    def primary(self, request, user_id=None, pk=None):
        phone = self._phone(user_id, pk)
        try:
            phones.set_primary_phone(phone)
        except DjangoValidationError as error:
            raise _invalid(error)
        record_event(AuditLog.Action.UPDATE, actor=request.user, target=phone, request=request,
                     changes={"event": "phone_primary", "user": phone.user_id})
        return Response(UserPhoneSerializer(phone).data)

    @action(detail=True, methods=["post"])
    def deactivate(self, request, user_id=None, pk=None):
        phone = phones.deactivate_phone(self._phone(user_id, pk))
        record_event(AuditLog.Action.SOFT_DELETE, actor=request.user, target=phone, request=request,
                     changes={"event": "phone_deactivated", "user": phone.user_id})
        return Response(UserPhoneSerializer(phone).data)


# --- قائمة خفيفة للدول المفعّلة: لاختيار بادئة الدولة عند إضافة مستخدم ---

class ActivePhoneCountryViewSet(viewsets.ReadOnlyModelViewSet):
    serializer_class = PhoneCountrySerializer
    pagination_class = None

    def get_queryset(self):
        return PhoneCountry.objects.filter(is_active=True).order_by("-is_default", "name")


__all__ = [
    "ActivePhoneCountryViewSet", "ExtensionDirectoryView", "ExtensionViewSet", "PhoneCountryViewSet", "PhoneOperatorViewSet", "PhonePrefixViewSet",
    "UserPhoneViewSet", "UserTypeLookupViewSet", "DjangoPermissionDenied", "Q",
]
