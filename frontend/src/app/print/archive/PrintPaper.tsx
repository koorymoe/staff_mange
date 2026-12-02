/* eslint-disable @next/next/no-img-element -- الشعار والباركود صور محلية/blob تُطبع كما هي */
import RichText from "@/components/editor/RichText";
import { fontStack } from "@/lib/fonts";
import type { LayoutConfig, PrintField } from "@/lib/print-layout";
import paper from "./paper.module.css";

// --- ورقة طباعة كتاب الأرشيف حسب القالب: نفس المكوّن للطباعة الفعلية وللمعاينة في «تصميم الورقة» ---

export type PaperData = {
  collegeName: string;
  archiveTitle: string;
  subject: string;
  rows: Partial<Record<PrintField, [string, string]>>;
  level: string | null;        // درجة السرية إن كانت أعلى من العادي، أو «محدود الاطلاع»
  body: string;                // نص الكتاب المولّد من قالب (إن وُجد)
  signatory: { name: string; title: string } | null;
  summaryLabel: string;
  summary: string;
  filesLabel: string;
  files: string[];
  watermark: string;
  note: string;
  printed: string;
  qrUrl: string | null;        // null في المعاينة: يظهر مربع بديل
};

const lines = (text: string) => text.split("\n").map((line) => line.trim()).filter(Boolean);

export type PaperEdit = { header: (side: "right" | "center" | "left", text: string) => void; footer: (text: string) => void; caption: (text: string) => void };

// نص يُكتب عليه مباشرة: غير متحكَّم به أثناء الكتابة (حتى لا يقفز المؤشر)، ويُسلَّم عند الخروج منه
export function Editable({ value, placeholder, onChange, className }: { value: string; placeholder: string; onChange: (text: string) => void; className?: string }) {
  return (
    <div key={value} className={`${paper.editable} ${className ?? ""}`} contentEditable suppressContentEditableWarning
      data-placeholder={placeholder} role="textbox" aria-multiline aria-label={placeholder}
      onBlur={(event) => { const text = event.currentTarget.innerText.replace(/\n{3,}/g, "\n\n").trim(); if (text !== value) onChange(text); }}
      onKeyDown={(event) => { if (event.key === "Escape") (event.currentTarget as HTMLElement).blur(); }}>{value}</div>
  );
}

export default function PrintPaper({ layout, data, preview = false, edit, slots }: { layout: LayoutConfig; data: PaperData; preview?: boolean; edit?: PaperEdit;
  slots?: { subject?: React.ReactNode; body?: React.ReactNode } }) {
  const style = {
    "--accent": layout.accent, "--font": `${layout.font_size}px`, "--margin": `${layout.margin_mm}mm`,
    "--line": layout.line_height ?? "1.8", ...(layout.font_family ? { fontFamily: fontStack(layout.font_family) } : {}),
    "--logo": `${layout.logo.size}px`, "--qr": `${layout.qr.size}px`,
  } as React.CSSProperties;
  const logo = layout.logo.show ? <img src="/brand/asbat-mark.png" alt="" className={paper.logo} /> : null;
  const side = (key: "right" | "center" | "left") => (
    <div className={paper.headSide} data-side={key}>
      {layout.logo.position === key ? logo : null}
      {key === "center" && layout.header.show_college ? <><strong>{data.collegeName}</strong><span>{data.archiveTitle}</span></> : null}
      {edit ? <Editable value={layout.header[key]} placeholder="اكتب هنا…" onChange={(text) => edit.header(key, text)} />
        : lines(layout.header[key]).map((line, index) => <span key={index}>{line}</span>)}
    </div>
  );
  const qr = layout.qr.show ? (
    <div className={paper.qr} data-side={layout.qr.position}>
      {data.qrUrl ? <img src={data.qrUrl} alt="" /> : <div className={paper.qrPlaceholder} aria-hidden>QR</div>}
      {edit ? <small><Editable value={layout.qr.caption} placeholder="تعليق الباركود" onChange={edit.caption} /></small>
        : layout.qr.caption ? <small>{layout.qr.caption}</small> : null}
    </div>
  ) : null;

  return (
    <article className={paper.paper} data-paper={layout.paper} data-preview={preview || undefined} style={style}>
      {layout.watermark ? <span className={paper.watermark} aria-hidden>{data.watermark}</span> : null}
      <header className={paper.head}>
        {side("right")}{side("center")}{side("left")}
      </header>
      {data.level ? <em className={paper.level}>{data.level}</em> : null}
      <h1 className={paper.subject}>{slots?.subject ?? data.subject}</h1>
      {data.body || slots?.body ? (
        <>
          {slots?.body ?? <RichText value={data.body} className={paper.text} />}
          {data.signatory ? <div className={paper.signature}><strong>{data.signatory.name}</strong><span>{data.signatory.title}</span></div> : null}
        </>
      ) : null}
      {layout.fields.length ? (
        <table className={paper.table}>
          <tbody>
            {layout.fields.map((key) => data.rows[key]).filter(Boolean).map((row) => (
              <tr key={row![0]}><th scope="row">{row![0]}</th><td>{row![1]}</td></tr>
            ))}
          </tbody>
        </table>
      ) : null}
      {data.summary ? <><h2 className={paper.label}>{data.summaryLabel}</h2><p className={paper.text}>{data.summary}</p></> : null}
      {layout.show_files && data.files.length ? (
        <><h2 className={paper.label}>{data.filesLabel}</h2><ul className={paper.files}>{data.files.map((file) => <li key={file}>{file}</li>)}</ul></>
      ) : null}
      <footer className={paper.foot}>
        {qr}
        <div className={paper.footText}>
          {edit ? <Editable value={layout.footer} placeholder="اكتب نص التذييل هنا…" onChange={edit.footer} />
            : layout.footer ? lines(layout.footer).map((line, index) => <span key={index}>{line}</span>) : null}
          <span>{data.note}</span>
          <span>{data.printed}</span>
        </div>
      </footer>
    </article>
  );
}
