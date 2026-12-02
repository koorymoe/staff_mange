"use client";

import { PenLine, Printer, Save, X } from "lucide-react";
import RichEditor from "@/components/editor/RichEditor";
import { toRich } from "@/lib/fonts";
import { useEffect, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { archiveApi, archiveMessage, type Letter } from "@/lib/archive";
import { DEFAULT_LAYOUT, type PrintField, type ResolvedLayout } from "@/lib/print-layout";
import { fill, useDates } from "../../../archive/shared";
import PrintPaper, { Editable, type PaperData } from "../PrintPaper";
import sheet from "./print.module.css";

type Content = Dictionary["archive"];
type Copy = { letter: Letter; stamp: { by: string; at: string; body: string }; layout?: ResolvedLayout };

// --- طباعة كتاب الأرشيف بالقالب الافتراضي (تصميم الورقة من إعدادات الأرشيف)، مع شعار الكلية والباركود ---

export default function ArchivePrint({ id, locale, content, brand }: { id: number; locale: Locale; content: Content; brand: Dictionary["brand"] }) {
  const dates = useDates(locale);
  const texts = content.tracking.policy;
  const [copy, setCopy] = useState<Copy | null>(null);
  const [qrUrl, setQrUrl] = useState<string | null>(null);
  const [message, setMessage] = useState("");
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState({ subject: "", body: "" });
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState("");
  const asked = useRef(false);

  useEffect(() => {
    if (asked.current) return; // طلب واحد = تسجيل طباعة واحد
    asked.current = true;
    void archiveApi.printCopy(id).then((result) => {
      if (result.ok) setCopy(result.data as Copy);
      else setMessage(archiveMessage(result.error, content.errors));
    });
  }, [id, content]);

  // الباركود يفتح صفحة الكتاب؛ الصفحة تفحص صلاحية من يمسحه
  useEffect(() => {
    let url: string | null = null;
    let live = true;
    void archiveApi.qr(id, window.location.origin).then((result) => {
      if (!live || !result.ok) return;
      url = URL.createObjectURL(result.data.blob);
      setQrUrl(url);
    });
    return () => { live = false; if (url) URL.revokeObjectURL(url); };
  }, [id]);

  if (message) return <main className={sheet.page}><p role="alert">{message}</p></main>;
  if (!copy) return <main className={sheet.page}><p>{content.loading}</p></main>;
  const { letter, stamp } = copy;

  // نفس ملء الخادم (services/policy.py render_body) لعرض النص بعد الحفظ دون طلب طباعة جديد
  const escape = (text: string) => text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  const startEdit = () => { setDraft({ subject: letter.subject, body: toRich(letter.body ?? "") }); setNotice(""); setEditing(true); };
  const saveEdit = async () => {
    setSaving(true);
    const result = await archiveApi.update(letter.id, { subject: draft.subject.trim(), body: draft.body });
    setSaving(false);
    if (!result.ok) { setNotice(archiveMessage(result.error, content.errors)); return; }
    setCopy({ ...copy, letter: result.data, stamp: { ...stamp, body: filledFrom(result.data) } });
    setEditing(false);
    setNotice("تم حفظ التعديل في الكتاب.");
  };
  const filledFrom = (saved: Letter) => {
    const values: Record<string, string> = {
      number: saved.registry_number ?? "……", date: saved.letter_date ? saved.letter_date.replaceAll("-", "/") : "……",
      party: saved.party?.name ?? "……", subject: saved.subject, signatory: saved.signatory?.name ?? "……", signatory_title: saved.signatory_title ?? "",
    };
    return Object.entries(values).reduce((text, [key, value]) => text.replaceAll(`{{${key}}}`, escape(value)), saved.body ?? "");
  };
  const layout = copy.layout?.config ?? DEFAULT_LAYOUT;
  const rows: Record<PrintField, [string, string]> = {
    registry_number: [content.fields.registry_number, letter.registry_number ?? content.unnumbered],
    direction: [content.fields.direction, content.direction[letter.direction]],
    letter_date: [content.fields.letter_date, dates.day(letter.letter_date)],
    received_or_issued_on: [content.fields.received_or_issued_on, dates.day(letter.received_or_issued_on)],
    external_reference: [content.fields.external_reference, letter.external_reference || content.none],
    party: [content.fields.party, letter.party?.name ?? content.none],
    letter_type: [content.fields.letter_type, letter.letter_type?.name ?? content.none],
    category: [content.fields.category, letter.category?.name ?? content.none],
    owning_unit: [content.fields.owning_unit, letter.owning_unit?.name ?? content.none],
    confidentiality: [content.fields.confidentiality, letter.confidentiality.name],
  };
  const data: PaperData = {
    collegeName: brand.collegeName, archiveTitle: content.title, subject: letter.subject, rows,
    level: letter.confidentiality.rank > 1 || letter.restricted
      ? `${letter.confidentiality.name}${letter.restricted ? ` · ${texts.restricted}` : ""}` : null,
    body: stamp.body, signatory: letter.signatory ? { name: letter.signatory.name, title: letter.signatory_title } : null,
    summaryLabel: content.fields.summary, summary: letter.summary,
    filesLabel: content.detail.attachments, files: letter.files.map((file) => `${file.original_name} — ${file.sha256.slice(0, 16)}…`),
    watermark: `${stamp.by} · ${dates.moment(stamp.at)}`, note: texts.printNote,
    printed: fill(texts.printedBy, { name: stamp.by, at: dates.moment(stamp.at) }), qrUrl,
  };

  return (
    <main className={sheet.page} dir={locale === "ar" ? "rtl" : "ltr"}>
      <div className={sheet.tools}>
        <button type="button" onClick={() => window.print()}><Printer size={16} aria-hidden /> {texts.print}</button>
        {editing ? (
          <>
            <button type="button" disabled={saving || !draft.subject.trim()} onClick={() => void saveEdit()}><Save size={16} aria-hidden /> حفظ في الكتاب</button>
            <button type="button" onClick={() => setEditing(false)}><X size={16} aria-hidden /> إلغاء</button>
          </>
        ) : letter.state !== "ARCHIVED" ? <button type="button" onClick={startEdit}><PenLine size={16} aria-hidden /> تعديل الكتاب</button> : null}
      </div>
      {editing ? <p className={sheet.editNote}>اكتب الموضوع ونص الكتاب على الورقة مباشرة، ثم «حفظ في الكتاب». يُسجَّل التعديل في سجل الكتاب.</p> : null}
      {notice ? <p className={sheet.editNote} role="status">{notice}</p> : null}
      <div className={sheet.editArea} data-editing={editing || undefined}>
        <PrintPaper layout={layout} data={editing ? { ...data, body: data.body || " " } : data} slots={editing ? {
          subject: <Editable value={draft.subject} placeholder="موضوع الكتاب" onChange={(text) => setDraft((d) => ({ ...d, subject: text.replace(/\n/g, " ") }))} />,
          body: <RichEditor value={draft.body} onChange={(body) => setDraft((d) => ({ ...d, body }))} fontFamily={layout.font_family} label="نص الكتاب" />,
        } : undefined} />
      </div>
      <style>{`@page { size: ${layout.paper}; margin: 0; }`}</style>
    </main>
  );
}
