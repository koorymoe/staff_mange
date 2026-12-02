"use client";

import { CircleCheck, FilePlus2, FileText, FolderOpen, Hash, Info, LoaderCircle, NotebookPen, Save, UploadCloud, X } from "lucide-react";
import Image from "next/image";
import { useEffect, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { DOCUMENT_KINDS, documentsApi, EDUCATION_KINDS, educationApi, type DocumentKind, type PersonalDocument, type Qualification } from "@/lib/hr";
import { IssuerPicker, KIND_SPECS } from "../administration/hr/documents/DocumentsPanel";
import art from "../../../public/profile/docs-folder-clear.webp";
import styles from "./add-document.module.css";

// --- نافذة «إضافة وثيقة جديدة» بالملف الشخصي ---

const MAX = 10 * 1024 * 1024;
const TYPES = ["application/pdf", "image/jpeg", "image/png"];

export default function AddDocument({ locale, content, onClose, onSaved, kinds, title: presetTitle = "", doc, userId = "me" }: {
  /** صاحب الملف: «me» للبروفايل، أو رقم الموظف للموارد البشرية */
  userId?: number | "me";
  locale: Locale; content: Dictionary["home"]["hr"]["docs"]; onClose: () => void; onSaved: () => void;
  /** من كارت وثيقة مطلوبة: أنواعها فقط */
  kinds?: readonly DocumentKind[]; title?: string;
  /** تعديل وثيقة موجودة */
  doc?: PersonalDocument;
}) {
  const ar = locale === "ar";
  const [title, setTitle] = useState(doc ? doc.title || doc.kind_label : presetTitle);
  const [kind, setKind] = useState<DocumentKind | "">(doc ? doc.kind : kinds?.length === 1 ? kinds[0] : "");
  const choices = kinds?.length ? kinds : DOCUMENT_KINDS;
  const [number, setNumber] = useState(doc?.number ?? "");
  const [issue, setIssue] = useState(doc?.issue_date ?? "");
  const [expiry, setExpiry] = useState(doc?.expiry_date ?? "");
  const [notes, setNotes] = useState(doc?.notes ?? "");
  const [issuer, setIssuer] = useState<{ id: number | null; text: string }>({ id: doc?.issuing_institution?.id ?? null, text: doc?.issuer ?? "" });
  const [qualification, setQualification] = useState<number | null>(doc?.qualification?.id ?? null);
  const [qualifications, setQualifications] = useState<Qualification[]>([]);
  const spec = kind ? KIND_SPECS[kind] : undefined;
  const educational = !!kind && (EDUCATION_KINDS as readonly string[]).includes(kind);
  useEffect(() => {
    if (!educational) return;
    let live = true;
    void educationApi.list(userId).then((result) => { if (live && result.ok) setQualifications(result.data.results); });
    return () => { live = false; };
  }, [educational, userId]);
  const [file, setFile] = useState<File | null>(null);
  const [dragging, setDragging] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const input = useRef<HTMLInputElement>(null);

  function pick(next: File | undefined) {
    if (!next) return;
    if (!TYPES.includes(next.type)) return setError(ar ? "الملف لازم يكون PDF أو JPG أو PNG." : "Use PDF, JPG or PNG.");
    if (next.size > MAX) return setError(ar ? "حجم الملف أكبر من 10 ميغابايت." : "The file is larger than 10 MB.");
    setError("");
    setFile(next);
  }

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (!kind) return setError(ar ? "اختر نوع الوثيقة." : "Choose the document type.");
    if (!title.trim()) return setError(ar ? "اكتبي اسم الوثيقة." : "Enter the document name.");
    if (doc?.has_file && file && !window.confirm(ar
      ? "سيُستبدل ملف هذه الوثيقة ويعود توثيقها «قيد المراجعة». يُحفظ الملف الحالي نسخةً سابقة. متابعة؟"
      : "This replaces the file and resets its verification. The current file is kept as a previous version. Continue?")) return;
    setSaving(true);
    setError("");
    const input = {
      kind, title: title.trim(), number: !spec || spec.number ? number.trim() : "",
      issuer: spec?.issuer ? issuer.text : "", issuing_institution: spec?.issuer ? issuer.id : null,
      issue_date: issue || null, expiry_date: spec?.expiry ? expiry || null : null,
      qualification: educational ? qualification : null, notes: notes.trim(),
    };
    const result = doc ? await documentsApi.update(userId, doc.id, input, file, false) : await documentsApi.create(userId, input, file);
    setSaving(false);
    if (!result.ok) {
      return setError(result.error.kind === "validation"
        ? Object.values(result.error.fields).flat().join(" ")
        : result.error.kind === "forbidden" ? (ar ? "ما عندچ صلاحية إضافة وثائق." : "You may not add documents.") : content.failed);
    }
    onSaved();
  }

  return (
    <div className={styles.overlay} role="dialog" aria-modal="true" aria-labelledby="add-doc-title" onClick={(event) => { if (event.target === event.currentTarget) onClose(); }}>
      <form className={styles.dialog} onSubmit={(event) => void save(event)} noValidate>
        <button type="button" className={styles.close} onClick={onClose} aria-label={content.cancel}><X size={20} /></button>

        <div className={styles.main}>
          <header className={styles.head}>
            <FilePlus2 size={40} strokeWidth={1.6} aria-hidden />
            <div>
              <h2 id="add-doc-title">{doc ? (ar ? "تعديل الوثيقة" : "Edit document") : (ar ? "إضافة وثيقة جديدة" : "Add a new document")}</h2>
              <p>{ar ? "أضف وثيقة إلى ملفك الوظيفي مع تحديد معلوماتها الأساسية." : "Add a document to your file with its basic details."}</p>
            </div>
          </header>

          <section className={styles.panel}>
            <h3><FileText size={20} aria-hidden /> {ar ? "معلومات الوثيقة" : "Document details"}</h3>
            <div className={styles.row2}>
              <label className={styles.field}>
                <span>{content.fields.title} <b>*</b></span>
                <span className={styles.control}><FileText size={18} aria-hidden />
                  <input value={title} maxLength={200} placeholder={ar ? "مثال: شهادة، أمر إداري، هوية وطنية …" : "e.g. certificate"} onChange={(event) => setTitle(event.target.value)} /></span>
              </label>
              <label className={styles.field}>
                <span>{content.fields.kind} <b>*</b></span>
                <span className={styles.control}>
                  <select value={kind} disabled={!!doc} onChange={(event) => setKind(event.target.value as DocumentKind)}>
                    <option value="">{ar ? "اختر نوع الوثيقة" : "Choose a type"}</option>
                    {choices.map((key) => <option key={key} value={key}>{content.kinds[key]}</option>)}
                  </select>
                </span>
              </label>
            </div>
            <div className={styles.row3}>
              <label className={styles.field}>
                <span>{ar ? "رقم الوثيقة (اختياري)" : "Number (optional)"}</span>
                <span className={styles.control}><Hash size={18} aria-hidden />
                  <input value={number} maxLength={100} placeholder={ar ? "أدخل رقم الوثيقة" : "Number"} onChange={(event) => setNumber(event.target.value)} /></span>
              </label>
              <label className={styles.field}>
                <span>{content.fields.issue_date}</span>
                <span className={styles.control}><input type="date" value={issue} onChange={(event) => setIssue(event.target.value)} /></span>
              </label>
              {!spec || spec.expiry ? (
                <label className={styles.field}>
                  <span>{ar ? "تاريخ الانتهاء (إن وجد)" : "Expiry (if any)"}</span>
                  <span className={styles.control}><input type="date" value={expiry} onChange={(event) => setExpiry(event.target.value)} /></span>
                </label>
              ) : null}
            </div>
            {spec?.issuer || educational ? (
              <div className={styles.row2}>
                {spec?.issuer ? (
                  <div className={styles.field}>
                    <IssuerPicker content={content} value={issuer.id} text={issuer.text} onChange={(id, text) => setIssuer({ id, text })} />
                  </div>
                ) : null}
                {educational ? (
                  <label className={styles.field}>
                    <span>{content.fields.qualification}</span>
                    <span className={styles.control}>
                      <select value={qualification ?? ""} onChange={(event) => setQualification(event.target.value ? Number(event.target.value) : null)}>
                        <option value="">{content.noQualification}</option>
                        {qualifications.map((item) => <option key={item.id} value={item.id}>{item.degree_label} — {item.general_specialization} ({item.graduation_year})</option>)}
                      </select>
                    </span>
                  </label>
                ) : null}
              </div>
            ) : null}
            <label className={styles.field}>
              <span><NotebookPen size={16} aria-hidden /> {ar ? "ملاحظة (اختياري)" : "Note (optional)"}</span>
              <textarea value={notes} maxLength={1000} rows={3} placeholder={ar ? "أضف ملاحظة قصيرة حول الوثيقة …" : "A short note…"} onChange={(event) => setNotes(event.target.value)} />
            </label>

            <div className={styles.drop} data-dragging={dragging || undefined}
              onDragOver={(event) => { event.preventDefault(); setDragging(true); }} onDragLeave={() => setDragging(false)}
              onDrop={(event) => { event.preventDefault(); setDragging(false); pick(event.dataTransfer.files[0]); }}>
              <UploadCloud size={40} aria-hidden />
              <strong>{file ? file.name : doc?.has_file ? (ar ? `الملف الحالي: ${doc.original_name} — اختر ملفاً لاستبداله` : `Current: ${doc.original_name}`) : (ar ? "رفع الملف" : "Upload the file")}</strong>
              <small>{ar ? "اسحب الملف هنا أو اضغط للاختيار" : "Drag the file here or click to choose"}</small>
              <button type="button" onClick={() => input.current?.click()}><FolderOpen size={18} aria-hidden /> {ar ? "اختيار ملف" : "Choose file"}</button>
              <input ref={input} type="file" accept=".pdf,.jpg,.jpeg,.png" hidden onChange={(event) => { pick(event.target.files?.[0]); event.target.value = ""; }} />
            </div>
          </section>
          {error ? <p className={styles.error} role="alert">{error}</p> : null}
        </div>

        <aside className={styles.side}>
          <span className={styles.art} aria-hidden><Image src={art} alt="" fill sizes="280px" className={styles.contain} /></span>
          <h3><Info size={20} aria-hidden /> {ar ? "ملاحظات مهمة" : "Notes"}</h3>
          <ul>
            <li><CircleCheck size={16} aria-hidden /> {ar ? "استخدم ملفات بصيغة PDF أو صور (JPG, PNG)." : "Use PDF or images (JPG, PNG)."}</li>
            <li><CircleCheck size={16} aria-hidden /> {ar ? "الحد الأقصى لحجم الملف 10 ميغابايت." : "Up to 10 MB."}</li>
            <li><CircleCheck size={16} aria-hidden /> {ar ? "تأكد من وضوح البيانات في الوثيقة." : "Make sure the document is legible."}</li>
          </ul>
          <div className={styles.buttons}>
            <button type="button" className={styles.cancel} onClick={onClose}><X size={18} aria-hidden /> {content.cancel}</button>
            <button type="submit" className={styles.save} disabled={saving}>
              {saving ? <LoaderCircle size={18} className={styles.spin} aria-hidden /> : <Save size={18} aria-hidden />} {doc ? (ar ? "حفظ التعديل" : "Save changes") : (ar ? "حفظ الوثيقة" : "Save document")}
            </button>
          </div>
        </aside>
      </form>
    </div>
  );
}
