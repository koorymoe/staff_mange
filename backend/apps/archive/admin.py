from django.contrib import admin

from core.admin_mixins import ServiceErrorsAdminMixin

from .models import AttachmentPolicy
from .services.settings import update_attachment_policy


@admin.register(AttachmentPolicy)
class AttachmentPolicyAdmin(ServiceErrorsAdminMixin, admin.ModelAdmin):
    list_display = ["max_file_bytes", "max_pages", "accept_images", "updated_at"]
    fields = ["max_file_bytes", "max_pages", "accept_images"]

    def has_delete_permission(self, request, obj=None):
        return False

    def save_model(self, request, obj, form, change):
        saved = self.call_service(
            update_attachment_policy, actor=request.user, request=request, max_file_bytes=obj.max_file_bytes,
            max_pages=obj.max_pages, accept_images=obj.accept_images,
        )
        obj.pk = saved.pk
