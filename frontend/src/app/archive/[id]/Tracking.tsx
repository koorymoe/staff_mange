"use client";

import { CalendarClock, Check, CheckCheck, ListChecks, CornerDownLeft, Forward, Inbox, Link2, LoaderCircle, Lock, LockOpen, Megaphone, Paperclip, Send, Undo2 } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import {
  archiveApi, archiveMessage, newRequestId, type ArchiveFile, type Letter, type LetterRow, type Recipient, type Referral, type Tracking as TrackingState,
} from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import { Dialog, fill, useDates, type Content } from "../shared";
import { Hint, hints } from "./hints";
import track from "../tracking.module.css";

const STAGES: TrackingState[] = ["NEW", "REFERRED", "IN_PROGRESS", "ANSWERED", "CLOSED"];

type DialogKind =
  | { kind: "refer"; parent?: Referral }
  | { kind: "answer"; referral: Referral }
  | { kind: "withdraw"; referral: Referral }
  | { kind: "reply" }
  | { kind: "close" }
  | { kind: "reopen" }
  | { kind: "deadline" }
  | { kind: "escalate"; referral: Referral };

export function daysUntil(due: string | null) {
  if (!due) return null;
  const today = new Date();
  const start = Date.UTC(today.getFullYear(), today.getMonth(), today.getDate());
  const [y, m, d] = due.slice(0, 10).split("-").map(Number);
  return Math.round((Date.UTC(y, m - 1, d) - start) / 86_400_000);
}

export function DueBadge({ due, content }: { due: string | null; content: Content }) {
  const left = daysUntil(due);
  if (left === null) return null;
  const late = left < 0;
  const text = late ? fill(content.tracking.lateBy, { n: -left }) : left === 0 ? content.tracking.dueToday : fill(content.tracking.leftDays, { n: left });
  return <span className={track.state} data-state={late ? "late" : left <= 2 ? "REFERRED" : "NEW"}><CalendarClock size={12} aria-hidden /> {text}</span>;
}

export function TrackBar({ state, content }: { state: TrackingState; content: Content }) {
  const at = STAGES.indexOf(state);
  return (
    <ol className={track.track} aria-label={content.tracking.title}>
      {STAGES.map((stage, index) => (
        <li key={stage} className={track.stage} data-done={index <= at || undefined} data-current={index === at || undefined}
          aria-current={index === at ? "step" : undefined}>
          <span className={track.dot} aria-hidden>{index < at ? <Check size={12} /> : index + 1}</span>
          {content.tracking.state[stage]}
        </li>
      ))}
    </ol>
  );
}

export function TrackingChip({ state, late, content }: { state: TrackingState | null; late?: boolean; content: Content }) {
  if (!state) return null;
  return <span className={track.state} data-state={late ? "late" : state}>{late ? content.tracking.overdue : content.tracking.state[state]}</span>;
}

function who(row: Referral, content: Content) {
  return row.to_user?.name ?? (row.to_unit ? `${content.tracking.unit}: ${row.to_unit.name}` : content.none);
}

export default function TrackingPanel({ letter, content, locale, codes, onChanged, onAccess }: {
  letter: Letter; content: Content; locale: Locale; codes: readonly string[]; onChanged: () => void; onAccess: (participant: boolean) => void;
}) {
  const canEscalate = codes.includes("archive.escalate_referral");
  const dates = useDates(locale);
  const [rows, setRows] = useState<Referral[] | null>(null);
  const [canRefer, setCanRefer] = useState(false);
  const [dialog, setDialog] = useState<DialogKind | null>(null);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const result = await archiveApi.referrals(letter.id);
    if (!result.ok) return setRows([]);
    setRows(result.data.referrals);
    setCanRefer(result.data.can_refer);
    onAccess(result.data.referrals.length > 0);
  }, [letter.id, onAccess]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load, letter.tracking]);

  const depth = useMemo(() => {
    const byId = new Map((rows ?? []).map((row) => [row.id, row]));
    const level = (row: Referral): number => (row.parent && byId.has(row.parent) ? 1 + level(byId.get(row.parent)!) : 0);
    return new Map((rows ?? []).map((row) => [row.id, level(row)]));
  }, [rows]);

  if (letter.direction !== "IN" || !letter.tracking) return null;
  const closed = letter.tracking === "CLOSED";
  const archived = letter.state === "ARCHIVED";
  const open = (row: Referral) => row.status === "PENDING" || row.status === "ACKNOWLEDGED";

  async function act(action: () => Promise<{ ok: boolean; error?: unknown }>) {
    setBusy(true);
    setMessage("");
    const result = await action();
    setBusy(false);
    if (!result.ok) {
      setMessage(archiveMessage(result.error as Parameters<typeof archiveMessage>[0], content.errors));
      return false;
    }
    setDialog(null);
    await load();
    onChanged();
    return true;
  }

  return (
    <section id="letter-tracking" className={shell.panel} aria-labelledby="archive-tracking">
      <div className={styles.headerRow}>
        <div>
          <h2 id="archive-tracking" className={styles.sectionTitle}><Inbox size={16} aria-hidden /> {content.tracking.title}</h2>
          <Hint locale={locale} part="tracking" />
        </div>
        {!archived ? (
          <div className={styles.actions}>
            {canRefer && !closed ? (
              <>
                <button type="button" className={forms.primaryButton} title={hints(locale).tips.refer} onClick={() => { setMessage(""); setDialog({ kind: "refer" }); }}>
                  <Send size={15} aria-hidden /> {content.tracking.refer}
                </button>
                <button type="button" className={forms.linkButton} title={hints(locale).tips.reply} onClick={() => { setMessage(""); setDialog({ kind: "reply" }); }}>
                  <Link2 size={15} aria-hidden /> {content.tracking.reply}
                </button>
                <button type="button" className={shell.secondaryButton} title={hints(locale).tips.close} onClick={() => { setMessage(""); setDialog({ kind: "close" }); }}>
                  <Lock size={15} aria-hidden /> {content.tracking.close}
                </button>
              </>
            ) : null}
            {canRefer && closed ? (
              <button type="button" className={shell.secondaryButton} onClick={() => { setMessage(""); setDialog({ kind: "reopen" }); }}>
                <LockOpen size={15} aria-hidden /> {content.tracking.reopen}
              </button>
            ) : null}
          </div>
        ) : null}
      </div>

      <TrackBar state={letter.tracking} content={content} />

      <div className={track.head}>
        <span className={track.meta}>
          <CalendarClock size={14} aria-hidden /> {content.tracking.deadline}: <strong>{letter.due_date ? dates.day(letter.due_date) : content.tracking.noDeadline}</strong>
          {letter.urgent ? <span className={track.state} data-state="late">{content.tracking.urgent}</span> : null}
          {!closed ? <DueBadge due={letter.due_date} content={content} /> : null}
        </span>
        {canRefer && !closed && !archived ? (
          <button type="button" className={forms.linkButton} title={hints(locale).tips.deadline} onClick={() => { setMessage(""); setDialog({ kind: "deadline" }); }}>
            <CalendarClock size={15} aria-hidden /> {content.tracking.setDeadline}
          </button>
        ) : null}
      </div>

      {letter.reply_letter ? (
        <p className={track.meta}>
          {content.tracking.replyLetter}: <Link className={track.letterLink} href={`/archive/${letter.reply_letter.id}`}>{letter.reply_letter.registry_number}</Link> — {letter.reply_letter.subject}
        </p>
      ) : null}
      {closed && letter.tracking_closed_by ? (
        <p className={track.meta}>{content.tracking.closedBy}: {letter.tracking_closed_by.name} · {dates.moment(letter.tracking_closed_at)}</p>
      ) : null}
      {message && !dialog ? <p className={forms.error} role="alert">{message}</p> : null}

      {rows === null ? <p className={forms.hint}><LoaderCircle className={shell.spinner} size={16} aria-hidden /> {content.loading}</p>
        : !rows.length ? <p className={forms.empty}>{content.tracking.empty}</p> : (
          <ul className={track.list}>
            {rows.map((row) => (
              <li key={row.id} className={track.card} data-status={row.status} data-late={row.overdue || undefined}
                data-child={depth.get(row.id) ? true : undefined} style={{ marginInlineStart: `${(depth.get(row.id) ?? 0) * 22}px` }}>
                <div className={track.head}>
                  <span className={track.route}>{row.from_user?.name ?? content.none} <CornerDownLeft size={14} aria-hidden /> {who(row, content)}</span>
                  <span className={track.state} data-state={row.overdue ? "late" : row.status === "ANSWERED" ? "ANSWERED" : row.status === "PENDING" ? "REFERRED" : "IN_PROGRESS"}>
                    {row.overdue ? content.tracking.overdue : content.tracking.status[row.status]}
                  </span>
                </div>
                <p className={track.text}>{row.instruction}</p>
                <div className={track.meta}>
                  <span>{dates.moment(row.created_at)}</span>
                  {row.due_date ? <span>{fill(content.tracking.dueOn, { date: dates.day(row.due_date) })}</span> : null}
                  {row.acknowledged_at ? <span><CheckCheck size={13} aria-hidden /> {row.acknowledged_by?.name} · {dates.moment(row.acknowledged_at)}</span> : null}
                  {row.escalated_at ? <span><Megaphone size={13} aria-hidden /> {fill(content.tracking.escalated, { name: row.escalated_to?.name ?? "" })}</span> : null}
                </div>
                {row.answer ? <p className={track.answer}><strong>{row.answered_by?.name}:</strong> {row.answer}</p> : null}
                {row.files.length ? (
                  <div className={track.meta}><Paperclip size={13} aria-hidden /> {row.files.map((file) => file.original_name).join("، ")}</div>
                ) : null}
                {!archived && open(row) && (row.mine || canRefer || canEscalate) ? (
                  <div className={track.buttons}>
                    {row.mine && row.status === "PENDING" ? (
                      <button type="button" className={forms.primaryButton} disabled={busy}
                        onClick={() => void act(() => archiveApi.referralAct(row.id, "acknowledge"))}>
                        <Check size={15} aria-hidden /> {content.tracking.acknowledge}
                      </button>
                    ) : null}
                    {row.mine ? (
                      <>
                        <button type="button" className={row.status === "PENDING" ? forms.linkButton : forms.primaryButton}
                          onClick={() => { setMessage(""); setDialog({ kind: "answer", referral: row }); }}>
                          <CornerDownLeft size={15} aria-hidden /> {content.tracking.answer}
                        </button>
                        <button type="button" className={forms.linkButton} onClick={() => { setMessage(""); setDialog({ kind: "refer", parent: row }); }}>
                          <Forward size={15} aria-hidden /> {content.tracking.forward}
                        </button>
                      </>
                    ) : null}
                    {row.mine || canRefer ? (
                      <Link className={forms.linkButton} href={`/assignments?${new URLSearchParams({
                        archive: String(letter.id), title: `${letter.registry_number ?? ""} — ${letter.subject}`.slice(0, 250),
                        note: row.instruction, ...(row.due_date ? { due: row.due_date } : {}),
                      }).toString()}`}>
                        <ListChecks size={15} aria-hidden /> {content.tracking.toTask}
                      </Link>
                    ) : null}
                    {canEscalate && !row.escalated_at && !row.mine ? (
                      <button type="button" className={forms.linkButton} onClick={() => { setMessage(""); setDialog({ kind: "escalate", referral: row }); }}>
                        <Megaphone size={15} aria-hidden /> {content.tracking.escalate}
                      </button>
                    ) : null}
                    {canRefer ? (
                      <button type="button" className={forms.linkButton} onClick={() => { setMessage(""); setDialog({ kind: "withdraw", referral: row }); }}>
                        <Undo2 size={15} aria-hidden /> {content.tracking.withdraw}
                      </button>
                    ) : null}
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}

      <Dialog open={dialog !== null} onClose={() => setDialog(null)} title={
        dialog?.kind === "refer" ? content.tracking.referTitle
          : dialog?.kind === "answer" ? content.tracking.answerTitle
            : dialog?.kind === "reply" ? content.tracking.replyTitle
              : dialog?.kind === "close" ? content.tracking.close
                : dialog?.kind === "reopen" ? content.tracking.reopen
                  : dialog?.kind === "deadline" ? content.tracking.setDeadline
                    : dialog?.kind === "escalate" ? content.tracking.escalate : content.tracking.withdraw}>
        {dialog?.kind === "refer" ? (
          <ReferForm content={content} busy={busy} message={message} onCancel={() => setDialog(null)}
            onSubmit={(input) => void act(() => dialog.parent
              ? archiveApi.referralAct(dialog.parent.id, "forward", input)
              : archiveApi.refer(letter.id, input))} />
        ) : dialog?.kind === "answer" ? (
          <AnswerForm referral={dialog.referral} content={content} busy={busy} message={message} setMessage={setMessage}
            onCancel={() => setDialog(null)}
            onSubmit={(text) => void act(() => archiveApi.referralAct(dialog.referral.id, "answer", { answer: text }))} />
        ) : dialog?.kind === "reply" ? (
          <ReplyForm content={content} busy={busy} message={message} onCancel={() => setDialog(null)}
            onSubmit={(reply) => void act(() => archiveApi.track(letter.id, "reply", { reply }))} />
        ) : dialog?.kind === "deadline" ? (
          <DeadlineForm letter={letter} content={content} busy={busy} message={message} onCancel={() => setDialog(null)}
            onSubmit={(due, urgent) => void act(() => archiveApi.track(letter.id, "deadline", { due_date: due, urgent }))} />
        ) : dialog?.kind === "escalate" ? (
          <>
            <p>{content.tracking.escalateConfirm}</p>
            {message ? <p className={forms.error} role="alert">{message}</p> : null}
            <Footer content={content} busy={busy} onCancel={() => setDialog(null)}
              onConfirm={() => void act(() => archiveApi.referralAct(dialog.referral.id, "escalate"))} />
          </>
        ) : dialog ? (
          <TextForm content={content} busy={busy} message={message} onCancel={() => setDialog(null)}
            label={dialog.kind === "close" ? content.tracking.closeNote : content.tracking.reason} required={dialog.kind !== "close"}
            onSubmit={(text) => void act(() => dialog.kind === "close" ? archiveApi.track(letter.id, "close", { note: text })
              : dialog.kind === "reopen" ? archiveApi.track(letter.id, "reopen", { reason: text })
                : archiveApi.referralAct(dialog.referral.id, "withdraw", { reason: text }))} />
        ) : null}
      </Dialog>
    </section>
  );
}

// --- النماذج ---

function Footer({ content, busy, disabled, onCancel, onConfirm }: { content: Content; busy: boolean; disabled?: boolean; onCancel: () => void; onConfirm: () => void }) {
  return (
    <div className={styles.formActions}>
      <button type="button" className={forms.linkButton} onClick={onCancel}>{content.detail.cancel}</button>
      <button type="button" className={forms.primaryButton} disabled={busy || disabled} onClick={onConfirm}>
        {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {content.detail.confirm}
      </button>
    </div>
  );
}

export function RecipientPicker({ content, value, onChange }: { content: Content; value: Recipient | null; onChange: (value: Recipient | null) => void }) {
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<Recipient[]>([]);
  const [open, setOpen] = useState(false);
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => {
    window.clearTimeout(timer.current);
    if (!open) return;
    timer.current = window.setTimeout(() => {
      void archiveApi.recipients(query.trim()).then((result) => setFound(result.ok ? result.data : []));
    }, 200);
    return () => window.clearTimeout(timer.current);
  }, [query, open]);

  if (value) {
    return (
      <span className={track.picked}>
        {value.kind === "unit" ? `${content.tracking.unit}: ` : ""}{value.name}
        <button type="button" aria-label={content.detail.cancel} onClick={() => onChange(null)}>×</button>
      </span>
    );
  }
  return (
    <div className={track.picker}>
      <input value={query} placeholder={content.tracking.searchRecipient} onFocus={() => setOpen(true)}
        onBlur={() => window.setTimeout(() => setOpen(false), 150)} onChange={(event) => setQuery(event.target.value)} />
      {open && found.length ? (
        <ul className={track.options} role="listbox">
          {found.map((row) => (
            <li key={`${row.kind}-${row.id}`}>
              <button type="button" className={track.option} onMouseDown={(event) => event.preventDefault()}
                onClick={() => { onChange(row); setOpen(false); setQuery(""); }}>
                <span>{row.kind === "unit" ? `${content.tracking.unit}: ` : ""}{row.name}</span>
                {row.kind === "unit" ? <small>{row.head ? fill(content.tracking.unitHead, { name: row.head }) : content.tracking.noHead}</small> : <small>{content.tracking.person}</small>}
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  );
}

function ReferForm({ content, busy, message, onCancel, onSubmit }: {
  content: Content; busy: boolean; message: string; onCancel: () => void;
  onSubmit: (input: { to_user: number | null; to_unit: number | null; instruction: string; due_date: string | null }) => void;
}) {
  const [to, setTo] = useState<Recipient | null>(null);
  const [instruction, setInstruction] = useState("");
  const [due, setDue] = useState("");
  return (
    <>
      <label className={styles.field}>{content.tracking.recipient}<RecipientPicker content={content} value={to} onChange={setTo} /></label>
      <label className={styles.field}>
        {content.tracking.instruction}
        <textarea value={instruction} maxLength={4000} placeholder={content.tracking.instructionHint} onChange={(event) => setInstruction(event.target.value)} />
      </label>
      <label className={styles.field}>{content.tracking.due}<input type="date" value={due} onChange={(event) => setDue(event.target.value)} /></label>
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      <Footer content={content} busy={busy} disabled={!to || !instruction.trim()} onCancel={onCancel}
        onConfirm={() => to && onSubmit({
          to_user: to.kind === "user" ? to.id : null, to_unit: to.kind === "unit" ? to.id : null,
          instruction: instruction.trim(), due_date: due || null,
        })} />
    </>
  );
}

function AnswerForm({ referral, content, busy, message, setMessage, onCancel, onSubmit }: {
  referral: Referral; content: Content; busy: boolean; message: string; setMessage: (text: string) => void; onCancel: () => void; onSubmit: (text: string) => void;
}) {
  const [text, setText] = useState("");
  const [files, setFiles] = useState<ArchiveFile[]>(referral.files);
  const [uploading, setUploading] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  async function upload(file: File) {
    setUploading(true);
    setMessage("");
    const result = await archiveApi.answerFile(referral.id, file, newRequestId());
    setUploading(false);
    if (!result.ok) return setMessage(archiveMessage(result.error, content.errors));
    setFiles((current) => [...current, result.data]);
  }

  return (
    <>
      <p className={track.text}>{referral.instruction}</p>
      <label className={styles.field}>
        {content.tracking.answerText}
        <textarea value={text} maxLength={8000} onChange={(event) => setText(event.target.value)} />
      </label>
      <div className={track.buttons}>
        <input ref={input} type="file" hidden accept=".pdf,image/jpeg,image/png"
          onChange={(event) => { const file = event.target.files?.[0]; event.target.value = ""; if (file) void upload(file); }} />
        <button type="button" className={forms.linkButton} disabled={uploading} onClick={() => input.current?.click()}>
          {uploading ? <LoaderCircle className={shell.spinner} size={15} aria-hidden /> : <Paperclip size={15} aria-hidden />} {content.tracking.attach}
        </button>
        {files.length ? <span className={track.meta}>{content.tracking.attached}: {files.map((file) => file.original_name).join("، ")}</span> : null}
      </div>
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      <Footer content={content} busy={busy} disabled={!text.trim() || uploading} onCancel={onCancel} onConfirm={() => onSubmit(text.trim())} />
    </>
  );
}

function ReplyForm({ content, busy, message, onCancel, onSubmit }: { content: Content; busy: boolean; message: string; onCancel: () => void; onSubmit: (id: number) => void }) {
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<LetterRow[]>([]);
  const [picked, setPicked] = useState<LetterRow | null>(null);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void archiveApi.letters({ direction: "OUT", search: query.trim() || undefined, state: "REGISTERED" })
        .then((result) => setFound(result.ok ? result.data.results.slice(0, 8) : []));
    }, 250);
    return () => window.clearTimeout(timer);
  }, [query]);

  return (
    <>
      {picked ? (
        <span className={track.picked}>{picked.registry_number} — {picked.subject}<button type="button" aria-label={content.detail.cancel} onClick={() => setPicked(null)}>×</button></span>
      ) : (
        <>
          <input value={query} placeholder={content.tracking.replySearch} onChange={(event) => setQuery(event.target.value)} />
          <ul className={track.list}>
            {found.map((row) => (
              <li key={row.id}>
                <button type="button" className={track.option} onClick={() => setPicked(row)}>
                  <span className={styles.number}>{row.registry_number}</span>
                  <small>{row.subject}</small>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      <Footer content={content} busy={busy} disabled={!picked} onCancel={onCancel} onConfirm={() => picked && onSubmit(picked.id)} />
    </>
  );
}

function TextForm({ content, label, required, busy, message, onCancel, onSubmit }: {
  content: Content; label: string; required: boolean; busy: boolean; message: string; onCancel: () => void; onSubmit: (text: string) => void;
}) {
  const [text, setText] = useState("");
  return (
    <>
      <label className={styles.field}>{label}<textarea value={text} maxLength={1000} onChange={(event) => setText(event.target.value)} /></label>
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      <Footer content={content} busy={busy} disabled={required && !text.trim()} onCancel={onCancel} onConfirm={() => onSubmit(text.trim())} />
    </>
  );
}

function DeadlineForm({ letter, content, busy, message, onCancel, onSubmit }: {
  letter: Letter; content: Content; busy: boolean; message: string; onCancel: () => void; onSubmit: (due: string | null, urgent: boolean) => void;
}) {
  const [due, setDue] = useState(letter.due_date ?? "");
  const [urgent, setUrgent] = useState(letter.urgent);
  return (
    <>
      <label className={styles.field}>{content.tracking.deadline}<input type="date" value={due} onChange={(event) => setDue(event.target.value)} /></label>
      <label className={styles.check}><input type="checkbox" checked={urgent} onChange={(event) => setUrgent(event.target.checked)} /> {content.tracking.urgent}</label>
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      <Footer content={content} busy={busy} onCancel={onCancel} onConfirm={() => onSubmit(due || null, urgent)} />
    </>
  );
}
