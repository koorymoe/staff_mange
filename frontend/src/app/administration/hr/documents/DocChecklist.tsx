"use client";

import {
  AlertTriangle, BadgeCheck, Building2, Camera, CalendarClock, CircleGauge, Clock3, Eye, FileBadge, FileWarning, FolderUp, GraduationCap, Home, IdCard,
  LoaderCircle, Lock, ShieldX, Unlock, Upload, type LucideIcon,
} from "lucide-react";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { hrApi, type Checklist, type ChecklistState, type DocumentKind } from "@/lib/hr";
import styles from "./checklist.module.css";

// --- الوثائق الأساسية: بطاقة لكل وثيقة بحالتها، وزر رفع مباشر؛ ولمدير السياسة زر تفعيل الرفع للموظفين ---

const ICONS: Record<string, LucideIcon> = {
  identity: IdCard, nationality: FileBadge, residence: Home, photo: Camera, graduation: GraduationCap, appointment: Building2,
};

const T = {
  ar: {
    title: "الوثائق الأساسية للملف", sub: "ما يكتمل به ملفك الوظيفي",
    states: { MISSING: "غير مرفوعة", NO_FILE: "بلا ملف", PENDING: "بانتظار التوثيق", VERIFIED: "موثّقة", REJECTED: "مرفوضة — أعد الرفع", COVERED: "غير مطلوبة" },
    coveredBy: "تكفيها: {kind}",
    pendingNote: "تُحتسب ضمن اكتمال الملف بعد توثيقها من الموارد البشرية.",
    upload: "ارفع", replace: "أعد الرفع", locked: "بيد الموارد البشرية",
    lockedNote: "رفع الوثائق مغلق على الموظفين حسب سياسة الملف؛ الموارد البشرية ترفعها.",
    enable: "فعّل رفع الوثائق للموظفين", enabling: "جارٍ التفعيل…", enabled: "فُعّل: يستطيع الموظفون الآن رفع وثائقهم، وتبقى بانتظار توثيقكم.",
    openNote: "صورة واضحة أو PDF حتى 10 ميغابايت. تبقى الوثيقة «بانتظار التوثيق» حتى تراجعها الموارد البشرية.",
    complete: "اكتملت الوثائق الأساسية",
    summary: { profile: "اكتمال الملف الوظيفي", missing: "وثائق ناقصة", update: "تحتاج تحديثاً", last: "آخر تحديث", never: "لم يُحدَّث بعد" },
    expired: "منتهية الصلاحية", soon: "تنتهي قريباً", view: "عرض",
  },
  en: {
    title: "Essential documents", sub: "What completes the staff record",
    states: { MISSING: "Not uploaded", NO_FILE: "No file", PENDING: "Pending verification", VERIFIED: "Verified", REJECTED: "Rejected — upload again", COVERED: "Not required" },
    coveredBy: "Covered by: {kind}",
    pendingNote: "Counts towards record completeness once HR verifies it.",
    upload: "Upload", replace: "Upload again", locked: "HR uploads",
    lockedNote: "Uploading is closed to staff by the profile policy; HR uploads documents.",
    enable: "Let staff upload their documents", enabling: "Enabling…", enabled: "Enabled: staff can now upload; documents wait for your verification.",
    openNote: "A clear image or PDF up to 10 MB. It stays pending until HR verifies it.",
    complete: "All essential documents are in",
    summary: { profile: "Record completeness", missing: "Missing documents", update: "Need updating", last: "Last update", never: "Never" },
    expired: "Expired", soon: "Expires soon", view: "View",
  },
};

const STATE_ICONS: Record<ChecklistState, LucideIcon> = {
  MISSING: Upload, NO_FILE: Upload, PENDING: Clock3, VERIFIED: BadgeCheck, REJECTED: ShieldX, COVERED: BadgeCheck,
};

export default function DocChecklist({ checklist, locale, canEdit, mine, busy, onUpload, onOpen, onPolicyChanged }: {
  checklist: Checklist; locale: Locale; canEdit: boolean; mine: boolean; busy: boolean;
  onUpload: (kind: DocumentKind, kinds: DocumentKind[]) => void; onOpen: (documentId: number) => void; onPolicyChanged: () => void;
}) {
  const text = T[locale];
  const [canManage, setCanManage] = useState(false);
  const [enabling, setEnabling] = useState(false);
  const [message, setMessage] = useState("");
  const percent = Math.round((100 * checklist.done) / checklist.total);

  useEffect(() => {
    if (!mine || canEdit) return;
    let live = true;
    void hrApi.policy().then((result) => { if (live && result.ok) setCanManage(result.data.can_manage); });
    return () => { live = false; };
  }, [mine, canEdit]);

  async function enable() {
    setEnabling(true);
    const result = await hrApi.savePolicy({ documents: "direct" });
    setEnabling(false);
    if (result.ok) {
      setMessage(text.enabled);
      onPolicyChanged();
    }
  }

  return (
    <section className={styles.box} aria-labelledby="doc-checklist-title">
      <header className={styles.head}>
        <div className={styles.ring} style={{ "--p": `${percent}%` } as React.CSSProperties} aria-hidden>
          <span>{checklist.done}/{checklist.total}</span>
        </div>
        <div className={styles.titles}>
          <h3 id="doc-checklist-title">{percent === 100 ? text.complete : text.title}</h3>
          <p>{text.sub}</p>
        </div>
        {mine && !canEdit && canManage ? (
          <button type="button" className={styles.enable} onClick={() => void enable()} disabled={enabling}>
            {enabling ? <LoaderCircle size={16} className={styles.spin} aria-hidden /> : <Unlock size={16} aria-hidden />}
            {enabling ? text.enabling : text.enable}
          </button>
        ) : null}
      </header>

      <div className={styles.summary}>
        <span className={styles.summaryArt} aria-hidden><FolderUp size={58} strokeWidth={1.3} /></span>
        <div data-tone="primary"><CircleGauge size={18} aria-hidden /><span><strong>{checklist.profile_percent}%</strong>{text.summary.profile}</span></div>
        <div data-tone={checklist.missing ? "muted" : "ok"}><FileWarning size={18} aria-hidden /><span><strong>{checklist.missing}</strong>{text.summary.missing}</span></div>
        <div data-tone={checklist.needs_update ? "warn" : "ok"}><AlertTriangle size={18} aria-hidden /><span><strong>{checklist.needs_update}</strong>{text.summary.update}</span></div>
        <div data-tone="muted"><CalendarClock size={18} aria-hidden /><span>
          <strong className={styles.small}>{checklist.last_updated ? new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" }).format(new Date(checklist.last_updated)) : text.summary.never}</strong>
          {text.summary.last}</span></div>
      </div>

      <ul className={styles.grid}>
        {checklist.items.map((row) => {
          const Icon = ICONS[row.key] ?? FileBadge;
          const StateIcon = STATE_ICONS[row.state];
          const needs = row.state === "MISSING" || row.state === "NO_FILE" || row.state === "REJECTED";
          return (
            <li key={row.key} className={styles.tile} data-state={row.state} data-expiry={row.expiry ?? undefined}
              data-clickable={row.document || (canEdit && row.state === "MISSING") ? true : undefined}
              role={row.document || (canEdit && row.state === "MISSING") ? "button" : undefined}
              tabIndex={row.document || (canEdit && row.state === "MISSING") ? 0 : undefined}
              onKeyDown={(event) => { if (event.key === "Enter") (event.currentTarget as HTMLElement).click(); }}
              onClick={row.document ? () => onOpen(row.document!) : canEdit && row.state === "MISSING" && !busy ? () => onUpload(row.kinds[0], row.key === "nationality" ? ["nationality_certificate"] : row.kinds) : undefined}>
              <span className={styles.icon} aria-hidden><Icon size={20} strokeWidth={1.8} /></span>
              <span className={styles.body}>
                <strong>{row.label}</strong>
                <small>{row.covered_by ? text.coveredBy.replace("{kind}", row.covered_by) : row.reason || row.hint}</small>
                <span className={styles.pills}>
                  <span className={styles.pill}><StateIcon size={12} aria-hidden /> {text.states[row.state]}</span>
                  {row.expiry ? <span className={styles.pill} data-tone="warn"><AlertTriangle size={12} aria-hidden /> {text[row.expiry]}</span> : null}
                </span>
                {/* الحالة كما يرسلها الخادم؛ لا حساب هنا */}
                {row.state === "PENDING" ? <span className={styles.pendingNote}>{text.pendingNote}</span> : null}
              </span>
              {row.document && !(row.state === "MISSING") ? (
                <button type="button" className={styles.view} onClick={(event) => { event.stopPropagation(); onOpen(row.document!); }}>
                  <Eye size={15} aria-hidden /> {text.view}
                </button>
              ) : null}
              {needs ? (
                canEdit ? (
                  <button type="button" className={styles.upload} disabled={busy} onClick={(event) => { event.stopPropagation(); onUpload(row.kinds[0], row.key === "nationality" ? ["nationality_certificate"] : row.kinds); }}>
                    <Upload size={15} aria-hidden /> {row.state === "REJECTED" ? text.replace : text.upload}
                  </button>
                ) : <span className={styles.locked} title={text.lockedNote}><Lock size={13} aria-hidden /> {text.locked}</span>
              ) : null}
            </li>
          );
        })}
      </ul>

      <p className={styles.note} data-tone={message ? "ok" : undefined}>
        {message || (canEdit ? text.openNote : mine ? text.lockedNote : "")}
      </p>
    </section>
  );
}
