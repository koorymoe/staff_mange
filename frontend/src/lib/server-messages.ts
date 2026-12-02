// رسائل الخادم الإنگليزية بلا ترجمة عربية بعد: نترجم المعروف منها، ونعطي غيرها سطرًا عربيًا عامًا مع الأصل.
// الحل الدائم ترجمة الخادم نفسه (ملفات .po)؛ هذا احتياط في الواجهة فقط.
const KNOWN: Record<string, string> = {
  "The subject's unit has no active leadership position.": "لا يوجد منصب قيادي فعّال في وحدة صاحب الطلب.",
  "You do not have permission to perform this operation.": "لا تملك صلاحية تنفيذ هذه العملية.",
  "This workflow has already finished.": "انتهت هذه المعاملة.",
  "This workflow is already running on this subject.": "توجد معاملة جارية على هذا الطلب.",
  "This workflow does not exist.": "هذه المعاملة غير موجودة.",
  "This task does not exist.": "هذه المهمة غير موجودة.",
  "This record no longer exists.": "هذا السجل لم يعد موجودًا.",
  "This unit does not exist.": "هذه الوحدة غير موجودة.",
  "This request is not waiting for changes.": "هذا الطلب لا ينتظر تعديلات.",
  "Work on this request has started; it can no longer be withdrawn.": "بدأ العمل على هذا الطلب؛ لا يمكن سحبه.",
  "You head this unit, so you would handle your own request. Choose another of your units.": "أنت مسؤول هذه الوحدة فستعالج طلبك بنفسك. اختر وحدة أخرى من وحداتك.",
  "A cancellation needs a reason.": "الإلغاء يحتاج سببًا.",
  "A cancellation needs its reason.": "الإلغاء يحتاج سببًا.",
  "A revocation needs its reason.": "السحب يحتاج سببًا.",
  "An assignment cannot end before it starts.": "لا يمكن أن ينتهي التكليف قبل أن يبدأ.",
  "A membership cannot end before it starts.": "لا يمكن أن تنتهي العضوية قبل أن تبدأ.",
  "This move would create a circular reference.": "هذا النقل يجعل الوحدة تابعة لنفسها.",
  "An inactive position cannot be assigned.": "لا يمكن التكليف بمنصب غير فعّال.",
  "Nobody can give or manage a position assignment of their own.": "لا يمكن لأحد أن يمنح نفسه منصبًا أو يدير تكليفه.",
  "Nobody can give a role to themselves, or change a role they hold.": "لا يمكن لأحد أن يمنح نفسه دوراً أو يغيّر دوراً يحمله؛ يكلّفه به مسؤول آخر.",
  "Only an active superuser can manage roles and permissions.": "إدارة الأدوار والصلاحيات لمدير النظام الفعّال فقط.",
};

const ARABIC = /[؀-ۿ]/;

export function localizeServerMessage(message: string, locale: string): string {
  if (locale !== "ar" || ARABIC.test(message) || !/[A-Za-z]/.test(message)) return message;
  return KNOWN[message.trim()] ?? `تعذّر تنفيذ الطلب. (${message})`;
}

/** لغة الواجهة الحالية من وسم الصفحة؛ خارج المتصفح تبقى الرسالة كما هي. */
export function pageLocale(): string {
  return typeof document === "undefined" ? "en" : document.documentElement.lang || "ar";
}
