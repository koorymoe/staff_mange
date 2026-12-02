from apps.authorization.targets import register_resource

from .models import WorkflowDefinition, WorkflowInstance, WorkflowTask


def register():
    register_resource(WorkflowDefinition)
    register_resource(WorkflowInstance, owner_profile="subject_owner")
    register_resource(WorkflowTask, unit="assigned_unit", owner_profile="assignee")
