from django.contrib import admin

from .models import Notification, NotificationAudience, NotificationDelivery


class AudienceInline(admin.TabularInline):
    model = NotificationAudience
    extra = 0
    raw_id_fields = ["unit", "position", "user"]


@admin.register(Notification)
class NotificationAdmin(admin.ModelAdmin):
    list_display = ["title", "sender", "priority", "category", "publish_at", "withdrawn_at"]
    list_filter = ["priority", "category"]
    search_fields = ["title", "body"]
    raw_id_fields = ["sender", "withdrawn_by"]
    inlines = [AudienceInline]


@admin.register(NotificationDelivery)
class NotificationDeliveryAdmin(admin.ModelAdmin):
    list_display = ["notification", "recipient", "read_at", "acknowledged_at", "email_status"]
    list_filter = ["email_status"]
    raw_id_fields = ["notification", "recipient"]
