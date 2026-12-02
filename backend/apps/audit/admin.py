from django.contrib import admin
from django.core.exceptions import PermissionDenied

from .models import IMMUTABLE_MESSAGE, AuditLog


@admin.register(AuditLog)
class AuditLogAdmin(admin.ModelAdmin):
    list_display = (
        "created_at",
        "actor_display",
        "action",
        "target_content_type",
        "target_object_id",
        "ip_address",
        "device_type",
        "browser",
    )
    list_filter = ("action", "device_type", "browser", "target_content_type")
    list_select_related = ("actor__profile", "target_content_type")
    search_fields = ("actor__username", "ip_address")
    date_hierarchy = "created_at"

    @admin.display(description="المنفّذ", ordering="actor__username")
    def actor_display(self, obj):
        return obj.actor_label()

    def has_add_permission(self, request):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False

    def delete_model(self, request, obj):
        raise PermissionDenied(IMMUTABLE_MESSAGE)

    def delete_queryset(self, request, queryset):
        raise PermissionDenied(IMMUTABLE_MESSAGE)
