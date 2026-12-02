// ترجمة سجل التدقيق لكلام مفهوم: الحدث، ونوع الهدف، وحقول التعديل — بالعربية والإنجليزية.
// أي مفتاح غير مترجم يُعرض بصيغة مقروءة (بلا شرطات سفلية) بدل النص البرمجي الخام.

import type { Locale } from "@/i18n/dictionaries";

type Pair = { ar: string; en: string };

// أنواع الأحداث (قيمة الحقل "event" داخل تفاصيل السجل)
const EVENTS: Record<string, Pair> = {
  academic_deleted: { ar: "حذف مؤهل علمي", en: "Academic qualification deleted" },
  academic_saved: { ar: "حفظ مؤهل علمي", en: "Academic qualification saved" },
  account_deleted: { ar: "حذف حساب", en: "Account deleted" },
  acknowledged: { ar: "إقرار", en: "Acknowledged" },
  activities_exported: { ar: "تصدير الأنشطة", en: "Activities exported" },
  activity_attachment_downloaded: { ar: "تنزيل مرفق نشاط", en: "Activity attachment downloaded" },
  activity_exported: { ar: "تصدير نشاط", en: "Activity exported" },
  approval_level: { ar: "مستوى المصادقة", en: "Approval level" },
  assignment_attachment_downloaded: { ar: "تنزيل مرفق تكليف", en: "Assignment attachment downloaded" },
  attachment_policy_saved: { ar: "حفظ سياسة المرفقات", en: "Attachment policy saved" },
  catalog_saved: { ar: "حفظ الدليل", en: "Catalog saved" },
  clarification_answered: { ar: "الإجابة على استيضاح", en: "Clarification answered" },
  clarification_requested: { ar: "طلب استيضاح", en: "Clarification requested" },
  commendation_file_downloaded: { ar: "تنزيل ملف كتاب شكر", en: "Commendation file downloaded" },
  commendation_issuer: { ar: "جهة كتاب الشكر", en: "Commendation issuer" },
  commendations_exported: { ar: "تصدير كتب الشكر", en: "Commendations exported" },
  contact_info_saved: { ar: "حفظ معلومات التواصل", en: "Contact info saved" },
  divisions_import_applied: { ar: "تطبيق استيراد الأقسام", en: "Divisions import applied" },
  document_archived: { ar: "أرشفة وثيقة", en: "Document archived" },
  document_downloaded: { ar: "تنزيل وثيقة", en: "Document downloaded" },
  document_restored: { ar: "استعادة وثيقة", en: "Document restored" },
  document_reviewed: { ar: "تدقيق وثيقة", en: "Document reviewed" },
  document_saved: { ar: "حفظ وثيقة", en: "Document saved" },
  document_version_downloaded: { ar: "تنزيل نسخة وثيقة", en: "Document version downloaded" },
  emergency_contact_saved: { ar: "حفظ جهة اتصال طوارئ", en: "Emergency contact saved" },
  extension_approved: { ar: "الموافقة على تحويلة", en: "Extension approved" },
  extension_rejected: { ar: "رفض تحويلة", en: "Extension rejected" },
  extension_removed: { ar: "حذف تحويلة", en: "Extension removed" },
  extension_requested: { ar: "طلب تحويلة", en: "Extension requested" },
  file_added: { ar: "إضافة ملف", en: "File added" },
  file_downloaded: { ar: "تنزيل ملف", en: "File downloaded" },
  file_replaced: { ar: "استبدال ملف", en: "File replaced" },
  hall_booked: { ar: "حجز قاعة", en: "Hall booked" },
  hall_booking_cancelled: { ar: "إلغاء حجز قاعة", en: "Hall booking cancelled" },
  hall_booking_decided: { ar: "البتّ في حجز قاعة", en: "Hall booking decided" },
  hall_photo_added: { ar: "إضافة صورة قاعة", en: "Hall photo added" },
  hall_photo_removed: { ar: "حذف صورة قاعة", en: "Hall photo removed" },
  hall_saved: { ar: "حفظ قاعة", en: "Hall saved" },
  hall_status_changed: { ar: "تغيير حالة قاعة", en: "Hall status changed" },
  institution_activated: { ar: "تفعيل مؤسسة", en: "Institution activated" },
  institution_alias_added: { ar: "إضافة اسم بديل لمؤسسة", en: "Institution alias added" },
  institution_alias_removed: { ar: "حذف اسم بديل لمؤسسة", en: "Institution alias removed" },
  leave_attachment_opened: { ar: "فتح مرفق إجازة", en: "Leave attachment opened" },
  leave_balance: { ar: "رصيد الإجازات", en: "Leave balance" },
  leave_dashboard_exported: { ar: "تصدير لوحة الإجازات", en: "Leave dashboard exported" },
  leave_decided: { ar: "البتّ في إجازة", en: "Leave decided" },
  leave_holiday: { ar: "عطلة رسمية", en: "Official holiday" },
  leave_profile: { ar: "إعداد الإجازات", en: "Leave profile" },
  leave_resubmitted: { ar: "إعادة تقديم إجازة", en: "Leave resubmitted" },
  leave_submitted: { ar: "تقديم إجازة", en: "Leave submitted" },
  leave_task_unhandled: { ar: "مهمة إجازة غير معالجة", en: "Leave task unhandled" },
  leave_type: { ar: "نوع إجازة", en: "Leave type" },
  leave_usage_decided: { ar: "البتّ في استخدام إجازة", en: "Leave usage decided" },
  leave_usage_policy: { ar: "سياسة استخدام الإجازات", en: "Leave usage policy" },
  leave_usage_policy_deleted: { ar: "حذف سياسة استخدام إجازات", en: "Leave usage policy deleted" },
  leave_workweek: { ar: "أسبوع العمل", en: "Work week" },
  leave_year_closed: { ar: "إغلاق سنة الإجازات", en: "Leave year closed" },
  letter_access: { ar: "صلاحية كتاب", en: "Letter access" },
  letter_archived: { ar: "أرشفة كتاب", en: "Letter archived" },
  letter_changed: { ar: "تعديل كتاب", en: "Letter changed" },
  letter_deadline: { ar: "موعد كتاب", en: "Letter deadline" },
  letter_disposed: { ar: "التصرّف بكتاب", en: "Letter disposed" },
  letter_drafted: { ar: "تسويد كتاب", en: "Letter drafted" },
  letter_hold: { ar: "تعليق كتاب", en: "Letter put on hold" },
  letter_printed: { ar: "طباعة كتاب", en: "Letter printed" },
  letter_registered: { ar: "تسجيل كتاب", en: "Letter registered" },
  letter_restored: { ar: "استعادة كتاب", en: "Letter restored" },
  letter_restricted: { ar: "تقييد كتاب", en: "Letter restricted" },
  letter_viewed: { ar: "عرض كتاب", en: "Letter viewed" },
  letters_linked: { ar: "ربط كتب", en: "Letters linked" },
  letters_unlinked: { ar: "فك ربط كتب", en: "Letters unlinked" },
  linked: { ar: "ربط", en: "Linked" },
  login_email_synced: { ar: "مزامنة بريد الدخول", en: "Login email synced" },
  lookup_deleted: { ar: "حذف قيمة مرجعية", en: "Lookup value deleted" },
  lookup_saved: { ar: "حفظ قيمة مرجعية", en: "Lookup value saved" },
  membership_type: { ar: "نوع العضوية", en: "Membership type" },
  numbering_policy_published: { ar: "نشر سياسة الترقيم", en: "Numbering policy published" },
  own_password_changed: { ar: "غيّر كلمة المرور الخاصة به", en: "Changed their own password" },
  password_set: { ar: "تعيين كلمة مرور", en: "Password set" },
  personal_record_saved: { ar: "حفظ الملف الوظيفي", en: "Personal record saved" },
  personal_record_self_saved: { ar: "حفظ الموظف لملفه", en: "Employee saved their own record" },
  phone_added: { ar: "إضافة هاتف", en: "Phone added" },
  phone_deactivated: { ar: "تعطيل هاتف", en: "Phone deactivated" },
  phone_edited: { ar: "تعديل هاتف", en: "Phone edited" },
  phone_primary: { ar: "تعيين هاتف رئيسي", en: "Primary phone set" },
  print_layout_deleted: { ar: "حذف قالب طباعة", en: "Print layout deleted" },
  print_layout_saved: { ar: "حفظ قالب طباعة", en: "Print layout saved" },
  profile_change_requested: { ar: "طلب تعديل ملف", en: "Profile change requested" },
  profile_policy_changed: { ar: "تغيير سياسة الملف", en: "Profile policy changed" },
  profile_saved: { ar: "حفظ الملف", en: "Profile saved" },
  published: { ar: "نشر", en: "Published" },
  qualification_deleted: { ar: "حذف مؤهل", en: "Qualification deleted" },
  qualification_saved: { ar: "حفظ مؤهل", en: "Qualification saved" },
  reassigned: { ar: "إعادة إحالة", en: "Reassigned" },
  record_change_requested: { ar: "طلب تعديل ملف", en: "Record change requested" },
  record_change_reviewed: { ar: "البتّ في طلب تعديل ملف", en: "Record change reviewed" },
  referral_escalated: { ar: "تصعيد إحالة", en: "Referral escalated" },
  retention_rule: { ar: "قاعدة حفظ", en: "Retention rule" },
  sent: { ar: "إرسال", en: "Sent" },
  support_ticket_replied: { ar: "الرد على بلاغ دعم", en: "Support ticket replied" },
  support_ticket_submitted: { ar: "تقديم بلاغ دعم", en: "Support ticket submitted" },
  system_cleaned_for_handover: { ar: "تنظيف النظام للتسليم", en: "System cleaned for handover" },
  test_accounts_purged: { ar: "حذف الحسابات التجريبية", en: "Test accounts purged" },
  tracking_settings: { ar: "إعدادات التتبّع", en: "Tracking settings" },
  unlinked: { ar: "فك ربط", en: "Unlinked" },
  withdrawn: { ar: "سحب", en: "Withdrawn" },
};

// أنواع الهدف (app_label.model)
const TARGETS: Record<string, Pair> = {
  "accounts.user": { ar: "حساب مستخدم", en: "User account" },
  "authorization.permission": { ar: "صلاحية", en: "Permission" },
  "authorization.role": { ar: "دور", en: "Role" },
  "authorization.roleassignment": { ar: "إسناد دور", en: "Role assignment" },
  "authorization.rolepermission": { ar: "صلاحية ضمن دور", en: "Role permission" },
  "authorization.scope": { ar: "نطاق صلاحية", en: "Scope" },
  "hr.personalrecord": { ar: "ملف وظيفي", en: "Personal record" },
  "hr.recordchangerequest": { ar: "طلب تعديل ملف", en: "Record change request" },
  "notifications.notification": { ar: "تبليغ", en: "Notification" },
};

// حقول التعديل (مفاتيح داخل التفاصيل)
const FIELDS: Record<string, Pair> = {
  old: { ar: "السابق", en: "Before" },
  new: { ar: "الجديد", en: "After" },
  user: { ar: "المستخدم", en: "User" },
  field: { ar: "الحقل", en: "Field" },
  is_active: { ar: "نشط", en: "Active" },
  is_staff: { ar: "موظف نظام", en: "Staff" },
  is_superuser: { ar: "مدير عام", en: "Superuser" },
  role: { ar: "الدور", en: "Role" },
  scope: { ar: "النطاق", en: "Scope" },
  profile: { ar: "الملف", en: "Profile" },
  permission: { ar: "الصلاحية", en: "Permission" },
  code: { ar: "الرمز", en: "Code" },
  name_ar: { ar: "الاسم (عربي)", en: "Name (Arabic)" },
  name_en: { ar: "الاسم (إنجليزي)", en: "Name (English)" },
  valid_from: { ar: "من تاريخ", en: "Valid from" },
  valid_until: { ar: "إلى تاريخ", en: "Valid until" },
  unit: { ar: "الوحدة", en: "Unit" },
  request: { ar: "الطلب", en: "Request" },
  fields: { ar: "الحقول", en: "Fields" },
  key: { ar: "المفتاح", en: "Key" },
  changed: { ar: "المتغيّر", en: "Changed" },
  approved: { ar: "موافَق عليه", en: "Approved" },
  reason: { ar: "السبب", en: "Reason" },
  revoke_reason: { ar: "سبب السحب", en: "Revocation reason" },
  rejection_reason: { ar: "سبب الرفض", en: "Rejection reason" },
  recipients: { ar: "المستلمون", en: "Recipients" },
  section: { ar: "القسم", en: "Section" },
  status: { ar: "الحالة", en: "Status" },
};

// أسماء حقول الملف (تظهر كقيمة للمفاتيح field/changed/fields)
const RECORD_FIELDS: Record<string, Pair> = {
  first_name_ar: { ar: "الاسم الأول (عربي)", en: "First name (Arabic)" },
  second_name_ar: { ar: "الاسم الثاني (عربي)", en: "Second name (Arabic)" },
  third_name_ar: { ar: "الاسم الثالث (عربي)", en: "Third name (Arabic)" },
  last_name_ar: { ar: "اللقب (عربي)", en: "Last name (Arabic)" },
  first_name_en: { ar: "الاسم الأول (إنجليزي)", en: "First name (English)" },
  second_name_en: { ar: "الاسم الثاني (إنجليزي)", en: "Second name (English)" },
  third_name_en: { ar: "الاسم الثالث (إنجليزي)", en: "Third name (English)" },
  last_name_en: { ar: "اللقب (إنجليزي)", en: "Last name (English)" },
  mother_name_ar: { ar: "اسم الأم (عربي)", en: "Mother's name (Arabic)" },
  mother_name_en: { ar: "اسم الأم (إنجليزي)", en: "Mother's name (English)" },
  birth_date: { ar: "تاريخ الميلاد", en: "Date of birth" },
  birth_place: { ar: "محل الميلاد", en: "Place of birth" },
  "profile.gender": { ar: "الجنس", en: "Gender" },
  "profile.marital_status": { ar: "الحالة الاجتماعية", en: "Marital status" },
  "profile.nationality": { ar: "الجنسية", en: "Nationality" },
};

// اسم حقل الملف كقيمة مقروءة؛ غير المعروف يُعرض بصيغة مقروءة بدل النص الخام
function recordFieldValue(value: string, locale: Locale): string {
  return pick(RECORD_FIELDS[value], locale, humanize(value.includes(".") ? value.split(".").pop()! : value));
}

// مفاتيح داخلية لا تُعرض للمستخدم (مفتاح منع التكرار، وعلامات النظام)
const HIDDEN = new Set(["event_key", "system", "_system"]);

// صيغة مقروءة لأي مفتاح غير مترجم: نحذف الشرطات السفلية ونجعل أول حرف كبيراً
function humanize(key: string): string {
  const text = key.replace(/_/g, " ").trim();
  return text ? text[0].toUpperCase() + text.slice(1) : key;
}

function pick(pair: Pair | undefined, locale: Locale, fallback: string): string {
  if (!pair) return fallback;
  return locale === "ar" ? pair.ar : pair.en;
}

export function eventLabel(key: string, locale: Locale): string {
  return pick(EVENTS[key], locale, humanize(key));
}

export function targetLabel(path: string | null | undefined, locale: Locale): string {
  if (!path) return "";
  const known = TARGETS[path];
  if (known) return locale === "ar" ? known.ar : known.en;
  // غير معروف: نعرض اسم النموذج فقط بصيغة مقروءة بدل app_label.model
  return humanize(path.split(".").pop() ?? path);
}

export function fieldLabel(key: string, locale: Locale): string {
  return pick(FIELDS[key], locale, humanize(key));
}

function showValue(value: unknown, locale: Locale): string {
  if (value === null || value === undefined || value === "") return locale === "ar" ? "—" : "—";
  if (typeof value === "boolean") return value ? (locale === "ar" ? "نعم" : "Yes") : (locale === "ar" ? "لا" : "No");
  if (typeof value === "string" || typeof value === "number") return String(value);
  if (Array.isArray(value)) return value.map((item) => showValue(item, locale)).join("، ");
  return JSON.stringify(value);
}

// يحوّل كائن التفاصيل إلى أسطر عربية/إنجليزية مفهومة بدل key: value البرمجي.
export function describeChanges(changes: unknown, locale: Locale): string[] {
  if (!changes || typeof changes !== "object" || Array.isArray(changes)) return [];
  const entries = Object.entries(changes as Record<string, unknown>).filter(([key]) => !HIDDEN.has(key));
  const lines: string[] = [];
  for (const [key, value] of entries) {
    // سطر الحدث: جملة وحدها بلا مفتاح
    if (key === "event" && typeof value === "string") {
      lines.unshift(eventLabel(value, locale));
      continue;
    }
    // تغيير قيمة: من X إلى Y
    if (value && typeof value === "object" && !Array.isArray(value) && "old" in (value as object) && "new" in (value as object)) {
      const row = value as { old: unknown; new: unknown };
      const from = showValue(row.old, locale);
      const to = showValue(row.new, locale);
      lines.push(locale === "ar"
        ? `${fieldLabel(key, locale)}: من «${from}» إلى «${to}»`
        : `${fieldLabel(key, locale)}: from “${from}” to “${to}”`);
      continue;
    }
    // قيمة المفتاح هي اسم حقل في الملف: نترجمه (مفرداً أو قائمة)
    if (key === "field" || key === "changed") {
      const shown = typeof value === "string" ? recordFieldValue(value, locale) : showValue(value, locale);
      lines.push(`${fieldLabel(key, locale)}: ${shown}`);
      continue;
    }
    if (key === "fields" && Array.isArray(value)) {
      const shown = value.map((item) => (typeof item === "string" ? recordFieldValue(item, locale) : showValue(item, locale))).join("، ");
      lines.push(`${fieldLabel(key, locale)}: ${shown}`);
      continue;
    }
    lines.push(`${fieldLabel(key, locale)}: ${showValue(value, locale)}`);
  }
  return lines;
}
