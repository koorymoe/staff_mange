from django.contrib import admin

from .models import EmergencyContact, Profile, ProfileAddress


class AddressInline(admin.StackedInline):
    model = ProfileAddress
    extra = 0


class ContactInline(admin.TabularInline):
    model = EmergencyContact
    extra = 0


@admin.register(Profile)
class ProfileAdmin(admin.ModelAdmin):
    list_display = ("__str__", "user", "gender", "marital_status", "nationality", "updated_at")
    list_filter = ("gender", "marital_status")
    search_fields = ("first_name", "middle_name", "last_name", "display_name", "user__username")
    autocomplete_fields = ("user",)
    raw_id_fields = ("updated_by",)
    readonly_fields = ("created_at", "updated_at")
    inlines = [AddressInline, ContactInline]

    def get_readonly_fields(self, request, obj=None):
        fields = super().get_readonly_fields(request, obj)
        return (*fields, "user") if obj is not None else fields

    def has_delete_permission(self, request, obj=None):
        return False
