from django.contrib import admin

from .models import Hall, HallBooking


@admin.register(Hall)
class HallAdmin(admin.ModelAdmin):
    list_display = ("name_ar", "number", "capacity", "organisation_unit", "workflow_code", "is_active")
    search_fields = ("name_ar", "name_en", "number", "code")


@admin.register(HallBooking)
class HallBookingAdmin(admin.ModelAdmin):
    list_display = ("hall", "date", "start_time", "end_time", "repeat_weekly", "requester", "status")
    list_filter = ("status", "hall")
    readonly_fields = ("status", "decided_at")
