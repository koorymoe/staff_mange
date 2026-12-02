"use client";

import {
  Ban, CalendarClock, CalendarPlus, CheckCheck, CircleDot, ClipboardList, Eye, MailCheck, MessageSquare, Paperclip, Pencil, Play, Plus, Send,
  TrendingUp, Undo2, Upload, UserRoundCog, Users, X, Crown, Lock, Pause, PlayCircle, MessageCircleQuestion, Link2, Search,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { kit, Notice, Section, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { assignmentsApi, elapsed, localName, type Detail, type EventKind, type LinkKind, type LinkTarget, type Options } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import shell from "../../home.module.css";
import PersonPicker from "../../administration/hr/activities/PersonPicker";
import AssignmentForm from "../AssignmentForm";
import styles from "../assignments.module.css";
import { AssignmentsFrame, Avatars, BASE, DueChip, Failed, Loading, Row, StatusPill, TimingChip, fill, useOptions, type Content, type PageProps } from "../shared";

type Load = { status: "loading" } | { status: "missing" } | { status: "error"; message: string } | { status: "ready"; row: Detail };
type Prompt = "submit" | "approve" | "return" | "cancel" | "progress" | "extension" | "reject_extension" | "hold" | "clarify" | "answer"
  | "reassign" | null;

const ICONS: Record<EventKind, typeof CircleDot> = {
  CREATED: Plus, STARTED: Play, PROGRESS: TrendingUp, SUBMITTED: Send, RETURNED: Undo2, APPROVED: CheckCheck, COMPLETED: CheckCheck,
  EDITED: Pencil, CANCELLED: Ban, COMMENT: MessageSquare, ATTACHMENT: Paperclip, ACKNOWLEDGED: MailCheck, REASSIGNED: UserRoundCog,
  CLARIFY_ASK: MessageCircleQuestion, CLARIFY_ANS: MessageSquare,
  SENT: Send, HELD: Pause, RESUMED: PlayCircle, ENDORSED: CheckCheck,
  EXT_REQUEST: CalendarPlus, EXT_APPROVED: CalendarClock, EXT_REJECTED: X,
};

export default function DetailView({ id, ...props }: PageProps & { id: number }) {
  return (
    <AssignmentsFrame {...props} crumb={`#${id}`}>
      <Gate id={id} content={props.dictionary.assignments} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ id, content, locale }: { id: number; content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return <Task id={id} content={content} locale={locale} options={load.options} />;
}

function Task({ id, content, locale, options }: { id: number; content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const [mode, setMode] = useState<"view" | "edit" | "subtask">("view");
  const [prompt, setPrompt] = useState<Prompt>(null);
  const [note, setNote] = useState("");
  const [percent, setPercent] = useState(0);
  const [newDue, setNewDue] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [move, setMove] = useState<{ from: string; to: number | null }>({ from: "", to: null });
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState(false);

  const reload = useCallback(async () => {
    const result = await assignmentsApi.get(id);
    if (result.ok) return setLoad({ status: "ready", row: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "not_found") return setLoad({ status: "missing" });
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [id, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 0);
    return () => clearTimeout(timer);
  }, [reload]);

  const failed = (error: ApiError) => setNotice({
    tone: "error",
    text: error.kind === "validation" ? error.detail ?? (Object.values(error.fields).flat().join(" ") || content.failed) : userMessage(error, content),
  });

  async function act(action: Parameters<typeof assignmentsApi.act>[1], body: Record<string, unknown> = {}) {
    setBusy(true);
    const result = await assignmentsApi.act(id, action, body);
    setBusy(false);
    if (!result.ok) return failed(result.error);
    setLoad({ status: "ready", row: result.data });
    setPrompt(null);
    setNote("");
    setNotice(action === "comment" ? null : { tone: "success", text: content.saved });
    return true;
  }

  // التسليم: يُرفق المستند أولاً (إن اختير)، ثم يُرسل الإنجاز بملخصه.
  async function submitWork() {
    if (files.length) {
      setBusy(true);
      const uploaded = await assignmentsApi.attach(id, files);
      setBusy(false);
      if (!uploaded.ok) return failed(uploaded.error);
      setFiles([]);
    }
    return act("submit", { note });
  }

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "missing") return <Failed message={content.notFound} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />;
  const { row } = load;

  if (mode !== "view") {
    return (
      <section className={shell.panel}>
        <AssignmentForm content={content} locale={locale} options={options} row={mode === "edit" ? row : null} parent={mode === "subtask" ? row : null}
          onCancel={() => setMode("view")}
          onSaved={(saved) => { setMode("view"); if (saved !== row.id) router.push(`${BASE}/${saved}`); else void reload(); }} />
      </section>
    );
  }

  const can = row.can;
  const promptText = prompt === "reassign" ? content.reassign.why : prompt === "submit" ? `${content.review.submitTitle} — ${content.review.summary}` : prompt === "clarify" ? content.review.clarifyWhy
    : prompt === "answer" ? content.review.answerWhy : prompt === "hold" ? content.prompts.hold : prompt === "extension" ? content.extension.why : prompt === "reject_extension" ? content.extension.rejectWhy
    : prompt ? content.prompts[prompt] : "";
  const required = prompt === "return" || prompt === "cancel" || prompt === "extension" || prompt === "reject_extension" || prompt === "hold"
    || prompt === "clarify" || prompt === "answer" || prompt === "reassign" || (prompt === "submit" && row.kind !== "PERSONAL");
  const acknowledged = new Set(row.acknowledged.map((entry) => entry.user));

  return (
    <>
      <section className={shell.panel}>
        <div className={styles.hero} data-priority={row.priority}>
          <div className={styles.top} style={{ marginBlockEnd: 0 }}>
            <div>
              {row.parent ? <Link href={`${BASE}/${row.parent}`} className={kit.hint}>{content.detail.parent} #{row.parent}</Link> : null}
              <h2>{row.title}</h2>
            </div>
            <StatusPill status={row.status} content={content} />
          </div>
          <div className={styles.meta}>
            <DueChip row={row} content={content} locale={locale} />
            <TimingChip row={row} content={content} />
            <span>{content.priority[row.priority]}</span>
            {row.type ? <span className={styles.type}>{localName(row.type, locale)}</span> : null}
            {row.kind === "PERSONAL" ? <span className={styles.personal}>{content.modes.personalTag}</span> : null}
            {row.stage_order ? <span className={styles.type}>{fill(content.modes.stageOf, row.stage_order)}</span> : null}
            <span>{localName(row.unit, locale)}</span>
          </div>
          <TimeTrack row={row} content={content} locale={locale} />
          {row.status === "DRAFT" ? <Notice tone="info">{content.draft.note}</Notice> : null}
          {row.status === "ON_HOLD" ? <Notice tone="warning">{fill(content.track.hold, row.hold_reason)}</Notice> : null}
          {row.description ? <p style={{ margin: 0, whiteSpace: "pre-wrap", lineHeight: 1.8 }}>{row.description}</p> : null}
          {row.status === "CANCELLED" ? <Notice tone="error">{content.detail.cancelled}: {row.cancel_reason}</Notice> : null}
          {can.review ? <Notice tone="warning">{content.detail.reviewNote}</Notice> : null}
          {row.pending_clarification ? (
            <div className={styles.callout} data-tone="gold">
              <MessageCircleQuestion size={20} aria-hidden />
              <span>
                {content.review.asked.replace("{who}", row.pending_clarification.by.name)}
                <small>{row.pending_clarification.question}</small>
              </span>
              {can.answer ? <button type="button" className={kit.primary} onClick={() => setPrompt("answer")}>{content.review.answer}</button>
                : <small>{content.review.waitingAnswer}</small>}
            </div>
          ) : null}
          {row.blocking ? (
            <Link href={`${BASE}/${row.blocking.id}`} className={styles.callout} data-tone={row.blocking.overdue ? "danger" : undefined}
              style={{ textDecoration: "none" }}>
              <Lock size={20} aria-hidden />
              <span>
                {row.blocking.overdue ? content.blocking.title : content.blocking.waiting}: {fill(content.blocking.stage, row.blocking.order)} — {row.blocking.title}
                <small>
                  {content.blocking.owner}: {row.blocking.lead?.name ?? "—"}
                  {row.blocking.overdue ? ` · ${content.blocking.late}` : ""}
                </small>
              </span>
            </Link>
          ) : null}
          {can.acknowledge ? (
            <div className={styles.callout}>
              <MailCheck size={20} aria-hidden />
              <span>{content.receipt.ask}</span>
              <button type="button" className={kit.primary} disabled={busy} onClick={() => void act("acknowledge")}>{content.receipt.confirm}</button>
            </div>
          ) : null}
          {row.pending_extension ? (
            <div className={styles.callout} data-tone="gold">
              <CalendarPlus size={20} aria-hidden />
              <span>
                {fill(content.extension.pending, formatDate(row.pending_extension.due_date, locale)).replace("{who}", row.pending_extension.by.name)}
                <small>{row.pending_extension.reason}</small>
              </span>
              {can.decide_extension ? (
                <span className={styles.actions}>
                  <button type="button" className={kit.primary} disabled={busy} onClick={() => void act("extension-decision", { approve: true })}>
                    {content.extension.approve}
                  </button>
                  <button type="button" className={kit.ghost} onClick={() => setPrompt("reject_extension")}>{content.extension.reject}</button>
                </span>
              ) : null}
            </div>
          ) : null}

          <div className={styles.actions}>
            {can.send ? <button type="button" className={kit.primary} disabled={busy} onClick={() => void act("send")}><Send size={16} aria-hidden /> {content.draft.send}</button> : null}
            {can.resume ? <button type="button" className={kit.primary} disabled={busy} onClick={() => void act("resume")}><Play size={16} aria-hidden /> {content.actions.resume}</button> : null}
            {can.start ? <button type="button" className={kit.primary} disabled={busy} onClick={() => void act("start")}><Play size={16} aria-hidden /> {content.actions.start}</button> : null}
            {can.progress ? <button type="button" className={kit.ghost} onClick={() => { setPercent(row.progress); setPrompt("progress"); }}><TrendingUp size={16} aria-hidden /> {content.fields.progress}</button> : null}
            {can.extend ? <button type="button" className={kit.ghost} onClick={() => setPrompt("extension")}><CalendarPlus size={16} aria-hidden /> {content.extension.request}</button> : null}
            {can.submit ? <button type="button" className={kit.primary} onClick={() => setPrompt("submit")}><Send size={16} aria-hidden /> {content.actions.submit}</button> : null}
            {can.review ? <button type="button" className={kit.primary} onClick={() => setPrompt("approve")}><CheckCheck size={16} aria-hidden /> {content.actions.approve}</button> : null}
            {can.review ? <button type="button" className={kit.ghost} onClick={() => setPrompt("return")}><Undo2 size={16} aria-hidden /> {content.actions.return}</button> : null}
            {can.clarify ? <button type="button" className={kit.ghost} onClick={() => setPrompt("clarify")}><MessageCircleQuestion size={16} aria-hidden /> {content.review.clarify}</button> : null}
            {can.hold ? <button type="button" className={kit.ghost} onClick={() => setPrompt("hold")}><Pause size={16} aria-hidden /> {content.actions.hold}</button> : null}
            {can.subtask ? <button type="button" className={kit.ghost} onClick={() => setMode("subtask")}><Plus size={16} aria-hidden /> {content.actions.subtask}</button> : null}
            {can.attach ? (
              <label className={kit.ghost} style={{ cursor: "pointer" }}>
                <Upload size={16} aria-hidden /> {content.actions.attach}
                <input type="file" multiple accept=".pdf,.jpg,.jpeg,.png" hidden onChange={async (event) => {
                  const files = Array.from(event.target.files ?? []);
                  event.target.value = "";
                  if (!files.length) return;
                  const result = await assignmentsApi.attach(id, files);
                  if (!result.ok) return failed(result.error);
                  setLoad({ status: "ready", row: result.data });
                }} />
              </label>
            ) : null}
            {can.reassign ? <button type="button" className={kit.ghost} onClick={() => { setMove({ from: String(row.lead?.id ?? ""), to: null }); setPrompt("reassign"); }}>
              <UserRoundCog size={16} aria-hidden /> {content.reassign.action}</button> : null}
            {can.edit ? <button type="button" className={kit.ghost} onClick={() => setMode("edit")}><Pencil size={16} aria-hidden /> {content.edit}</button> : null}
            {can.cancel ? <button type="button" className={kit.danger} onClick={() => setPrompt("cancel")}><Ban size={16} aria-hidden /> {content.actions.cancel}</button> : null}
          </div>

          {prompt ? (
            <div className={styles.prompt}>
              <strong>{promptText}</strong>
              {prompt === "reassign" ? (
                <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 10 }}>
                  <label className={kit.field}>
                    <span className={kit.label}>{content.reassign.from}</span>
                    <select className={kit.select} value={move.from} onChange={(event) => setMove({ ...move, from: event.target.value })}>
                      {row.team.map((member) => <option key={member.person.id} value={member.person.id}>{member.person.name}</option>)}
                    </select>
                  </label>
                  <div className={kit.field} role="group" aria-label={content.reassign.to}>
                    <span className={kit.label}>{content.reassign.to}</span>
                    <PersonPicker people={options.staff.filter((person) => !row.team.some((member) => member.person.id === person.id))}
                      selected={move.to ? options.staff.filter((person) => person.id === move.to) : []} placeholder={content.searchPeople}
                      emptyLabel={content.noMatch} removeLabel={content.remove}
                      onAdd={(person) => setMove({ ...move, to: person.id })} onRemove={() => setMove({ ...move, to: null })} />
                  </div>
                </div>
              ) : null}
              {prompt === "submit" ? (
                <>
                  <small className={kit.hint}>{content.review.summaryHint}</small>
                  <label className={kit.field}>
                    <span className={kit.label}>{content.review.file}</span>
                    <input type="file" multiple accept=".pdf,.jpg,.jpeg,.png" className={kit.input}
                      onChange={(event) => setFiles(Array.from(event.target.files ?? []))} />
                  </label>
                  {row.requires_attachment ? <small className={kit.error}>{content.review.fileRequired}</small> : null}
                </>
              ) : null}
              {prompt === "extension" ? (
                <input type="date" className={kit.input} value={newDue} min={row.due_date ?? undefined} onChange={(event) => setNewDue(event.target.value)}
                  aria-label={content.extension.newDue} />
              ) : null}
              {prompt === "progress" ? (
                <label className={styles.bar} style={{ gap: 12 }}>
                  <input type="range" min={0} max={100} step={5} value={percent} onChange={(event) => setPercent(Number(event.target.value))}
                    style={{ flex: 1, accentColor: "var(--primary)" }} />
                  <b>{percent}%</b>
                </label>
              ) : null}
              <textarea className={kit.textarea} rows={2} value={note} onChange={(event) => setNote(event.target.value)} autoFocus />
              <div className={styles.actions}>
                <button type="button" className={prompt === "cancel" || prompt === "return" ? kit.danger : kit.primary}
                  disabled={busy || (required && !note.trim()) || (prompt === "extension" && !newDue) || (prompt === "reassign" && (!move.from || !move.to))}
                  onClick={() => void (prompt === "cancel" ? act("cancel", { reason: note })
                    : prompt === "hold" ? act("hold", { reason: note })
                    : prompt === "submit" ? submitWork()
                    : prompt === "reassign" ? act("reassign", { from_user: Number(move.from), to_user: move.to, reason: note })
                    : prompt === "clarify" || prompt === "answer" ? act(prompt, { note })
                    : prompt === "progress" ? act("progress", { progress: percent, note })
                    : prompt === "extension" ? act("extension", { due_date: newDue, reason: note })
                    : prompt === "reject_extension" ? act("extension-decision", { approve: false, note })
                    : act(prompt, { note }))}>
                  {prompt === "progress" ? content.actions.progress : prompt === "extension" ? content.extension.send
                    : prompt === "reject_extension" ? content.extension.reject : prompt === "hold" ? content.actions.hold
                    : prompt === "submit" ? (row.requires_review && row.kind !== "PERSONAL" ? content.review.send : content.review.sendClose)
                    : prompt === "clarify" ? content.review.clarify : prompt === "answer" ? content.review.answer
                    : prompt === "reassign" ? content.reassign.action : content.actions[prompt]}
                </button>
                <button type="button" className={kit.ghost} onClick={() => { setPrompt(null); setNote(""); }}>{content.cancel}</button>
              </div>
            </div>
          ) : null}
          {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}

          <div className={styles.facts}>
            {/* الأدوار الأربعة منفصلة: المكلِّف، ومسؤول التنفيذ، والمتابعة، والاعتماد. */}
            <div className={styles.fact}><small>{content.modes.roles.creator}</small>{row.created_by.name}</div>
            <div className={styles.fact}>
              <small>{content.modes.roles.lead}</small>
              <span className={styles.people}>
                {row.lead ? (
                  <span data-ok={acknowledged.has(row.lead.id) || undefined}
                    title={acknowledged.has(row.lead.id) ? content.receipt.done : content.receipt.waiting}>
                    <Crown size={14} aria-hidden /> {row.lead.name} {acknowledged.has(row.lead.id) ? <MailCheck size={14} aria-hidden /> : null}
                  </span>
                ) : null}
              </span>
            </div>
            <div className={styles.fact}><small>{content.modes.roles.follow}</small>{row.watchers.length ? row.watchers.map((p) => p.name).join("، ") : "—"}</div>
            <div className={styles.fact}>
              <small>{content.modes.roles.approve}</small>
              {row.kind === "PERSONAL" ? content.modes.personalTag : !row.requires_review ? content.settings.direct : row.reviewer?.name ?? content.detail.reviewerSelf}
            </div>
            {row.target_unit ? <div className={styles.fact}><small>{content.modes.toUnit}</small>{localName(row.target_unit, locale)}</div> : null}
            {row.start_date ? <div className={styles.fact}><small>{content.fields.start_date}</small>{formatDate(row.start_date, locale)}</div> : null}
            <div className={styles.fact}><small>{content.detail.createdAt}</small>{formatDate(row.created_at, locale, true)}</div>
            {row.completed_at ? <div className={styles.fact}><small>{content.detail.completedAt}</small>{formatDate(row.completed_at, locale, true)}</div> : null}
          </div>
        </div>
      </section>

      {row.team.length > 1 ? (
        <section className={shell.panel}>
          <Section icon={Users} title={`${content.modes.teamTitle} (${row.team.length})`}>
            <div className={styles.teamTable}>
              {row.team.map((member) => (
                <div key={member.person.id} className={styles.teamRow} data-lead={member.lead || undefined}>
                  <span className={styles.lead} aria-pressed={member.lead} title={member.lead ? content.modes.lead : undefined}>
                    {member.lead ? <Crown size={15} aria-hidden /> : <Avatars people={[member.person]} />}
                  </span>
                  <strong>
                    {member.person.name}{" "}
                    {member.acknowledged ? <MailCheck size={14} aria-hidden style={{ color: "var(--success)" }} /> : null}
                  </strong>
                  <span className={kit.hint}>{member.part || "—"}</span>
                  {member.due_date ? <DueChip row={{ due_date: member.due_date, status: row.status }} content={content} locale={locale} />
                    : <span className={kit.hint}>—</span>}
                </div>
              ))}
            </div>
          </Section>
        </section>
      ) : null}

      {row.subtasks.length ? (
        <section className={shell.panel}>
          <Section icon={ClipboardList} title={`${row.staged ? content.modes.stagesField : content.detail.subtasks} (${row.subtasks.length})`}>
            {row.staged ? (
              <ol className={styles.stepper}>
                {row.subtasks.map((child) => (
                  <li key={child.id} data-done={child.status === "DONE" || undefined} data-locked={child.locked || undefined}>
                    <span className={styles.stepNo}>{child.locked ? <Lock size={14} aria-hidden /> : child.status === "DONE" ? <CheckCheck size={15} aria-hidden /> : child.stage_order}</span>
                    <div className={styles.main}>
                      <Link href={`${BASE}/${child.id}`}>{child.title}</Link>
                      <div className={styles.meta}>
                        {child.lead ? <span><Crown size={13} aria-hidden /> {child.lead.name}</span> : null}
                        <DueChip row={child} content={content} locale={locale} />
                        {child.locked ? <span>{content.modes.locked}</span> : null}
                      </div>
                    </div>
                    <StatusPill status={child.status} content={content} />
                  </li>
                ))}
              </ol>
            ) : (
              <ul className={styles.list}>
                {row.subtasks.map((child, index) => <Row key={child.id} row={child} content={content} locale={locale} index={index} />)}
              </ul>
            )}
          </Section>
        </section>
      ) : null}

      <section className={shell.panel}>
        <Section icon={Link2} title={`${content.linksUi.title} (${row.links.length})`} hint={content.linksUi.hint}>
          <Links row={row} content={content} onChanged={(next) => setLoad({ status: "ready", row: next })} onError={failed} />
        </Section>
      </section>

      {row.approvals.length ? (
        <section className={shell.panel}>
          <Section icon={CheckCheck} title={content.chain.title}>
            <ol className={styles.stepper}>
              {row.approvals.map((step) => (
                <li key={`${step.round}-${step.level}`} data-done={step.status === "APPROVED" || undefined}
                  data-locked={step.status === "SKIPPED" || undefined}>
                  <span className={styles.stepNo}>{step.status === "APPROVED" ? <CheckCheck size={15} aria-hidden /> : step.level}</span>
                  <div className={styles.main}>
                    <strong>{step.user.name}</strong>
                    <div className={styles.meta}>
                      <span>{fill(content.chain.level, step.level)}{step.unit ? ` · ${localName(step.unit, locale)}` : ""}</span>
                      {step.decided_at ? <span>{formatDate(step.decided_at, locale, true)}</span> : null}
                      {step.note ? <span>{step.note}</span> : null}
                    </div>
                  </div>
                  <span className={styles.extStatus} data-status={step.status === "RETURNED" ? "REJECTED" : step.status}>{content.chain.status[step.status]}</span>
                </li>
              ))}
            </ol>
          </Section>
        </section>
      ) : null}

      <section className={shell.panel}>
        <Section icon={Send} title={content.review.history}>
          <Submissions row={row} content={content} locale={locale} />
        </Section>
      </section>

      <section className={shell.panel}>
        <Section icon={CalendarClock} title={content.times.title}>
          <Times row={row} content={content} locale={locale} />
        </Section>
      </section>

      <section className={shell.panel}>
        <Section icon={Paperclip} title={`${content.detail.attachments} (${row.attachments.length})`}>
          {row.attachments.length === 0 ? <p className={kit.hint}>{content.detail.noAttachments}</p> : (
            <ul className={kit.rows}>
              {row.attachments.map((file) => (
                <li key={file.id} className={kit.rowItem}>
                  <div className={kit.rowMain}>
                    <span className={kit.rowTitle}>{file.name}</span>
                    <span className={kit.hint}>{Math.ceil(file.size / 1024)} KB · {formatDate(file.created_at, locale)}</span>
                  </div>
                  <button type="button" className={kit.ghost} onClick={async () => {
                    const result = await assignmentsApi.file(id, file.id);
                    if (!result.ok) return failed(result.error);
                    window.open(URL.createObjectURL(result.data.blob), "_blank", "noopener");
                  }}>
                    <Eye size={16} aria-hidden /> {content.actions.open}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Section>
      </section>

      <section className={shell.panel}>
        <Section icon={Users} title={content.detail.timeline}>
          <ol className={styles.timeline}>
            {row.events.map((event) => {
              const Icon = ICONS[event.kind] ?? CircleDot;
              const label = event.kind === "PROGRESS" ? fill(content.events.PROGRESS, String(event.data.new ?? "")) : content.events[event.kind];
              return (
                <li key={event.id}>
                  <span className={styles.dot} data-kind={event.kind}><Icon size={15} aria-hidden /></span>
                  <div className={styles.eventText}>
                    <span><strong>{event.actor.name}</strong> {label}</span>
                    <small>{formatDate(event.at, locale, true)}</small>
                    {event.note ? <div className={styles.bubble}>{event.note}</div> : null}
                  </div>
                </li>
              );
            })}
          </ol>
          <div className={styles.comment}>
            <textarea className={kit.textarea} rows={2} value={comment} placeholder={content.prompts.comment} onChange={(event) => setComment(event.target.value)} />
            <button type="button" className={kit.primary} disabled={busy || !comment.trim()}
              onClick={async () => { if (await act("comment", { text: comment })) setComment(""); }}>
              <MessageSquare size={16} aria-hidden /> {content.actions.comment}
            </button>
          </div>
        </Section>
      </section>
    </>
  );
}

/** تاريخ الإسناد ← الموعد النهائي: شريط الوقت المنقضي، وتحته التقدم (المبلَّغ عنه أو المحسوب من الخطوات). */
function TimeTrack({ row, content, locale }: { row: Detail; content: Content; locale: Locale }) {
  const time = elapsed(row.assigned_at, row.due_date);
  const late = row.timing === "overdue" || row.timing === "done_late";
  return (
    <div className={styles.track}>
      <div className={styles.trackDates}>
        <span>{content.track.assigned}<b>{row.assigned_at ? formatDate(row.assigned_at, locale) : content.track.notSent}</b></span>
        <span>{content.track.due}<b>{row.due_date ? formatDate(row.due_date, locale) : content.noDue}</b></span>
      </div>
      {time !== null && row.status !== "DONE" && row.status !== "CANCELLED" ? (
        <div className={styles.lane}>
          <header><span>{content.track.time}</span><b>{time}%</b></header>
          <div className={styles.laneBar} data-kind="time" data-late={late || undefined}><i style={{ width: `${time}%` }} /></div>
        </div>
      ) : null}
      <div className={styles.lane}>
        <header><span>{row.progress_source === "steps" ? content.track.steps : content.track.reported}</span><b>{row.progress}%</b></header>
        <div className={styles.laneBar}><i style={{ width: `${row.progress}%` }} /></div>
      </div>
      {row.progress_source === "steps" ? <span className={styles.trackNote}>{content.track.stepsNote}</span> : null}
    </div>
  );
}

function Times({ row, content, locale }: { row: Detail; content: Content; locale: Locale }) {
  const text = content.times;
  const t = row.times;
  const at = (value: string | null, time = true) => (value ? formatDate(value, locale, time) : text.notYet);
  const rows: [string, string][] = [
    [text.created, at(t.created_at)],
    [text.assigned, at(t.assigned_at)],
    [text.expectedStart, at(t.expected_start, false)],
    [text.started, at(t.started_at)],
    [text.due, at(t.due_date, false)],
    ...(t.effective_due && t.effective_due !== t.due_date ? [[text.effective, at(t.effective_due, false)] as [string, string]] : []),
    [text.estimate, t.estimated_hours ? fill(text.hours, t.estimated_hours) : text.notYet],
    [text.submitted, at(t.submitted_at)],
    [text.closed, at(t.completed_at)],
    [text.paused, t.paused_hours ? `${fill(text.pausedValue, t.paused_hours)} · ${t.hold_excluded ? text.excluded : text.counted}` : text.notYet],
  ];
  return (
    <>
      <dl className={styles.times}>
        {rows.map(([label, value]) => (
          <div key={label}><dt>{label}</dt><dd>{value}</dd></div>
        ))}
      </dl>
      <h4 className={styles.subhead}>{text.extensions}</h4>
      {row.extensions.length === 0 ? <p className={kit.hint}>{text.noExtensions}</p> : (
        <ul className={styles.extensions}>
          {row.extensions.map((ext) => (
            <li key={ext.requested_at} data-status={ext.status}>
              <header>
                <strong>{ext.from ? `${formatDate(ext.from, locale)} ← ` : ""}{formatDate(ext.to, locale)}</strong>
                <span className={styles.extStatus} data-status={ext.status}>{text.extStatus[ext.status]}</span>
              </header>
              <span>{text.requestedBy}: {ext.by.name} · {formatDate(ext.requested_at, locale, true)}</span>
              <p>{ext.reason}</p>
              {ext.decided_by ? <small>{ext.decided_by.name}{ext.note ? `: ${ext.note}` : ""}</small> : null}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function Submissions({ row, content, locale }: { row: Detail; content: Content; locale: Locale }) {
  const text = content.review;
  if (row.submissions.length === 0) return <p className={kit.hint}>{text.noHistory}</p>;
  return (
    <ol className={styles.submissions}>
      {row.submissions.map((entry, index) => (
        <li key={entry.at} data-outcome={entry.outcome}>
          <header>
            <strong>{fill(text.attempt, index + 1)} · {entry.by.name}</strong>
            <span>{formatDate(entry.at, locale, true)} · {text.outcome[entry.outcome]}</span>
          </header>
          <p style={{ margin: 0, whiteSpace: "pre-wrap" }}>{entry.summary || "—"}</p>
          {entry.clarifications.length ? (
            <ul className={styles.qa}>
              {entry.clarifications.map((qa) => (
                <li key={qa.at} data-kind={qa.kind}><b>{qa.by.name}:</b> {qa.text}</li>
              ))}
            </ul>
          ) : null}
          {entry.decided_by ? (
            <span className={styles.decision}>{entry.decided_by.name} · {formatDate(entry.decided_at, locale, true)}{entry.decision_note ? `: ${entry.decision_note}` : ""}</span>
          ) : null}
        </li>
      ))}
    </ol>
  );
}

const LINK_KINDS: LinkKind[] = ["ARCHIVE", "REQUEST", "CORRESPONDENCE", "DOCUMENT"];

function Links({ row, content, onChanged, onError }: {
  row: Detail; content: Content; onChanged: (row: Detail) => void; onError: (error: ApiError) => void;
}) {
  const text = content.linksUi;
  const [kind, setKind] = useState<LinkKind>("REQUEST");
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<LinkTarget[] | null>(null);

  async function find() {
    const result = await assignmentsApi.linkSearch(kind, query);
    if (result.ok) setResults(result.data.results);
    else onError(result.error);
  }

  async function act(action: "link" | "unlink", body: Record<string, unknown>) {
    const result = await assignmentsApi.act(row.id, action, body);
    if (!result.ok) return onError(result.error);
    onChanged(result.data);
    setResults(null);
  }

  return (
    <>
      {row.links.length === 0 ? <p className={kit.hint}>{text.none}</p> : (
        <ul className={kit.rows}>
          {row.links.map((entry) => (
            <li key={entry.link_id} className={kit.rowItem}>
              <div className={kit.rowMain}>
                <span className={kit.rowTitle}>
                  {entry.hidden ? <span className={kit.hint}>{text.hidden}</span>
                    : entry.url ? <Link href={entry.url}>{entry.label}</Link> : entry.label}
                </span>
                <span className={kit.hint}>{text.kinds[entry.kind]}</span>
              </div>
              {row.can.link ? <button type="button" className={kit.ghost} onClick={() => void act("unlink", { link: entry.link_id })}>{text.remove}</button> : null}
            </li>
          ))}
        </ul>
      )}
      {row.can.link ? (
        <div className={styles.prompt}>
          <div className={styles.tools} style={{ margin: 0 }}>
            <select className={kit.select} style={{ maxWidth: 180 }} value={kind} onChange={(event) => { setKind(event.target.value as LinkKind); setResults(null); }}>
              {LINK_KINDS.map((value) => <option key={value} value={value}>{text.kinds[value]}</option>)}
            </select>
            <input className={kit.input} value={query} placeholder={text.search} onChange={(event) => setQuery(event.target.value)}
              onKeyDown={(event) => { if (event.key === "Enter") { event.preventDefault(); void find(); } }} />
            <button type="button" className={kit.ghost} onClick={() => void find()}><Search size={16} aria-hidden /></button>
          </div>
          {results ? (
            results.length === 0 ? <small className={kit.hint}>{content.noMatch}</small> : (
              <ul className={kit.rows}>
                {results.map((target) => (
                  <li key={target.id} className={kit.rowItem}>
                    <div className={kit.rowMain}><span className={kit.rowTitle}>{target.label}</span><span className={kit.hint}>#{target.id}</span></div>
                    <button type="button" className={kit.primary} onClick={() => void act("link", { kind: target.kind, object_id: target.id })}>{text.add}</button>
                  </li>
                ))}
              </ul>
            )
          ) : null}
        </div>
      ) : null}
    </>
  );
}
