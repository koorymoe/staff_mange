"use client";

import { AlertTriangle, BarChart3, BookOpen, CalendarDays, GraduationCap, Inbox, Info, Layers, LoaderCircle, ShieldCheck, Tags, UsersRound } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { academicApi, type AcademicReport } from "@/lib/academic";
import { organisationApi, type Unit } from "@/lib/organisation";
import shell from "../../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../../home/AppShell";
import { PageBanner } from "../../../../profile/DocumentsHome";
import { HR_PATH } from "../../sections";
import styles from "./report.module.css";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };

// --- تقرير التطوير الأكاديمي: يعرض ما يرسله الخادم كما هو (بنطاق صلاحية المستخدم)؛ لا حساب ولا فلترة هنا ---

const T = {
  ar: {
    title: "تقرير التطوير الأكاديمي", crumb: "تقرير التطوير",
    intro: "الدورات الأكثر شيوعاً، ومجالات التدريب، والتخصصات التي لم يتدرّب أصحابها تدريباً موثّقاً خلال الفترة المختارة.",
    scope: "يشمل الموظفين الذين تصل إليهم صلاحيتك فقط.",
    verification: "لكل رقم: المسجّل (موثّق وغير موثّق) والموثّق منه. الدورة الموثّقة لها وثيقة إثبات موثّقة من الموارد البشرية.",
    unit: "الوحدة", allUnits: "كل الوحدات في نطاقك", subtree: "تشمل الوحدات التابعة", specFilter: "التخصص", anySpec: "كل التخصصات",
    recorded: "مسجّل", verifiedShort: "موثّق", coursesTotal: "الدورات", untrainedVerified: "بلا تدريب موثّق",
    periodLabel: "الفترة", last365: "آخر 365 يوماً", calendar: "سنة تقويمية", yearLabel: "السنة", periodShown: "الفترة المعروضة: {start} — {end}",
    trainedDef: "المتدرّب: موظف له دورة واحدة على الأقل بدأت في الفترة وإثباتها موثّق. يُعدّ مرة واحدة.",
    unverifiedOnly: "سجّلوا دورات غير موثّقة فقط", pendingTitle: "دورات مسجّلة غير موثّقة (للمراجعة)", pendingNote: "لا تُعدّ تدريباً حتى يُوثَّق إثباتها.",
    person: "الموظف", startDate: "تاريخ البداية", state: "الحالة", states: { UNVERIFIED: "بلا إثبات", PENDING: "إثباتها بانتظار التوثيق", REJECTED: "إثباتها مرفوض" },
    people: "موظفون في نطاقك", trained: "تدرّبوا (موثّق)", untrainedShare: "بلا تدريب موثّق",
    courses: "الدورات الأكثر شيوعاً", fields: "مجالات التدريب", needs: "تخصصات تحتاج إلى تطوير",
    course: "الدورة", field: "المجال", times: "عدد المرات", specialization: "التخصص", staff: "أصحابه", untrained: "لم يتدرّبوا",
    none: "لا بيانات بعد.", denied: "هذا التقرير لمن يملك صلاحية على ملفات الموارد البشرية.", failed: "تعذّر تحميل التقرير.",
    back: "الشهادات والتطوير",
  },
  en: {
    title: "Academic development report", crumb: "Development report",
    intro: "Most common courses, training fields, and specialisations whose holders had no verified training in the chosen period.",
    scope: "Covers only the staff within your permission.",
    verification: "Each figure shows recorded (verified or not) and verified. A verified course has proof verified by HR.",
    unit: "Unit", allUnits: "All units in scope", subtree: "Include sub-units", specFilter: "Specialisation", anySpec: "All specialisations",
    recorded: "recorded", verifiedShort: "verified", coursesTotal: "Courses", untrainedVerified: "No verified training",
    periodLabel: "Period", last365: "Last 365 days", calendar: "Calendar year", yearLabel: "Year", periodShown: "Showing: {start} — {end}",
    trainedDef: "Trained: at least one course started in the period with verified proof. Each person counts once.",
    unverifiedOnly: "Recorded only unverified courses", pendingTitle: "Recorded unverified courses (for review)", pendingNote: "Not counted as training until verified.",
    person: "Employee", startDate: "Start", state: "State", states: { UNVERIFIED: "No proof", PENDING: "Proof pending", REJECTED: "Proof rejected" },
    people: "Staff in scope", trained: "Trained (verified)", untrainedShare: "No verified training",
    courses: "Most common courses", fields: "Training fields", needs: "Specialisations needing development",
    course: "Course", field: "Field", times: "Times", specialization: "Specialisation", staff: "Holders", untrained: "Not trained",
    none: "No data yet.", denied: "This report needs an HR records permission.", failed: "Could not load the report.",
    back: "Education",
  },
};

function Bars({ rows, label, value, verifiedLabel }: { rows: { name: string; count: number; verified: number }[]; label: string; value: string; verifiedLabel: string }) {
  const top = Math.max(1, ...rows.map((row) => row.count));
  return (
    <table className={styles.table}>
      <thead><tr><th scope="col">{label}</th><th scope="col" className={styles.num}>{value}</th><th scope="col" className={styles.num}>{verifiedLabel}</th></tr></thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.name}>
            <td>
              <span className={styles.barName}>{row.name}</span>
              <span className={styles.bar} aria-hidden><span style={{ width: `${(100 * row.count) / top}%` }} /></span>
            </td>
            <td className={styles.num}>{row.count}</td>
            <td className={styles.num} data-tone="ok">{row.verified}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Stat({ icon, value, label, sub, tone }: { icon: React.ReactNode; value: number; label: string; sub?: string; tone?: string }) {
  return (
    <div className={styles.stat} data-tone={tone}>
      <span className={styles.statIcon} aria-hidden>{icon}</span>
      <span className={styles.statText}><strong>{value}</strong><b>{label}</b>{sub ? <small>{sub}</small> : null}</span>
    </div>
  );
}

export default function ReportView({ locale, dictionary }: Props) {
  const { home, administration } = dictionary;
  const text = T[locale];
  const [data, setData] = useState<AcademicReport | "denied" | "error" | null>(null);
  const [units, setUnits] = useState<Unit[]>([]);
  const [unit, setUnit] = useState("");
  const [subtree, setSubtree] = useState(true);
  const [specialization, setSpecialization] = useState("");
  const [mode, setMode] = useState<"last_365" | "calendar">("last_365");
  const [year, setYear] = useState(new Date().getFullYear());

  useEffect(() => {
    void organisationApi.allUnits().then((result) => { if (result.ok) setUnits(result.data.filter((row) => row.is_active !== false)); });
  }, []);

  useEffect(() => {
    let live = true;
    const timer = window.setTimeout(() => {
      // الفلترة في الخادم وبنطاق الصلاحية؛ الواجهة ترسل الاختيار فقط
      void academicApi.report({ unit: unit ? Number(unit) : undefined, subtree, specialization, period: mode, year }).then((result) => {
        if (!live) return;
        setData(result.ok ? result.data : result.error.kind === "forbidden" ? "denied" : "error");
      });
    }, 300);
    return () => { live = false; window.clearTimeout(timer); };
  }, [unit, subtree, specialization, mode, year]);

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{home.hr.title}</Link></li>
              <li><Link href={`${HR_PATH}/education`}>{text.back}</Link></li>
              <li aria-current="page">{text.crumb}</li>
            </ol>
          </nav>
          <PageBanner title={text.title} subtitle={text.intro} icon={BarChart3} />

          {data === null ? <LoaderCircle size={20} className={styles.spin} aria-hidden />
            : data === "denied" ? <p className={styles.notice} role="alert"><ShieldCheck size={18} aria-hidden /> {text.denied}</p>
            : data === "error" ? <p className={styles.notice} role="alert"><AlertTriangle size={18} aria-hidden /> {text.failed}</p>
            : (
              <>
                <div className={styles.notes}>
                  <p><ShieldCheck size={15} aria-hidden /> {text.scope}</p>
                  <p><Info size={15} aria-hidden /> {text.verification}</p>
                  <p><Info size={15} aria-hidden /> {text.trainedDef}</p>
                  <p className={styles.periodShown}><CalendarDays size={15} aria-hidden /> {text.periodShown.replace("{start}", data.period.start).replace("{end}", data.period.end)}</p>
                  <span className={styles.notesArt} aria-hidden><GraduationCap size={70} strokeWidth={1.3} /></span>
                </div>

                <div className={styles.filters}>
                  <label>
                    <span><CalendarDays size={14} aria-hidden /> {text.periodLabel}</span>
                    <select value={mode} onChange={(event) => setMode(event.target.value as "last_365" | "calendar")}>
                      <option value="last_365">{text.last365}</option>
                      <option value="calendar">{text.calendar}</option>
                    </select>
                  </label>
                  {mode === "calendar" ? (
                    <label>
                      <span><CalendarDays size={14} aria-hidden /> {text.yearLabel}</span>
                      <select value={year} onChange={(event) => setYear(Number(event.target.value))}>
                        {Array.from({ length: 15 }, (_, index) => new Date().getFullYear() - index).map((value) => <option key={value} value={value}>{value}</option>)}
                      </select>
                    </label>
                  ) : null}
                  <label>
                    <span><Layers size={14} aria-hidden /> {text.unit}</span>
                    <select value={unit} onChange={(event) => setUnit(event.target.value)}>
                      <option value="">{text.allUnits}</option>
                      {units.map((row) => <option key={row.id} value={row.id}>{(locale === "ar" ? row.name_ar : null) || row.name_en}</option>)}
                    </select>
                  </label>
                  {unit ? (
                    <label className={styles.check}>
                      <input type="checkbox" checked={subtree} onChange={(event) => setSubtree(event.target.checked)} /> {text.subtree}
                    </label>
                  ) : null}
                  <label>
                    <span><GraduationCap size={14} aria-hidden /> {text.specFilter}</span>
                    <input type="search" value={specialization} placeholder={text.anySpec} onChange={(event) => setSpecialization(event.target.value)} />
                  </label>
                </div>

                <div className={styles.stats}>
                  <Stat icon={<UsersRound size={20} />} value={data.people} label={text.people} sub={text.scope} />
                  <Stat tone="blue" icon={<Layers size={20} />} value={data.courses.recorded} label={text.coursesTotal} sub={`${text.verifiedShort} ${data.courses.verified}`} />
                  <Stat tone="ok" icon={<BookOpen size={20} />} value={data.trained} label={text.trained} />
                  <Stat tone="warn" icon={<AlertTriangle size={20} />} value={Math.max(0, data.people - data.trained)} label={text.untrainedShare} sub={`${text.unverifiedOnly} ${data.with_unverified_only}`} />
                </div>

                <div className={styles.grid}>
                  <section className={styles.panel}>
                    <h2><BookOpen size={17} aria-hidden /> {text.courses}</h2>
                    {data.top_courses.length ? <Bars rows={data.top_courses.map((row) => ({ name: row.title, count: row.count, verified: row.verified }))} label={text.course} value={text.recorded} verifiedLabel={text.verifiedShort} />
                      : <p className={styles.empty}><Inbox size={34} strokeWidth={1.3} aria-hidden /> {text.none}</p>}
                  </section>
                  <section className={styles.panel}>
                    <h2><Tags size={17} aria-hidden /> {text.fields}</h2>
                    {data.top_fields.length ? <Bars rows={data.top_fields.map((row) => ({ name: row.field, count: row.count, verified: row.verified }))} label={text.field} value={text.recorded} verifiedLabel={text.verifiedShort} />
                      : <p className={styles.empty}><Inbox size={34} strokeWidth={1.3} aria-hidden /> {text.none}</p>}
                  </section>
                </div>

                <section className={styles.panel}>
                  <h2><AlertTriangle size={17} aria-hidden /> {text.needs}</h2>
                  {data.needs_development.length ? (
                    <table className={styles.table}>
                      <thead><tr><th scope="col">{text.specialization}</th><th scope="col" className={styles.num}>{text.staff}</th><th scope="col" className={styles.num}>{text.untrainedVerified}</th></tr></thead>
                      <tbody>
                        {data.needs_development.map((row) => (
                          <tr key={row.specialization}>
                            <td>{row.specialization}</td>
                            <td className={styles.num}>{row.staff}</td>
                            <td className={styles.num} data-tone={row.untrained === row.staff ? "warn" : undefined}>{row.untrained}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  ) : <p className={styles.empty}><Inbox size={34} strokeWidth={1.3} aria-hidden /> {text.none}</p>}
                </section>

                <section className={styles.panel}>
                  <h2><Info size={17} aria-hidden /> {text.pendingTitle} <span className={styles.badge}>{data.unverified_courses.length}</span></h2>
                  <p className={styles.sub}>{text.pendingNote}</p>
                  {data.unverified_courses.length ? (
                    <table className={styles.table}>
                      <thead><tr><th scope="col">{text.person}</th><th scope="col">{text.course}</th><th scope="col">{text.startDate}</th><th scope="col">{text.state}</th></tr></thead>
                      <tbody>
                        {data.unverified_courses.map((row) => (
                          <tr key={row.id}>
                            <td>{row.person}</td>
                            <td>{row.title}</td>
                            <td>{row.start_date}</td>
                            <td>{text.states[row.verification as keyof typeof text.states] ?? row.verification}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  ) : <p className={styles.empty}><Inbox size={34} strokeWidth={1.3} aria-hidden /> {text.none}</p>}
                </section>
              </>
            )}
        </div>
      )}
    </AppShell>
  );
}
