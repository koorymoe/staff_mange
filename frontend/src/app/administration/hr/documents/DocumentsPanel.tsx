"use client";

import { AlertTriangle, Archive, ArchiveRestore, BadgeCheck, BookOpenCheck, BriefcaseBusiness, Clock3, Eye, ShieldX, FileText, IdCard, Paperclip, Pencil, Plus, Search } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { institutionChoicesApi, type InstitutionChoice } from "@/lib/institutions";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import {
  ACADEMIC_KINDS, documentsApi, EDUCATION_KINDS, EMPLOYMENT_KINDS, expiryState,
  type ArchivedDocument, type Checklist, type DocumentKind, type PersonalDocument, type Verification,
} from "@/lib/hr";
import forms from "../../../contact-methods/contact-methods.module.css";
import items from "../items.module.css";
import AddDocument from "../../../profile/AddDocument";
import DocChecklist from "./DocChecklist";
import DocumentDialog from "./DocumentDialog";
import DocTimeline from "./DocTimeline";

type Content = Dictionary["home"]["hr"]["docs"];
type Props = { userId: number | "me"; content: Content; locale: Locale; loading: string };

export const GROUPS = [
  { key: "identity", icon: IdCard },
  { key: "education", icon: BookOpenCheck },
  { key: "employment", icon: BriefcaseBusiness },
  { key: "academic", icon: BookOpenCheck },
  { key: "other", icon: FileText },
] as const;

// --- حقول كل نوع: ما يظهر في الاستمارة وتسمياته. ما لا يخص النوع لا يظهر ولا يُرسل ---
type KindSpec = { number?: [string, string]; issuer?: boolean; issue?: [string, string]; expiry?: boolean; hint: [string, string] };
export const KIND_SPECS: Record<string, KindSpec> = {
  national_id: { number: ["الرقم الوطني", "National number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"], expiry: true,
    hint: ["ارفع وجهي البطاقة في ملف واحد (PDF) أو صورتين واضحتين.", "Upload both sides in one PDF or two clear images."] },
  civil_id: { number: ["رقم الهوية", "ID number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"],
    hint: ["هوية الأحوال المدنية القديمة، لمن لم يصدر له بطاقة وطنية.", "The old civil ID, for those without a national card."] },
  residence_card: { number: ["رقم بطاقة السكن", "Card number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"],
    hint: ["بطاقة السكن السارية لعنوانك الحالي.", "Your current residence card."] },
  passport: { number: ["رقم الجواز", "Passport number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"], expiry: true,
    hint: ["صفحة البيانات الشخصية من الجواز.", "The passport data page."] },
  nationality_certificate: { number: ["رقم الشهادة", "Certificate number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"],
    hint: ["لا تلزم إن رُفعت البطاقة الوطنية.", "Not needed when a national card is uploaded."] },
  personal_photo: { hint: ["صورة حديثة بخلفية فاتحة، JPG أو PNG.", "A recent photo on a light background, JPG or PNG."] },
  graduation_confirmation: { number: ["رقم الكتاب", "Letter number"], issuer: true, issue: ["تاريخ الكتاب", "Letter date"],
    hint: ["تأييد التخرج الصادر من الكلية أو الجامعة.", "The graduation confirmation letter."] },
  graduation_certificate: { number: ["رقم الوثيقة", "Certificate number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"],
    hint: ["وثيقة التخرج لأعلى شهادة.", "The certificate of your highest degree."] },
  transcript: { number: ["رقم الكشف", "Transcript number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"],
    hint: ["كشف الدرجات الرسمي.", "The official transcript."] },
  appointment_order: { number: ["رقم الأمر الإداري", "Order number"], issuer: true, issue: ["تاريخ الأمر", "Order date"],
    hint: ["الأمر الإداري بتعيينك في الكلية.", "The administrative order of your appointment."] },
  experience_proof: { number: ["رقم الكتاب", "Letter number"], issuer: true, issue: ["تاريخ الكتاب", "Letter date"],
    hint: ["كتاب أو تأييد يثبت الخبرة التدريسية.", "A letter confirming teaching experience."] },
  publication_proof: { issue: ["تاريخ النشر", "Published"], hint: ["صفحة البحث المنشور أو كتاب قبول النشر.", "The published paper or acceptance letter."] },
  training_certificate: { number: ["رقم الشهادة", "Certificate number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"],
    hint: ["شهادة المشاركة أو الإكمال.", "Participation or completion certificate."] },
  supervision_order: { number: ["رقم الأمر", "Order number"], issuer: true, issue: ["تاريخ الأمر", "Order date"],
    hint: ["الأمر الإداري بالإشراف.", "The supervision order."] },
  other: { number: ["رقم الوثيقة", "Number"], issuer: true, issue: ["تاريخ الإصدار", "Issued"], expiry: true,
    hint: ["أي وثيقة أخرى؛ اكتب اسمها.", "Any other document; name it."] },
};

export function kindGroup(kind: string): (typeof GROUPS)[number]["key"] {
  if ((EDUCATION_KINDS as readonly string[]).includes(kind)) return "education";
  if ((EMPLOYMENT_KINDS as readonly string[]).includes(kind)) return "employment";
  if ((ACADEMIC_KINDS as readonly string[]).includes(kind)) return "academic";
  return kind === "other" ? "other" : "identity";
}

function sizeOf(bytes: number) {
  return bytes >= 1_048_576 ? `${(bytes / 1_048_576).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

// --- وثائق الموظف مجمّعة: الهوية والسكن، الدراسية، وأخرى ---

export default function DocumentsPanel({ userId, content, locale, loading }: Props) {
  const [docs, setDocs] = useState<PersonalDocument[] | "error" | null>(null);
  const [canEdit, setCanEdit] = useState(false);
  const [checklist, setChecklist] = useState<Checklist | null>(null);
  const [startKind, setStartKind] = useState<DocumentKind | null>(null);
  const [startKinds, setStartKinds] = useState<DocumentKind[] | null>(null);
  const mine = userId === "me";
  const [viewing, setViewing] = useState<PersonalDocument | null>(null);
  const [tick, setTick] = useState(0);
  const [editing, setEditing] = useState<PersonalDocument | "new" | null>(null);
  const [notice, setNotice] = useState("");
  const [status, setStatus] = useState<Verification | "all">("all");
  const [rejecting, setRejecting] = useState<number | null>(null);
  const [reason, setReason] = useState("");
  const [reviewError, setReviewError] = useState("");
  const [archiving, setArchiving] = useState<number | null>(null);
  const [archiveReason, setArchiveReason] = useState("");
  const ar = locale === "ar";
  const date = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });

  const reload = useCallback(async () => {
    const result = await documentsApi.list(userId);
    setDocs(result.ok ? result.data.results : "error");
    setCanEdit(result.ok && result.data.can_edit);
    setChecklist(result.ok ? result.data.checklist ?? null : null);
  }, [userId]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);


  async function archive(doc: PersonalDocument) {
    const result = await documentsApi.archive(userId, doc.id, archiveReason.trim());
    if (!result.ok) {
      setReviewError(result.error.kind === "validation" ? Object.values(result.error.fields).flat().join(" ") || (ar ? "تعذّرت الأرشفة." : "Could not archive.")
        : result.error.kind === "forbidden" ? (result.error.detail ?? (ar ? "تعذّرت الأرشفة." : "Could not archive.")) : (ar ? "تعذّرت الأرشفة." : "Could not archive."));
      return;
    }
    setArchiving(null);
    setNotice(ar ? "أُرشفت الوثيقة: خرجت من الملف وبقيت محفوظة مع نسخها." : "Archived: removed from the file, kept with its versions.");
    setTick((n) => n + 1);
    await reload();
  }

  async function review(doc: PersonalDocument, decision: "VERIFIED" | "REJECTED") {
    if (typeof userId !== "number") return;
    setReviewError("");
    const result = await documentsApi.review(userId, doc.id, decision, decision === "REJECTED" ? reason : "");
    if (!result.ok) {
      const error = result.error;
      setReviewError(error.kind === "validation" ? Object.values(error.fields)[0]?.[0] ?? content.failed
        : error.kind === "forbidden" ? error.detail ?? content.failed : content.failed);
      return;
    }
    setRejecting(null);
    setReason("");
    setNotice(decision === "VERIFIED" ? content.review.verifiedNotice : content.review.rejectedNotice);
    void reload();
  }

  if (docs === null) return <p className={forms.hint}>{loading}</p>;
  if (docs === "error") return <p className={forms.error}>{content.failed}</p>;

  return (
    <div className={items.panel}>
      <div className={`${items.toolbar} ${items.docsToolbar}`}>
        <span className={items.count}><FileText size={16} aria-hidden /> {content.count.replace("{count}", String(docs.length))}</span>
        {!canEdit && userId !== "me" ? <span className={items.viewOnly}>{content.viewOnly}</span> : null}
        {!mine ? <Link href="/administration/hr/documents/search" className={items.searchLink}><Search size={16} aria-hidden /> {locale === "ar" ? "بحث في كل الوثائق والنواقص…" : "Search all documents…"}</Link> : null}
        {canEdit && editing === null ? (
          <button type="button" className={forms.primaryButton} onClick={() => { setNotice(""); setStartKind(null); setStartKinds(null); setEditing("new"); }}>
            <Plus size={16} aria-hidden /> {content.add}
          </button>
        ) : null}
      </div>
      {docs.length ? (
        <div className={items.statusFilter} role="radiogroup" aria-label={content.review.filter}>
          {(["all", "PENDING", "VERIFIED", "REJECTED"] as const).map((key) => (
            <button key={key} type="button" role="radio" aria-checked={status === key} data-status={key} onClick={() => setStatus(key)}>
              {key === "all" ? content.review.all : content.review.states[key]}
              <em>{key === "all" ? docs.length : docs.filter((doc) => doc.verification_status === key).length}</em>
            </button>
          ))}
        </div>
      ) : null}
      {notice ? <p className={forms.success} role="status">{notice}</p> : null}
      {reviewError ? <p className={forms.error} role="alert">{reviewError}</p> : null}

      {checklist ? (
        <DocChecklist checklist={checklist} locale={locale} canEdit={canEdit} mine={mine} busy={editing !== null}
          onUpload={(kind, kinds) => { setNotice(""); setStartKind(kind); setStartKinds(kinds); setEditing("new"); }}
          onOpen={(id) => setViewing(docs.find((doc) => doc.id === id) ?? null)} onPolicyChanged={() => void reload()} />
      ) : null}

      {editing !== null ? (
        <AddDocument key={editing === "new" ? `new-${startKind ?? ""}` : editing.id} userId={userId} locale={locale} content={content}
          doc={editing === "new" ? undefined : editing} kinds={editing === "new" ? startKinds ?? undefined : undefined}
          onClose={() => setEditing(null)}
          onSaved={() => { setEditing(null); setNotice(content.saved); void reload(); setTick((value) => value + 1); }} />
      ) : null}

      {!docs.length && editing === null ? <p className={items.empty}>{content.empty}</p> : null}

      {GROUPS.map(({ key, icon: Icon }) => {
        const rows = docs.filter((doc) => doc.category === key && (status === "all" || doc.verification_status === status));
        if (!rows.length) return null;
        return (
          <section key={key} className={items.group}>
            <h3 className={items.groupTitle}><span className={items.groupIcon} aria-hidden><Icon size={17} /></span>{content.groups[key]}<span className={items.groupCount}>{rows.length}</span></h3>
            <ul className={items.cards}>
              {rows.map((doc) => {
                const expiry = expiryState(doc.expiry_date);
                return (
                  <li key={doc.id} className={items.card} data-tone={key}>
                    <div className={items.cardHead}>
                      <strong>{doc.kind === "other" ? doc.title : content.kinds[doc.kind]}</strong>
                      {expiry ? <span className={items.flag} data-state={expiry}><AlertTriangle size={13} aria-hidden />{content[expiry]}</span> : null}
                      <span className={items.verify} data-status={doc.verification_status}>
                        {doc.verification_status === "VERIFIED" ? <BadgeCheck size={13} aria-hidden /> : doc.verification_status === "REJECTED" ? <ShieldX size={13} aria-hidden /> : <Clock3 size={13} aria-hidden />}
                        {content.review.states[doc.verification_status]}
                      </span>
                    </div>
                    {doc.verification_status === "REJECTED" && doc.rejection_reason ? (
                      <p className={items.rejection}><strong>{content.review.reason}:</strong> {doc.rejection_reason}</p>
                    ) : null}
                    {doc.verified_by && doc.verified_at && doc.verification_status !== "PENDING" ? (
                      <p className={items.reviewedBy}>{content.review.by.replace("{name}", doc.verified_by.name).replace("{date}", date.format(new Date(doc.verified_at)))}</p>
                    ) : null}
                    <dl className={items.facts}>
                      {doc.number ? <div><dt>{content.fields.number}</dt><dd dir="ltr">{doc.number}</dd></div> : null}
                      {doc.issuing_institution || doc.issuer ? <div><dt>{content.fields.issuer}</dt><dd>{doc.issuing_institution?.path ?? doc.issuer}</dd></div> : null}
                      {doc.issue_date ? <div><dt>{content.fields.issue_date}</dt><dd>{date.format(new Date(doc.issue_date))}</dd></div> : null}
                      {doc.expiry_date ? <div><dt>{content.fields.expiry_date}</dt><dd>{date.format(new Date(doc.expiry_date))}</dd></div> : null}
                      {doc.qualification ? <div><dt>{content.fields.qualification}</dt><dd>{doc.qualification.label}</dd></div> : null}
                    </dl>
                    {doc.notes ? <p className={items.notes}>{doc.notes}</p> : null}
                    <div className={items.cardFoot}>
                      {doc.has_file ? (
                        <button type="button" className={items.fileButton} onClick={() => setViewing(doc)} title={doc.original_name}>
                          <Eye size={15} aria-hidden /> {content.open} <span className={items.fileMeta}>{sizeOf(doc.size)}</span>
                        </button>
                      ) : <span className={items.noFile}><Paperclip size={14} aria-hidden /> {content.noFile}</span>}
                      {canEdit && !(mine && doc.verification_status === "VERIFIED") ? (
                        <span className={items.actions}>
                          <button type="button" className={items.iconButton} onClick={() => { setNotice(""); setEditing(doc); }} aria-label={content.edit} title={content.edit}><Pencil size={15} /></button>
                          <button type="button" className={items.iconButton} onClick={() => { setReviewError(""); setArchiveReason(""); setArchiving(doc.id); }}
                            aria-label={ar ? "أرشفة" : "Archive"} title={ar ? "أرشفة (تخرج من الملف وتبقى محفوظة)" : "Archive (kept, hidden from the file)"}><Archive size={15} /></button>
                        </span>
                      ) : null}
                    </div>
                    {archiving === doc.id ? (
                      <div className={items.reviewBar}>
                        <input value={archiveReason} autoFocus placeholder={ar ? (mine ? "السبب (اختياري)" : "سبب الأرشفة (مطلوب)") : (mine ? "Reason (optional)" : "Reason (required)")}
                          onChange={(event) => setArchiveReason(event.target.value)} aria-label={ar ? "سبب الأرشفة" : "Archive reason"} />
                        <button type="button" className={items.rejectButton} disabled={!mine && !archiveReason.trim()} onClick={() => void archive(doc)}>
                          <Archive size={15} aria-hidden /> {ar ? "تأكيد الأرشفة" : "Confirm archive"}
                        </button>
                        <button type="button" className={forms.linkButton} onClick={() => setArchiving(null)}>{content.cancel}</button>
                      </div>
                    ) : null}
                    {canEdit && !mine ? (
                      rejecting === doc.id ? (
                        <div className={items.reviewBar}>
                          <input value={reason} autoFocus placeholder={content.review.reasonHint} onChange={(event) => setReason(event.target.value)} aria-label={content.review.reason} />
                          <button type="button" className={items.rejectButton} disabled={!reason.trim()} onClick={() => void review(doc, "REJECTED")}>{content.review.confirmReject}</button>
                          <button type="button" className={forms.linkButton} onClick={() => { setRejecting(null); setReason(""); }}>{content.cancel}</button>
                        </div>
                      ) : (
                        <div className={items.reviewBar}>
                          {doc.verification_status !== "VERIFIED" ? (
                            <button type="button" className={items.verifyButton} disabled={!doc.has_file} title={doc.has_file ? undefined : content.review.needsFile}
                              onClick={() => void review(doc, "VERIFIED")}><BadgeCheck size={15} aria-hidden /> {content.review.verify}</button>
                          ) : null}
                          {doc.verification_status !== "REJECTED" ? (
                            <button type="button" className={items.rejectButton} onClick={() => { setReviewError(""); setReason(""); setRejecting(doc.id); }}>
                              <ShieldX size={15} aria-hidden /> {content.review.reject}
                            </button>
                          ) : null}
                        </div>
                      )
                    ) : null}
                  </li>
                );
              })}
            </ul>
          </section>
        );
      })}
      {canEdit && !mine && typeof userId === "number" ? <ArchivedList userId={userId} locale={locale} refresh={tick} onRestored={() => { void reload(); setTick((n) => n + 1); }} /> : null}
      <DocTimeline userId={userId} locale={locale} refresh={tick} />
      {viewing ? (
        <DocumentDialog doc={viewing} userId={userId} locale={locale} canEdit={canEdit && !(mine && viewing.verification_status === "VERIFIED")}
          title={viewing.kind === "other" ? viewing.title : content.kinds[viewing.kind]}
          onClose={() => setViewing(null)} onEdit={(doc) => { setViewing(null); setNotice(""); setEditing(doc); }} />
      ) : null}
    </div>
  );
}


// --- جهة الإصدار: الجهة الرئيسية ثم فرعها من قائمة المؤسسات، و«غير موجودة» تفتح حقلاً نصياً ---

export function IssuerPicker({ content, value, text, onChange, error }: {
  content: Content; value: number | null; text: string; onChange: (institution: number | null, text: string) => void; error?: string;
}) {
  const [choices, setChoices] = useState<InstitutionChoice[] | null>(null);
  const [manual, setManual] = useState(value === null && Boolean(text));

  useEffect(() => {
    let live = true;
    void institutionChoicesApi.all().then((result) => live && setChoices(result.ok ? result.data : []));
    return () => {
      live = false;
    };
  }, []);

  const byId = new Map((choices ?? []).map((row) => [row.id, row]));
  const picked = value !== null ? byId.get(value) : undefined;
  const top = picked ? (picked.parent !== null ? picked.parent : picked.id) : null;
  const roots = (choices ?? []).filter((row) => row.parent === null || !byId.has(row.parent));
  const branches = top !== null ? (choices ?? []).filter((row) => row.parent === top) : [];

  if (manual || (choices !== null && !choices.length)) {
    return (
      <label className={items.field}>
        <span>{content.fields.issuer}</span>
        <input value={text} placeholder={content.issuerManual} onChange={(event) => onChange(null, event.target.value)} />
        {choices && choices.length ? <button type="button" className={items.inlineLink} onClick={() => { setManual(false); onChange(null, ""); }}>{content.issuerFromList}</button> : null}
        {error ? <small className={items.fieldError}>{error}</small> : null}
      </label>
    );
  }

  return (
    <>
      <label className={items.field}>
        <span>{content.fields.issuer}</span>
        <select value={top ?? ""} disabled={choices === null}
          onChange={(event) => {
            if (event.target.value === "manual") { setManual(true); onChange(null, ""); return; }
            onChange(event.target.value ? Number(event.target.value) : null, "");
          }}>
          <option value="">{choices === null ? content.issuerLoading : content.issuerChoose}</option>
          {roots.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
          <option value="manual">{content.issuerNotListed}</option>
        </select>
        {error ? <small className={items.fieldError}>{error}</small> : null}
      </label>
      {branches.length ? (
        <label className={items.field}>
          <span>{content.issuerBranch}</span>
          <select value={picked && picked.parent !== null ? picked.id : ""} onChange={(event) => onChange(event.target.value ? Number(event.target.value) : top, "")}>
            <option value="">{content.issuerWhole}</option>
            {branches.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
          </select>
        </label>
      ) : null}
    </>
  );
}

// --- الوثائق المؤرشفة (للموارد البشرية): تبقى محفوظة، وتُسترجع للملف بضغطة ---

function ArchivedList({ userId, locale, refresh, onRestored }: { userId: number; locale: Locale; refresh: number; onRestored: () => void }) {
  const [rows, setRows] = useState<ArchivedDocument[] | null>(null);
  const ar = locale === "ar";
  const date = new Intl.DateTimeFormat(ar ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });
  useEffect(() => {
    let live = true;
    void documentsApi.archived(userId).then((result) => { if (live) setRows(result.ok ? result.data : null); });
    return () => { live = false; };
  }, [userId, refresh]);
  if (!rows || !rows.length) return null;
  return (
    <details className={items.archived}>
      <summary><Archive size={15} aria-hidden /> {ar ? `الوثائق المؤرشفة (${rows.length})` : `Archived documents (${rows.length})`}</summary>
      <ul>
        {rows.map((row) => (
          <li key={row.id}>
            <span><strong>{row.title || row.kind_label}</strong>{row.original_name ? ` · ${row.original_name}` : ""}</span>
            <small>{date.format(new Date(row.archived_at))}{row.archived_by ? ` · ${row.archived_by}` : ""}{row.reason ? ` · ${row.reason}` : ""}</small>
            <button type="button" className={items.verifyButton} onClick={() => void documentsApi.restore(userId, row.id).then((result) => { if (result.ok) onRestored(); })}>
              <ArchiveRestore size={15} aria-hidden /> {ar ? "استرجاع" : "Restore"}
            </button>
          </li>
        ))}
      </ul>
    </details>
  );
}
