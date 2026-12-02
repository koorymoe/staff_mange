"use client";

import { Ban, CalendarDays, Eye, FilePen, LoaderCircle, Pencil, Printer, Send, Star, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Field, kit, Notice, Pill, Section, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { changeText, commendationsApi, localName, STATE_TONE, type CommendationDetail, type Options } from "@/lib/commendations";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import { HR_PATH } from "../../sections";
import CommendationForm from "../CommendationForm";
import { ThanksFrame, type Content, type PageProps } from "../shared";

type Load = { status: "loading" } | { status: "missing" } | { status: "unavailable"; message: string } | { status: "ready"; row: CommendationDetail };

export default function DetailView({ id, ...props }: PageProps & { id: number }) {
  return (
    <ThanksFrame {...props} crumb={`#${id}`}>
      <Detail id={id} content={props.dictionary.commendations} locale={props.locale} />
    </ThanksFrame>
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
    const result = await commendationsApi.get(id);
    if (result.ok) return setLoad({ status: "ready", row: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "not_found") return setLoad({ status: "missing" });
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  const failed = (error: ApiError) => setNotice({ tone: "error", text: error.kind === "validation" && error.detail ? error.detail : userMessage(error, content) });
  const done = async (result: { ok: true; data: CommendationDetail } | { ok: false; error: ApiError }, text: string) => {
    if (!result.ok) return failed(result.error);
    setNotice({ tone: "success", text });
    if (result.data.id !== id) return router.push(`${HR_PATH}/thanks/${result.data.id}`);
    setLoad({ status: "ready", row: result.data });
  };

  if (load.status === "loading") {
    return <section className={shell.panel}><p className={kit.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p></section>;
  }
  if (load.status === "missing" || load.status === "unavailable") {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{load.status === "missing" ? content.notFound : load.message}</Notice>
        <Link href={`${HR_PATH}/thanks`} className={kit.ghost}>{content.back}</Link>
      </section>
    );
  }
  const { row } = load;

  if (editing) {
    return (
      <section className={shell.panel}>
        <CommendationForm content={content} locale={locale} options={editing} row={row} onCancel={() => setEditing(null)}
          onSaved={() => { setEditing(null); setNotice({ tone: "success", text: content.saved }); void reload(); }} />
      </section>
    );
  }

  const live = row.live;

  return (
    <>
      <section className={shell.panel}>
        <div className={kit.toolbar}>
          <Link href={`${HR_PATH}/thanks`} className={kit.ghost}>{content.back}</Link>
          <span className={kit.spacer} />
          <Link href={`/print/commendations/${id}`} className={kit.ghost}>
            <Printer size={16} aria-hidden /> {content.printing.open}
          </Link>
          {row.can_edit ? (
            <button type="button" className={kit.ghost} onClick={async () => {
              const options = await commendationsApi.options();
              if (options.ok) setEditing(options.data);
              else failed(options.error);
            }}>
              <Pencil size={16} aria-hidden /> {content.edit}
            </button>
          ) : null}
          {row.can_submit ? (
            <button type="button" className={kit.primary} onClick={async () => done(await commendationsApi.submit(id), content.submitted)}>
              <Send size={16} aria-hidden /> {content.submit}
            </button>
          ) : null}
          {row.can_correct ? (
            <button type="button" className={kit.ghost} onClick={async () => {
              if (window.confirm(content.confirmCorrect)) await done(await commendationsApi.correct(id), content.corrected);
            }}>
              <FilePen size={16} aria-hidden /> {content.correct}
            </button>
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
                await done(await commendationsApi.cancel(id, reason.trim()), content.cancelled);
                setCancelling(false);
              }}>
                {content.cancelLetter}
              </button>
            </div>
          </Section>
        ) : null}

        <div className={kit.cardHead} style={{ marginBlock: 8 }}>
          <span className={kit.avatar} aria-hidden><Star size={20} /></span>
          <div style={{ flex: 1, minWidth: 0 }}>
            <h2 className={kit.cardTitle}>{row.title}</h2>
            <span className={kit.code}>{row.reference_number || content.noNumber}</span>
          </div>
          <Pill tone={STATE_TONE[row.state]} dot>{content.state[row.state]}</Pill>
        </div>
        <div className={kit.cardBody}>
          <Pill tone={row.serial_number ? "success" : undefined}>
            {content.fields.serial_number}: {row.serial_number || content.serialPending}
          </Pill>
          <Pill tone="primary">{localName(row.kind, locale)}</Pill>
          <Pill>{content.sections.issuer}: {localName(row.issuer, locale)}</Pill>
          <Pill><CalendarDays size={13} aria-hidden /> {formatDate(row.letter_date, locale)}</Pill>
          {row.received_on ? <Pill>{content.fields.received_on}: {formatDate(row.received_on, locale)}</Pill> : null}
          {row.archive_reference ? <Pill>{content.fields.archive_reference}: {row.archive_reference}</Pill> : null}
          <Pill>{content.fields.registering_unit}: {localName(row.registering_unit, locale)}</Pill>
          {row.supersedes ? <Pill tone="warning">{content.supersedes.replace("{id}", String(row.supersedes))}</Pill> : null}
          {row.replacements?.map((item) => (
            <Link key={item.id} href={`${HR_PATH}/thanks/${item.id}`} style={{ textDecoration: "none" }}>
              <Pill tone="warning">{content.replacedBy.replace("{id}", String(item.id))} · {content.state[item.state]}</Pill>
            </Link>
          ))}
        </div>
        <p style={{ whiteSpace: "pre-wrap", lineHeight: 1.8 }}>{row.reason}</p>
        {row.duplicate_acknowledged ? <Notice tone="warning">{content.acknowledged}: {row.duplicate_note}</Notice> : null}
        {row.state === "CANCELLED" && row.cancel_reason ? <Notice tone="error">{content.cancelReason}: {row.cancel_reason}</Notice> : null}
        {live ? (
          <Notice tone={live.overdue ? "error" : "info"}>
            {content.nowWith}: {live.position || live.unit} · {localName(live.step, locale)}
            {live.due_at ? ` · ${content.dueAt}: ${formatDate(live.due_at, locale)}` : ""}
            {live.overdue ? ` · ${content.overdue}` : ""}
          </Notice>
        ) : null}
        {row.has_file && row.can_open_file ? (
          <button type="button" className={kit.ghost} onClick={async () => {
            const file = await commendationsApi.file(id);
            if (!file.ok) return failed(file.error);
            window.open(URL.createObjectURL(file.data.blob), "_blank", "noopener");
          }}>
            <Eye size={16} aria-hidden /> {content.download}
          </button>
        ) : <span className={kit.hint}>{row.has_file ? content.fileRestricted : content.noFile}</span>}
      </section>

      <section className={shell.panel}>
        <Section icon={Users} title={`${content.sections.recipients} (${row.recipients.length})`}>
          <ul className={kit.rows}>
            {row.recipients.map((person) => (
              <li key={person.id} className={kit.rowItem}>
                <div className={kit.rowMain}>
                  <span className={kit.rowTitle}>{person.name}</span>
                  <span className={kit.rowMeta}>
                    {person.employee_number ? <Pill>{person.employee_number}</Pill> : null}
                    {person.unit_at_issue ? <Pill>{content.unitAtIssue}: {localName(person.unit_at_issue, locale)}</Pill> : null}
                  </span>
                </div>
              </li>
            ))}
          </ul>
        </Section>
      </section>

      {row.timeline?.length ? (
        <section className={shell.panel}>
          <Section icon={Send} title={content.timelineTitle}>
            <ol className={kit.rows}>
              {row.timeline.map((event, index) => (
                <li key={`${event.at}-${index}`} className={kit.rowItem}>
                  <span className={kit.stepIndex}>{index + 1}</span>
                  <div className={kit.rowMain}>
                    <span className={kit.rowTitle}>
                      {(content.timeline as Record<string, string>)[event.code] ?? event.code}
                      {event.step ? ` ${localName(event.step, locale)}` : ""}
                    </span>
                    <span className={kit.hint}>{event.actor ? `${event.actor} · ` : ""}{formatDate(event.at, locale, true)}</span>
                    {event.changes?.length ? (
                      <ul className={kit.hint} style={{ margin: 0, paddingInlineStart: 18 }}>
                        {event.changes.map((change) => (
                          <li key={change.field}>
                            <strong>{(content.fields as Record<string, string>)[change.field] ?? change.field}</strong>: {changeText(change.old)} ← {changeText(change.new)}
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
