"use client";

import { BellRing, CalendarDays, ChevronLeft, ChevronRight, Clock3, NotebookPen, Type, UsersRound, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { assignmentsApi, type Summary } from "@/lib/assignments";
import { byDay, describeReminder, isoDay, monthRange, type ReminderKind } from "@/lib/reminders";
import styles from "../home.module.css";
import cal from "./calendar-reminders.module.css";

const WEEKS_SHOWN = 6;
const DAYS_IN_WEEK = 7;
const WEEK_START = 6;

function sameDay(a: Date, b: Date) {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

type Props = { content: Dictionary["home"]["calendar"]; locale: Locale };

export default function UniversityCalendar({ content, locale }: Props) {
  const [today] = useState(() => new Date());
  const [offset, setOffset] = useState(0);
  const [items, setItems] = useState<Map<string, Summary[]>>(new Map());
  const [picked, setPicked] = useState<string | null>(null);
  const [version, setVersion] = useState(0);

  const tag = locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB";
  const month = new Date(today.getFullYear(), today.getMonth() + offset, 1);
  const leading = (month.getDay() - WEEK_START + DAYS_IN_WEEK) % DAYS_IN_WEEK;
  const daysInMonth = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const cells = [
    ...Array.from({ length: leading }, () => null),
    ...Array.from({ length: daysInMonth }, (_, index) => new Date(month.getFullYear(), month.getMonth(), index + 1)),
  ];
  // دائماً ٦ أسابيع (٤٢ خانة) حتى يبقى ارتفاع التقويم ثابتاً وما تتمدد الشاشة مع الشهر الطويل
  while (cells.length < WEEKS_SHOWN * DAYS_IN_WEEK) cells.push(null);

  const weekdayFormat = new Intl.DateTimeFormat(tag, { weekday: locale === "ar" ? "long" : "short" });
  const weekdays = Array.from({ length: DAYS_IN_WEEK }, (_, index) =>
    weekdayFormat.format(new Date(2024, 0, 6 + index)),
  );
  const title = new Intl.DateTimeFormat(tag, { month: "long", year: "numeric" }).format(month);
  const dayFormat = new Intl.DateTimeFormat(tag, { dateStyle: "full" });
  const monthKey = isoDay(month);

  useEffect(() => {
    let alive = true;
    assignmentsApi.list("mine", { ...monthRange(new Date(monthKey)), page_size: 200 })
      .then((result) => { if (alive) setItems(result.ok ? byDay(result.data.results) : new Map()); })
      .catch(() => { if (alive) setItems(new Map()); });
    return () => { alive = false; };
  }, [monthKey, version]);

  const saved = useCallback(() => setVersion((value) => value + 1), []);

  return (
    <section className={`${styles.panel} ${styles.calendarPanel}`} aria-labelledby="calendar-title">
      <header className={styles.panelHeader}>
        <h2 id="calendar-title" className={styles.panelTitle}>
          <CalendarDays size={20} strokeWidth={1.8} aria-hidden />
          {content.title}
        </h2>
      </header>

      <div className={styles.monthBar}>
        <button type="button" className={styles.iconButton} onClick={() => setOffset((value) => value - 1)} aria-label={content.previous}>
          <ChevronRight className={styles.flip} size={18} aria-hidden />
        </button>
        <p className={styles.monthTitle} aria-live="polite">
          {title}
        </p>
        <button type="button" className={styles.iconButton} onClick={() => setOffset((value) => value + 1)} aria-label={content.next}>
          <ChevronLeft className={styles.flip} size={18} aria-hidden />
        </button>
      </div>

      <div className={styles.calendarGrid} role="grid" aria-labelledby="calendar-title">
        <div role="row" className={styles.calendarRow}>
          {weekdays.map((name) => (
            <span key={name} role="columnheader" className={styles.weekday}>
              {name}
            </span>
          ))}
        </div>
        {Array.from({ length: WEEKS_SHOWN }, (_, week) => (
          <div key={week} role="row" className={styles.calendarRow}>
            {cells.slice(week * DAYS_IN_WEEK, week * DAYS_IN_WEEK + DAYS_IN_WEEK).map((day, index) =>
              day ? (
                <button
                  type="button"
                  key={index}
                  role="gridcell"
                  className={`${styles.day} ${cal.dayButton}`}
                  data-today={sameDay(day, today) || undefined}
                  data-picked={picked === isoDay(day) || undefined}
                  aria-current={sameDay(day, today) ? "date" : undefined}
                  aria-label={dayFormat.format(day)}
                  onClick={() => setPicked(isoDay(day))}
                >
                  {day.getDate()}
                  {items.has(isoDay(day)) ? <i className={cal.dot} aria-hidden /> : null}
                </button>
              ) : (
                <span key={index} role="gridcell" className={styles.day} aria-hidden />
              ),
            )}
          </div>
        ))}
      </div>

      {picked ? (
        <DayCard
          key={picked}
          day={picked}
          content={content}
          heading={dayFormat.format(new Date(`${picked}T00:00`))}
          items={items.get(picked) ?? []}
          onClose={() => setPicked(null)}
          onSaved={saved}
        />
      ) : null}
    </section>
  );
}

const LEADS = [0, 15, 30, 60, 1440];

type CardProps = {
  day: string; heading: string; content: Props["content"]; items: Summary[];
  onClose: () => void; onSaved: () => void;
};

function DayCard({ day, heading, content, items, onClose, onSaved }: CardProps) {
  const [kind, setKind] = useState<ReminderKind>("personal");
  const [title, setTitle] = useState("");
  const [date, setDate] = useState(day);
  const [time, setTime] = useState("");
  const [notes, setNotes] = useState("");
  const [before, setBefore] = useState(30);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ tone: "ok" | "error"; text: string } | null>(null);

  const lead = (value: number) => value === 0 ? content.none : value === 60 ? content.hour : value === 1440 ? content.day
    : content.minutes.replace("{n}", String(value));

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (!title.trim()) return setMessage({ tone: "error", text: content.titleRequired });
    setBusy(true);
    setMessage(null);
    try {
      const loaded = await assignmentsApi.options();
      if (!loaded.ok) return setMessage({ tone: "error", text: content.failed });
      const options = loaded.data;
      const unit = options.my_units[0];
      if (!unit) return setMessage({ tone: "error", text: content.noUnit });
      const form = new FormData();
      form.append("title", title.trim());
      form.append("description", describeReminder({ kind, time, before, notes }));
      form.append("priority", kind === "meeting" ? "HIGH" : "NORMAL");
      form.append("unit", String(unit));
      form.append("due_date", date);
      form.append("assignees", JSON.stringify([options.me]));
      form.append("watchers", "[]");
      const created = await assignmentsApi.create(form);
      if (!created.ok) return setMessage({ tone: "error", text: ("detail" in created.error && created.error.detail) || content.failed });
      setTitle(""); setNotes(""); setTime("");
      setMessage({ tone: "ok", text: content.saved });
      onSaved();
    } catch {
      setMessage({ tone: "error", text: content.failed });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className={cal.card} role="dialog" aria-label={content.add}>
      <header className={cal.head}>
        <span className={cal.headIcon}><BellRing size={18} aria-hidden /></span>
        <div>
          <h3>{content.add}</h3>
          <small>{heading}</small>
        </div>
        <button type="button" className={cal.close} onClick={onClose} aria-label={content.close}><X size={16} aria-hidden /></button>
      </header>

      <div className={cal.list}>
        <b>{content.dayItems}</b>
        {items.length ? items.map((item) => (
          <Link key={item.id} href={`/assignments/${item.id}`} className={cal.item}>
            <i data-kind={item.priority === "HIGH" ? "meeting" : "personal"} aria-hidden />
            <span>{item.title}</span>
            <em>{content.open}</em>
          </Link>
        )) : <p>{content.dayEmpty}</p>}
      </div>

      <form className={cal.form} onSubmit={save}>
        <div className={cal.tabs} role="tablist">
          {(["personal", "meeting"] as const).map((value) => (
            <button key={value} type="button" role="tab" aria-selected={kind === value} onClick={() => setKind(value)}>
              {value === "personal" ? <BellRing size={15} aria-hidden /> : <UsersRound size={15} aria-hidden />}
              {content[value]}
            </button>
          ))}
        </div>
        <label className={cal.field}>
          <Type size={16} aria-hidden />
          <input value={title} onChange={(event) => setTitle(event.target.value)} placeholder={content.titlePlaceholder} maxLength={200} />
        </label>
        <div className={cal.pair}>
          <label className={cal.field}>
            <CalendarDays size={16} aria-hidden />
            <input type="date" value={date} onChange={(event) => setDate(event.target.value)} aria-label={content.date} required />
          </label>
          <label className={cal.field}>
            <Clock3 size={16} aria-hidden />
            <input type="time" value={time} onChange={(event) => setTime(event.target.value)} aria-label={content.time} />
          </label>
        </div>
        <label className={cal.field}>
          <NotebookPen size={16} aria-hidden />
          <textarea value={notes} onChange={(event) => setNotes(event.target.value)} placeholder={content.notes} rows={2} />
        </label>
        <label className={cal.field}>
          <BellRing size={16} aria-hidden />
          <span className={cal.leadLabel}>{content.before}</span>
          <select value={before} onChange={(event) => setBefore(Number(event.target.value))}>
            {LEADS.map((value) => <option key={value} value={value}>{lead(value)}</option>)}
          </select>
        </label>
        {message ? <p className={cal.message} data-tone={message.tone} role="status">{message.text}</p> : null}
        <button type="submit" className={cal.save} disabled={busy}>
          <BellRing size={16} aria-hidden />
          {busy ? content.saving : content.save}
        </button>
      </form>
    </div>
  );
}
