from django import forms
from django.contrib import admin
from django.utils.translation import gettext_lazy as _

from core.admin_mixins import ServiceErrorsAdminMixin

from . import services
from .models import (
    Condition,
    Permission,
    PositionRole,
    Role,
    RoleAssignment,
    RolePermission,
    RolePermissionCondition,
    Scope,
)

TIMESTAMPS = ("created_at", "updated_at")


def _actor(request):
    return request.user if request.user.is_authenticated else None


class ManagementAdmin(ServiceErrorsAdminMixin, admin.ModelAdmin):

    create_fields = ()
    change_fields = ()
    fixed_fields = ()

    def _superuser(self, request):
        return request.user.is_active and request.user.is_superuser

    def has_module_permission(self, request):
        return self._superuser(request)

    def has_view_permission(self, request, obj=None):
        return self._superuser(request)

    def has_add_permission(self, request):
        return self._superuser(request)

    def has_change_permission(self, request, obj=None):
        return self._superuser(request)

    def has_delete_permission(self, request, obj=None):
        return False

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions

    def get_fields(self, request, obj=None):
        return list(self.create_fields) if obj is None else [*self.fixed_fields, *self.change_fields, "is_active", *TIMESTAMPS]

    def get_readonly_fields(self, request, obj=None):
        return () if obj is None else (*self.fixed_fields, "is_active", *TIMESTAMPS)

    def save_model(self, request, obj, form, change):
        if change:
            self.change(request, obj, form)
            return
        created = self.create(request, obj, form)
        obj.pk, obj._state.adding = created.pk, False

    def create(self, request, obj, form):
        raise NotImplementedError

    def change(self, request, obj, form):
        raise NotImplementedError


class ActiveToggleForm(forms.ModelForm):
    active = forms.BooleanField(required=False, label=_("Active"))

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        if self.instance.pk:
            self.fields["active"].initial = self.instance.is_active


class DefinitionAdmin(ManagementAdmin):
    create_fields = ("code", "name_en", "name_ar", "description")
    change_fields = ("name_en", "name_ar", "description", "active")
    fixed_fields = ("code",)
    form = ActiveToggleForm
    list_display = ("code", "name_en", "name_ar", "is_active")
    list_filter = ("is_active",)
    search_fields = ("code", "name_en", "name_ar")

    def get_fields(self, request, obj=None):
        return list(self.create_fields) if obj is None else [*self.fixed_fields, *self.change_fields, *TIMESTAMPS]

    def change(self, request, obj, form):
        names = {name: form.cleaned_data[name] for name in ("name_en", "name_ar", "description") if name in form.changed_data}
        if names:
            self.call_service(self.update_service, actor=_actor(request), request=request, **{self.target: obj}, **names)
        if "active" in form.changed_data:
            self.call_service(self.active_service, actor=_actor(request), request=request, **{self.target: obj},
                              is_active=form.cleaned_data["active"])


@admin.register(Permission)
class PermissionAdmin(DefinitionAdmin):
    target = "permission"
    update_service = staticmethod(services.update_permission)
    active_service = staticmethod(services.set_permission_active)

    def create(self, request, obj, form):
        return self.call_service(services.create_permission, actor=_actor(request), request=request, code=obj.code,
                                 name_en=obj.name_en, name_ar=obj.name_ar, description=obj.description)


@admin.register(Role)
class RoleAdmin(DefinitionAdmin):
    target = "role"
    update_service = staticmethod(services.update_role)
    active_service = staticmethod(services.set_role_active)

    def create(self, request, obj, form):
        return self.call_service(services.create_role, actor=_actor(request), request=request, code=obj.code,
                                 name_en=obj.name_en, name_ar=obj.name_ar, description=obj.description)


class ToggleAdmin(ManagementAdmin):

    form = ActiveToggleForm
    change_fields = ("active",)

    def get_fields(self, request, obj=None):
        return list(self.create_fields) if obj is None else [*self.fixed_fields, "active", *TIMESTAMPS]

    def get_readonly_fields(self, request, obj=None):
        return () if obj is None else (*self.fixed_fields, *TIMESTAMPS)

    def change(self, request, obj, form):
        if "active" in form.changed_data:
            self.toggle(request, obj, form.cleaned_data["active"])


@admin.register(RolePermission)
class RolePermissionAdmin(ToggleAdmin):
    create_fields = fixed_fields = ("role", "permission")
    list_display = ("role", "permission", "is_active")
    list_filter = ("is_active", "role")
    list_select_related = ("role", "permission")
    autocomplete_fields = ("role", "permission")

    def create(self, request, obj, form):
        return self.call_service(services.grant_role_permission, actor=_actor(request), request=request,
                                 role=obj.role, permission=obj.permission)

    def toggle(self, request, obj, active):
        if active:
            self.call_service(services.grant_role_permission, actor=_actor(request), request=request,
                              role=obj.role, permission=obj.permission)
        else:
            self.call_service(services.withdraw_role_permission, actor=_actor(request), request=request, role_permission=obj)


@admin.register(Scope)
class ScopeAdmin(ManagementAdmin):

    create_fields = fixed_fields = ("scope_type", "organisation", "organisation_unit")
    list_display = ("__str__", "scope_type", "organisation", "organisation_unit")
    list_filter = ("scope_type",)
    list_select_related = ("organisation", "organisation_unit")
    search_fields = ("organisation__name_en", "organisation__code", "organisation_unit__name_en", "organisation_unit__code")
    autocomplete_fields = ("organisation", "organisation_unit")

    def get_fields(self, request, obj=None):
        return list(self.create_fields) if obj is None else [*self.fixed_fields, *TIMESTAMPS]

    def get_readonly_fields(self, request, obj=None):
        return () if obj is None else (*self.fixed_fields, *TIMESTAMPS)

    def has_change_permission(self, request, obj=None):
        return obj is None and self._superuser(request)

    def create(self, request, obj, form):
        scope, _created = self.call_service(
            services.get_or_create_scope, actor=_actor(request), request=request, scope_type=obj.scope_type,
            organisation=obj.organisation, organisation_unit=obj.organisation_unit,
        )
        return scope


class RoleAssignmentForm(forms.ModelForm):
    revoke = forms.BooleanField(required=False, label=_("Revoke this assignment now"))
    reason = forms.CharField(required=False, widget=forms.Textarea(attrs={"rows": 2}), label=_("Revocation reason"))

    def clean(self):
        cleaned_data = super().clean()
        if cleaned_data.get("revoke") and not (cleaned_data.get("reason") or "").strip():
            self.add_error("reason", _("A revocation needs its reason."))
        return cleaned_data


@admin.register(RoleAssignment)
class RoleAssignmentAdmin(ManagementAdmin):
    form = RoleAssignmentForm
    create_fields = ("profile", "role", "scope", "valid_from", "valid_until")
    fixed_fields = ("profile", "role", "scope")
    list_display = ("profile", "role", "scope", "valid_from", "valid_until", "is_active")
    list_filter = ("is_active", "role", "scope__scope_type")
    list_select_related = ("profile__user", "role", "scope")
    search_fields = ("profile__user__username", "profile__display_name", "role__code")
    autocomplete_fields = ("profile", "role", "scope")
    _RECORD = ("is_active", "revoked_at", "revoke_reason", *TIMESTAMPS)

    def get_fields(self, request, obj=None):
        if obj is None:
            return list(self.create_fields)
        if not obj.is_active:
            return [*self.fixed_fields, "valid_from", "valid_until", *self._RECORD]
        return [*self.fixed_fields, "valid_from", "valid_until", "revoke", "reason", *self._RECORD]

    def get_readonly_fields(self, request, obj=None):
        if obj is None:
            return ()
        fixed = (*self.fixed_fields, *self._RECORD)
        return fixed if obj.is_active else (*fixed, "valid_from", "valid_until")

    def create(self, request, obj, form):
        return self.call_service(services.assign_role, actor=_actor(request), request=request, profile=obj.profile,
                                 role=obj.role, scope=obj.scope, valid_from=obj.valid_from, valid_until=obj.valid_until)

    def change(self, request, obj, form):
        if form.cleaned_data.get("revoke"):
            self.call_service(services.revoke_role, actor=_actor(request), request=request, assignment=obj,
                              reason=form.cleaned_data["reason"])
            return
        dates = {name: getattr(obj, name) for name in ("valid_from", "valid_until") if name in form.changed_data}
        if dates:
            self.call_service(services.update_role_assignment, actor=_actor(request), request=request, assignment=obj, **dates)


@admin.register(PositionRole)
class PositionRoleAdmin(ToggleAdmin):
    create_fields = fixed_fields = ("position", "position_kind", "role", "scope_type")
    list_display = ("__str__", "role", "scope_type", "is_active")
    list_filter = ("is_active", "scope_type", "role")
    list_select_related = ("position", "position_kind", "role")
    autocomplete_fields = ("position", "position_kind", "role")

    def create(self, request, obj, form):
        return self.call_service(services.create_position_role, actor=_actor(request), request=request, role=obj.role,
                                 scope_type=obj.scope_type, position=obj.position, position_kind=obj.position_kind)

    def toggle(self, request, obj, active):
        self.call_service(services.set_position_role_active, actor=_actor(request), request=request,
                          position_role=obj, is_active=active)


@admin.register(Condition)
class ConditionAdmin(ToggleAdmin):

    create_fields = fixed_fields = ("name", "condition_type", "params")
    list_display = ("__str__", "condition_type", "is_active")
    list_filter = ("is_active", "condition_type")
    search_fields = ("name",)

    def create(self, request, obj, form):
        return self.call_service(services.create_condition, actor=_actor(request), request=request,
                                 condition_type=obj.condition_type, params=obj.params, name=obj.name)

    def toggle(self, request, obj, active):
        self.call_service(services.set_condition_active, actor=_actor(request), request=request, condition=obj, is_active=active)


@admin.register(RolePermissionCondition)
class RolePermissionConditionAdmin(ToggleAdmin):
    create_fields = fixed_fields = ("role_permission", "condition")
    list_display = ("role_permission", "condition", "is_active")
    list_filter = ("is_active",)
    list_select_related = ("role_permission__role", "role_permission__permission", "condition")

    def create(self, request, obj, form):
        return self.call_service(services.attach_condition, actor=_actor(request), request=request,
                                 role_permission=obj.role_permission, condition=obj.condition)

    def toggle(self, request, obj, active):
        if active:
            self.call_service(services.attach_condition, actor=_actor(request), request=request,
                              role_permission=obj.role_permission, condition=obj.condition)
        else:
            self.call_service(services.detach_condition, actor=_actor(request), request=request, link=obj)
