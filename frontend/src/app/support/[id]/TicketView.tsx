"use client";

import { ArrowRight, LifeBuoy, Send } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { supportApi, type Options, type Ticket } from "@/lib/support";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import list from "../../archive/letters.module.css";
import { PageBanner } from "../../profile/DocumentsHome";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import { errorText, supportText } from "../text";

// --- بلاغ واحد: تفاصيله وصوره والمتابعة؛ صاحبه يرد، وفريق الدعم يرد ويغيّر الحالة ---

export default function TicketView({ id, locale, dictionary }: { id: number; locale: Locale; dictionary: ShellDictionary }) {
  const text = supportText(locale);
  const [ticket, setTicket] = useState<Ticket | "failed" | null>(null);
  const [options, setOptions] = useState<Options | null>(null);

  const load = useCallback(() => {
    void supportApi.ticket(id).then((result) => setTicket(result.ok ? result.data : "failed"));
  }, [id]);

  useEffect(() => {
    load();
    void supportApi.options().then((result) => setOptions(result.ok ? result.data : null));
  }, [load]);

  const when = (value: string) => new Date(value).toLocaleString(locale === "ar" ? "ar-IQ" : "en-GB");

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <PageBanner title={text.title} subtitle={text.subtitle} icon={LifeBuoy} />
          <Link href="/support" className={forms.linkButton}><ArrowRight size={15} aria-hidden /> {text.back}</Link>
          {ticket === null ? <p className={forms.hint}>{text.loading}</p>
            : ticket === "failed" ? <p className={forms.error}>{text.failed}</p> : (
              <>
                <section className={list.panel}>
                  <h2 className={list.heading}>#{ticket.id} — {ticket.title}</h2>
                  <p className={list.muted}>
                    {ticket.requester} · {ticket.kind_label} · {ticket.section_label} · {ticket.priority_label} · {when(ticket.created_at)}
                  </p>
                  <p><span className={ticket.status === "RESOLVED" || ticket.status === "CLOSED" ? forms.badgeInactive : forms.badgeActive}>{ticket.status_label}</span></p>
                  <p style={{ whiteSpace: "pre-wrap" }}>{ticket.body}</p>
                  {ticket.images.length ? <Screenshots urls={ticket.images} /> : null}
                </section>
                <section className={list.panel}>
                  <h2 className={list.heading}>{text.thread}</h2>
                  {ticket.thread.length === 0 ? <p className={forms.empty}>{text.noReplies}</p> : (
                    <ul className={forms.list}>
                      {ticket.thread.map((item) => (
                        <li key={item.id} className={forms.row}>
                          <div className={forms.rowText}>
                            <b>{item.is_requester ? item.author : `${item.author} (${text.team})`}</b>
                            <small className={forms.rowMeta}> {when(item.created_at)}</small>
                            {item.body ? <p style={{ whiteSpace: "pre-wrap" }}>{item.body}</p> : null}
                            {item.status_to ? <small className={forms.rowMeta}>{text.changeStatus}: {item.status_to_label}</small> : null}
                          </div>
                        </li>
                      ))}
                    </ul>
                  )}
                  <ReplyForm locale={locale} ticket={ticket} statuses={ticket.can_manage ? options?.statuses ?? [] : []} onDone={setTicket} />
                </section>
              </>
            )}
        </div>
      )}
    </AppShell>
  );
}

function ReplyForm({ locale, ticket, statuses, onDone }: { locale: Locale; ticket: Ticket; statuses: Options["statuses"]; onDone: (ticket: Ticket) => void }) {
  const text = supportText(locale);
  const [body, setBody] = useState("");
  const [statusTo, setStatusTo] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function send(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    const result = await supportApi.reply(ticket.id, body, statusTo);
    setBusy(false);
    if (!result.ok) return setError(errorText(result.error, text.failed));
    setBody("");
    setStatusTo("");
    onDone(result.data);
  }

  return (
    <form className={forms.form} onSubmit={send}>
      <label className={forms.field}>
        <span>{text.reply}</span>
        <textarea rows={3} value={body} onChange={(event) => setBody(event.target.value)} />
      </label>
      {statuses.length ? (
        <label className={forms.field}>
          <span>{text.changeStatus}</span>
          <select value={statusTo} onChange={(event) => setStatusTo(event.target.value)}>
            <option value="">{text.keepStatus}</option>
            {statuses.filter((item) => item.value !== ticket.status).map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
          </select>
        </label>
      ) : null}
      {error ? <p className={forms.error}>{error}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={busy || (!body.trim() && !statusTo)}><Send size={15} aria-hidden /> {text.sendReply}</button>
      </div>
    </form>
  );
}

/** صور البلاغ: تُجلب بالتوكن ثم تُعرض من رابط محلي، وتُحرَّر عند المغادرة. */
function Screenshots({ urls }: { urls: string[] }) {
  const [srcs, setSrcs] = useState<string[]>([]);
  const key = urls.join(",");
  useEffect(() => {
    let alive = true;
    const made: string[] = [];
    void Promise.all(urls.map(async (url) => {
      const result = await supportApi.image(url);
      if (!result.ok) return null;
      const local = URL.createObjectURL(result.data.blob);
      made.push(local);
      return local;
    })).then((rows) => { if (alive) setSrcs(rows.filter((row): row is string => row !== null)); });
    return () => { alive = false; made.forEach((url) => URL.revokeObjectURL(url)); };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- تُعاد الجلب حين تتغير الصور نفسها فقط.
  }, [key]);
  return (
    <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
      {srcs.map((src) => (
        <a key={src} href={src} target="_blank" rel="noreferrer">
          {/* eslint-disable-next-line @next/next/no-img-element -- رابط محلي (blob). */}
          <img src={src} alt="" style={{ maxWidth: 280, maxHeight: 200, borderRadius: 8, border: "1px solid var(--border, #ccc)" }} />
        </a>
      ))}
    </div>
  );
}
