// نصوص صفحات الدعم التقني (عربي/إنكليزي).
export const SUPPORT_TEXT = {
  ar: {
    title: "الدعم التقني", subtitle: "أرسل ملاحظاتك ومشاكلك واقتراحاتك على النظام، وتابع رد فريق الدعم عليها.",
    newTicket: "بلاغ جديد", kind: "النوع", section: "الجزء من النظام", priority: "الأولوية", titleField: "العنوان",
    titleHint: "جملة قصيرة تصف المشكلة أو الاقتراح", body: "التفاصيل", bodyHint: "ماذا فعلت؟ ماذا توقعت؟ ماذا حدث؟",
    images: "صور الشاشة (اختياري، حتى 3)", send: "إرسال البلاغ", sending: "جارٍ الإرسال…", sent: "أُرسل بلاغك. سيصلك إشعار عند الرد.",
    choose: "اختر…", mine: "بلاغاتي", all: "كل البلاغات", allStatuses: "كل الحالات", empty: "لا بلاغات بعد.",
    loading: "جارٍ التحميل…", failed: "تعذّر التحميل.", requester: "مقدّم البلاغ", status: "الحالة", date: "التاريخ",
    replies: "ردود", back: "رجوع إلى البلاغات", thread: "المتابعة", reply: "اكتب رداً", sendReply: "إرسال الرد",
    changeStatus: "تغيير الحالة", keepStatus: "دون تغيير", noReplies: "لا ردود بعد.", team: "فريق الدعم", oldestFirst: "الأسبق أولاً",
  },
  en: {
    title: "Technical support", subtitle: "Send your notes, problems and suggestions about the system, and follow the support team's replies.",
    newTicket: "New ticket", kind: "Type", section: "Part of the system", priority: "Priority", titleField: "Title",
    titleHint: "A short line describing the problem or idea", body: "Details", bodyHint: "What did you do? What did you expect? What happened?",
    images: "Screenshots (optional, up to 3)", send: "Send ticket", sending: "Sending…", sent: "Your ticket was sent. You'll be notified of replies.",
    choose: "Choose…", mine: "My tickets", all: "All tickets", allStatuses: "All statuses", empty: "No tickets yet.",
    loading: "Loading…", failed: "Could not load.", requester: "From", status: "Status", date: "Date",
    replies: "Replies", back: "Back to tickets", thread: "Follow-up", reply: "Write a reply", sendReply: "Send reply",
    changeStatus: "Change status", keepStatus: "No change", noReplies: "No replies yet.", team: "Support team", oldestFirst: "Oldest first",
  },
};

// رسالة خطأ واحدة مفهومة من رد الخادم.
export function errorText(error: import("@/lib/api").ApiError, failed: string): string {
  if (error.kind === "validation") return error.detail ?? Object.values(error.fields ?? {}).flat()[0] ?? failed;
  if (error.kind === "forbidden") return error.detail ?? failed;
  return failed;
}

export function supportText(locale: string) {
  return SUPPORT_TEXT[locale === "ar" ? "ar" : "en"];
}
