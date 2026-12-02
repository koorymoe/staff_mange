"use client";

import { Ban, CalendarDays, Eye, History, Megaphone, Paperclip, Pencil, Upload, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Field, kit, Notice, Pill, Section, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { activitiesApi, changeText, localName, type ActivityDetail, type Options } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import ActivityForm from "../ActivityForm";
import { ActivitiesFrame, BASE, Failed, Loading, fill, type Content, type PageProps } from "../shared";

type Load = { status: "loading" } | { status: "missing" } | { status: "error"; message: string } | { status: "ready"; row: ActivityDetail };

export default function DetailView({ id, ...props }: PageProps & { id: number }) {
  return (
    <ActivitiesFrame {...props} crumb={`#${id}`}>
      <Detail id={id} content={props.dictionary.activities} locale={props.locale} />
    </ActivitiesFrame>
  );
}

function Detail({ id, content, locale }: { id: number; content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const [editing, setEditing] = useState<Options | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const [reason, setReason] = useState("");

  const reload = useCallback(async () => {
    const result = await activitiesApi.get(id);
    if (result.ok) return setLoad({ status: "ready", row: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "not_found") return setLoad({ status: "missing" });
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  const failed = (error: ApiError) => setNotice({ tone: "error", text: error.kind === "validation" && error.detail ? error.detail
    : error.kind === "validation" ? Object.values(error.fields).flat().join(" ") || content.failed : userMessage(error, content) });

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "missing") return <Failed message={content.notFound} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />;
  const { row } = load;

  if (editing) {
    return (
      <section className={shell.panel}>
        <ActivityForm content={content} locale={locale} options={editing} row={row} onCancel={() => setEditing(null)}
          onSaved={() => { setEditing(null); setNotice({ tone: "success", text: content.saved }); void reload(); }} />
      </section>
    );
  }

  const fieldName = (field: string) => (content.fields as Record<string, string>)[field] ?? field;

  return (
    <>
      <section className={shell.panel}>
        <div className={kit.toolbar}>
          <Link href={BASE} className={kit.ghost}>{content.back}</Link>
          <span className={kit.spacer} />
          {row.can_edit ? (
            <>
              <label className={kit.ghost} style={{ cursor: "pointer" }}>
                <Upload size={16} aria-hidden /> {content.attach}
                <input type="file" multiple accept=".pdf,.jpg,.jpeg,.png" hidden onChange={async (event) => {
                  const files = Array.from(event.target.files ?? []);
                  event.target.value = "";
                  if (!files.length) return;
                  const result = await activitiesApi.attach(id, files);
                  if (!result.ok) return failed(result.error);
                  setLoad({ status: "ready", row: result.data });
                  setNotice({ tone: "success", text: content.saved });
                }} />
              </label>
              <button type="button" className={kit.ghost} onClick={async () => {
                const options = await activitiesApi.options();
                if (options.ok) setEditing(options.data);
                else failed(options.error);
              }}>
                <Pencil size={16} aria-hidden /> {content.edit}
              </button>
            </>
          ) : null}
          {row.can_cancel ? (
            <button type="button" className={kit.danger} onClick={() => setCancelling(!cancelling)}>
              <Ban size={16} aria-hidden /> {content.cancelLetter}
            </button>
          ) : null}
        </div>
        {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}
        {cancelling ? (
          <Section icon={Ban} title={content.cancelLetter} hint={content.confirmCancel}>
            <Field label={content.cancelReason} required>
              <input className={kit.input} value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} />
            </Field>
            <div>
              <button type="button" className={kit.danger} disabled={!reason.trim()} onClick={async () => {
                const result = await activitiesApi.cancel(id, reason.trim());
                if (!result.ok) return failed(result.error);
                setCancelling(false);
                setLoad({ status: "ready", row: result.data });
                setNotice({ tone: "success", text: content.cancelled });
              }}>
                {content.cancelLetter}
              </button>
            </div>
          </Section>
        ) : null}

        <div className={kit.cardHead} style={{ marginBlock: 8 }}>
          <span className={kit.avatar} aria-hidden><Megaphone size={20} /></span>
          <div style={{ flex: 1, minWidth: 0 }}>
            <h2 className={kit.cardTitle}>{row.title}</h2>
            <span className={kit.code}>{localName(row.type, locale)}</span>
          </div>
          <Pill tone={row.state === "ACTIVE" ? "success" : "warning"} dot>{content.state[row.state]}</Pill>
        </div>
        <div className={kit.cardBody}>
          <Pill tone="primary"><CalendarDays size={13} aria-hidden /> {content.activityDate}: {formatDate(row.start_date, locale)}
            {row.end_date && row.end_date !== row.start_date ? ` – ${formatDate(row.end_date, locale)}` : ""}</Pill>
          <Pill>{fill(content.days, row.days)}</Pill>
          {row.hours ? <Pill>{fill(content.hours, row.hours)}</Pill> : null}
          {row.location ? <Pill>{content.fields.location}: {row.location}</Pill> : null}
          {row.organizer ? <Pill>{content.fields.organizer}: {row.organizer}</Pill> : null}
          <Pill>{content.fields.organizing_unit}: {localName(row.organizing_unit, locale)}</Pill>
        </div>
        {row.description ? <p style={{ whiteSpace: "pre-wrap", lineHeight: 1.8 }}>{row.description}</p> : null}
        {row.notes ? <p className={kit.hint} style={{ whiteSpace: "pre-wrap" }}>{content.fields.notes}: {row.notes}</p> : null}
        {row.duplicate_acknowledged ? <Notice tone="warning">{content.acknowledged}: {row.duplicate_note}</Notice> : null}
        {row.state === "CANCELLED" ? <Notice tone="error">{content.cancelReason}: {row.cancel_reason}</Notice> : null}
        <span className={kit.date}>
          {content.createdAt}: {formatDate(row.created_at, locale, true)} · {content.updatedAt}: {formatDate(row.updated_at, locale, true)}
        </span>
      </section>

      <section className={shell.panel}>
        <Section icon={Users} title={`${content.sections.people} (${row.participants_count})`}>
          <ul className={kit.rows}>
            {row.participants.map((person) => (
              <li key={person.id} className={kit.rowItem}>
                <div className={kit.rowMain}>
                  <span className={kit.rowTitle}><Link href={`${BASE}/people/${person.id}`}>{person.name}</Link></span>
                  <span className={kit.rowMeta}>
                    <Pill tone="primary">{content.roles[person.role]}</Pill>
                    {person.employee_number ? <Pill>{person.employee_number}</Pill> : null}
                    {person.unit_at_activity ? <Pill>{content.unitAtActivity}: {localName(person.unit_at_activity, locale)}</Pill> : null}
                  </span>
                </div>
              </li>
            ))}
          </ul>
          {row.hidden_participants ? <p className={kit.hint}>{fill(content.hiddenParticipants, row.hidden_participants)}</p> : null}
        </Section>
      </section>

      <section className={shell.panel}>
        <Section icon={Paperclip} title={`${content.sections.evidence} (${row.attachments.length})`}>
          {row.attachments.length === 0 ? <Notice tone="warning">{content.noEvidence}</Notice> : (
            <ul className={kit.rows}>
              {row.attachments.map((file) => (
                <li key={file.id} className={kit.rowItem}>
                  <div className={kit.rowMain}>
                    <span className={kit.rowTitle}>{file.name}</span>
                    <span className={kit.hint}>{Math.ceil(file.size / 1024)} KB · {formatDate(file.created_at, locale)}</span>
                  </div>
                  <button type="button" className={kit.ghost} onClick={async () => {
                    const result = await activitiesApi.file(id, file.id);
                    if (!result.ok) return failed(result.error);
                    window.open(URL.createObjectURL(result.data.blob), "_blank", "noopener");
                  }}>
                    <Eye size={16} aria-hidden /> {content.open}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Section>
      </section>

      {row.history.length ? (
        <section className={shell.panel}>
          <Section icon={History} title={content.history.title}>
            <ol className={kit.rows}>
              {row.history.map((event, index) => (
                <li key={`${event.at}-${index}`} className={kit.rowItem}>
                  <span className={kit.stepIndex}>{index + 1}</span>
                  <div className={kit.rowMain}>
                    <span className={kit.rowTitle}>{content.history[event.code]}</span>
                    <span className={kit.hint}>{event.actor ? `${event.actor} · ` : ""}{formatDate(event.at, locale, true)}</span>
                    {event.changes.length ? (
                      <ul className={kit.hint} style={{ margin: 0, paddingInlineStart: 18 }}>
                        {event.changes.map((change) => (
                          <li key={change.field}>
                            <strong>{fieldName(change.field)}</strong>: {changeText(change.old)} ← {changeText(change.new)}
                          </li>
                        ))}
                      </ul>
                    ) : event.note ? <span>{event.note}</span> : null}
                  </div>
                </li>
              ))}
            </ol>
          </Section>
        </section>
      ) : null}
    </>
  );
}
