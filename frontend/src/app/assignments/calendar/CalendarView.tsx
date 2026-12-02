"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Notice } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { monthGrid, monthRange } from "@/lib/activities";
import { assignmentsApi, type Box, type Options, type Summary } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import grid from "../../administration/hr/activities/calendar/calendar.module.css";
import shell from "../../home.module.css";
import styles from "../assignments.module.css";
import { AssignmentsFrame, BASE, Failed, Loading, StatusPill, fill, useOptions, type Content, type PageProps } from "../shared";

const LIMIT = 200;
type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; rows: Summary[]; count: number };

export default function CalendarView(props: PageProps) {
  return (
    <AssignmentsFrame {...props} crumb={props.dictionary.assignments.tabs.calendar}>
      <Gate content={props.dictionary.assignments} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return <Calendar content={content} locale={locale} options={load.options} />;
}

// لون الشريحة حسب الحالة والتأخر: متأخرة بالأحمر، ومنجزة بالأخضر، وبانتظار المراجعة بالذهبي.
function tone(row: Summary) {
  if (row.overdue) return "late";
  if (row.status === "DONE") return "2";
  if (row.status === "IN_REVIEW") return "1";
  return "0";
}

function Calendar({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const now = new Date();
  const [month, setMonth] = useState({ year: now.getFullYear(), month: now.getMonth() + 1 });
  const [box, setBox] = useState<Box>("mine");
  const [load, setLoad] = useState<Load>({ status: "loading" });

  // المواعيد النهائية في الشهر.
  const reload = useCallback(async () => {
    const range = monthRange(month.year, month.month);
    const result = await assignmentsApi.list(box, { due_from: range.from, due_to: range.to, page_size: LIMIT, order: "due" });
    if (result.ok) return setLoad({ status: "ready", rows: result.data.results, count: result.data.count });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [month, box, content, router]);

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
  const boxes: Box[] = ["mine", "outgoing", ...(options.can_view_unit ? (["unit"] as Box[]) : [])];

  return (
    <section className={shell.panel}>
      <div className={grid.head}>
        <div className={grid.title}>
          <strong>{content.months[month.month - 1]} {month.year}</strong>
          {load.status === "ready" ? <span>{fill(content.calendar.count, load.count)}</span> : null}
        </div>
        <div className={styles.chips} style={{ margin: 0 }}>
          {boxes.map((value) => (
            <button key={value} type="button" className={styles.chip} aria-pressed={box === value} onClick={() => setBox(value)}>
              {content.tabs[value as "mine" | "outgoing" | "unit"]}
            </button>
          ))}
        </div>
        <div className={grid.nav}>
          <button type="button" aria-label={content.calendar.previous} onClick={() => shift(-1)}><Prev size={18} aria-hidden /></button>
          <button type="button" onClick={() => setMonth({ year: now.getFullYear(), month: now.getMonth() + 1 })}>{content.calendar.today}</button>
          <button type="button" aria-label={content.calendar.next} onClick={() => shift(1)}><Next size={18} aria-hidden /></button>
        </div>
      </div>
      {load.status === "loading" ? <Loading content={content} /> : load.status === "error" ? (
        <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />
      ) : (
        <>
          {load.count > LIMIT ? <Notice tone="warning">{fill(content.calendar.more, load.count - LIMIT)}</Notice> : null}
          <div className={`${grid.board} ${grid.compact}`}>
            <div className={grid.scroll}>
              <div className={grid.grid}>
                {content.weekdays.map((day, index) => (
                  <div key={day} className={`${grid.weekday} ${index === 6 ? grid.weekend : ""}`}>{day}</div>
                ))}
                {weeks.flat().map((day, index) => {
                  const rows = day ? load.rows.filter((row) => row.due_date === day) : [];
                  const classes = [grid.cell, !day ? grid.outside : "", day && index % 7 === 6 ? grid.friday : "", day === todayKey ? grid.today : ""].join(" ");
                  return (
                    <div key={index} className={classes}>
                      {day ? (
                        <>
                          <span className={grid.day}>{Number(day.slice(8))}</span>
                          {rows.slice(0, 3).map((row) => (
                            <Link key={row.id} href={`${BASE}/${row.id}`} className={grid.event} data-tone={tone(row)}
                              style={tone(row) === "late" ? { background: "var(--danger-soft)", color: "var(--danger)", borderColor: "var(--danger)" } : undefined}>
                              <span className={grid.label}>{row.title.split(/\s+/).slice(0, 2).join(" ")}{row.title.split(/\s+/).length > 2 ? "…" : ""}</span>
                              <span className={grid.tip} role="tooltip">
                                <strong>{row.title}</strong>
                                <span>{content.priority[row.priority]} · {row.assignees.map((person) => person.name).join("، ")}</span>
                                <span><StatusPill status={row.status} content={content} /></span>
                              </span>
                            </Link>
                          ))}
                          {rows.length > 3 ? <span className={grid.more}>{fill(content.calendar.more, rows.length - 3)}</span> : null}
                        </>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            </div>
          </div>
        </>
      )}
    </section>
  );
}
