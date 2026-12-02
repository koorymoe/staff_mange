from django import forms
from django.contrib import admin
from django.contrib.admin.options import csrf_protect_m, messages
from django.contrib.admin.utils import unquote
from django.core.exceptions import PermissionDenied, ValidationError
from django.db import router, transaction
from django.db.models import Count, F, OuterRef, Q, Subquery
from django.http import HttpResponseRedirect
from django.urls import reverse
from django.utils import timezone
from django.contrib.auth.admin import GroupAdmin, UserAdmin
from django.contrib.auth.forms import AdminUserCreationForm, UserChangeForm
from django.contrib.auth.models import Group
from rest_framework_simplejwt.token_blacklist.models import BlacklistedToken, OutstandingToken

from .models import (
    Extension,
    PhoneCountry,
    PhoneNumber,
    PhoneOperator,
    PhonePrefix,
    Policy,
    PolicyAcceptance,
    User,
    UserType,
)
from apps.audit.models import AuditLog
from apps.profile.models import Profile
from apps.audit.services import record_event

from .services.account import deactivate_account
from .services.phone import deactivate_phone, ensure_primary_phone, set_primary_phone, validate_new_phone_number
from .services.policy import create_next_draft, create_policy_draft, publish_draft, set_policy_active
from .services.privileges import (
    FLAGS,
    IDENTITY_FIELDS,
    OWNER_OR_SUPERUSER_FIELDS,
    RELATIONS,
    check_flag_change,
    PASSWORD,
    CredentialsRefused,
    credentials_refused,
    lock_credentials,
    may_change_privileges,
    may_manage_credentials,
    privilege_refusal,
    set_account_flags,
    set_account_relations,
)

TIMESTAMPS = ("created_at", "updated_at")


def _active_superuser(user):
    return user.is_active and user.is_superuser


def user_types_field():
    return forms.ModelMultipleChoiceField(
        queryset=UserType.objects.filter(is_active=True),
        required=False,
        widget=forms.CheckboxSelectMultiple,
        label="أنواع المستخدم",
    )


class AccountCreationForm(AdminUserCreationForm):
    types = user_types_field()

    class Meta(AdminUserCreationForm.Meta):
        model = User
        fields = ("username", "email")


class AccountChangeForm(UserChangeForm):
    types = user_types_field()
    privilege_actor = None
    privilege_request = None

    class Meta(UserChangeForm.Meta):
        model = User

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        if self.instance.pk and "types" in self.fields:
            held = Q(users=self.instance)
            self.fields["types"].queryset = UserType.objects.filter(Q(is_active=True) | held).distinct()
            self.fields["types"].initial = self.instance.user_types.all()

    def clean(self):
        cleaned_data = super().clean()
        changed = [name for name in (*FLAGS, *RELATIONS) if name in self.changed_data]
        if changed and self.instance.pk:
            try:
                refusal = privilege_refusal(self.privilege_actor, self.instance)
                if refusal:
                    raise PermissionDenied(refusal)
                check_flag_change(
                    self.privilege_actor, self.instance, {name: cleaned_data.get(name) for name in FLAGS if name in changed}
                )
            except PermissionDenied as error:
                raise ValidationError(str(error)) from error
        identity = [name for name in IDENTITY_FIELDS if name in self.changed_data]
        if identity and self.instance.pk:
            refused = credentials_refused(self.privilege_actor, self.instance, identity)
            if refused:
                refused.record(self.privilege_actor, self.privilege_request)
                raise ValidationError(str(refused))
        return cleaned_data


class ProfileInline(admin.StackedInline):
    model = Profile
    fk_name = "user"
    can_delete = False
    fields = ("first_name", "middle_name", "last_name", "display_name")


@admin.register(User)
class AccountAdmin(UserAdmin):
    form = AccountChangeForm
    add_form = AccountCreationForm
    inlines = [ProfileInline]
    list_display = ("username", "email", "types", "is_active", "is_staff", "date_joined", "last_login")
    list_filter = ("is_active", "user_types", "is_staff", "is_superuser", "groups")
    search_fields = (
        "username",
        "email",
        "student_number",
        "employee_number",
        "profile__first_name",
        "profile__last_name",
        "profile__display_name",
    )
    ordering = ("username",)
    readonly_fields = ("email_verified", "last_login", "date_joined", *TIMESTAMPS)
    fieldsets = (
        (None, {"fields": ("username", "password", "email", "email_verified", "types")}),
        ("معرّفات الدخول", {"fields": ("student_number", "employee_number")}),
        ("الصلاحيات", {"fields": ("is_active", "is_staff", "is_superuser", "groups", "user_permissions")}),
        ("التواريخ", {"fields": ("last_login", "date_joined", *TIMESTAMPS)}),
    )
    add_fieldsets = (
        (None, {"classes": ("wide",), "fields": ("username", "email", "types", "usable_password", "password1", "password2")}),
    )
    actions = ["deactivate_selected"]

    def get_inlines(self, request, obj):
        return self.inlines if obj else []

    def get_form(self, request, obj=None, **kwargs):
        form = super().get_form(request, obj, **kwargs)
        return type(form.__name__, (form,), {"privilege_actor": request.user, "privilege_request": request})

    @csrf_protect_m
    def changeform_view(self, request, object_id=None, form_url="", extra_context=None):
        try:
            return super().changeform_view(request, object_id, form_url, extra_context)
        except CredentialsRefused as refused:
            refused.record(request.user, request)
            raise

    def get_readonly_fields(self, request, obj=None):
        fields = super().get_readonly_fields(request, obj)
        if obj is not None and not may_change_privileges(request.user, obj):
            fields = (*fields, *FLAGS, *RELATIONS)
        if obj is not None and not may_manage_credentials(request.user, obj):
            fields = (*fields, *IDENTITY_FIELDS)
        else:
            if obj is not None and not may_manage_credentials(request.user, obj, OWNER_OR_SUPERUSER_FIELDS):
                fields = (*fields, *OWNER_OR_SUPERUSER_FIELDS)
            if obj is not None and not may_manage_credentials(request.user, obj, ("username",)):
                fields = (*fields, "username", "student_number", "employee_number")
            if obj is not None and not may_manage_credentials(request.user, obj, ("types",)):
                fields = (*fields, "types")
        return fields

    def has_change_permission(self, request, obj=None):
        if obj is not None and obj.is_superuser and not _active_superuser(request.user):
            return False
        return super().has_change_permission(request, obj)

    def save_model(self, request, obj, form, change):
        if not change:
            super().save_model(request, obj, form, change)
            return
        flags = {name: getattr(obj, name) for name in FLAGS if name in form.changed_data}
        concrete = {field.name for field in obj._meta.concrete_fields}
        fields = [name for name in form.changed_data if name in concrete and name not in FLAGS]
        identity = [name for name in IDENTITY_FIELDS if name in form.changed_data]
        if identity:
            lock_credentials(request.user, obj, identity)
        if fields:
            obj.save(update_fields=[*fields, "updated_at"])
        if flags:
            set_account_flags(actor=request.user, user=obj, request=request, **flags)

    def get_queryset(self, request):
        return super().get_queryset(request).prefetch_related("user_types")

    @admin.display(description="أنواع المستخدم")
    def types(self, obj):
        return "، ".join(user_type.name for user_type in obj.user_types.all())

    def save_related(self, request, form, formsets, change):
        relations = {}
        for name in RELATIONS:
            if name in form.cleaned_data:
                value = form.cleaned_data.pop(name)
                if name in form.changed_data:
                    relations[name] = value
        super().save_related(request, form, formsets, change)
        if "types" in form.cleaned_data:
            form.instance.user_types.set(form.cleaned_data["types"])
        if relations:
            set_account_relations(actor=request.user, user=form.instance, request=request, **relations)

    def user_change_password(self, request, id, form_url=""):
        try:
            with transaction.atomic(using=router.db_for_write(self.model)):
                target = self.get_object(request, unquote(id))
                if target is not None:
                    lock_credentials(request.user, target, (PASSWORD,))
                return super().user_change_password(request, id, form_url)
        except CredentialsRefused as refused:
            refused.record(request.user, request)
            raise

    def log_change(self, request, obj, message):
        entry = super().log_change(request, obj, message)
        match = request.resolver_match
        if match is not None and match.url_name == "auth_user_password_change":
            record_event(
                AuditLog.Action.UPDATE, actor=request.user, target=obj, request=request,
                changes={"event": "password_set" if obj.has_usable_password() else "password_disabled"},
            )
        return entry

    def has_delete_permission(self, request, obj=None):
        return False

    @admin.action(description="تعطيل الحسابات المحددة", permissions=["change"])
    def deactivate_selected(self, request, queryset):
        done = 0
        for user in queryset:
            try:
                deactivate_account(user, actor=request.user, request=request)
            except PermissionDenied as error:
                self.message_user(request, f"{user}: {error}", messages.ERROR)
            else:
                done += 1
        if done:
            self.message_user(request, f"تم تعطيل {done} حساب.", messages.SUCCESS)


if admin.site.is_registered(Group):
    admin.site.unregister(Group)


def _permission_codes(group):
    rows = group.permissions.values_list("content_type__app_label", "codename")
    return sorted(f"{app_label}.{codename}" for app_label, codename in rows)


@admin.register(Group)
class AccessGroupAdmin(GroupAdmin):
    def has_module_permission(self, request):
        return _active_superuser(request.user)

    def has_view_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def has_add_permission(self, request):
        return _active_superuser(request.user)

    def has_change_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def has_delete_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def save_related(self, request, form, formsets, change):
        before = _permission_codes(form.instance) if change else []
        super().save_related(request, form, formsets, change)
        after = _permission_codes(form.instance)
        if not change or before != after:
            record_event(
                AuditLog.Action.UPDATE if change else AuditLog.Action.CREATE,
                actor=request.user, target=form.instance, request=request,
                changes={"name": form.instance.name, "permissions": {"old": before, "new": after}},
            )

    def delete_model(self, request, obj):
        record_event(
            AuditLog.Action.DELETE, actor=request.user, target=obj, request=request,
            changes={"name": obj.name, "permissions": _permission_codes(obj)},
        )
        super().delete_model(request, obj)

    def delete_queryset(self, request, queryset):
        for group in queryset:
            self.delete_model(request, group)


@admin.register(UserType)
class UserTypeAdmin(admin.ModelAdmin):
    list_display = ("name", "code", "is_active")
    list_filter = ("is_active",)
    search_fields = ("name", "code")

    def get_readonly_fields(self, request, obj=None):
        return ("code", *TIMESTAMPS) if obj else TIMESTAMPS


POLICY_STATUSES = {"draft": "مسودة", "current": "حالية", "superseded": "سابقة", "inactive": "موقوفة"}


def policy_status(policy):
    if not policy.is_active:
        return "inactive"
    if policy.published_at is None:
        return "draft"
    return "current" if policy.version == policy.current_version else "superseded"


class PolicyStatusFilter(admin.SimpleListFilter):
    title = "الحالة"
    parameter_name = "status"

    def lookups(self, request, model_admin):
        return list(POLICY_STATUSES.items())

    def queryset(self, request, queryset):
        published = queryset.filter(is_active=True, published_at__isnull=False)
        return {
            "draft": queryset.filter(is_active=True, published_at__isnull=True),
            "current": published.filter(version=F("current_version")),
            "superseded": published.exclude(version=F("current_version")),
            "inactive": queryset.filter(is_active=False),
        }.get(self.value(), queryset)


class PolicyAddForm(forms.ModelForm):
    class Meta:
        model = Policy
        fields = ("code", "title", "content", "is_required")

    def clean_code(self):
        code = self.cleaned_data["code"]
        if Policy.objects.filter(code=code).exists():
            raise forms.ValidationError("توجد سياسة بهذا الرمز؛ استخدم «إنشاء نسخة جديدة».")
        return code


@admin.register(Policy)
class PolicyAdmin(admin.ModelAdmin):
    add_form = PolicyAddForm
    list_display = ("title", "code", "version", "status", "is_required", "is_active", "published_at", "acceptance_count")
    list_filter = (PolicyStatusFilter, "is_required", "is_active")
    search_fields = ("code", "title")
    actions = ["create_new_version", "publish", "stop_policy", "reactivate_policy"]
    change_fields = (
        "code", "version", "status", "title", "content", "is_required", "is_active", "published_at", "acceptance_count",
        *TIMESTAMPS,
    )

    def get_queryset(self, request):
        current = Policy.objects.filter(
            code=OuterRef("code"), is_active=True, published_at__isnull=False, published_at__lte=timezone.now()
        ).order_by("-version").values("version")[:1]
        return super().get_queryset(request).annotate(
            current_version=Subquery(current), acceptance_total=Count("acceptances")
        )

    def get_form(self, request, obj=None, **kwargs):
        if obj is None:
            kwargs["form"] = self.add_form
        return super().get_form(request, obj, **kwargs)

    def get_fields(self, request, obj=None):
        return self.add_form.Meta.fields if obj is None else self.change_fields

    def get_readonly_fields(self, request, obj=None):
        if obj is None:
            return ()
        always = ("code", "version", "status", "is_active", "published_at", "acceptance_count", *TIMESTAMPS)
        return always if obj.published_at is None else (*always, "title", "content", "is_required")

    def save_model(self, request, obj, form, change):
        if change:
            super().save_model(request, obj, form, change)
            return
        created = create_policy_draft(
            code=obj.code, title=obj.title, content=obj.content, is_required=obj.is_required
        )
        obj.pk, obj.version, obj._state.adding = created.pk, created.version, False

    def has_delete_permission(self, request, obj=None):
        if obj is None:
            return super().has_delete_permission(request)
        return obj.published_at is None and not obj.acceptances.exists() and super().has_delete_permission(request, obj)

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions

    @admin.display(description="الحالة")
    def status(self, obj):
        return POLICY_STATUSES[policy_status(obj)]

    @admin.display(description="عدد الموافقات", ordering="acceptance_total")
    def acceptance_count(self, obj):
        return obj.acceptance_total

    def run_for_each(self, request, policies, operation, success):
        done = 0
        for policy in policies:
            try:
                operation(policy)
                done += 1
            except ValidationError as error:
                self.message_user(request, f"{policy}: {error.messages[0]}", messages.ERROR)
        if done:
            self.message_user(request, success.format(count=done), messages.SUCCESS)

    @admin.action(description="إنشاء نسخة جديدة", permissions=["change"])
    def create_new_version(self, request, queryset):
        codes = sorted(set(queryset.values_list("code", flat=True)))
        created = []

        def create(code):
            created.append(create_next_draft(code))

        self.run_for_each(request, codes, create, "أُنشئت {count} نسخة جديدة كمسودة.")
        if len(created) == 1:
            return HttpResponseRedirect(reverse("admin:accounts_policy_change", args=[created[0].pk]))

    @admin.action(description="نشر", permissions=["change"])
    def publish(self, request, queryset):
        self.run_for_each(request, queryset.order_by("code", "version"), publish_draft, "نُشرت {count} نسخة.")

    @admin.action(description="إيقاف السياسة", permissions=["change"])
    def stop_policy(self, request, queryset):
        codes = sorted(set(queryset.values_list("code", flat=True)))
        self.run_for_each(request, codes, lambda code: set_policy_active(code, False), "أُوقفت {count} سياسة بكل نسخها.")

    @admin.action(description="إعادة تفعيل السياسة", permissions=["change"])
    def reactivate_policy(self, request, queryset):
        codes = sorted(set(queryset.values_list("code", flat=True)))
        self.run_for_each(request, codes, lambda code: set_policy_active(code, True), "أُعيد تفعيل {count} سياسة.")


@admin.register(PolicyAcceptance)
class PolicyAcceptanceAdmin(admin.ModelAdmin):
    list_display = ("user", "policy", "policy_version", "accepted_at")
    list_filter = ("policy__code", "policy_version", "accepted_at")
    list_select_related = ("user", "policy")
    search_fields = ("user__username", "policy__code")

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


@admin.register(PhoneCountry)
class PhoneCountryAdmin(admin.ModelAdmin):
    list_display = ("name", "code", "calling_code", "min_length", "max_length", "is_default", "is_active")
    list_filter = ("is_active",)
    search_fields = ("name", "code", "calling_code")
    readonly_fields = TIMESTAMPS


@admin.register(PhoneOperator)
class PhoneOperatorAdmin(admin.ModelAdmin):
    list_display = ("name", "code", "country", "is_active")
    list_filter = ("country", "is_active")
    search_fields = ("name", "code")
    readonly_fields = TIMESTAMPS


@admin.register(PhonePrefix)
class PhonePrefixAdmin(admin.ModelAdmin):
    list_display = ("prefix", "operator", "country", "is_active")
    list_filter = ("country", "operator", "is_active")
    search_fields = ("prefix",)
    readonly_fields = TIMESTAMPS


class PhoneNumberAdminForm(forms.ModelForm):
    class Meta:
        model = PhoneNumber
        fields = ("user", "number", "country")

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        if "country" in self.fields:
            self.fields["country"].required = False

    def clean(self):
        cleaned = super().clean()
        if self.instance.pk or not cleaned.get("number"):
            return cleaned
        try:
            parsed = validate_new_phone_number(cleaned["number"], cleaned.get("country"))
        except forms.ValidationError as error:
            self.add_error("number", error)
            return cleaned
        cleaned["country"] = parsed.country
        self.instance.operator = parsed.operator
        self.instance.normalized_number = parsed.e164
        return cleaned


@admin.register(PhoneNumber)
class PhoneNumberAdmin(admin.ModelAdmin):
    form = PhoneNumberAdminForm
    list_display = ("normalized_number", "user", "operator", "is_primary", "is_verified", "is_active")
    list_filter = ("is_active", "is_verified", "is_primary", "country", "operator")
    search_fields = ("normalized_number", "number", "user__username")
    autocomplete_fields = ("user",)
    actions = ["make_primary", "deactivate"]

    def get_readonly_fields(self, request, obj=None):
        fields = ("normalized_number", "operator", "is_primary", "is_verified", "verified_at", "is_active", *TIMESTAMPS)
        return ("user", "number", "country", *fields) if obj else fields

    def has_change_permission(self, request, obj=None):
        if obj is not None and not may_manage_credentials(request.user, obj.user):
            return False
        return super().has_change_permission(request, obj)

    def save_model(self, request, obj, form, change):
        lock_credentials(request.user, obj.user)
        super().save_model(request, obj, form, change)
        if not change:
            ensure_primary_phone(obj.user)

    def has_delete_permission(self, request, obj=None):
        return False

    @admin.action(description="جعل الرقم أساسيًا", permissions=["change"])
    def make_primary(self, request, queryset):
        if queryset.count() != 1:
            self.message_user(request, "اختر رقمًا واحدًا فقط.", messages.WARNING)
            return
        try:
            with transaction.atomic():
                phone = queryset.get()
                lock_credentials(request.user, phone.user)
                set_primary_phone(phone)
        except PermissionDenied as error:
            self.message_user(request, str(error), messages.ERROR)
        except forms.ValidationError as error:
            self.message_user(request, error.messages[0], messages.ERROR)

    @admin.action(description="تعطيل الأرقام المحددة", permissions=["change"])
    def deactivate(self, request, queryset):
        for phone in queryset.filter(is_active=True):
            try:
                with transaction.atomic():
                    lock_credentials(request.user, phone.user)
                    deactivate_phone(phone)
            except PermissionDenied as error:
                self.message_user(request, f"{phone}: {error}", messages.ERROR)


@admin.register(Extension)
class ExtensionAdmin(admin.ModelAdmin):
    list_display = ("extension_number", "is_active")
    list_filter = ("is_active",)
    search_fields = ("extension_number",)
    readonly_fields = TIMESTAMPS


for token_model in (OutstandingToken, BlacklistedToken):
    if admin.site.is_registered(token_model):
        admin.site.unregister(token_model)
