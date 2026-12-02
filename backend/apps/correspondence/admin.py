from django.contrib import admin

from . import services
from .models import Correspondence, CorrespondenceRouteStep, CorrespondenceType


def _active_superuser(user):
    return user.is_active and user.is_superuser


class _SuperuserOnly:
    def has_module_permission(self, request):
        return _active_superuser(request.user)

    def has_view_permission(self, request, obj=None):
        return _active_superuser(request.user)


@admin.register(CorrespondenceType)
class CorrespondenceTypeAdmin(_SuperuserOnly, admin.ModelAdmin):

    list_display = ("code", "name_en", "name_ar", "is_active")
    list_filter = ("is_active",)
    search_fields = ("code", "name_en", "name_ar")

    def has_add_permission(self, request):
        return _active_superuser(request.user)

    def has_change_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def has_delete_permission(self, request, obj=None):
        return False

    def save_model(self, request, obj, form, change):
        super().save_model(request, obj, form, change)
        services.record_type_save(instance=obj, is_create=not change, actor=request.user, request=request)


class _HistoryAdminMixin(_SuperuserOnly):

    def has_add_permission(self, request, obj=None):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


class CorrespondenceRouteStepInline(_HistoryAdminMixin, admin.TabularInline):
    model = CorrespondenceRouteStep
    extra = 0
    can_delete = False
    fields = ("sequence", "action", "from_position", "to_position", "actor", "from_assignment", "to_assignment", "note", "created_at")
    readonly_fields = fields


@admin.register(Correspondence)
class CorrespondenceAdmin(_HistoryAdminMixin, admin.ModelAdmin):

    list_display = ("subject", "sender_position", "requested_target_position", "current_recipient_position", "status", "created_at")
    list_filter = ("status", "correspondence_type")
    search_fields = ("subject",)
    list_select_related = ("sender_position", "requested_target_position", "current_recipient_position")
    inlines = [CorrespondenceRouteStepInline]

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions
