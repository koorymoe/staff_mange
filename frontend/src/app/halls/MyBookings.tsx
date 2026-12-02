"use client";

import { ArrowLeft, CalendarDays, CheckCircle2, Clock3, Eye, LayoutGrid, XCircle } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { useCallback, useState } from "react";
import { hallsApi, type Booking, type BookingStatus } from "@/lib/halls";
import college from "../../../public/halls/college.webp";
import shell from "../home.module.css";
import styles from "./halls.module.css";
import { useLoad, Waiting, type Content } from "./parts";
import { bookingCounts, bookingsBy } from "./week";

type Filter = "ALL" | "APPROVED" | "PENDING" | "CANCELLED";
const TONE: Record<BookingStatus, string> = { APPROVED: "free", PENDING: "soon", CANCELLED: "busy", REJECTED: "busy" };

// حلقة الإجمالي: قطعة لكل حالة بنسبتها من كل الطلبات.
function Donut({ parts, total, value, label, note }: {
  parts: { key: string; value: number; color: string; active: boolean }[]; total: number; value: number; label: string; note: string | null;
}) {
  const radius = 54;
  const length = 2 * Math.PI * radius;
  let offset = 0;
  return (
    <div className={styles.donut}>
      <svg viewBox="0 0 140 140" aria-hidden>
        <circle cx="70" cy="70" r={radius} className={styles.donutTrack} />
        {total > 0 ? parts.filter((part) => part.value > 0).map((part) => {
          const size = (part.value / total) * length;
          const circle = (
            <circle key={part.key} cx="70" cy="70" r={radius} stroke={part.color} className={styles.donutPart} data-dim={!part.active || undefined}
              strokeDasharray={`${size} ${length - size}`} strokeDashoffset={-offset} />
          );
          offset += size;
          return circle;
        }) : null}
      </svg>
      <span className={styles.donutText}>
        <strong>{value}</strong>
        <span>{label}</span>
        {note ? <small>{note}</small> : null}
      </span>
    </div>
  );
}

export default function MyBookings({ content }: { content: Content }) {
  const text = content.mine;
  const load = useCallback(() => hallsApi.mine(), []);
  const { data, failure, reload } = useLoad<Booking[]>(load, content);
  const [filter, setFilter] = useState<Filter>("ALL");

  if (!data) return <section className={shell.panel}><Waiting content={content} failure={failure} retry={() => void reload()} /></section>;

  const counts = bookingCounts(data);
  const rows = bookingsBy(data, filter);
  // آخر طلب ما زال قيد المعالجة: يتابعه المستخدم من البطاقة.
  const pending = data.find((row) => row.status === "PENDING") ?? null;
  const filters: { key: Filter; label: string; icon: typeof LayoutGrid; count: number; empty: string }[] = [
    { key: "ALL", label: text.all, icon: LayoutGrid, count: counts.total, empty: text.emptyAll },
    { key: "APPROVED", label: text.approved, icon: CheckCircle2, count: counts.APPROVED, empty: text.emptyApproved },
    { key: "PENDING", label: text.pending, icon: Clock3, count: counts.PENDING, empty: text.emptyPending },
    { key: "CANCELLED", label: text.cancelled, icon: XCircle, count: counts.CANCELLED, empty: text.emptyCancelled },
  ];
  const current = filters.find((item) => item.key === filter) ?? filters[0];
  const legend = [
    { key: "APPROVED", label: text.legendApproved, value: counts.APPROVED, color: "var(--primary)" },
    { key: "PENDING", label: text.legendPending, value: counts.PENDING, color: "var(--gold)" },
    { key: "CANCELLED", label: text.legendCancelled, value: counts.CANCELLED, color: "var(--danger)" },
    // المرفوضة تظهر فقط إن وُجدت، حتى يطابق مجموع الدليل الإجمالي.
    ...(counts.REJECTED ? [{ key: "REJECTED", label: text.legendRejected, value: counts.REJECTED, color: "var(--text-muted)" }] : []),
  ].map((item) => ({ ...item, active: filter === "ALL" || filter === item.key }));

  return (
    <section className={`${shell.panel} ${styles.mine}`} aria-labelledby="mine-title">
      <header className={styles.mineHead}>
        <div>
          <h2 id="mine-title" className={styles.mineTitle}><CalendarDays size={24} aria-hidden /> {text.title}</h2>
          <p className={styles.hint}>{text.subtitle}</p>
        </div>
        <div className={styles.mineFilters} role="group" aria-label={text.status}>
          {filters.map((item) => (
            <button key={item.key} type="button" className={styles.mineFilter} aria-pressed={filter === item.key} onClick={() => setFilter(item.key)}>
              <item.icon size={18} aria-hidden /> {item.label} <span className={styles.filterCount}>{item.count}</span>
            </button>
          ))}
        </div>
      </header>

      <div className={styles.mineBody}>
        <aside className={styles.follow}>
          <div className={styles.followPhoto}>
            <Image src={college} alt="" fill sizes="240px" className={styles.followImage} />
          </div>
          <p className={styles.followTitle}>
            <CheckCircle2 size={18} aria-hidden /> {pending ? text.followTitle : text.noneTitle}
          </p>
          <p className={styles.followNote}>{pending ? text.followNote : text.noneNote}</p>
          {pending ? (
            <Link href={`/halls/bookings/${pending.id}`} className={styles.followButton}>
              {text.followButton} <ArrowLeft size={16} aria-hidden />
            </Link>
          ) : null}
        </aside>

        <div className={styles.mineTable}>
          <table>
            <thead>
              <tr>
                <th scope="col">{text.number}</th>
                <th scope="col">{text.hall}</th>
                <th scope="col">{text.when}</th>
                <th scope="col">{text.status}</th>
                <th scope="col">{text.actions}</th>
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 ? (
                <tr><td colSpan={5} className={styles.empty}>{current.empty}</td></tr>
              ) : rows.map((row) => (
                <tr key={row.id}>
                  <td><bdi>#{row.id}</bdi></td>
                  <td>{row.hall.name_ar}</td>
                  <td><bdi dir="ltr">{row.date.replaceAll("-", "/")} - {row.start_time}</bdi></td>
                  <td><span className={styles.badge} data-state={TONE[row.status]}>{content.status[row.status]}</span></td>
                  <td>
                    <Link href={`/halls/bookings/${row.id}`} className={styles.editLink}>
                      <Eye size={15} aria-hidden /> {text.view}
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <aside className={styles.mineStats}>
          {/* الضغط على بند من الدليل يفلتر الجدول بحالته، وضغطه مرة ثانية يرجع للكل */}
          <ul className={styles.mineLegend}>
            {legend.map((item) => {
              const own = filters.find((row) => row.key === item.key);
              return (
                <li key={item.key}>
                  {own ? (
                    <button type="button" aria-pressed={filter === item.key} onClick={() => setFilter(filter === item.key ? "ALL" : own.key)}>
                      <i style={{ background: item.color }} aria-hidden /> <span>{item.label}</span> <strong>{item.value}</strong>
                    </button>
                  ) : (
                    <span className={styles.legendRow}><i style={{ background: item.color }} aria-hidden /> <span>{item.label}</span> <strong>{item.value}</strong></span>
                  )}
                </li>
              );
            })}
          </ul>
          <Donut parts={legend} total={counts.total} value={current.count}
            label={filter === "ALL" ? text.total : current.label} note={filter === "ALL" ? null : text.of.replace("{n}", String(counts.total))} />
        </aside>
      </div>
    </section>
  );
}
