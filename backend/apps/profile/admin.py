from django.contrib import admin

from .models import Profile


@admin.register(Profile)
class ProfileAdmin(admin.ModelAdmin):
    list_display = ["user", "full_name_ar", "full_name_en", "created_at"]
    search_fields = [
        "user__username",
        "first_name_ar",
        "family_name_ar",
        "first_name_en",
        "family_name_en",
    ]
    readonly_fields = ["user", "created_at", "updated_at"]
    fieldsets = [
        (None, {"fields": ["user"]}),
        (
            "الاسم بالعربي",
            {"fields": ["first_name_ar", "second_name_ar", "third_name_ar", "fourth_name_ar", "family_name_ar"]},
        ),
        (
            "الاسم بالإنكليزي",
            {"fields": ["first_name_en", "second_name_en", "third_name_en", "fourth_name_en", "family_name_en"]},
        ),
        ("اسم الأم", {"fields": ["mother_name_ar", "mother_name_en"]}),
        ("التوقيت", {"fields": ["created_at", "updated_at"]}),
    ]

    # Profiles are created automatically with the account and are never deleted
    def has_add_permission(self, request):
        return False

    def has_delete_permission(self, request, obj=None):
        return False
