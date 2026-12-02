"use client";

import { LoaderCircle } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { localName, requestsApi, returnNote, type RequestDetail } from "@/lib/requests";
import { userMessage } from "@/lib/users";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import { ItemsTable } from "../ItemPicker";
import { formatDate, RequestsFrame, StageBadge, type Content, type PageProps } from "../shared";

type Load = { status: "loading" } | { status: "missing" } | { status: "unavailable"; message: string } | { status: "ready"; row: RequestDetail };
type Notice = { tone: "success" | "error"; text: string } | null;

export default function RequestView({ id, ...props }: PageProps & { id: number }) {
  return (
    <RequestsFrame {...props} crumb={`#${id}`}>
      <Detail id={id} content={props.dictionary.myRequests} locale={props.locale} />
    </RequestsFrame>
  );
}

function Detail({ id, content, locale }: { id: number; content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [notice, setNotice] = useState<Notice>(null);
  const [mode, setMode] = useState<"view" | "edit" | "withdraw">("view");

  const reload = useCallback(async () => {
    const result = await requestsApi.get(id);
    if (result.ok) return setLoad({ status: "ready", row: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "not_found") return setLoad({ status: "missing" });
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  const done = (row: RequestDetail, text: string) => {
    setMode("view");
    setLoad({ status: "ready", row });
    setNotice({ tone: "success", text });
  };

  if (load.status === "loading") {
    return (
      <section className={shell.panel}>
        <p className={forms.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      </section>
    );
  }
  if (load.status === "missing") {
    return (
      <section className={shell.panel} role="alert">
        <p className={forms.error}>{content.notFound}</p>
        <Link href="/requests" className={forms.linkButton}>
          {content.back}
        </Link>
      </section>
    );
  }
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel} role="alert">
        <p className={forms.error}>{load.message}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
          {content.retry}
        </button>
      </section>
    );
  }

  const { row } = load;
  const live = row.live_steps.find((step) => step.step_type !== "START");
  const note = row.can_resubmit ? returnNote(row.history) : "";

  return (
    <>
      <section className={shell.panel}>
        <p>
          <Link href="/requests" className={forms.linkButton}>
            {content.back}
          </Link>
        </p>
        <div className={forms.rowText}>
          <span className={forms.rowValue}>{row.title}</span>
          <span className={forms.rowMeta}>
            {localName(row.request_type, locale)} · {localName(row.organisation_unit, locale)}
          </span>
          <span className={forms.rowMeta}>
            {content.submittedAt}: {formatDate(row.created_at, locale)}
          </span>
          <StageBadge row={row} content={content} />
          {live && (live.position || live.unit) ? (
            <span className={forms.rowMeta}>
              {content.now}: {live.position ?? live.unit}
              {live.due_at ? ` · ${content.due}: ${formatDate(live.due_at, locale)}` : ""}
            </span>
          ) : null}
        </div>
        <ItemsTable content={content} items={row.items} />
        <p style={{ whiteSpace: "pre-wrap" }}>{row.body}</p>
        {notice ? (
          <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>
            {notice.text}
          </p>
        ) : null}
        {note ? (
          <p className={forms.error} role="status">
            {content.returnedNote}: {note}
          </p>
        ) : null}

        {mode === "edit" ? (
          <ResubmitForm content={content} row={row} onCancel={() => setMode("view")} onDone={(next) => done(next, content.resubmitted)} />
        ) : mode === "withdraw" ? (
          <WithdrawForm content={content} row={row} onCancel={() => setMode("view")} onDone={(next) => done(next, content.withdrawn)} />
        ) : (
          <div className={forms.formActions}>
            {row.can_resubmit ? (
              <button type="button" className={forms.primaryButton} onClick={() => setMode("edit")}>
                {content.resubmit}
              </button>
            ) : null}
            {row.can_withdraw ? (
              <button type="button" className={shell.secondaryButton} onClick={() => setMode("withdraw")}>
                {content.withdraw}
              </button>
            ) : null}
          </div>
        )}
      </section>

      <section className={shell.panel}>
        <h2 className={shell.settingsTitle}>{content.history}</h2>
        <ol className={forms.list}>
          {row.history.map((event, index) => (
            <li key={`${event.at}-${index}`} className={forms.row}>
              <div className={forms.rowText}>
                <span className={forms.rowValue}>
                  {event.action
                    ? content.actions[event.action as keyof Content["actions"]] ?? event.action
                    : content.events[event.event as keyof Content["events"]] ?? event.event}
                  {event.to_step_name && event.event !== "ACTION_TAKEN"
                    ? ` ${localName({ name_en: event.to_step_name.en, name_ar: event.to_step_name.ar }, locale)}`
                    : ""}
                </span>
                <span className={forms.rowMeta}>
                  {event.actor ? `${event.actor} · ` : ""}
                  {formatDate(event.at, locale)}
                </span>
                {event.comment ? <span className={forms.rowMeta}>{event.comment}</span> : null}
              </div>
            </li>
          ))}
        </ol>
      </section>
    </>
  );
}

function useFormError(content: Content) {
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? [userMessage(error, content)] : error?.kind === "validation" && error.detail ? [error.detail] : [];
  return { setError, errors, general };
}

function ResubmitForm({ content, row, onCancel, onDone }: {
  content: Content;
  row: RequestDetail;
  onCancel: () => void;
  onDone: (row: RequestDetail) => void;
}) {
  const [input, setInput] = useState({ title: row.title, body: row.body });
  const { setError, errors, general } = useFormError(content);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await requestsApi.resubmit(row.id, { title: input.title.trim(), body: input.body.trim() });
    if (result.ok) onDone(result.data);
    else setError(result.error);
  }

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      <label className={forms.field}>
        <span>{content.fields.title}</span>
        <input value={input.title} maxLength={200} onChange={(event) => setInput({ ...input, title: event.target.value })} />
        {errors.title ? <small className={forms.fieldError}>{errors.title.join(" ")}</small> : null}
      </label>
      <label className={forms.field}>
        <span>{content.fields.body}</span>
        <textarea rows={6} value={input.body} onChange={(event) => setInput({ ...input, body: event.target.value })} />
        {errors.body ? <small className={forms.fieldError}>{errors.body.join(" ")}</small> : null}
      </label>
      {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton}>
          {content.resubmit}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}

function WithdrawForm({ content, row, onCancel, onDone }: {
  content: Content;
  row: RequestDetail;
  onCancel: () => void;
  onDone: (row: RequestDetail) => void;
}) {
  const [reason, setReason] = useState("");
  const { setError, errors, general } = useFormError(content);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!window.confirm(content.confirmWithdraw)) return;
    setError(null);
    const result = await requestsApi.withdraw(row.id, reason.trim());
    if (result.ok) onDone(result.data);
    else setError(result.error);
  }

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      <label className={forms.field}>
        <span>{content.fields.reason}</span>
        <textarea rows={3} maxLength={500} value={reason} onChange={(event) => setReason(event.target.value)} />
        {errors.reason ? <small className={forms.fieldError}>{errors.reason.join(" ")}</small> : null}
      </label>
      {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton}>
          {content.withdraw}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}
