"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import Link from "next/link";
import { useCallback, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { monthGrid, monthRange } from "@/lib/activities";
import { hallsApi, type BookingStatus, type CalendarSlot, type Hall } from "@/lib/halls";
// نفس شبكة تقويم النظام (النشاطات والمهام) حتى تبدو التقاويم كلها واحدة.
import grid from "../administration/hr/activities/calendar/calendar.module.css";
import shell from "../home.module.css";
import styles from "./halls.module.css";
import { collegeNow, useLoad, Waiting, type Content } from "./parts";

const PER_DAY = 3;
const STATUSES = ["APPROVED", "PENDING", "REJECTED", "CANCELLED"] as const satisfies readonly BookingStatus[];
// ألوان التقويم المشتركة: 2 أخضر (مؤكد)، 1 ذهبي (بانتظار الموافقة).
const TONE: Record<BookingStatus, string> = { APPROVED: "2", PENDING: "1", REJECTED: "0", CANCELLED: "0" };

export default function HallsCalendar({ content, locale }: { content: Content; locale: Locale }) {
  const text = content.calendar;
  const [{ today }] = useState(collegeNow);
  const [month, setMonth] = useState(() => ({ year: Number(today.slice(0, 4)), month: Number(today.slice(5, 7)) }));
  const [hall, setHall] = useState<number | null>(null);
  const [status, setStatus] = useState<BookingStatus | null>(null);
  const range = monthRange(month.year, month.month);
  // القاعات للفلتر، ومواعيد الشهر من تقويم الخادم (يشمل الماضي، وكل القاعات ضمن نطاق المستخدم).
  const loadHalls = useCallback(() => hallsApi.halls(), []);
  const halls = useLoad<Hall[]>(loadHalls, content);
  const loadMonth = useCallback(() => hallsApi.calendar(range.from, range.to, { hall: hall ?? undefined, status: status ?? undefined }), [range.from, range.to, hall, status]);
  const { data: slots, failure, reload } = useLoad<CalendarSlot[]>(loadMonth, content);

  if (!slots && !halls.data) return <section className={shell.panel}><Waiting content={content} failure={failure ?? halls.failure} retry={() => void reload()} /></section>;

  const events = (slots ?? []).slice().sort((a, b) => a.day.localeCompare(b.day) || a.from.localeCompare(b.from));
  const weeks = monthGrid(month.year, month.month);
  const shift = (delta: number) => {
    const index = month.year * 12 + (month.month - 1) + delta;
    setMonth({ year: Math.floor(index / 12), month: (index % 12) + 1 });
  };
  const Prev = locale === "ar" ? ChevronRight : ChevronLeft;
  const Next = locale === "ar" ? ChevronLeft : ChevronRight;

  return (
    <section className={shell.panel}>
      <div className={grid.head}>
        <div className={grid.title}>
          <strong>{text.months[month.month - 1]} {month.year}</strong>
          <span>{text.count.replace("{n}", String(events.length))}</span>
        </div>
        <div className={styles.calFilters}>
          <label>
            <span className={shell.srOnly}>{text.hall}</span>
            <select value={hall ?? ""} onChange={(event) => setHall(event.target.value ? Number(event.target.value) : null)}>
              <option value="">{text.allHalls}</option>
              {(halls.data ?? []).map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
            </select>
          </label>
          <label>
            <span className={shell.srOnly}>{text.status}</span>
            <select value={status ?? ""} onChange={(event) => setStatus((event.target.value || null) as BookingStatus | null)}>
              <option value="">{content.live.calendarActive}</option>
              {STATUSES.map((value) => <option key={value} value={value}>{content.status[value]}</option>)}
            </select>
          </label>
        </div>
        <div className={grid.nav}>
          <button type="button" aria-label={text.previous} onClick={() => shift(-1)}><Prev size={18} aria-hidden /></button>
          <button type="button" onClick={() => setMonth({ year: Number(today.slice(0, 4)), month: Number(today.slice(5, 7)) })}>{text.today}</button>
          <button type="button" aria-label={text.next} onClick={() => shift(1)}><Next size={18} aria-hidden /></button>
        </div>
      </div>

      {failure ? <p className={styles.problem} role="alert">{failure}</p> : null}
      <div className={grid.board}>
        <div className={grid.scroll}>
          <div className={grid.grid}>
            {text.weekdays.map((day, index) => (
              <div key={day} className={`${grid.weekday} ${index === 6 ? grid.weekend : ""}`}>{day}</div>
            ))}
            {weeks.flat().map((day, index) => {
              const rows = day ? events.filter((row) => row.day === day) : [];
              const classes = [grid.cell, !day ? grid.outside : "", day && index % 7 === 6 ? grid.friday : "", day === today ? grid.today : ""].join(" ");
              return (
                <div key={index} className={classes}>
                  {day ? (
                    <>
                      <span className={grid.day}>{Number(day.slice(8))}</span>
                      {rows.slice(0, PER_DAY).map((row) => (
                        <Link key={`${row.booking}-${row.starts_at}`} href={`/halls/bookings/${row.booking}`} className={grid.event} data-tone={TONE[row.status]}>
                          <span className={grid.label}><bdi>{row.from}</bdi> {row.hall.name_ar}</span>
                          <span className={grid.tip} role="tooltip">
                            <strong>{row.purpose}</strong>
                            <span>{row.hall.name_ar} · <bdi>{row.from} – {row.to}</bdi></span>
                            <span>{row.requester} · {content.status[row.status]}</span>
                          </span>
                        </Link>
                      ))}
                      {rows.length > PER_DAY ? <span className={grid.more}>{text.more.replace("{n}", String(rows.length - PER_DAY))}</span> : null}
                    </>
                  ) : null}
                </div>
              );
            })}
          </div>
        </div>
        <div className={grid.foot}>
          <span className={grid.legend}><i data-tone="2" /> {content.status.APPROVED}</span>
          <span className={grid.legend}><i data-tone="1" /> {content.status.PENDING}</span>
          <span>{text.note}</span>
        </div>
      </div>
    </section>
  );
}
