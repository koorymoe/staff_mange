"use client";

import { FileText, PanelTop } from "lucide-react";
import { useEffect, useState } from "react";
import PrintPaper, { type PaperData } from "@/app/print/archive/PrintPaper";
import { DEFAULT_LAYOUT, printLayoutsApi, type LayoutConfig } from "@/lib/print-layout";
import RichEditor from "./RichEditor";
import styles from "./RichEditor.module.css";

// --- كتابة نص الكتاب على الورقة الرسمية (القالب الافتراضي من «تصميم الورقة») أو كمحرر عادي ---
// إن لم يُصمَّم قالب بعد تُستعمل الورقة الرسمية المعتادة (DEFAULT_LAYOUT)، وهي نفسها التي يُطبع عليها الكتاب.

let cached: Promise<LayoutConfig> | null = null;
const officialLayout = () => (cached ??= printLayoutsApi.list().then((result) => {
  if (!result.ok) return DEFAULT_LAYOUT;
  return result.data.results.find((row) => row.is_default)?.config ?? result.data.defaults ?? DEFAULT_LAYOUT;
}).catch(() => DEFAULT_LAYOUT));

export default function PaperEditor({ value, onChange, subject, label, placeholder }: {
  value: string; onChange: (html: string) => void; subject: string; label: string; placeholder?: string;
}) {
  const [layout, setLayout] = useState<LayoutConfig | null>(null);
  const [onPaper, setOnPaper] = useState(true);
  useEffect(() => { let live = true; void officialLayout().then((config) => { if (live) setLayout(config); }); return () => { live = false; }; }, []);

  const editor = <RichEditor value={value} onChange={onChange} label={label} placeholder={placeholder} fontFamily={layout?.font_family} />;
  const data: PaperData = {
    collegeName: "كلية الأسباط الجامعة", archiveTitle: "", subject: subject || "موضوع الكتاب", rows: {}, level: null, body: " ",
    signatory: null, summaryLabel: "", summary: "", filesLabel: "", files: [], watermark: "", note: "", printed: "", qrUrl: null,
  };

  return (
    <div className={styles.paperEditor}>
      <div className={styles.viewSwitch} role="radiogroup" aria-label="طريقة العرض">
        <button type="button" role="radio" aria-checked={onPaper} onClick={() => setOnPaper(true)}><PanelTop size={15} aria-hidden /> على الورقة الرسمية</button>
        <button type="button" role="radio" aria-checked={!onPaper} onClick={() => setOnPaper(false)}><FileText size={15} aria-hidden /> محرر فقط</button>
      </div>
      {onPaper && layout ? (
        <div className={styles.paperDesk} dir="rtl">
          <PrintPaper layout={{ ...layout, watermark: false, fields: [], show_files: false }} data={data} preview slots={{ body: editor }} />
        </div>
      ) : editor}
    </div>
  );
}
