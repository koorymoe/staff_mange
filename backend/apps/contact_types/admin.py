from django.contrib import admin
from django.contrib.admin.options import csrf_protect_m

from . import services
from .models import ContactMethod, ContactMethodType


def _actor(request):
    return request.user if request.user.is_authenticated else None


def _active_superuser(user):
    return user.is_active and user.is_superuser


@admin.register(ContactMethodType)
class ContactMethodTypeAdmin(admin.ModelAdmin):

    list_display = ("code", "name_en", "name_ar", "is_active")
    list_filter = ("is_active",)
    search_fields = ("code", "name_en", "name_ar")

    def has_module_permission(self, request):
        return _active_superuser(request.user)

    def has_view_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def has_add_permission(self, request):
        return _active_superuser(request.user)

    def has_change_permission(self, request, obj=None):
        return _active_superuser(request.user)

    def has_delete_permission(self, request, obj=None):
        return False

    def save_model(self, request, obj, form, change):
        super().save_model(request, obj, form, change)
        services.record_type_save(instance=obj, is_create=not change, actor=_actor(request), request=request)


@admin.register(ContactMethod)
class ContactMethodAdmin(admin.ModelAdmin):

    list_display = ("profile", "contact_method_type", "resolved_value", "is_active")
    list_filter = ("is_active", "contact_method_type")
    search_fields = ("profile__user__username", "value")
    list_select_related = ("profile", "contact_method_type", "phone_number")
    autocomplete_fields = ("profile",)
    fields = ("profile", "contact_method_type", "value", "phone_number", "is_active")

    def get_queryset(self, request):
        return services.visible_contact_methods(request.user, super().get_queryset(request))

    def get_readonly_fields(self, request, obj=None):
        return ("profile",) if obj is not None else ()

    def has_delete_permission(self, request, obj=None):
        return False

    @csrf_protect_m
    def changeform_view(self, request, object_id=None, form_url="", extra_context=None):
        if request.method in ("GET", "HEAD", "OPTIONS", "TRACE"):
            return self._changeform_view(request, object_id, form_url, extra_context)
        with services.deciding_block(_actor(request), request):
            return self._changeform_view(request, object_id, form_url, extra_context)

    def save_model(self, request, obj, form, change):
        actor = _actor(request)
        if not change:
            created = services.create_contact_method(
                actor=actor, request=request, profile=obj.profile, contact_method_type=obj.contact_method_type,
                value=obj.value, phone_number=obj.phone_number,
            )
            obj.pk, obj._state.adding = created.pk, False
            return
        stored = type(obj).objects.get(pk=obj.pk)
        edits = {name: getattr(obj, name) for name in services.EDITABLE_FIELDS if name in form.changed_data}
        if edits:
            services.update_contact_method(actor=actor, contact_method=stored, request=request, **edits)
        if "is_active" in form.changed_data:
            toggle = services.reactivate_contact_method if obj.is_active else services.deactivate_contact_method
            toggle(actor=actor, contact_method=stored, request=request)
