"use client";

import { CalendarDays, UserMinus, UserPlus, UsersRound, XCircle } from "lucide-react";
import { useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { named, organisationApi, type Membership, type MembershipType, type Unit } from "@/lib/organisation";
import { userMessage, usersApi, type ManagedUser } from "@/lib/users";
import forms from "../../../contact-methods/contact-methods.module.css";
import shell from "../../../home.module.css";
import styles from "./unit.module.css";

type Content = Dictionary["organisation"];

const today = () => new Date().toISOString().slice(0, 10);

// انتماء قائم اليوم: غير ملغى، بدأ، ولم ينته.
export function inForce(row: Membership) {
  const now = today();
  return row.is_active && row.start_date <= now && (row.end_date === null || row.end_date >= now);
}

// المنتسبون إلى الوحدة: الحاليون، والسابقون عند الطلب، وإضافة وإنهاء وإلغاء للمدير العام. لا يمنح الانتماء أي صلاحية.
export default function Members({ content, locale, unit, rows, types, editable, onDone, onFailed }: {
  content: Content; locale: Locale; unit: Unit; rows: Membership[]; types: MembershipType[]; editable: boolean;
  onDone: (text: string) => void; onFailed: (error: ApiError) => void;
}) {
  const page = content.unitPage.members;
  const [past, setPast] = useState(false);
  const [adding, setAdding] = useState(false);
  const current = rows.filter(inForce);
  const earlier = rows.filter((row) => !inForce(row));
  const shown = past ? [...current, ...earlier] : current;

  const end = async (row: Membership) => {
    const date = window.prompt(page.endPrompt, today());
    if (date === null) return;
    const result = await organisationApi.endMembership(row.id, date.trim() || null);
    if (result.ok) onDone(page.endedDone);
    else onFailed(result.error);
  };
  const cancel = async (row: Membership) => {
    const reason = window.prompt(page.cancelPrompt)?.trim();
    if (!reason) return;
    const result = await organisationApi.cancelMembership(row.id, reason);
    if (result.ok) onDone(page.cancelledDone);
    else onFailed(result.error);
  };

  return (
    <section className={styles.card}>
      <header className={styles.cardHead}>
        <h2><UsersRound size={18} aria-hidden /> {page.title}</h2>
        <span className={styles.cardTools}>
          {earlier.length ? (
            <label className={styles.toggle}>
              <input type="checkbox" checked={past} onChange={(event) => setPast(event.target.checked)} /> {page.showPast.replace("{count}", String(earlier.length))}
            </label>
          ) : null}
          {editable && !adding ? (
            <button type="button" className={styles.smallButton} onClick={() => setAdding(true)}><UserPlus size={14} aria-hidden /> {page.add}</button>
          ) : null}
        </span>
      </header>
      <p className={styles.muted}>{page.hint}</p>
      {adding ? (
        <AddMember content={content} locale={locale} unit={unit} types={types} onCancel={() => setAdding(false)}
          onDone={(text) => { setAdding(false); onDone(text); }} />
      ) : null}
      {shown.length ? (
        <ul className={styles.members}>
          {shown.map((row) => {
            const live = inForce(row);
            return (
              <li key={row.id} data-ended={!live || undefined}>
                <span className={styles.avatar} aria-hidden>{(row.person.name || row.person.username).slice(0, 1)}</span>
                <span className={styles.memberText}>
                  <strong>{row.person.name || row.person.username}</strong>
                  <span className={styles.tags}>
                    <span data-type={row.membership_type.is_primary ? "REGULAR" : undefined}>{named(row.membership_type, locale)}</span>
                    <span><CalendarDays size={12} aria-hidden /> {content.unitPage.since.replace("{date}", row.start_date)}</span>
                    <span>{row.end_date ? content.unitPage.until.replace("{date}", row.end_date) : content.unitPage.openEnded}</span>
                    {!row.is_active ? <span data-cancelled>{page.cancelled}</span> : !live ? <span>{content.unitPage.ended}</span> : null}
                  </span>
                  {row.note ? <small>{row.note}</small> : null}
                  {row.cancellation_reason ? <small>{content.cancelledFor.replace("{reason}", row.cancellation_reason)}</small> : null}
                </span>
                {editable && row.is_active ? (
                  <span className={styles.rowActions}>
                    {live || !row.end_date ? <button type="button" onClick={() => void end(row)}><UserMinus size={14} aria-hidden /> {page.endAction}</button> : null}
                    <button type="button" className={styles.danger} onClick={() => void cancel(row)}><XCircle size={14} aria-hidden /> {page.cancelAction}</button>
                  </span>
                ) : null}
              </li>
            );
          })}
        </ul>
      ) : <p className={styles.muted}>{page.none}</p>}
    </section>
  );
}

function AddMember({ content, locale, unit, types, onCancel, onDone }: {
  content: Content; locale: Locale; unit: Unit; types: MembershipType[]; onCancel: () => void; onDone: (text: string) => void;
}) {
  const page = content.unitPage.members;
  const active = types.filter((type) => type.is_active);
  const [search, setSearch] = useState("");
  const [found, setFound] = useState<ManagedUser[]>([]);
  const [input, setInput] = useState({ user: "", membership_type: active[0] ? String(active[0].id) : "", start_date: today(), end_date: "", note: "" });
  const [error, setError] = useState<string | null>(null);

  async function find(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await usersApi.page({ search: search.trim() || undefined });
    if (result.ok) setFound(result.data.results);
    else setError(userMessage(result.error, content));
  }
  async function submit() {
    setError(null);
    const result = await organisationApi.addMembership({
      user: Number(input.user), organisation_unit: unit.id, membership_type: Number(input.membership_type),
      start_date: input.start_date, end_date: input.end_date || null, note: input.note.trim(),
    });
    if (result.ok) onDone(page.added);
    else setError(userMessage(result.error, content));
  }

  if (!active.length) return <p className={forms.error}>{page.noTypes}</p>;
  return (
    <div className={`${forms.form} ${styles.addBox}`}>
      <form className={forms.formActions} onSubmit={find} role="search">
        <label className={forms.field}>
          <span>{content.person}</span>
          <input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={content.findPerson} />
        </label>
        <button type="submit" className={shell.secondaryButton}>{content.find}</button>
      </form>
      {found.length ? (
        <label className={forms.field}>
          <span>{content.choosePerson}</span>
          <select value={input.user} onChange={(event) => setInput({ ...input, user: event.target.value })}>
            <option value="">—</option>
            {found.map((row) => <option key={row.id} value={row.id}>{row.display_name || row.username} ({row.username})</option>)}
          </select>
        </label>
      ) : null}
      <label className={forms.field}>
        <span>{page.type}</span>
        <select value={input.membership_type} onChange={(event) => setInput({ ...input, membership_type: event.target.value })}>
          {active.map((type) => <option key={type.id} value={type.id}>{named(type, locale)}{type.is_primary ? ` — ${page.primary}` : ""}</option>)}
        </select>
      </label>
      <label className={forms.field}>
        <span>{content.startDate}</span>
        <input type="date" value={input.start_date} onChange={(event) => setInput({ ...input, start_date: event.target.value })} />
      </label>
      <label className={forms.field}>
        <span>{content.endDate}</span>
        <input type="date" value={input.end_date} onChange={(event) => setInput({ ...input, end_date: event.target.value })} />
      </label>
      <label className={forms.field}>
        <span>{page.note}</span>
        <input value={input.note} onChange={(event) => setInput({ ...input, note: event.target.value })} />
      </label>
      {error ? <p className={forms.error} role="alert">{error}</p> : null}
      <div className={forms.formActions}>
        <button type="button" className={forms.primaryButton} disabled={!input.user || !input.membership_type || !input.start_date} onClick={() => void submit()}>
          {page.add}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{content.cancel}</button>
      </div>
    </div>
  );
}
