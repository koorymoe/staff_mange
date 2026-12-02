"use client";

import { EyeOff, Gavel, LoaderCircle, Printer, QrCode, ShieldCheck, Trash2, UserMinus, UserPlus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { ARCHIVE, archiveApi, archiveMessage, holds, type AccessRow, type Letter, type Recipient, type Retention } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import { Dialog, fill, useDates, type Content } from "../shared";
import track from "../tracking.module.css";
import { Hint, hints } from "./hints";
import { RecipientPicker } from "./Tracking";

export default function PolicyPanel({ letter, content, locale, codes, onChanged }: {
  letter: Letter; content: Content; locale: Locale; codes: readonly string[]; onChanged: () => void;
}) {
  const texts = content.tracking.policy;
  const dates = useDates(locale);
  const canRestrict = holds(codes, ARCHIVE.restrict);
  const canPrint = holds(codes, ARCHIVE.print);
  const canDispose = holds(codes, ARCHIVE.dispose);
  const canHold = holds(codes, ARCHIVE.hold);
  const [holding, setHolding] = useState(false);
  const [holdText, setHoldText] = useState("");
  const [qr, setQr] = useState<string | null>(null);

  useEffect(() => {
    let url: string | null = null;
    let live = true;
    void archiveApi.qr(letter.id, window.location.origin).then((result) => {
      if (!live || !result.ok) return;
      url = URL.createObjectURL(result.data.blob);
      setQr(url);
    });
    return () => { live = false; if (url) URL.revokeObjectURL(url); };
  }, [letter.id]);
  const [access, setAccess] = useState<AccessRow[]>([]);
  const [retention, setRetention] = useState<Retention | null>(null);
  const [adding, setAdding] = useState<Recipient | null>(null);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [disposing, setDisposing] = useState(false);
  const [reason, setReason] = useState("");
  const [reference, setReference] = useState("");

  const load = useCallback(async () => {
    const [rows, kept] = await Promise.all([
      canRestrict || letter.restricted ? archiveApi.access(letter.id) : Promise.resolve(null),
      archiveApi.retention(letter.id),
    ]);
    if (rows && rows.ok) setAccess(rows.data);
    if (kept.ok) setRetention(kept.data);
  }, [letter.id, letter.restricted, canRestrict]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load, letter.disposed_at]);

  async function run(action: () => Promise<{ ok: boolean; error?: unknown }>) {
    setBusy(true);
    setMessage("");
    const result = await action();
    setBusy(false);
    if (!result.ok) {
      setMessage(archiveMessage(result.error as Parameters<typeof archiveMessage>[0], content.errors));
      return false;
    }
    await load();
    onChanged();
    return true;
  }

  const due = retention?.until && retention.until <= new Date().toISOString().slice(0, 10);
  const mayDispose = canDispose && letter.state === "ARCHIVED" && !letter.disposed_at && !letter.legal_hold && due && retention?.rule?.action !== "PERMANENT";

  return (
    <section id="letter-policy" className={shell.panel} aria-labelledby="archive-policy">
      <div className={styles.headerRow}>
        <div>
          <h2 id="archive-policy" className={styles.sectionTitle}><ShieldCheck size={16} aria-hidden /> {texts.title}</h2>
          <Hint locale={locale} part="policy" />
        </div>
        <div className={styles.actions}>
          {canPrint && !letter.disposed_at ? (
            <a className={forms.linkButton} title={hints(locale).tips.print} href={`/print/archive/${letter.id}`} target="_blank" rel="noopener"><Printer size={15} aria-hidden /> {texts.print}</a>
          ) : null}
          {canRestrict && !letter.disposed_at ? (
            <button type="button" className={letter.restricted ? shell.secondaryButton : forms.linkButton} disabled={busy} title={hints(locale).tips.restrict}
              onClick={() => void run(() => archiveApi.restrict(letter.id, !letter.restricted))}>
              <EyeOff size={15} aria-hidden /> {letter.restricted ? texts.unrestrict : texts.restrict}
            </button>
          ) : null}
          {canHold && !letter.disposed_at ? (
            <button type="button" className={letter.legal_hold ? shell.secondaryButton : forms.linkButton} title={hints(locale).tips.hold}
              onClick={() => { setMessage(""); setHoldText(""); setHolding(true); }}>
              <Gavel size={15} aria-hidden /> {letter.legal_hold ? texts.holdOff : texts.holdOn}
            </button>
          ) : null}
          {mayDispose ? (
            <button type="button" className={shell.secondaryButton} title={hints(locale).tips.dispose} onClick={() => { setMessage(""); setDisposing(true); }}>
              <Trash2 size={15} aria-hidden /> {texts.dispose}
            </button>
          ) : null}
        </div>
      </div>

      {letter.disposed_at && retention?.disposal ? (
        <p className={styles.notice} data-tone="warn">{fill(texts.disposed, { at: dates.moment(retention.disposal.at), reference: retention.disposal.reference })} — {retention.disposal.reason}</p>
      ) : null}
      {letter.legal_hold ? <p className={styles.notice} data-tone="warn"><Gavel size={14} aria-hidden /> <strong>{texts.hold}:</strong> {letter.hold_reason} — {texts.holdHint}</p> : null}
      {letter.restricted ? <p className={styles.notice}><EyeOff size={14} aria-hidden /> <strong>{texts.restricted}:</strong> {texts.restrictedHint}</p> : null}
      {message && !disposing ? <p className={forms.error} role="alert">{message}</p> : null}

      {letter.restricted && (canRestrict || access.length) ? (
        <div className={track.list} style={{ marginBlock: 10 }}>
          <strong className={track.meta}>{texts.accessList}</strong>
          {!access.length ? <span className={forms.empty}>{texts.noAccess}</span> : access.map((row) => (
            <div key={row.user.id} className={track.head}>
              <span>{row.user.name} <small className={track.meta}>· {row.granted_by} · {dates.moment(row.at)}</small></span>
              {canRestrict ? (
                <button type="button" className={forms.linkButton} disabled={busy} onClick={() => void run(() => archiveApi.changeAccess(letter.id, row.user.id, false))}>
                  <UserMinus size={14} aria-hidden /> {texts.remove}
                </button>
              ) : null}
            </div>
          ))}
          {canRestrict ? (
            <div className={track.buttons}>
              <RecipientPicker content={content} value={adding} onChange={(value) => setAdding(value && value.kind === "user" ? value : null)} />
              <button type="button" className={forms.primaryButton} disabled={!adding || busy}
                onClick={() => adding && void run(() => archiveApi.changeAccess(letter.id, adding.id, true)).then((ok) => ok && setAdding(null))}>
                <UserPlus size={15} aria-hidden /> {texts.addPerson}
              </button>
            </div>
          ) : null}
        </div>
      ) : null}

      <dl className={styles.facts}>
        <div><dt>{texts.rule}</dt><dd>{retention?.rule ? `${retention.rule.name} · ${texts.actions[retention.rule.action]}` : texts.noRule}</dd></div>
        <div><dt>{texts.until}</dt><dd>{retention?.rule?.action === "PERMANENT" ? texts.permanent : dates.day(retention?.until ?? null)}</dd></div>
      </dl>

      {qr ? (
        <div className={track.head} style={{ marginTop: 10 }}>
          <span className={track.meta}><QrCode size={14} aria-hidden /> {texts.qr} — {texts.qrHint}</span>
          {/* eslint-disable-next-line @next/next/no-img-element -- صورة SVG محلية من الخادم */}
          <img src={qr} alt={texts.qr} width={96} height={96} style={{ background: "#fff", borderRadius: 8, padding: 4 }} />
        </div>
      ) : null}

      <Dialog open={holding} title={texts.hold} onClose={() => setHolding(false)}>
        <p className={styles.muted}>{texts.holdHint}</p>
        <label className={styles.field}>{texts.holdReason}<textarea value={holdText} maxLength={1000} onChange={(event) => setHoldText(event.target.value)} /></label>
        {message ? <p className={forms.error} role="alert">{message}</p> : null}
        <div className={styles.formActions}>
          <button type="button" className={forms.linkButton} onClick={() => setHolding(false)}>{content.detail.cancel}</button>
          <button type="button" className={forms.primaryButton} disabled={busy || !holdText.trim()}
            onClick={() => void run(() => archiveApi.hold(letter.id, !letter.legal_hold, holdText.trim())).then((ok) => ok && setHolding(false))}>
            {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {content.detail.confirm}
          </button>
        </div>
      </Dialog>

      <Dialog open={disposing} title={texts.disposeTitle} onClose={() => setDisposing(false)}>
        <p className={styles.notice} data-tone="warn">{texts.disposeWarn}</p>
        <label className={styles.field}>{texts.reason}<textarea value={reason} maxLength={2000} onChange={(event) => setReason(event.target.value)} /></label>
        <label className={styles.field}>{texts.reference}<input value={reference} maxLength={100} onChange={(event) => setReference(event.target.value)} /></label>
        {message ? <p className={forms.error} role="alert">{message}</p> : null}
        <div className={styles.formActions}>
          <button type="button" className={forms.linkButton} onClick={() => setDisposing(false)}>{content.detail.cancel}</button>
          <button type="button" className={forms.primaryButton} disabled={busy || !reason.trim() || !reference.trim()}
            onClick={() => void run(() => archiveApi.dispose(letter.id, reason.trim(), reference.trim())).then((ok) => ok && setDisposing(false))}>
            {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {content.detail.confirm}
          </button>
        </div>
      </Dialog>
    </section>
  );
}
