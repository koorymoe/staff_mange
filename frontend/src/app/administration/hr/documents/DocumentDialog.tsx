"use client";

import { BadgeCheck, Clock3, Download, FileText, History, LoaderCircle, Pencil, ShieldX, UploadCloud, UserRound, X } from "lucide-react";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { documentsApi, type DocumentVersion, type PersonalDocument } from "@/lib/hr";
import styles from "./dialog.module.css";

// --- نافذة الوثيقة: معاينة الملف، تفاصيل الرفع والتدقيق، النسخ السابقة، وأزرار حسب الصلاحية ---

const T = {
  ar: {
    close: "إغلاق", download: "تنزيل", replace: "استبدال الملف", edit: "تعديل البيانات", noFile: "لم يُرفع ملف بعد.", upload: "رفع الملف",
    noPreview: "لا معاينة لهذا النوع؛ نزّله لفتحه.", uploaded: "آخر رفع", by: "بواسطة", review: "التدقيق", reviewed: "راجعه",
    reason: "سبب الرفض", number: "الرقم", issued: "تاريخ الإصدار", expiry: "تاريخ النفاذ", versions: "النسخ السابقة",
    pendingNote: "تُحتسب ضمن اكتمال الملف بعد توثيقها من الموارد البشرية.",
    noVersions: "لا نسخ سابقة؛ هذا أول ملف.", replacedBy: "استُبدل بواسطة", states: { PENDING: "بانتظار التوثيق", VERIFIED: "موثّقة", REJECTED: "مرفوضة" },
  },
  en: {
    close: "Close", download: "Download", replace: "Replace file", edit: "Edit details", noFile: "No file uploaded yet.", upload: "Upload file",
    noPreview: "No preview for this type; download to open.", uploaded: "Last upload", by: "by", review: "Review", reviewed: "Reviewed by",
    reason: "Rejection reason", number: "Number", issued: "Issued", expiry: "Expires", versions: "Previous versions",
    pendingNote: "Counts towards record completeness once HR verifies it.",
    noVersions: "No previous versions.", replacedBy: "Replaced by", states: { PENDING: "Pending verification", VERIFIED: "Verified", REJECTED: "Rejected" },
  },
};

function sizeOf(bytes: number) {
  return bytes >= 1_048_576 ? `${(bytes / 1_048_576).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

export default function DocumentDialog({ doc, userId, locale, title, canEdit, onClose, onEdit }: {
  doc: PersonalDocument; userId: number | "me"; locale: Locale; title: string; canEdit: boolean;
  onClose: () => void; onEdit: (doc: PersonalDocument) => void;
}) {
  const text = T[locale];
  const [preview, setPreview] = useState<{ url: string; type: string } | null>(null);
  const [loading, setLoading] = useState(doc.has_file);
  const [versions, setVersions] = useState<DocumentVersion[] | null>(null);
  const date = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });
  const stamp = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" });

  useEffect(() => {
    let url = "";
    let live = true;
    if (doc.has_file) {
      void documentsApi.file(userId, doc.id).then((result) => {
        if (!live) return;
        setLoading(false);
        if (!result.ok) return;
        url = URL.createObjectURL(result.data.blob);
        setPreview({ url, type: result.data.contentType ?? doc.content_type });
      });
    }
    void documentsApi.versions(userId, doc.id).then((result) => { if (live) setVersions(result.ok ? result.data : []); });
    const onKey = (event: KeyboardEvent) => { if (event.key === "Escape") onClose(); };
    window.addEventListener("keydown", onKey);
    return () => {
      live = false;
      window.removeEventListener("keydown", onKey);
      if (url) URL.revokeObjectURL(url);
    };
  }, [doc, userId, onClose]);

  async function save(version?: DocumentVersion) {
    const result = await documentsApi.file(userId, doc.id, version?.id);
    if (!result.ok) return;
    const url = URL.createObjectURL(result.data.blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = version?.original_name || doc.original_name || "document";
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 30_000);
  }

  const StateIcon = doc.verification_status === "VERIFIED" ? BadgeCheck : doc.verification_status === "REJECTED" ? ShieldX : Clock3;

  return (
    <div className={styles.backdrop} role="presentation" onClick={onClose}>
      <div className={styles.dialog} role="dialog" aria-modal="true" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <header className={styles.head}>
          <span className={styles.headIcon} aria-hidden><FileText size={20} /></span>
          <div className={styles.headText}>
            <h2>{title}</h2>
            <span className={styles.state} data-status={doc.verification_status}><StateIcon size={13} aria-hidden /> {text.states[doc.verification_status]}</span>
            {doc.verification_status === "PENDING" && doc.has_file ? <span className={styles.pendingNote}>{text.pendingNote}</span> : null}
          </div>
          <button type="button" className={styles.close} onClick={onClose} aria-label={text.close}><X size={18} /></button>
        </header>

        <div className={styles.body}>
          <div className={styles.preview}>
            {!doc.has_file ? <p className={styles.empty}><UploadCloud size={30} aria-hidden />{text.noFile}</p>
              : loading ? <LoaderCircle size={24} className={styles.spin} aria-hidden />
              // eslint-disable-next-line @next/next/no-img-element -- معاينة ملف خاص من رابط blob محلي، لا تمر بمحسّن الصور
              : preview?.type.startsWith("image/") ? <img src={preview.url} alt={title} />
              : preview?.type === "application/pdf" ? <iframe src={preview.url} title={title} />
              : <p className={styles.empty}>{text.noPreview}</p>}
          </div>

          <aside className={styles.side}>
            <dl className={styles.facts}>
              {doc.has_file ? <div><dt>{text.uploaded}</dt><dd>{stamp.format(new Date(doc.updated_at))}{doc.updated_by ? ` · ${text.by} ${doc.updated_by.name}` : ""}</dd></div> : null}
              {doc.has_file ? <div><dt>{doc.original_name}</dt><dd>{sizeOf(doc.size)}</dd></div> : null}
              {doc.verified_by && doc.verified_at ? <div><dt>{text.reviewed}</dt><dd>{doc.verified_by.name} · {stamp.format(new Date(doc.verified_at))}</dd></div> : null}
              {doc.rejection_reason ? <div data-tone="danger"><dt>{text.reason}</dt><dd>{doc.rejection_reason}</dd></div> : null}
              {doc.number ? <div><dt>{text.number}</dt><dd dir="ltr">{doc.number}</dd></div> : null}
              {doc.issue_date ? <div><dt>{text.issued}</dt><dd>{date.format(new Date(doc.issue_date))}</dd></div> : null}
              {doc.expiry_date ? <div><dt>{text.expiry}</dt><dd>{date.format(new Date(doc.expiry_date))}</dd></div> : null}
            </dl>

            <div className={styles.buttons}>
              {doc.has_file ? <button type="button" className={styles.secondary} onClick={() => void save()}><Download size={15} aria-hidden /> {text.download}</button> : null}
              {canEdit ? (
                <button type="button" className={styles.primary} onClick={() => onEdit(doc)}>
                  {doc.has_file ? <><UploadCloud size={15} aria-hidden /> {text.replace}</> : <><UploadCloud size={15} aria-hidden /> {text.upload}</>}
                </button>
              ) : null}
              {canEdit ? <button type="button" className={styles.secondary} onClick={() => onEdit(doc)}><Pencil size={15} aria-hidden /> {text.edit}</button> : null}
            </div>

            <section className={styles.versions}>
              <h3><History size={15} aria-hidden /> {text.versions}</h3>
              {versions === null ? <LoaderCircle size={16} className={styles.spin} aria-hidden />
                : versions.length === 0 ? <p className={styles.muted}>{text.noVersions}</p> : (
                  <ul>
                    {versions.map((row) => (
                      <li key={row.id}>
                        <span>
                          <strong>{row.original_name || "—"}</strong>
                          <small>{row.uploaded_at ? date.format(new Date(row.uploaded_at)) : ""}{row.uploaded_by ? ` · ${row.uploaded_by.name}` : ""}</small>
                          <small><UserRound size={11} aria-hidden /> {text.replacedBy} {row.replaced_by?.name ?? "—"} · {stamp.format(new Date(row.replaced_at))}</small>
                        </span>
                        <button type="button" onClick={() => void save(row)} aria-label={text.download} title={text.download}><Download size={15} /></button>
                      </li>
                    ))}
                  </ul>
                )}
            </section>
          </aside>
        </div>
      </div>
    </div>
  );
}
