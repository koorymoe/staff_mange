from django.contrib import admin

from apps.audit.models import AuditLog
from apps.audit.services import record_event

from .models import Commendation, CommendationIssuer, CommendationKind


@admin.register(CommendationKind)
class CommendationKindAdmin(admin.ModelAdmin):
    """أنواع التقدير: للمدير العام فقط، والحفظ مسجَّل. لا حذف (الكتب مربوطة بالنوع)؛ التعطيل بديله."""

    list_display = ("name_ar", "name_en", "code", "seniority_months", "is_active")
    list_filter = ("is_active",)
    search_fields = ("name_ar", "name_en", "code")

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
        super().save_model(request, obj, form, change)
        record_event(AuditLog.Action.UPDATE if change else AuditLog.Action.CREATE, actor=request.user, target=obj, request=request,
                     changes={name: form.cleaned_data.get(name) for name in form.changed_data})


@admin.register(CommendationIssuer)
class CommendationIssuerAdmin(CommendationKindAdmin):
    """الجهات المانحة الخارجية: للمدير العام فقط، والحفظ مسجَّل. لا حذف؛ التعطيل بديله."""

    list_display = ("name_ar", "name_en", "code", "is_active")


@admin.register(Commendation)
class CommendationAdmin(admin.ModelAdmin):
    """للاطلاع فقط: التسجيل والتدقيق والإلغاء عبر الخدمات والمسار."""

    list_display = ("title", "reference_number", "letter_date", "state", "registering_unit")
    list_filter = ("state", "kind")
    search_fields = ("title", "reference_number")

    def has_module_permission(self, request):
        return request.user.is_active and request.user.is_superuser

    def has_view_permission(self, request, obj=None):
        return request.user.is_active and request.user.is_superuser

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False
