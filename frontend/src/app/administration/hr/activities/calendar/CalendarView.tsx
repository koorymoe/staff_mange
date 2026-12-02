"use client";

import { ChevronLeft, ChevronRight, SlidersHorizontal } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { formatDate, kit, Notice } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { activitiesApi, cleanFilters, localName, monthGrid, monthSpan, onDay, type ActivitySummary, type Filters, type Options } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import styles from "./calendar.module.css";
import { ActivitiesFrame, BASE, Failed, FiltersPanel, Loading, fill, useOptions, type Content, type PageProps } from "../shared";

const LIMIT = 200;

// ترتيب اليوم داخل النشاط (1 = يوم البداية).
function dayIndex(start: string, day: string) {
  return Math.round((Date.parse(`${day}T00:00:00Z`) - Date.parse(`${start}T00:00:00Z`)) / 86_400_000) + 1;
}

// كلمتان من العنوان تكفيان في الخلية؛ العنوان كاملاً في التلميح.
function short(title: string) {
  const words = title.trim().split(/\s+/);
  return words.length > 2 ? `${words.slice(0, 2).join(" ")}…` : title;
}
type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; rows: ActivitySummary[]; count: number };

export default function CalendarView(props: PageProps) {
  return (
    <ActivitiesFrame {...props} crumb={props.dictionary.activities.tabs.calendar}>
      <Gate content={props.dictionary.activities} locale={props.locale} />
    </ActivitiesFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "denied") return <Failed message={content.denied} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return <Calendar content={content} locale={locale} options={load.options} />;
}

function Calendar({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const now = new Date();
  const [month, setMonth] = useState({ year: now.getFullYear(), month: now.getMonth() + 1 });
  const [filters, setFilters] = useState<Filters>({});
  const [showFilters, setShowFilters] = useState(false);
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const key = JSON.stringify(cleanFilters(filters));

  // كل نشاط تتقاطع أيامه مع الشهر، فالممتد بين شهرين أو سنتين يظهر في كليهما (الإحصاءات تبقى على تاريخ البداية).
  const reload = useCallback(async () => {
    const range = monthSpan(month.year, month.month);
    const result = await activitiesApi.list({ ...JSON.parse(key), ...range, state: "ACTIVE", page_size: LIMIT });
    if (result.ok) return setLoad({ status: "ready", rows: result.data.results, count: result.data.count });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [month, key, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 150);
    return () => clearTimeout(timer);
  }, [reload]);

  const shift = (delta: number) => {
    const index = month.year * 12 + (month.month - 1) + delta;
    setMonth({ year: Math.floor(index / 12), month: (index % 12) + 1 });
  };
  const weeks = monthGrid(month.year, month.month);
  const todayKey = now.toLocaleDateString("en-CA");
  const Prev = locale === "ar" ? ChevronRight : ChevronLeft;
  const Next = locale === "ar" ? ChevronLeft : ChevronRight;

  // لون ثابت لكل نوع نشاط (ثلاث درجات من هوية النظام)، مع مفتاح أسفل التقويم.
  const tones = new Map(options.types.map((type, index) => [type.id, String(index % 3)]));
  const used = load.status === "ready" ? options.types.filter((type) => load.rows.some((row) => row.type.id === type.id)) : [];
  const active = Object.values(cleanFilters(filters)).length;

  return (
    <section className={shell.panel}>
      <div className={styles.head}>
        <div className={styles.title}>
          <strong>{content.months[month.month - 1]} {month.year}</strong>
          {load.status === "ready" ? <span>{fill(content.calendar.count, load.count)}</span> : null}
        </div>
        <button type="button" className={`${kit.ghost} ${styles.filterToggle}`} aria-expanded={showFilters}
          onClick={() => setShowFilters(!showFilters)}>
          <SlidersHorizontal size={16} aria-hidden /> {content.filters.title}{active ? ` (${active})` : ""}
        </button>
        <div className={styles.nav}>
          <button type="button" aria-label={content.calendar.previous} onClick={() => shift(-1)}><Prev size={18} aria-hidden /></button>
          <button type="button" onClick={() => setMonth({ year: now.getFullYear(), month: now.getMonth() + 1 })}>{content.calendar.today}</button>
          <button type="button" aria-label={content.calendar.next} onClick={() => shift(1)}><Next size={18} aria-hidden /></button>
        </div>
      </div>
      {showFilters ? (
        <div className={styles.filters}>
          <FiltersPanel content={content} locale={locale} options={options} value={filters} onChange={setFilters}
            hide={["year", "month", "from", "to", "state"]} />
        </div>
      ) : null}
      {load.status === "loading" ? <Loading content={content} /> : load.status === "error" ? (
        <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />
      ) : (
        <>
          {load.count > LIMIT ? <Notice tone="warning">{content.calendar.truncated}</Notice> : null}
          <div className={styles.board}>
            <div className={styles.scroll}>
              <div className={styles.grid} role="grid" aria-label={`${content.months[month.month - 1]} ${month.year}`}>
                {content.weekdays.map((day, index) => (
                  <div key={day} role="columnheader" className={`${styles.weekday} ${index === 6 ? styles.weekend : ""}`}>{day}</div>
                ))}
                {weeks.flat().map((day, index) => {
                  const rows = day ? onDay(load.rows, day) : [];
                  const classes = [styles.cell, !day ? styles.outside : "", day && index % 7 === 6 ? styles.friday : "",
                    day === todayKey ? styles.today : ""].join(" ");
                  return (
                    <div key={index} role="gridcell" className={classes} aria-current={day === todayKey ? "date" : undefined}>
                      {day ? (
                        <>
                          <span className={styles.day}>{Number(day.slice(8))}</span>
                          {rows.slice(0, 3).map((row) => {
                            // الاسم يظهر في أول يوم للنشاط (أو أول يوم في الأسبوع)، وبقية أيامه شريط رفيع متصل.
                            const labelled = row.start_date === day || index % 7 === 0;
                            const end = row.end_date ?? row.start_date;
                            return (
                              <Link key={row.id} href={`${BASE}/${row.id}`} className={row.start_date === day ? styles.event : styles.cont}
                                data-tone={tones.get(row.type.id) ?? "0"} aria-label={row.title}>
                                {row.start_date === day ? <span className={styles.label}>{short(row.title)}</span> : (
                                  <>
                                    <i aria-hidden />
                                    <span className={styles.label}>
                                      {labelled ? `${short(row.title)} · ` : ""}{fill(content.calendar.dayOf, dayIndex(row.start_date, day)).replace("{total}", String(dayIndex(row.start_date, end)))}
                                    </span>
                                  </>
                                )}
                                <span className={styles.tip} role="tooltip">
                                  <strong>{row.title}</strong>
                                  <span>{localName(row.type, locale)}</span>
                                  <span>{formatDate(row.start_date, locale)}{end !== row.start_date ? ` – ${formatDate(end, locale)}` : ""}</span>
                                  {row.location ? <span>{row.location}</span> : null}
                                  <span>{fill(content.participantsCount, row.participants_count ?? 0)}</span>
                                </span>
                              </Link>
                            );
                          })}
                          {rows.length > 3 ? <span className={styles.more}>{fill(content.calendar.more, rows.length - 3)}</span> : null}
                        </>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            </div>
            {used.length ? (
              <div className={styles.foot}>
                {used.map((type) => (
                  <span key={type.id} className={styles.legend}><i data-tone={tones.get(type.id)} aria-hidden />{localName(type, locale)}</span>
                ))}
              </div>
            ) : load.count === 0 ? <div className={styles.foot}>{content.calendar.empty}</div> : null}
          </div>
        </>
      )}
    </section>
  );
}
