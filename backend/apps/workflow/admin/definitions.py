from django.contrib import admin, messages
from django.core.exceptions import PermissionDenied, ValidationError
from django.utils.translation import gettext_lazy as _

from core.admin_mixins import ServiceErrorsAdminMixin

from ..services import definitions as definition_services
from ..services.publishing import publish_definition
from ..models import DefinitionStatus, WorkflowDefinition, WorkflowStep, WorkflowTransition, WorkflowTransitionCondition

TIMESTAMPS = ("created_at", "updated_at")


class WorkflowAdminMixin:

    def _superuser(self, request):
        return request.user.is_active and request.user.is_superuser

    def _draft(self, obj):
        return obj is None or obj.is_draft

    def has_module_permission(self, request):
        return self._superuser(request)

    def has_view_permission(self, request, obj=None):
        return self._superuser(request)

    def has_add_permission(self, request, *args):
        return self._superuser(request)

    def get_actions(self, request):
        actions = super().get_actions(request)
        actions.pop("delete_selected", None)
        return actions


class DraftWritesMixin(ServiceErrorsAdminMixin):

    def save_model(self, request, obj, form, change):
        self.call_service(definition_services.save_part, instance=obj, actor=request.user, request=request)

    def delete_model(self, request, obj):
        self.call_service(definition_services.delete_part, instance=obj, actor=request.user, request=request)

    def save_formset(self, request, form, formset, change):
        instances = formset.save(commit=False)
        for obj in formset.deleted_objects:
            self.call_service(definition_services.delete_part, instance=obj, actor=request.user, request=request)
        for obj in instances:
            self.call_service(definition_services.save_part, instance=obj, actor=request.user, request=request)
        formset.save_m2m()


def _definition_of(obj):
    return obj if obj is None or isinstance(obj, WorkflowDefinition) else obj.definition


class WorkflowStepInline(WorkflowAdminMixin, admin.TabularInline):
    model = WorkflowStep
    extra = 0
    fields = ("order", "code", "name_en", "name_ar", "step_type", "assignment_strategy", "unit", "position", "due_days")
    autocomplete_fields = ("unit", "position")
    show_change_link = True

    def has_add_permission(self, request, obj=None):
        return self._superuser(request) and self._draft(obj)

    def has_change_permission(self, request, obj=None):
        return self._superuser(request) and self._draft(obj)

    def has_delete_permission(self, request, obj=None):
        return self._superuser(request) and obj is not None and obj.is_draft


@admin.register(WorkflowDefinition)
class WorkflowDefinitionAdmin(DraftWritesMixin, WorkflowAdminMixin, admin.ModelAdmin):
    list_display = ("code", "version", "name_en", "name_ar", "subject_type", "status", "activated_at")
    list_filter = ("status", "subject_type")
    search_fields = ("code", "name_en", "name_ar")
    fields = ("code", "subject_type", "version", "name_en", "name_ar", "predecessor", "status", "activated_at", *TIMESTAMPS)
    readonly_fields = ("status", "activated_at", *TIMESTAMPS)
    autocomplete_fields = ("predecessor",)
    inlines = (WorkflowStepInline,)
    actions = ("publish",)

    def formfield_for_dbfield(self, db_field, request, **kwargs):
        if db_field.name == "subject_type":
            from django import forms

            from ..subjects import registered_subjects

            choices = [(key, f"{subject.label} ({key})") for key, subject in registered_subjects().items()]
            return forms.ChoiceField(choices=[("", "---------"), *choices], label=db_field.verbose_name, required=True)
        return super().formfield_for_dbfield(db_field, request, **kwargs)

    @admin.action(description=_("Publish the selected draft"))
    def publish(self, request, queryset):
        if queryset.count() != 1:
            self.message_user(request, _("Select exactly one draft to publish."), messages.ERROR)
            return
        try:
            published = publish_definition(definition=queryset.get(), actor=request.user, request=request)
        except ValidationError as error:
            for message in error.messages:
                self.message_user(request, message, messages.ERROR)
            return
        except PermissionDenied as error:
            self.message_user(request, str(error), messages.ERROR)
            return
        self.message_user(request, _("%(definition)s is published.") % {"definition": published}, messages.SUCCESS)

    def has_change_permission(self, request, obj=None):
        return self._superuser(request) and self._draft(obj)

    def has_delete_permission(self, request, obj=None):
        return self._superuser(request) and obj is not None and obj.is_draft


@admin.register(WorkflowStep)
class WorkflowStepAdmin(DraftWritesMixin, WorkflowAdminMixin, admin.ModelAdmin):
    list_display = ("definition", "order", "code", "name_en", "step_type", "assignment_strategy", "unit", "position", "due_days")
    list_filter = ("step_type", "assignment_strategy", "definition__status")
    search_fields = ("code", "name_en", "name_ar", "definition__code")
    list_select_related = ("definition", "unit", "position")
    autocomplete_fields = ("definition", "unit", "position")
    readonly_fields = TIMESTAMPS

    def get_readonly_fields(self, request, obj=None):
        return (*TIMESTAMPS, "definition") if obj is not None else TIMESTAMPS

    def formfield_for_foreignkey(self, db_field, request, **kwargs):
        if db_field.name == "definition":
            kwargs["queryset"] = WorkflowDefinition.objects.filter(status=DefinitionStatus.DRAFT)
        return super().formfield_for_foreignkey(db_field, request, **kwargs)

    def has_change_permission(self, request, obj=None):
        return self._superuser(request) and self._draft(_definition_of(obj))

    def has_delete_permission(self, request, obj=None):
        return self._superuser(request) and obj is not None and obj.definition.is_draft


class WorkflowTransitionConditionInline(WorkflowAdminMixin, admin.TabularInline):
    model = WorkflowTransitionCondition
    extra = 0
    fields = ("condition",)
    autocomplete_fields = ("condition",)

    def has_add_permission(self, request, obj=None):
        return self._superuser(request) and (obj is None or obj.definition.is_draft)

    def has_change_permission(self, request, obj=None):
        return self._superuser(request) and (obj is None or obj.definition.is_draft)

    def has_delete_permission(self, request, obj=None):
        return self._superuser(request) and obj is not None and obj.definition.is_draft


@admin.register(WorkflowTransition)
class WorkflowTransitionAdmin(DraftWritesMixin, WorkflowAdminMixin, admin.ModelAdmin):
    list_display = ("definition", "from_step", "action", "to_step", "requires_comment")
    list_filter = ("action", "requires_comment", "definition__status")
    search_fields = ("definition__code", "from_step__code", "to_step__code")
    list_select_related = ("definition", "from_step", "to_step")
    fields = ("definition", "from_step", "action", "to_step", "requires_comment", *TIMESTAMPS)
    readonly_fields = ("definition", *TIMESTAMPS)
    inlines = (WorkflowTransitionConditionInline,)

    def formfield_for_foreignkey(self, db_field, request, **kwargs):
        if db_field.name in ("from_step", "to_step"):
            kwargs["queryset"] = WorkflowStep.objects.filter(
                definition__status=DefinitionStatus.DRAFT
            ).select_related("definition")
        return super().formfield_for_foreignkey(db_field, request, **kwargs)

    def has_change_permission(self, request, obj=None):
        return self._superuser(request) and self._draft(_definition_of(obj))

    def has_delete_permission(self, request, obj=None):
        return self._superuser(request) and obj is not None and obj.definition.is_draft
