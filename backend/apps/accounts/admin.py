from django.contrib import admin

from .models import User, UserType, UserTypeAssignment


@admin.register(UserType)
class UserTypeAdmin(admin.ModelAdmin):
    list_display = ["name", "code", "is_active"]


@admin.register(User)
class AccountAdmin(admin.ModelAdmin):
    list_display = ["username", "email", "is_active", "is_staff", "date_joined"]
    search_fields = ["username", "email", "student_number", "employee_number"]


admin.site.register(UserTypeAssignment)
