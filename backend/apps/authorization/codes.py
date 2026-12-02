from collections import namedtuple


Code = namedtuple("Code", "code name_en name_ar description")

BUSINESS_CODES = (
    Code("organisation.move_unit", "Move a unit", "نقل وحدة تنظيمية", "Change a unit's parent within its structure version."),
    Code("organisation.deactivate_unit", "Deactivate a unit", "تعطيل وحدة تنظيمية", ""),
    Code("organisation.reactivate_unit", "Reactivate a unit", "إعادة تفعيل وحدة تنظيمية", ""),
    Code("organisation.move_position", "Move a position", "نقل منصب", "Change a position's unit or reporting parent."),
    Code("organisation.activate_structureversion", "Activate a structure version", "تفعيل نسخة هيكل تنظيمي",
         "Archives the organisation's active version."),
    Code("organisation.assign_position", "Assign a position", "إسناد منصب", "Give a person a position assignment."),
    Code("organisation.change_positionassignment", "Change an assignment's period", "تعديل فترة تكليف", ""),
    Code("organisation.end_positionassignment", "End an assignment", "إنهاء تكليف", ""),
    Code("organisation.cancel_positionassignment", "Cancel an assignment", "إلغاء تكليف", "For one recorded in error."),
    Code("document.view_document", "View documents", "عرض المستندات", "Their data and their file."),
    Code("document.add_document", "Upload a document", "رفع مستند", ""),
    Code("document.change_document", "Edit a pending document", "تعديل مستند قيد المراجعة", "Its data and file, before review."),
    Code("document.verify_document", "Verify a document", "توثيق مستند", ""),
    Code("document.reject_document", "Reject a document", "رفض مستند", ""),
    Code("document.archive_document", "Archive a document", "أرشفة مستند", ""),
    Code("document.restore_document", "Restore a document", "استعادة مستند", ""),
    Code("contact_types.view_contactmethod", "View contact methods", "عرض وسائل التواصل", ""),
    Code("contact_types.add_contactmethod", "Add a contact method", "إضافة وسيلة تواصل", ""),
    Code("contact_types.change_contactmethod", "Change a contact method", "تعديل وسيلة تواصل", "Its type, value or phone; reactivating it."),
    Code("contact_types.delete_contactmethod", "Deactivate a contact method", "تعطيل وسيلة تواصل", "Kept, never removed."),
    Code("accounts.view_user", "View accounts", "عرض الحسابات", "SELF: one's own; GLOBAL: every account."),
    Code("accounts.add_user", "Create an account", "إنشاء حساب",
         "An ordinary account only; a staff or superuser account stays an active superuser's. Needs a GLOBAL grant."),
    Code("accounts.deactivate_user", "Deactivate an account", "تعطيل حساب", ""),
    Code("accounts.activate_user", "Activate an account", "تفعيل حساب", ""),
    Code("accounts.set_user_password", "Set an account's password", "تعيين كلمة مرور حساب", ""),
    Code("accounts.change_user_types", "Change an account's user types", "تعديل أنواع مستخدم الحساب", "Its sign-in identity."),
    Code("accounts.change_user_identity", "Change an account's identifiers", "تعديل معرّفات دخول الحساب",
         "Its username, student number and employee number; an ordinary account's only."),
    Code("accounts.create_policy_version", "Draft a policy version", "إنشاء نسخة سياسة", ""),
    Code("accounts.publish_policy", "Publish a policy", "نشر سياسة", ""),
    Code("accounts.suspend_policy", "Suspend or reactivate a policy", "إيقاف سياسة أو إعادة تفعيلها", ""),
    Code("accounts.set_primary_phone", "Set an account's primary phone", "تعيين الرقم الأساسي لحساب", ""),
    Code("accounts.deactivate_phone", "Deactivate an account's phone", "تعطيل رقم هاتف حساب", ""),
    Code("institution.appoint_leader", "Appoint an institution leader", "تعيين قيادة مؤسسة", ""),
    Code("institution.end_leadership", "End an institution leadership", "إنهاء قيادة مؤسسة", ""),
    Code("workflow.manage_definition", "Manage workflow definitions", "إدارة تعريفات سير العمل",
         "Draft definitions, their steps and transitions."),
    Code("workflow.publish_definition", "Publish a workflow definition", "نشر تعريف سير عمل",
         "Activates a draft and archives the version before it."),
    Code("workflow.start", "Start a workflow", "بدء سير عمل", ""),
    Code("workflow.act", "Act on a workflow task", "تنفيذ إجراء على مهمة سير عمل", ""),
    Code("workflow.view", "View workflows", "عرض سير العمل", ""),
    Code("workflow.reassign_task", "Reassign a workflow task", "نقل مهمة سير عمل إلى مقعد آخر",
         "Moves a live task to another seat, with a reason."),
    Code("workflow.cancel_instance", "Cancel a workflow", "إلغاء معاملة سير عمل إدارياً",
         "Ends a running workflow as cancelled, with a reason."),
    Code("correspondence.view_correspondence", "Read correspondence", "قراءة المخاطبات",
         "The letters at a position one holds (its inbox)."),
    Code("correspondence.add_correspondence", "Send correspondence", "إرسال مخاطبة", "From a position one holds."),
    Code("correspondence.forward_correspondence", "Forward correspondence", "تحويل مخاطبة", ""),
    Code("correspondence.return_correspondence", "Return correspondence", "إرجاع مخاطبة", ""),
    Code("correspondence.close_correspondence", "Close correspondence", "إغلاق مخاطبة", ""),
    Code("system.administration", "System administration (display)", "إدارة النظام (عرض)",
         "Shows the administration section in the interface; never a server-side check of its own."),
)


def crud_code(model, action):
    if action not in ("view", "add", "change", "delete"):
        raise ValueError(f"Not a CRUD action: {action!r}")
    return f"{model._meta.app_label}.{action}_{model._meta.model_name}"
