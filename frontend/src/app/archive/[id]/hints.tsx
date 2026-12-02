import type { Locale } from "@/i18n/dictionaries";
import styles from "../archive.module.css";

// --- شرح مختصر تحت عنوان كل قسم بصفحة الكتاب، وتلميحات أزرارها: حتى يكون عمل كل جزء واضحاً ---

const TEXT = {
  ar: {
    info: "بيانات الكتاب الأساسية: الرقم والتاريخ والجهة والموضوع والملخص.",
    tracking: "مسار متابعة الكتاب: أحِله لشخص أو قسم ليعمل عليه بموعد، وتابع ردّه، ثم أغلق المعاملة عند انتهائها.",
    files: "النسخة الإلكترونية من الكتاب ومرفقاته: ارفع ملفاً من جهازك، أو امسح الورقة بالسكنر مباشرة.",
    thread: "سلسلة المراسلات: الكتاب الأصلي وردوده والكتب المرتبطة به، بالترتيب.",
    policy: "من يطّلع على الكتاب، وكم يُحفظ، وهل هو مجمّد لسبب قانوني. والطباعة الرسمية من هنا.",
    history: "كل ما جرى على الكتاب: من سجّله، ومن عدّله، ومن أحاله وفتح مرفقاته، ومتى.",
    nav: "أقسام الكتاب",
    sections: { info: "البيانات", tracking: "المتابعة", files: "المرفقات", thread: "المترابطة", policy: "السرية والاحتفاظ", history: "السجل" },
    tips: {
      refer: "أرسل الكتاب لشخص أو قسم ليعمل عليه بموعد محدد",
      reply: "اربط كتاب الرد على هذا الكتاب حتى تكتمل السلسلة",
      close: "أنهِ المعاملة بعد إنجازها (يمكن إعادة فتحها)",
      deadline: "حدّد موعداً لإنجاز المعاملة؛ يصل تذكير قبله وعند التأخير",
      scan: "امسح الورقة بالسكنر المربوط بهذا الجهاز وأرفقها PDF",
      upload: "ارفع ملفاً من جهازك (PDF أو صورة)",
      versions: "عرض النسخ القديمة للمرفقات المستبدلة",
      print: "طباعة رسمية للكتاب ببياناته",
      restrict: "حصر الاطلاع على الكتاب بأشخاص تحددهم فقط",
      hold: "تجميد قانوني: يمنع الإتلاف والتعديل حتى يُرفع",
      dispose: "إتلاف الكتاب بعد انتهاء مدة حفظه (يُسجَّل ولا يُسترجع)",
    },
    emptyFiles: "لا توجد نسخة إلكترونية بعد. ابدأ بمسح الكتاب الورقي بالسكنر، أو ارفع ملفه من جهازك.",
  },
  en: {
    info: "Basic details: number, date, party, subject and summary.",
    tracking: "Follow-up: refer the letter to a person or unit with a deadline, track the answer, then close it.",
    files: "The electronic copy and its attachments: upload a file or scan the paper directly.",
    thread: "Correspondence chain: the original letter, its replies and linked letters, in order.",
    policy: "Who may see the letter, how long it is kept, and any legal hold. Official printing is here.",
    history: "Everything that happened to the letter: who registered, edited, referred and opened it, and when.",
    nav: "Letter sections",
    sections: { info: "Details", tracking: "Follow-up", files: "Attachments", thread: "Linked", policy: "Confidentiality", history: "History" },
    tips: {
      refer: "Send to a person or unit to work on by a deadline", reply: "Link the reply letter to complete the chain",
      close: "Close the case when done (can be reopened)", deadline: "Set a deadline; reminders are sent before and when late",
      scan: "Scan the paper with this computer's scanner and attach it as PDF", upload: "Upload a file (PDF or image)",
      versions: "Show older versions of replaced attachments", print: "Official print of the letter",
      restrict: "Limit access to chosen people only", hold: "Legal hold: blocks disposal and edits until lifted",
      dispose: "Dispose after the retention period (recorded, irreversible)",
    },
    emptyFiles: "No electronic copy yet. Scan the paper letter, or upload its file.",
  },
};

export type HintKey = "info" | "tracking" | "files" | "thread" | "policy" | "history";

export function hints(locale: Locale) {
  return TEXT[locale === "ar" ? "ar" : "en"];
}

export function Hint({ locale, part }: { locale: Locale; part: HintKey }) {
  return <p className={styles.sectionHint}>{hints(locale)[part]}</p>;
}

export function SectionNav({ locale }: { locale: Locale }) {
  const text = hints(locale);
  return (
    <nav className={styles.sectionNav} aria-label={text.nav}>
      {(Object.keys(text.sections) as HintKey[]).map((key) => (
        <a key={key} href={`#letter-${key}`}>{text.sections[key]}</a>
      ))}
    </nav>
  );
}
