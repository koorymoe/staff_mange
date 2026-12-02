from django import forms
from django.contrib import admin
from django.core.exceptions import ValidationError

from . import types
from .models import AdministrativeRequest, RequestType


class RequestTypeForm(forms.ModelForm):
    """التحقق نفسه الذي تمرّ به الـ API (types.validate_values)."""

    class Meta:
        model = RequestType
        fields = ("code", "name_en", "name_ar", "workflow_code", "is_active")

    def clean(self):
        cleaned = super().clean()
        values = {name: cleaned.get(name) for name in ("name_en", "name_ar", "workflow_code", "is_active")}
        if self.instance.pk is None:
            values["code"] = cleaned.get("code")
        try:
            types.validate_values(values, instance=self.instance if self.instance.pk else None)
        except ValidationError as error:
            for field, messages in error.message_dict.items():
                for message in messages:
                    self.add_error(field if field in self.fields else None, message)
        return cleaned

    def _post_clean(self):
        # لا يُنسخ شيء إلى النموذج هنا: الحفظ كله في الخدمة (save_model).
        pass


@admin.register(RequestType)
class RequestTypeAdmin(admin.ModelAdmin):
    """أنواع الطلبات: للمدير العام فقط هنا، ويحفظ عبر خدمات types (التحقق والتدقيق). لا حذف."""

    form = RequestTypeForm
    list_display = ("name_en", "name_ar", "code", "workflow_code", "is_active")
    list_filter = ("is_active",)
    search_fields = ("name_en", "name_ar", "code", "workflow_code")
    actions = None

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

    def get_readonly_fields(self, request, obj=None):
        return ("code",) if obj is not None else ()

    def save_model(self, request, obj, form, change):
        values = {name: form.cleaned_data.get(name) for name in ("name_en", "name_ar", "workflow_code", "is_active")}
        if change:
            saved = types.update_request_type(actor=request.user, request_type=obj, values=values, request=request)
        else:
            values["code"] = form.cleaned_data.get("code")
            saved = types.create_request_type(actor=request.user, values=values, request=request)
        obj.pk = saved.pk
        obj.refresh_from_db()


@admin.register(AdministrativeRequest)
class AdministrativeRequestAdmin(admin.ModelAdmin):
    """للاطلاع فقط: الطلبات تُقدَّم وتُعالج عبر خدماتها ومحرك workflow."""

    list_display = ("title", "requester", "organisation_unit", "request_type", "created_at")
    list_filter = ("request_type",)
    search_fields = ("title", "requester__display_name", "requester__user__username")
    list_select_related = ("requester__user", "organisation_unit", "request_type")

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False
