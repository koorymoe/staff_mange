"use client";

import { AlarmClock, CalendarClock, Check, ClipboardList, Gavel, Landmark, Undo2, User, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { hallsApi, type Booking } from "@/lib/halls";
import { loadBookingTasks } from "@/lib/halls-tasks";
import { actionProblem, isOverdue, tasksApi, type OfferedAction, type TaskRow } from "@/lib/tasks";
import { userMessage } from "@/lib/users";
import shell from "../home.module.css";
import styles from "./halls.module.css";
import { useLoad, Waiting, type Content } from "./parts";

type Row = { task: TaskRow; booking: number; details: Booking | null };

// مهام الحجز من صندوق المهام، ومع كل مهمة تفاصيل حجزها (المعالج يراها من خلال المعاملة).
async function loadRows() {
  const tasks = await loadBookingTasks();
  if (!tasks.ok) return tasks;
  const details = await Promise.all(tasks.data.map((row) => hallsApi.booking(row.booking)));
  return { ok: true as const, data: tasks.data.map((row, index) => ({ ...row, details: details[index].ok ? details[index].data : null })) };
}

export default function Approvals({ content, locale, onChange }: { content: Content; locale: Locale; onChange: () => void }) {
  const text = content.approvals;
  const load = useCallback(() => loadRows(), []);
  const { data, failure, reload } = useLoad<Row[]>(load, content);
  const [done, setDone] = useState(false);

  if (!data) return <section className={shell.panel}><Waiting content={content} failure={failure} retry={() => void reload()} /></section>;

  return (
    <section className={shell.panel}>
      <p className={styles.hint}>{text.intro}</p>
      {done ? <p className={styles.savedNote} role="status">{text.done}</p> : null}
      {data.length === 0 ? <p className={styles.empty}>{text.empty}</p> : (
        <ul className={styles.approvals}>
          {data.map((row) => (
            <ApprovalCard key={row.task.id} row={row} content={content} locale={locale}
              onDone={() => { setDone(true); void reload(); onChange(); }} />
          ))}
        </ul>
      )}
      <Decided content={content} locale={locale} />
    </section>
  );
}

// ما قرّره المستخدم سابقاً (موافقة أو رفض)، الأحدث أولاً؛ يبقى يراه بعد انتهاء المعاملة.
function Decided({ content, locale }: { content: Content; locale: Locale }) {
  const text = content.live;
  const [filter, setFilter] = useState<"APPROVED" | "REJECTED">("APPROVED");
  const load = useCallback(() => hallsApi.decided(filter), [filter]);
  const { data, failure, reload } = useLoad<Booking[]>(load, content);
  const when = (iso: string) => new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ" : "en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Baghdad" }).format(new Date(iso));
  return (
    <section className={styles.decided} aria-labelledby="decided-title">
      <header className={styles.weekHead}>
        <h2 id="decided-title" className={styles.title}><Gavel size={20} aria-hidden /> {text.decided}</h2>
        <div className={styles.mineFilters} role="group" aria-label={text.decided}>
          <button type="button" className={styles.mineFilter} aria-pressed={filter === "APPROVED"} onClick={() => setFilter("APPROVED")}>
            <Check size={16} aria-hidden /> {text.decidedApproved}
          </button>
          <button type="button" className={styles.mineFilter} aria-pressed={filter === "REJECTED"} onClick={() => setFilter("REJECTED")}>
            <X size={16} aria-hidden /> {text.decidedRejected}
          </button>
        </div>
      </header>
      {!data ? <Waiting content={content} failure={failure} retry={() => void reload()} /> : data.length === 0 ? <p className={styles.empty}>{text.decidedEmpty}</p> : (
        <ul className={styles.approvals}>
          {data.map((row) => (
            <li key={row.id} className={styles.approval}>
              <div className={styles.approvalHead}>
                <span className={styles.capsuleTile} aria-hidden><ClipboardList size={22} strokeWidth={1.6} /></span>
                <div className={styles.cardText}>
                  <strong>{row.purpose}</strong>
                  <span className={styles.meta}>
                    <Landmark size={14} aria-hidden /> {row.hall.name_ar}
                    <CalendarClock size={14} aria-hidden /> <bdi>{row.date} · {row.start_time} – {row.end_time}</bdi>
                    <User size={14} aria-hidden /> {row.requester}
                  </span>
                  {row.my_decision_at ? <span className={styles.meta}>{text.decidedOn.replace("{at}", when(row.my_decision_at))}</span> : null}
                </div>
                <span className={styles.badge} data-state={row.status === "APPROVED" ? "free" : row.status === "PENDING" ? "soon" : "busy"}>{content.status[row.status]}</span>
              </div>
              <div className={styles.approvalActions}>
                <Link href={`/halls/bookings/${row.id}`} className={styles.editLink}>{content.approvals.details}</Link>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function ApprovalCard({ row, content, locale, onDone }: { row: Row; content: Content; locale: Locale; onDone: () => void }) {
  const text = content.approvals;
  const [open, setOpen] = useState(false);
  const [actions, setActions] = useState<OfferedAction[] | null>(null);
  const [comment, setComment] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const { task, details } = row;
  const when = (iso: string) => new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ" : "en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Baghdad" }).format(new Date(iso));
  const late = isOverdue(task);

  // الإجراءات المتاحة يقررها الخادم لهذا المستخدم على هذه المهمة.
  async function toggle() {
    if (open) return setOpen(false);
    setOpen(true);
    setProblem(null);
    const result = await tasksApi.get(task.id);
    if (result.ok) setActions(result.data.can_act ? result.data.available_actions : []);
    else setProblem(userMessage(result.error, content));
  }

  async function act(action: OfferedAction) {
    if (actionProblem(action, comment)) return setProblem(text.commentRequired);
    setBusy(true);
    setProblem(null);
    const result = await tasksApi.act(task.id, action.action, comment.trim());
    setBusy(false);
    if (result.ok) onDone();
    else setProblem(userMessage(result.error as ApiError, content));
  }

  const label = (action: OfferedAction) => text.actions[action.action as keyof typeof text.actions] ?? action.label;
  const icon = (name: string) => name === "APPROVE" ? <Check size={16} aria-hidden /> : name === "REJECT" ? <X size={16} aria-hidden /> : name === "RETURN" ? <Undo2 size={16} aria-hidden /> : null;

  return (
    <li className={styles.approval} data-late={late || undefined}>
      <div className={styles.approvalHead}>
        <span className={styles.capsuleTile} aria-hidden><ClipboardList size={22} strokeWidth={1.6} /></span>
        <div className={styles.cardText}>
          <strong>{details ? details.purpose : `#${row.booking}`}</strong>
          {details ? (
            <span className={styles.meta}>
              <Landmark size={14} aria-hidden /> {details.hall.name_ar}
              <CalendarClock size={14} aria-hidden /> <bdi>{details.date} · {details.start_time} – {details.end_time}</bdi>
              <User size={14} aria-hidden /> {details.requester} · {details.organisation_unit.name_ar}
            </span>
          ) : <span className={styles.meta}>{text.hidden}</span>}
          <span className={styles.meta}>
            {text.step}: {task.step.name_ar || task.step.name_en} · {text.since} {when(task.opened_at)}
            {task.due_at ? <> · <AlarmClock size={14} aria-hidden /> {text.due} {when(task.due_at)}</> : null}
          </span>
        </div>
        {late ? <span className={styles.badge} data-state="busy">{text.overdue}</span> : null}
      </div>

      <div className={styles.approvalActions}>
        <Link href={`/halls/bookings/${row.booking}`} className={styles.editLink}>{text.details}</Link>
        <button type="button" className={styles.editLink} aria-expanded={open} onClick={() => void toggle()}>{open ? text.hide : text.act}</button>
      </div>

      {open ? (
        <div className={styles.approvalForm}>
          {actions === null && !problem ? <Waiting content={content} failure={null} retry={() => undefined} /> : null}
          {actions && actions.length === 0 ? <p className={styles.hint}>{text.noActions}</p> : null}
          {actions && actions.length > 0 ? (
            <>
              <label className={styles.commentField}>
                <span>{text.comment}</span>
                <textarea rows={2} value={comment} onChange={(event) => setComment(event.target.value)} />
              </label>
              <div className={styles.approvalButtons}>
                {actions.map((action) => (
                  <button key={action.action} type="button" disabled={busy} className={styles.actionButton} data-action={action.action} onClick={() => void act(action)}>
                    {icon(action.action)} {label(action)}
                  </button>
                ))}
              </div>
            </>
          ) : null}
          {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}
        </div>
      ) : null}
    </li>
  );
}
