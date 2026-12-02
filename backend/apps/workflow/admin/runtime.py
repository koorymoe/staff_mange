from django.contrib import admin

from ..models import WorkflowEvent, WorkflowInstance, WorkflowTask
from .definitions import WorkflowAdminMixin


class ReadOnlyRuntimeAdmin(WorkflowAdminMixin, admin.ModelAdmin):

    def has_add_permission(self, request, *args):
        return False

    def has_change_permission(self, request, obj=None):
        return False

    def has_delete_permission(self, request, obj=None):
        return False


class WorkflowTaskInline(admin.TabularInline):
    model = WorkflowTask
    extra = 0
    can_delete = False
    fields = ("step", "status", "assigned_unit_name", "assigned_position_name", "assignee", "opened_at", "due_at", "closed_at", "closed_by")
    readonly_fields = fields
    show_change_link = True

    def has_add_permission(self, request, obj=None):
        return False

    def has_change_permission(self, request, obj=None):
        return False


@admin.register(WorkflowInstance)
class WorkflowInstanceAdmin(ReadOnlyRuntimeAdmin):
    list_display = ("pk", "definition", "subject_type", "subject_id", "status", "started_by", "started_at", "finished_at")
    list_filter = ("status", "subject_type", "definition__code")
    search_fields = ("workflow_code", "=subject_id")
    list_select_related = ("definition", "started_by")
    inlines = (WorkflowTaskInline,)


@admin.register(WorkflowTask)
class WorkflowTaskAdmin(ReadOnlyRuntimeAdmin):
    list_display = ("pk", "instance", "step", "status", "assigned_unit_name", "assigned_position_name", "opened_at", "due_at")
    list_filter = ("status", "assignment_strategy", "blocked_reason")
    search_fields = ("instance__workflow_code", "step__code", "assigned_unit_name", "assigned_position_name")
    list_select_related = ("instance__definition", "step")


@admin.register(WorkflowEvent)
class WorkflowEventAdmin(ReadOnlyRuntimeAdmin):
    list_display = ("pk", "instance", "event_type", "action", "from_step", "to_step", "actor", "created_at")
    list_filter = ("event_type", "action")
    search_fields = ("instance__workflow_code",)
    list_select_related = ("instance__definition", "from_step", "to_step", "actor")
