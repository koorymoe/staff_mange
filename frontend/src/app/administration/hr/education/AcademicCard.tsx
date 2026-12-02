"use client";

import { Award, BookOpen, GraduationCap, Layers, Microscope, Presentation, School, UsersRound } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { academicApi, years, type AcademicItem, type AcademicSummary } from "@/lib/academic";
import AcademicSection, { type SectionSpec } from "./AcademicSection";
import EducationPanel from "./EducationPanel";
import PolicyLock from "./PolicyLock";
import { educationApi } from "@/lib/hr";
import styles from "./academic.module.css";

// --- التعليم والتطوير الأكاديمي: السجل العلمي · الخبرة التدريسية · البحوث · التطوير المهني ---

export type Tab = "qualifications" | "teaching" | "research" | "training" | "ongoing";
const opt = (key: string, ar: string, en: string): [string, string, string] => [key, ar, en];
const join = (...parts: (string | number | null | undefined)[]) => parts.filter((part) => part !== null && part !== undefined && part !== "").join(" · ");
const period = (item: AcademicItem, ar: boolean) => join(item.start_date as string, item.end_date ? `← ${item.end_date}` : ar ? "← حتى الآن" : "→ present");

const G_BASIC: [string, string] = ["الأساس", "Basics"];
const G_PERIOD: [string, string] = ["الفترة", "Period"];
const G_DETAILS: [string, string] = ["تفاصيل أخرى", "More details"];
const G_PUB: [string, string] = ["النشر", "Publication"];
const G_AUTHORS: [string, string] = ["الباحثون", "Authors"];
const G_STUDENT: [string, string] = ["الطالب والرسالة", "Student and thesis"];

const SPECS: Record<Exclude<Tab, "qualifications" | "ongoing"> | "supervision", SectionSpec> = {
  teaching: {
    section: "teaching", icon: Presentation, title: ["الخبرة التدريسية", "Teaching experience"], add: ["إضافة خبرة", "Add experience"],
    empty: ["لا خبرة تدريسية مسجّلة.", "No teaching experience yet."],
    fields: [
      { name: "kind", label: ["نوع الخبرة", "Type"], type: "select", group: G_BASIC, options: [opt("university", "تدريس جامعي", "University teaching"), opt("supervision", "إشراف علمي", "Supervision"), opt("other", "خبرة تدريسية أخرى", "Other")] },
      { name: "level", label: ["المستوى الدراسي", "Level"], type: "select", group: G_BASIC, options: [opt("", "—", "—"), opt("undergraduate", "دراسات أولية", "Undergraduate"), opt("postgraduate", "دراسات عليا", "Postgraduate"), opt("diploma", "دبلوم", "Diploma"), opt("other", "أخرى", "Other")] },
      { name: "institution", label: ["المؤسسة التعليمية", "Institution"], type: "institution", required: true, group: G_BASIC },
      { name: "start_date", label: ["من", "From"], type: "date", required: true, group: G_PERIOD },
      { name: "end_date", label: ["إلى (فارغ: حتى الآن)", "To (empty: present)"], type: "date", group: G_PERIOD },
      { name: "courses", label: ["المواد التي درّسها (مادة في كل سطر)", "Courses (one per line)"], type: "textarea", group: G_DETAILS },
      { name: "notes", label: ["ملاحظات", "Notes"], type: "textarea", group: G_DETAILS },
    ],
    headline: (item) => String(item.institution ?? ""),
    sub: (item, ar) => join(item.kind_label as string, item.level_label as string, period(item, ar),
      item.courses ? String(item.courses).split("\n").filter(Boolean).slice(0, 3).join("، ") : ""),
  },
  research: {
    section: "research", icon: Microscope, title: ["البحوث والإنتاج العلمي", "Research output"], add: ["إضافة بحث", "Add publication"],
    empty: ["لا بحوث مسجّلة.", "No publications yet."],
    fields: [
      { name: "title", label: ["عنوان البحث", "Title"], type: "text", required: true, wide: true, group: G_BASIC },
      { name: "kind", label: ["نوع النشر", "Type"], type: "select", group: G_BASIC, options: [opt("journal", "بحث في مجلة", "Journal article"), opt("conference", "بحث في مؤتمر", "Conference paper"), opt("book", "كتاب", "Book"), opt("chapter", "فصل في كتاب", "Book chapter"), opt("other", "أخرى", "Other")] },
      { name: "status", label: ["حالة النشر", "Status"], type: "select", group: G_BASIC, options: [opt("draft", "مسودة", "Draft"), opt("accepted", "مقبول للنشر", "Accepted"), opt("published", "منشور", "Published"), opt("withdrawn", "مسحوب", "Withdrawn")] },
      { name: "venue", label: ["المجلة أو المؤتمر", "Journal or conference"], type: "text", group: G_PUB },
      { name: "published_on", label: ["تاريخ النشر", "Published on"], type: "date", group: G_PUB },
      { name: "role", label: ["دور الموظف", "Role"], type: "select", group: G_AUTHORS, options: [opt("co_author", "باحث مشارك", "Co-author"), opt("first", "الباحث الأول", "First author"), opt("corresponding", "الباحث المراسل", "Corresponding"), opt("sole", "باحث منفرد", "Sole author")] },
      { name: "authors", label: ["الباحثون المشاركون (اسم في كل سطر)", "Co-authors (one per line)"], type: "textarea", group: G_AUTHORS },
      { name: "doi", label: ["المعرّف الرقمي DOI", "DOI"], type: "text", dir: "ltr", group: G_PUB },
      { name: "url", label: ["الرابط", "Link"], type: "url", dir: "ltr", group: G_PUB },
      { name: "notes", label: ["ملاحظات", "Notes"], type: "textarea", group: G_DETAILS },
    ],
    headline: (item) => String(item.title ?? ""),
    sub: (item) => join(item.kind_label as string, item.venue as string, item.published_on as string, item.role_label as string, item.doi ? `DOI ${item.doi}` : ""),
    // المنشورة منفصلة عن المسودات والمقبولة والمسحوبة
    groupBy: (item) => item.status === "published" ? ["1", "المنشورة / Published"] : item.status === "withdrawn" ? ["3", "المسحوبة / Withdrawn"] : ["2", "قيد النشر والمسودات / In progress"],
  },
  training: {
    section: "training", icon: Award, title: ["الدورات والتطوير المهني", "Training courses"], add: ["إضافة دورة", "Add course"],
    empty: ["لا دورات مسجّلة.", "No courses yet."],
    fields: [
      { name: "title", label: ["اسم الدورة", "Course"], type: "text", required: true, wide: true, group: G_BASIC },
      { name: "organiser", label: ["الجهة المنظمة", "Organiser"], type: "text", required: true, group: G_BASIC },
      { name: "field", label: ["المجال التدريبي", "Field"], type: "text", group: G_BASIC },
      { name: "start_date", label: ["من", "From"], type: "date", required: true, group: G_PERIOD },
      { name: "end_date", label: ["إلى", "To"], type: "date", group: G_PERIOD },
      { name: "hours", label: ["عدد الساعات", "Hours"], type: "number", group: G_PERIOD },
      { name: "result", label: ["النتيجة", "Result"], type: "text", group: G_DETAILS },
      { name: "notes", label: ["ملاحظات", "Notes"], type: "textarea", group: G_DETAILS },
    ],
    headline: (item) => String(item.title ?? ""),
    sub: (item, ar) => join(item.organiser as string, item.field as string, period(item, ar), item.hours ? `${item.hours} ${ar ? "ساعة" : "h"}` : "", item.result as string),
  },
  supervision: {
    section: "supervision", icon: UsersRound, title: ["الإشراف على طلبة الدراسات العليا", "Postgraduate supervision"], add: ["إضافة إشراف", "Add supervision"],
    empty: ["لا إشراف مسجّل.", "No supervision yet."],
    fields: [
      { name: "student_name", label: ["اسم الطالب", "Student"], type: "text", required: true, group: G_STUDENT },
      { name: "level", label: ["المرحلة", "Level"], type: "select", group: G_STUDENT, options: [opt("master", "ماجستير", "Master"), opt("phd", "دكتوراه", "PhD"), opt("higher_diploma", "دبلوم عالٍ", "Higher diploma")] },
      { name: "status", label: ["الحالة", "Status"], type: "select", group: G_STUDENT, options: [opt("ongoing", "مستمر", "Ongoing"), opt("completed", "منجز", "Completed"), opt("discontinued", "متوقف", "Discontinued")] },
      { name: "thesis_title", label: ["عنوان الرسالة أو الأطروحة", "Thesis title"], type: "text", wide: true, group: G_STUDENT },
      { name: "institution", label: ["الجامعة", "University"], type: "institution", group: G_STUDENT },
      { name: "start_date", label: ["من", "From"], type: "date", required: true, group: G_PERIOD },
      { name: "end_date", label: ["إلى", "To"], type: "date", group: G_PERIOD },
      { name: "notes", label: ["ملاحظات", "Notes"], type: "textarea", group: G_DETAILS },
    ],
    headline: (item) => String(item.student_name ?? ""),
    sub: (item, ar) => join(item.level_label as string, item.status_label as string, item.thesis_title as string, period(item, ar)),
  },
};

export default function AcademicCard({ userId, locale, content, loading, tab: outerTab, bare }: {
  userId: number | "me"; locale: Locale; content: Dictionary["home"]["hr"]["edu"]; loading: string;
  /** من واجهة خارجية تعرض البطاقات بنفسها: التبويب منها، والرأس والبطاقات تختفي */
  tab?: Tab; bare?: boolean;
}) {
  const ar = locale === "ar";
  const [innerTab, setTab] = useState<Tab>("qualifications");
  const tab = outerTab ?? innerTab;
  const [summary, setSummary] = useState<AcademicSummary | null>(null);
  const refresh = useCallback(() => {
    void academicApi.summary(userId).then((result) => { if (result.ok) setSummary(result.data); });
  }, [userId]);

  useEffect(() => { refresh(); }, [refresh]);

  // للموظف على ملفه: هل قسم المؤهلات مفتوح له؟ (الخادم يقرر؛ هنا للتنبيه فقط)
  const [qualLocked, setQualLocked] = useState(false);
  const [round, setRound] = useState(0);
  useEffect(() => {
    if (userId !== "me") return;
    let live = true;
    void educationApi.list("me").then((result) => { if (live) setQualLocked(result.ok && !result.data.can_edit); });
    return () => { live = false; };
  }, [userId, round]);

  const tiles: { key: Tab; icon: typeof School; title: string; note: string; value: string; sub: string }[] = [
    { key: "qualifications", icon: GraduationCap, title: ar ? "المؤهلات" : "Qualifications", note: ar ? "المراحل والشهادات العلمية" : "Degrees",
      value: summary ? String(summary.qualifications.completed) : "—",
      sub: summary?.qualifications.latest_verified ? `${ar ? "آخر موثّق" : "Latest verified"}: ${summary.qualifications.latest_verified.degree}` : ar ? "لا مؤهل موثّق بعد" : "None verified yet" },
    { key: "teaching", icon: Presentation, title: ar ? "التدريس" : "Teaching", note: ar ? "المواد والخبرة التدريسية" : "Experience",
      value: summary ? years(summary.teaching.verified_years, locale) : "—",
      sub: summary ? `${ar ? "موثّقة؛ المسجّل" : "verified; recorded"} ${years(summary.teaching.recorded_years, locale)}` : "" },
    { key: "research", icon: Microscope, title: ar ? "البحوث" : "Research", note: ar ? "الإنتاج البحثي والعلمي" : "Output",
      value: summary ? String(summary.research.published) : "—",
      sub: summary ? `${ar ? "منشور، منها موثّق" : "published, verified"} ${summary.research.verified} · ${ar ? "قيد النشر" : "in progress"} ${summary.research.in_progress}` : "" },
    { key: "training", icon: BookOpen, title: ar ? "التطوير" : "Development", note: ar ? "الدورات والشهادات التدريبية" : "Courses",
      value: summary ? String(summary.training.count) : "—",
      sub: summary ? `${summary.training.hours} ${ar ? "ساعة، الموثّق" : "h, verified"} ${summary.training.verified_hours}` : "" },
  ];

  return (
    <div className={styles.card}>
      {bare ? null : <><header className={styles.cardHead}>
        <span className={styles.cardIcon} aria-hidden><School size={22} /></span>
        <div>
          <h2>{ar ? "التعليم والتطوير الأكاديمي" : "Education and academic development"}</h2>
          <p>{ar ? "السجل العلمي · الخبرة التدريسية · البحوث · التطوير المهني" : "Degrees · Teaching · Research · Professional development"}</p>
          <small>{ar ? "الأرقام الكبيرة لما ثبت بإثبات موثّق؛ والمسجّل دون توثيق يظهر بحالته." : "Headline figures count verified records; unverified ones show their state."}</small>
        </div>
      </header>

      <div className={styles.tiles} role="tablist">
        {tiles.map((tile) => (
          <button key={tile.key} type="button" role="tab" aria-selected={tab === tile.key} className={styles.tile} onClick={() => setTab(tile.key)}>
            <span className={styles.tileIcon} aria-hidden><tile.icon size={18} /></span>
            <span className={styles.tileText}>
              <strong>{tile.title}</strong>
              <small>{tile.note}</small>
              <em>{tile.value}</em>
              <small>{tile.sub}</small>
            </span>
          </button>
        ))}
        <button type="button" role="tab" aria-selected={tab === "ongoing"} className={styles.tile} onClick={() => setTab("ongoing")}>
          <span className={styles.tileIcon} aria-hidden><Layers size={18} /></span>
          <span className={styles.tileText}>
            <strong>{ar ? "المستمرة والإشراف" : "Ongoing & supervision"}</strong>
            <small>{ar ? "دراسات جارية وإشراف" : "Studies and supervision"}</small>
            <em>{summary ? summary.qualifications.ongoing + summary.supervision.ongoing : 0}</em>
          </span>
        </button>
      </div></>}

      <div className={styles.body}>
        {tab === "qualifications" ? (
          <>
            {userId === "me" ? <PolicyLock section="qualifications" locked={qualLocked} locale={locale} onEnabled={() => setRound((value) => value + 1)} /> : null}
            <EducationPanel key={round} userId={userId} content={content} loading={loading} />
          </>
        )
          : tab === "ongoing" ? (
            <>
              <p className={styles.note}>{ar ? "الدراسة المستمرة تظهر هنا منفصلة، ولا تتحول إلى شهادة إلا بعد تسجيل إنجازها (حالتها «متخرج») وتوثيق وثيقتها. تُدار من تبويب المؤهلات." : "Ongoing studies appear here; they become a degree only once completed and verified (managed in Qualifications)."}</p>
              <p className={styles.note}>{summary ? `${ar ? "دراسات مستمرة" : "Ongoing studies"}: ${summary.qualifications.ongoing}` : ""}</p>
              <AcademicSection userId={userId} locale={locale} spec={SPECS.supervision} onChanged={refresh} />
            </>
          ) : <AcademicSection key={tab} userId={userId} locale={locale} spec={SPECS[tab]} onChanged={refresh} />}
      </div>
    </div>
  );
}
