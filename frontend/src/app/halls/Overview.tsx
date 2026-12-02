"use client";

import { CalendarDays, ChevronLeft, ChevronRight, CircleCheck, Clock3, DoorOpen, LayoutGrid, Users } from "lucide-react";
import Link from "next/link";
import { useCallback, useState } from "react";
import { hallsApi, type Hall, type Slot } from "@/lib/halls";
import shell from "../home.module.css";
import styles from "./halls.module.css";
import { collegeNow, NewBooking, useLoad, Waiting, type Content } from "./parts";
import { StatusBadge } from "./live";
import { addDays, weekLabel, daySlots, hallBadge, summary, weekDays, weekStart } from "./week";

export type Data = { halls: Hall[]; slots: Record<number, Slot[]> };

export async function loadAll() {
  const halls = await hallsApi.halls();
  if (!halls.ok) return halls;
  // جدول كل قاعة؛ قاعة لا يحق له رؤية جدولها تظهر فارغة بدل أن تُفشل الصفحة.
  const schedules = await Promise.all(halls.data.map((hall) => hallsApi.schedule(hall.id)));
  const slots = Object.fromEntries(halls.data.map((hall, index) => {
    const result = schedules[index];
    return [hall.id, result.ok ? result.data : []];
  }));
  return { ok: true as const, data: { halls: halls.data, slots } };
}

export default function Overview({ content, booking, onBooking }: {
  content: Content; booking: Hall | "pick" | null; onBooking: (hall: Hall | "pick" | null) => void;
}) {
  const text = { ...content.overview, open: content.detail.open };
  const load = useCallback(() => loadAll(), []);
  const { data, failure, reload } = useLoad<Data>(load, content);
  const [{ today, now }] = useState(collegeNow);
  const current = weekStart(today);
  const [start, setStart] = useState(current);

  if (!data) return <section className={shell.panel}><Waiting content={content} failure={failure} retry={() => void reload()} /></section>;

  const bookable = data.halls.filter((hall) => hall.can_book && hall.is_active && !hall.closed_today);
  if (booking) {
    return (
      <section className={shell.panel}>
        <NewBooking hall={booking === "pick" ? null : booking} halls={bookable} content={content}
          onDone={() => { onBooking(null); void reload(); }} onCancel={() => onBooking(null)} />
      </section>
    );
  }

  const all = Object.values(data.slots).flat();
  const stats = summary(data.halls, all, today);
  const days = weekDays(start);
  const shown = data.halls.filter((hall) => hall.is_active);
  const cards = [
    { label: text.pending, value: stats.pending, icon: Clock3, tone: "gold" },
    { label: text.today, value: stats.today, icon: CalendarDays, tone: "gold" },
    { label: text.active, value: stats.active, icon: CircleCheck, tone: "green" },
    { label: text.total, value: stats.total, icon: LayoutGrid, tone: "gold" },
  ];

  return (
    <>
      <section className={`${shell.stats} ${styles.statsRow}`} aria-label={text.halls}>
        {cards.map((card) => (
          <article key={card.label} className={`${shell.statCard} ${styles.stat}`} data-tone={card.tone}>
            <p className={shell.statValue}>{card.value}</p>
            <span className={shell.statIcon} aria-hidden><card.icon size={22} /></span>
            <p className={shell.statLabel}>{card.label}</p>
          </article>
        ))}
      </section>

      {data.halls.length === 0 ? (
        <section className={shell.panel}><p className={styles.empty}>{content.empty}</p></section>
      ) : (
        <div className={styles.layout}>
          <section id="week" className={`${shell.panel} ${styles.week}`} aria-labelledby="week-title">
            <header className={styles.weekHead}>
              <h2 id="week-title" className={styles.title}><CalendarDays size={20} aria-hidden /> {text.week}</h2>
              <div className={styles.weekNav}>
                {/* الخادم يرسل المواعيد من أمس فصاعداً، فلا رجوع لما قبل الأسبوع الحالي. */}
                <button type="button" className={styles.round} aria-label={text.previous} disabled={start <= current} onClick={() => setStart(addDays(start, -7))}>
                  <ChevronRight size={18} aria-hidden />
                </button>
                <button type="button" className={styles.pill} aria-pressed={start === current} onClick={() => setStart(current)}>{text.thisWeek}</button>
                <bdi className={styles.weekRange} dir="ltr">{weekLabel(start)}</bdi>
                <button type="button" className={styles.round} aria-label={text.next} onClick={() => setStart(addDays(start, 7))}>
                  <ChevronLeft size={18} aria-hidden />
                </button>
              </div>
            </header>
            <div className={styles.scroll}>
              <table className={styles.grid}>
                <thead>
                  <tr>
                    <th scope="col"><span className={shell.srOnly}>{content.fields.hall}</span></th>
                    {days.map((day, index) => (
                      <th key={day} scope="col" data-today={day === today || undefined}>
                        <span className={styles.dayName}>{text.days[index]}</span>
                        <bdi className={styles.dayDate}>{day.slice(8)}/{day.slice(5, 7)}</bdi>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {shown.map((hall) => {
                    const slots = data.slots[hall.id] ?? [];
                    const free = days.every((day) => daySlots(slots, day).length === 0);
                    return (
                      <tr key={hall.id}>
                        <th scope="row"><Link href={`/halls/${hall.id}`}>{hall.name_ar}</Link></th>
                        {free ? (
                          <td colSpan={7} className={styles.freeRow}><CircleCheck size={18} aria-hidden /> {text.freeWeek}</td>
                        ) : days.map((day) => (
                          <td key={day} data-today={day === today || undefined}>
                            {daySlots(slots, day).map((slot) => (
                              <Link href={`/halls/bookings/${slot.booking}`} key={`${slot.booking}-${slot.starts_at}`} className={styles.chip} data-status={slot.status}
                                title={`${slot.purpose} · ${slot.requester} · ${content.status[slot.status]}`}>
                                <strong>{slot.purpose}</strong>
                                <bdi>{slot.from} – {slot.to}</bdi>
                              </Link>
                            ))}
                          </td>
                        ))}
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <p className={styles.legend}>
              <span data-status="APPROVED">{content.status.APPROVED}</span>
              <span data-status="PENDING">{content.status.PENDING}</span>
            </p>
          </section>

          <aside className={`${shell.panel} ${styles.side}`} aria-labelledby="halls-title">
            <h2 id="halls-title" className={styles.title}><DoorOpen size={20} aria-hidden /> {text.halls}</h2>
            <ul className={styles.cards}>
              {data.halls.map((hall) => {
                const badge = hallBadge(hall, data.slots[hall.id] ?? [], today, now);
                return (
                  <li key={hall.id}>
                    {/* كبسولة القاعة: تفتح صفحة تفاصيلها */}
                    <Link href={`/halls/${hall.id}`} className={styles.capsule} aria-label={text.open.replace("{name}", hall.name_ar)}>
                      <span className={styles.capsuleTile} aria-hidden><DoorOpen size={24} strokeWidth={1.6} /></span>
                      <span className={styles.cardText}>
                        <strong>{hall.name_ar}</strong>
                        <span className={styles.meta}>
                          {hall.number ? <bdi>{hall.number}</bdi> : null}
                          {hall.capacity ? <><Users size={14} aria-hidden /> {text.people.replace("{n}", String(hall.capacity))}</> : null}
                        </span>
                      </span>
                      <StatusBadge badge={badge} content={content} />
                      <ChevronLeft size={18} className={styles.capsuleGo} aria-hidden />
                    </Link>
                  </li>
                );
              })}
            </ul>
          </aside>
        </div>
      )}
    </>
  );
}
