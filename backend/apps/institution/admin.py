from django import forms
from django.contrib import admin

from .models import Institution, InstitutionAlias, InstitutionLeadership, InstitutionLeadershipPosition, InstitutionType
from .services import appoint_institution_leader, end_institution_leadership, record_lookup_save

TIMESTAMPS = ("created_at", "updated_at")
NAMES = ("name_ar", "name_en", "code")
APPOINTMENT_FIELDS = ("institution", "position", "full_name_ar", "full_name_en", "start_date")


def _actor(request):
    return request.user if request.user.is_authenticated else None


class AuditedSaveMixin:
    def save_model(self, request, obj, form, change):
        super().save_model(request, obj, form, change)
        record_lookup_save(instance=obj, is_create=not change, actor=_actor(request), request=request)


@admin.register(InstitutionType)
class InstitutionTypeAdmin(AuditedSaveMixin, admin.ModelAdmin):
    list_display = (*NAMES, "is_active")
    list_editable = ("is_active",)
    list_filter = ("is_active",)
    search_fields = NAMES
    readonly_fields = TIMESTAMPS


@admin.register(InstitutionLeadershipPosition)
class InstitutionLeadershipPositionAdmin(AuditedSaveMixin, admin.ModelAdmin):
    list_display = (*NAMES, "is_active")
    list_editable = ("is_active",)
    list_filter = ("is_active",)
    search_fields = NAMES
    readonly_fields = TIMESTAMPS


class InstitutionAliasInline(admin.TabularInline):
    model = InstitutionAlias
    extra = 0


class InstitutionLeadershipInline(admin.TabularInline):
    model = InstitutionLeadership
    extra = 0
    fields = ("position", "full_name_ar", "full_name_en", "start_date", "end_date")
    readonly_fields = fields
    can_delete = False
    show_change_link = True

    def has_add_permission(self, request, obj=None):
        return False


@admin.register(Institution)
class InstitutionAdmin(AuditedSaveMixin, admin.ModelAdmin):
    inlines = [InstitutionAliasInline, InstitutionLeadershipInline]
    list_display = ("name_ar", "name_en", "institution_type", "established_year", "country", "is_active")
    list_filter = ("is_active", "institution_type", "country")
    list_select_related = ("institution_type", "country")
    search_fields = ("name_ar", "name_en", "aliases__alias")
    autocomplete_fields = ("institution_type", "country", "administrative_division", "locality")
    readonly_fields = TIMESTAMPS

    def has_delete_permission(self, request, obj=None):
        return False


class LeadershipAppointmentForm(forms.ModelForm):
    class Meta:
        model = InstitutionLeadership
        fields = APPOINTMENT_FIELDS

    def clean(self):
        cleaned_data = super().clean()
        institution, position, start_date = (cleaned_data.get(f) for f in ("institution", "position", "start_date"))
        if institution and position and start_date:
            current = InstitutionLeadership.objects.filter(
                institution=institution, position=position, end_date__isnull=True
            ).first()
            if current and start_date <= current.start_date:
                self.add_error("start_date", "يجب أن يكون تاريخ البداية بعد تاريخ بداية شاغل المنصب الحالي.")
        return cleaned_data


@admin.register(InstitutionLeadership)
class InstitutionLeadershipAdmin(admin.ModelAdmin):
    list_display = ("institution", "position", "full_name_ar", "full_name_en", "start_date", "end_date")
    list_filter = ("position", "institution")
    list_select_related = ("institution", "position")
    search_fields = ("full_name_ar", "full_name_en", "institution__name_ar", "institution__name_en")
    autocomplete_fields = ("institution", "position")

    def get_form(self, request, obj=None, **kwargs):
        if obj is None:
            kwargs["form"] = LeadershipAppointmentForm
        form = super().get_form(request, obj, **kwargs)
        if "end_date" in form.base_fields:
            form.base_fields["end_date"].help_text = "إدخال تاريخ الانتهاء يُنهي هذه الفترة، ولا يمكن تعديلها بعد ذلك."
        return form

    def get_fields(self, request, obj=None):
        return APPOINTMENT_FIELDS if obj is None else (*APPOINTMENT_FIELDS, "end_date", *TIMESTAMPS)

    def get_readonly_fields(self, request, obj=None):
        if obj is None:
            return ()
        frozen = (*APPOINTMENT_FIELDS, *TIMESTAMPS)
        return frozen if obj.end_date is None else (*frozen, "end_date")

    def save_model(self, request, obj, form, change):
        actor = _actor(request)
        if not change:
            created = appoint_institution_leader(
                **{field: form.cleaned_data[field] for field in APPOINTMENT_FIELDS}, actor=actor, request=request
            )
            obj.pk, obj._state.adding = created.pk, False
        elif "end_date" in form.changed_data and obj.end_date is not None:
            end_institution_leadership(leadership=obj, end_date=obj.end_date, actor=actor, request=request)

    def has_delete_permission(self, request, obj=None):
        return False
