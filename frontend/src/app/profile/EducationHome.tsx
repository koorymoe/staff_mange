"use client";

import { Award, BarChart3, BookOpen, FileText, GraduationCap, Microscope, Presentation, Zap, type LucideIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { academicApi, years, type AcademicItem, type AcademicSummary } from "@/lib/academic";
import { educationApi, hrApi, type Qualification } from "@/lib/hr";
import AcademicCard, { type Tab } from "../administration/hr/education/AcademicCard";
import styles from "./education-home.module.css";

// --- التعليم بالملف الشخصي: بطاقات، أحدث المسجّل، مؤشرات سنوية، إجراءات سريعة؛ والتفاصيل تحتها ---

type Entry = { key: string; title: string; date: string; tone: Tab; label: string; icon: LucideIcon };
const TONES: Record<string, [string, string, LucideIcon]> = {
  qualifications: ["مؤهل علمي", "Qualification", GraduationCap], research: ["بحث علمي", "Research", FileText],
  training: ["دورة تدريبية", "Course", Award], teaching: ["خبرة تدريسية", "Teaching", Presentation],
};
const dateOf = (item: AcademicItem) => String(item.published_on ?? item.start_date ?? item.updated_at ?? "").slice(0, 10);

export default function EducationHome({ locale, content, loading }: { locale: Locale; content: Dictionary["home"]["hr"]["edu"]; loading: string }) {
  const ar = locale === "ar";
  const [tab, setTab] = useState<Tab>("qualifications");
  const [summary, setSummary] = useState<AcademicSummary | null>(null);
  const [complete, setComplete] = useState<{ percent: number; missing: number } | null>(null);
  const [entries, setEntries] = useState<Entry[]>([]);
  const details = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let live = true;
    void academicApi.summary("me").then((result) => { if (live && result.ok) setSummary(result.data); });
    void hrApi.summary("me").then((result) => {
      if (live && result.ok) setComplete({ percent: result.data.completeness.percent, missing: result.data.completeness.missing.length });
    });
    const label = (tone: string) => TONES[tone][ar ? 0 : 1];
    void Promise.all([
      educationApi.list("me"),
      academicApi.list("me", "research"), academicApi.list("me", "training"), academicApi.list("me", "teaching"),
    ]).then(([quals, research, training, teaching]) => {
      if (!live) return;
      const rows: Entry[] = [];
      if (quals.ok) quals.data.results.forEach((item: Qualification) => rows.push({
        key: `q${item.id}`, tone: "qualifications", label: label("qualifications"), icon: TONES.qualifications[2],
        title: [item.degree_label, item.general_specialization].filter(Boolean).join(" - "),
        date: item.award_date ?? (item.graduation_year ? `${item.graduation_year}-01-01` : item.updated_at.slice(0, 10)),
      }));
      ([["research", research], ["training", training], ["teaching", teaching]] as const).forEach(([tone, result]) => {
        if (result.ok) result.data.results.forEach((item) => rows.push({
          key: `${tone}${item.id}`, tone, label: label(tone), icon: TONES[tone][2],
          title: String(item.title ?? item.courses ?? item.institution_name ?? label(tone)).split("\n")[0], date: dateOf(item),
        }));
      });
      setEntries(rows.filter((row) => row.date).sort((a, b) => b.date.localeCompare(a.date)));
    });
    return () => { live = false; };
  }, [ar]);

  function open(next: Tab) {
    setTab(next);
    window.setTimeout(() => details.current?.scrollIntoView({ behavior: "smooth", block: "start" }), 50);
  }

  const tiles: { key: Tab; icon: LucideIcon; title: string; note: string; value: string }[] = [
    { key: "qualifications", icon: GraduationCap, title: ar ? "المؤهلات العلمية" : "Qualifications", note: ar ? "المراحل والشهادات العلمية" : "Degrees",
      value: summary ? String(summary.qualifications.completed) : "—" },
    { key: "teaching", icon: Presentation, title: ar ? "التدريس" : "Teaching", note: ar ? "المواد والخبرة التدريسية" : "Experience",
      value: summary ? years(summary.teaching.recorded_years, locale) : "—" },
    { key: "research", icon: Microscope, title: ar ? "البحوث" : "Research", note: ar ? "الإنتاج البحثي والعلمي" : "Output",
      value: summary ? String(summary.research.published) : "—" },
    { key: "training", icon: BookOpen, title: ar ? "التطوير" : "Development", note: ar ? "الدورات والشهادات التدريبية" : "Courses",
      value: summary ? String(summary.training.count) : "—" },
  ];

  // مؤشرات آخر خمس سنوات: عدد ما سُجّل بكل سنة
  const now = new Date().getFullYear();
  const bars = Array.from({ length: 5 }, (_, index) => now - 4 + index).map((year) => ({ year, value: entries.filter((row) => row.date.startsWith(String(year))).length }));
  const top = Math.max(4, ...bars.map((bar) => bar.value));
  const percent = complete?.percent ?? 0;

  const actions: { tab: Tab; icon: LucideIcon; label: string }[] = [
    { tab: "qualifications", icon: GraduationCap, label: ar ? "إضافة مؤهل" : "Add qualification" },
    { tab: "research", icon: Microscope, label: ar ? "إضافة بحث" : "Add research" },
    { tab: "training", icon: Award, label: ar ? "إضافة دورة تطويرية" : "Add course" },
    { tab: "teaching", icon: Presentation, label: ar ? "إضافة خبرة تدريسية" : "Add teaching" },
  ];

  return (
    <div className={styles.page}>
      <div className={styles.stats}>
        <div className={styles.ringCard}>
          <span className={styles.ring} style={{ "--p": `${percent * 3.6}deg` } as React.CSSProperties}><b>{complete ? `${percent}%` : "—"}</b></span>
          <div><strong>{ar ? "اكتمال الملف" : "Profile completeness"}</strong>
            <small>{complete ? (complete.missing ? (ar ? `ناقص ${complete.missing} عنصراً` : `${complete.missing} missing`) : (ar ? "مكتمل" : "Complete")) : ""}</small></div>
        </div>
        {tiles.map(({ key, icon: Icon, title, note, value }) => (
          <button key={key} type="button" className={styles.tile} aria-pressed={tab === key} onClick={() => open(key)}>
            <span className={styles.tileIcon} aria-hidden><Icon size={24} /></span>
            <span className={styles.tileText}><strong>{title}</strong><small>{note}</small></span>
            <em>{value}</em>
          </button>
        ))}
      </div>

      <div className={styles.row}>
        <section className={styles.card}>
          <h3><span aria-hidden><FileText size={18} /></span> {ar ? "أحدث البيانات المسجلة" : "Latest entries"}</h3>
          {entries.length ? (
            <ul className={styles.latest}>
              {entries.slice(0, 4).map(({ key, title, date, tone, label, icon: Icon }) => (
                <li key={key}>
                  <Icon size={18} aria-hidden />
                  <span className={styles.chip} data-tone={tone}>{label}</span>
                  <span className={styles.entry}>{title}</span>
                  <time dir="ltr">{date}</time>
                </li>
              ))}
            </ul>
          ) : <p className={styles.muted}>{ar ? "لا شيء مسجّل بعد." : "Nothing yet."}</p>}
        </section>

        <section className={styles.card}>
          <h3><span aria-hidden><BarChart3 size={18} /></span> {ar ? "مؤشرات الأداء الأكاديمي" : "Academic indicators"}</h3>
          <div className={styles.chart} role="img" aria-label={bars.map((bar) => `${bar.year}: ${bar.value}`).join("، ")}>
            <div className={styles.axis} aria-hidden>{[top, Math.round(top * 0.75), Math.round(top / 2), Math.round(top / 4), 0].map((tick, index) => <span key={index}>{tick}</span>)}</div>
            <div className={styles.bars}>
              {bars.map((bar, index) => (
                <div key={bar.year} className={styles.bar}>
                  <span className={styles.fill} style={{ blockSize: `${(bar.value / top) * 100}%`, opacity: 0.35 + index * 0.16 }}><b>{bar.value}</b></span>
                  <small>{bar.year}</small>
                </div>
              ))}
            </div>
          </div>
        </section>

        <section className={styles.card}>
          <h3><span aria-hidden><Zap size={18} /></span> {ar ? "إجراءات سريعة" : "Quick actions"}</h3>
          <div className={styles.actions}>
            {actions.map(({ tab: target, icon: Icon, label }) => (
              <button key={target} type="button" onClick={() => open(target)}><Icon size={24} aria-hidden /> {label}</button>
            ))}
          </div>
          <button type="button" className={styles.ongoing} aria-pressed={tab === "ongoing"} onClick={() => open("ongoing")}>
            {ar ? "الدراسات المستمرة والإشراف" : "Ongoing studies and supervision"}
            {summary ? <b>{summary.qualifications.ongoing + summary.supervision.ongoing}</b> : null}
          </button>
        </section>
      </div>

      <div ref={details} className={styles.details}>
        <AcademicCard userId="me" locale={locale} content={content} loading={loading} tab={tab} bare />
      </div>
    </div>
  );
}
