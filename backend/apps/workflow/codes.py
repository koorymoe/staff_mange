from apps.authorization.codes import BUSINESS_CODES


MANAGE_DEFINITION = "workflow.manage_definition"
PUBLISH_DEFINITION = "workflow.publish_definition"
START = "workflow.start"
ACT = "workflow.act"
VIEW = "workflow.view"
REASSIGN_TASK = "workflow.reassign_task"
CANCEL_INSTANCE = "workflow.cancel_instance"

WORKFLOW_CODES = tuple(entry for entry in BUSINESS_CODES if entry.code.startswith("workflow."))
