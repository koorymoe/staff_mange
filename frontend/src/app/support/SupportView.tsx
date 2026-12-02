"use client";

import { LifeBuoy, Send } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { supportApi, type Options, type TicketRow } from "@/lib/support";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import list from "../archive/letters.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import { errorText, supportText } from "./text";

// --- الدعم التقني: كل موظف يرسل بلاغه ويتابعه؛ من يملك صلاحية الدعم يرى كل البلاغات (الأسبق أولاً) ---

type Scope = "mine" | "all";

export default function SupportView({ locale, dictionary }: { locale: Locale; dictionary: ShellDictionary }) {
  const text = supportText(locale);
  const [options, setOptions] = useState<Options | null>(null);
  const [scope, setScope] = useState<Scope>("mine");
  const [status, setStatus] = useState("");
  const [rows, setRows] = useState<TicketRow[] | "failed" | null>(null);

  useEffect(() => {
    void supportApi.options().then((result) => setOptions(result.ok ? result.data : null));
  }, []);

  const load = useCallback(() => {
    setRows(null);
    void supportApi.list(scope, status).then((result) => setRows(result.ok ? result.data : "failed"));
  }, [scope, status]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- تحميل القائمة عند تغيّر التبويب أو الحالة.
    load();
  }, [load]);

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <PageBanner title={text.title} subtitle={text.subtitle} icon={LifeBuoy} />
          {options ? <NewTicket locale={locale} options={options} onSent={() => { setScope("mine"); load(); }} /> : null}
          <section className={list.panel}>
            <div className={list.top}>
              <div className={forms.tabs} role="tablist">
                <button type="button" role="tab" className={forms.tab} aria-selected={scope === "mine"} onClick={() => setScope("mine")}>{text.mine}</button>
                {options?.can_view_all ? (
                  <button type="button" role="tab" className={forms.tab} aria-selected={scope === "all"} onClick={() => setScope("all")}>{text.all}</button>
                ) : null}
              </div>
              <select value={status} onChange={(event) => setStatus(event.target.value)} aria-label={text.status}>
                <option value="">{text.allStatuses}</option>
                {options?.statuses.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
              </select>
              <small className={list.muted}>{text.oldestFirst}</small>
            </div>
            {rows === null ? <p className={forms.hint}>{text.loading}</p>
              : rows === "failed" ? <p className={forms.error}>{text.failed}</p>
                : rows.length === 0 ? <p className={forms.empty}>{text.empty}</p> : (
                  <div className={list.tableWrap}><table className={list.table}>
                    <thead><tr><th>#</th><th>{text.titleField}</th>{scope === "all" ? <th>{text.requester}</th> : null}
                      <th>{text.kind}</th><th>{text.section}</th><th>{text.priority}</th><th>{text.status}</th><th>{text.date}</th></tr></thead>
                    <tbody>
                      {rows.map((row) => (
                        <tr key={row.id}>
                          <td><span className={list.num}>{row.id}</span></td>
                          <td><Link href={`/support/${row.id}`}><b>{row.title}</b></Link>{row.replies ? <small className={list.muted}> — {row.replies} {text.replies}</small> : null}</td>
                          {scope === "all" ? <td>{row.requester}</td> : null}
                          <td>{row.kind_label}</td><td>{row.section_label}</td><td>{row.priority_label}</td>
                          <td><span className={row.status === "RESOLVED" || row.status === "CLOSED" ? forms.badgeInactive : forms.badgeActive}>{row.status_label}</span></td>
                          <td dir="ltr">{new Date(row.created_at).toLocaleDateString(locale === "ar" ? "ar-IQ" : "en-GB")}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table></div>
                )}
          </section>
        </div>
      )}
    </AppShell>
  );
}

function NewTicket({ locale, options, onSent }: { locale: Locale; options: Options; onSent: () => void }) {
  const text = supportText(locale);
  const empty = { kind: "", section: "", priority: "NORMAL", title: "", body: "" };
  const [values, setValues] = useState(empty);
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null);
  const set = (field: keyof typeof empty) => (event: { target: { value: string } }) => setValues((current) => ({ ...current, [field]: event.target.value }));

  async function send(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setMessage(null);
    const form = new FormData();
    Object.entries(values).forEach(([key, value]) => form.append(key, value));
    files.slice(0, 3).forEach((file) => form.append("images", file));
    const result = await supportApi.submit(form);
    setBusy(false);
    if (!result.ok) {
      setMessage({ ok: false, text: errorText(result.error, text.failed) });
      return;
    }
    setValues(empty);
    setFiles([]);
    setMessage({ ok: true, text: text.sent });
    onSent();
  }

  const select = (field: "kind" | "section" | "priority", label: string, items: Options["kinds"]) => (
    <label className={forms.field}>
      <span>{label} *</span>
      <select required value={values[field]} onChange={set(field)}>
        {field !== "priority" ? <option value="">{text.choose}</option> : null}
        {items.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
      </select>
    </label>
  );

  return (
    <section className={list.panel}>
      <h2 className={list.heading}>{text.newTicket}</h2>
      <form className={forms.form} onSubmit={send}>
        <div className={forms.row}>
          {select("kind", text.kind, options.kinds)}
          {select("section", text.section, options.sections)}
          {select("priority", text.priority, options.priorities)}
        </div>
        <label className={forms.field}>
          <span>{text.titleField} *</span>
          <input required maxLength={200} value={values.title} onChange={set("title")} placeholder={text.titleHint} />
        </label>
        <label className={forms.field}>
          <span>{text.body} *</span>
          <textarea required rows={5} value={values.body} onChange={set("body")} placeholder={text.bodyHint} />
        </label>
        <label className={forms.field}>
          <span>{text.images}</span>
          <input type="file" accept="image/png,image/jpeg,image/webp" multiple
            onChange={(event) => setFiles(Array.from(event.target.files ?? []).slice(0, 3))} />
        </label>
        {message ? <p className={message.ok ? forms.success : forms.error}>{message.text}</p> : null}
        <div className={forms.formActions}>
          <button type="submit" className={forms.primaryButton} disabled={busy}><Send size={15} aria-hidden /> {busy ? text.sending : text.send}</button>
        </div>
      </form>
    </section>
  );
}
