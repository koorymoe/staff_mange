"use client";

import Link from "next/link";
import { useCallback, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { download, type ApiError } from "@/lib/api";
import { amount, leavesApi, period, type LeaveDetail, type Part } from "@/lib/leaves";
import { userMessage } from "@/lib/users";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import { routingNotice } from "@/lib/leaves";
import { errorsOf, Failure, formatDate, LeavesFrame, Loading, RoutingBadge, StatusBadge, useLoad, type Content, type PageProps } from "../shared";

export default function LeaveView({ id, ...props }: PageProps & { id: number }) {
  const content = props.dictionary.leaves;
  const fetcher = useCallback(() => leavesApi.get(id), [id]);
  const { load, reload } = useLoad(fetcher, content);

  return (
    <LeavesFrame {...props} crumb={load.status === "ready" ? `${load.data.leave_type.name_ar} — ${period(load.data)}` : String(id)}>
      {load.status === "loading" ? <Loading content={content} /> : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : (
        <Detail row={load.data} content={content} locale={props.locale} onChanged={() => void reload()} />
      )}
    </LeavesFrame>
  );
}

function Detail({ row, content, locale, onChanged }: { row: LeaveDetail; content: Content; locale: Locale; onChanged: () => void }) {
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);

  async function withdraw() {
    if (!window.confirm(content.withdraw)) return;
    const reason = window.prompt(content.withdrawReason) ?? "";
    const result = await leavesApi.withdraw(row.id, reason);
    if (result.ok) onChanged();
    else setError(result.error);
  }

  async function open(attachment: LeaveDetail["attachments"][number]) {
    const result = await download(leavesApi.attachmentUrl(attachment.id));
    if (!result.ok) return setError(result.error);
    const url = URL.createObjectURL(result.data.blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = result.data.filename ?? attachment.name;
    link.click();
    URL.revokeObjectURL(url);
  }

  return (
    <section className={shell.panel}>
      <div className={forms.row}>
        <div className={forms.rowText}>
          <span className={forms.rowValue}>{row.leave_type.name_ar}</span>
          <span className={forms.rowMeta}>{content.requester}: {row.requester.name} · {row.organisation_unit.name}</span>
          <span className={forms.rowMeta}>
            {content.period}: {period(row)}{row.part !== "FULL" ? ` (${content.part[row.part]})` : ""} · {content.amount}: {amount(row.amount)} {content.unit[row.leave_type.unit]}
          </span>
          <span className={forms.rowMeta}>{content.submittedAt}: {formatDate(row.created_at, locale)}</span>
        </div>
        <StatusBadge status={row.status} content={content} />
        <RoutingBadge row={row} content={content} />
      </div>
      {routingNotice(row) ? <p className={forms.hint} role="status">{content.routing[routingNotice(row)!].note}</p> : null}

      {row.reason ? <p>{row.reason}</p> : null}

      {row.attachments.length ? (
        <>
          <h2 className={shell.sectionTitle}>{content.attachments}</h2>
          <ul className={forms.list}>
            {row.attachments.map((item) => (
              <li key={item.id} className={forms.row}>
                <button type="button" className={forms.linkButton} onClick={() => void open(item)}>{item.name}</button>
              </li>
            ))}
          </ul>
        </>
      ) : null}

      {Object.keys(row.rules_snapshot).length ? (
        <>
          <h2 className={shell.sectionTitle}>{content.rulesApplied}</h2>
          <ul className={forms.list}>
            {Object.entries(row.rules_snapshot).map(([key, rule]) => (
              <li key={key} className={forms.rowMeta}>{key}: {amount(rule.value)}{rule.reference ? ` (${rule.reference})` : ""}</li>
            ))}
          </ul>
        </>
      ) : null}

      {error ? <p className={forms.error} role="alert">{error.kind === "validation" ? [...errorsOf(error).general, ...Object.values(errorsOf(error).fields).flat()].join(" ") : userMessage(error, content)}</p> : null}

      <div className={forms.formActions}>
        {row.open_task ? <Link href={`/tasks/${row.open_task}`} className={forms.primaryButton}>{content.openTask}</Link> : null}
        {row.can_resubmit && !editing ? <button type="button" className={forms.primaryButton} onClick={() => setEditing(true)}>{content.resubmit}</button> : null}
        {row.can_withdraw ? <button type="button" className={shell.secondaryButton} onClick={() => void withdraw()}>{content.withdraw}</button> : null}
        <Link href="/leaves" className={shell.secondaryButton}>{content.back}</Link>
      </div>

      {editing ? <Resubmit row={row} content={content} onDone={() => { setEditing(false); onChanged(); }} /> : null}

      <h2 className={shell.sectionTitle}>{content.history}</h2>
      <ol className={forms.list}>
        {row.history.map((event, index) => (
          <li key={index} className={forms.row}>
            <div className={forms.rowText}>
              <span className={forms.rowValue}>{event.action ?? event.type}{event.step ? ` → ${event.step}` : ""}</span>
              <span className={forms.rowMeta}>{event.actor?.name ?? ""} · {formatDate(event.at, locale)}</span>
              {event.comment ? <span className={forms.rowMeta}>{event.comment}</span> : null}
            </div>
          </li>
        ))}
      </ol>
    </section>
  );
}

function Resubmit({ row, content, onDone }: { row: LeaveDetail; content: Content; onDone: () => void }) {
  const [input, setInput] = useState({ start_date: row.start_date, end_date: row.end_date, part: row.part, hours: row.hours ?? "", reason: row.reason ?? "" });
  const [files, setFiles] = useState<File[]>([]);
  const [error, setError] = useState<ApiError | null>(null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await leavesApi.resubmit(row.id, { ...input, files });
    if (result.ok) onDone();
    else setError(result.error);
  }

  const { fields, general } = errorsOf(error);
  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      <label className={forms.field}><span>{content.fields.start_date}</span>
        <input type="date" value={input.start_date} onChange={(event) => setInput({ ...input, start_date: event.target.value })} />
        {fields.start_date ? <small className={forms.fieldError}>{fields.start_date.join(" ")}</small> : null}</label>
      {row.leave_type.unit === "DAY" ? (
        <label className={forms.field}><span>{content.fields.end_date}</span>
          <input type="date" value={input.end_date} onChange={(event) => setInput({ ...input, end_date: event.target.value })} />
          {fields.end_date ? <small className={forms.fieldError}>{fields.end_date.join(" ")}</small> : null}</label>
      ) : (
        <label className={forms.field}><span>{content.fields.hours}</span>
          <input type="number" value={input.hours} onChange={(event) => setInput({ ...input, hours: event.target.value })} /></label>
      )}
      {row.part !== "FULL" ? (
        <label className={forms.field}><span>{content.fields.part}</span>
          <select value={input.part} onChange={(event) => setInput({ ...input, part: event.target.value as Part })}>
            {(["FULL", "FIRST_HALF", "SECOND_HALF"] as Part[]).map((part) => <option key={part} value={part}>{content.part[part]}</option>)}
          </select></label>
      ) : null}
      {row ? (
        <label className={forms.field}><span>{content.fields.reason}</span>
          <textarea rows={3} value={input.reason} onChange={(event) => setInput({ ...input, reason: event.target.value })} /></label>
      ) : null}
      <label className={forms.field}><span>{content.fields.files}</span>
        <input type="file" multiple accept="application/pdf,image/jpeg,image/png" onChange={(event) => setFiles(Array.from(event.target.files ?? []))} />
        {fields.files ? <small className={forms.fieldError}>{fields.files.join(" ")}</small> : null}</label>
      {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton}>{content.resubmit}</button>
        <button type="button" className={shell.secondaryButton} onClick={onDone}>{content.cancel}</button>
      </div>
    </form>
  );
}
