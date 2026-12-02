"use client";

import { Check, Copy, Dices, Eye, EyeOff } from "lucide-react";
import { useState } from "react";
import { randomPassword } from "@/lib/password";

// حقل كلمة مرور يضعها المدير: يكتبها بنفسه أو يولّدها النظام، ويراها وينسخها ليسلّمها للموظف
// (لا تُحفظ في أي مكان؛ وصاحبها يُجبر على تغييرها أول دخول).

const TEXT = {
  ar: { generate: "توليد عشوائي", copy: "نسخ", copied: "نُسخت", show: "إظهار", hide: "إخفاء",
    note: "انسخها وسلّمها للموظف الآن؛ لا تُعرض مرة ثانية، ويجب عليه تغييرها أول دخول." },
  en: { generate: "Generate", copy: "Copy", copied: "Copied", show: "Show", hide: "Hide",
    note: "Copy it and give it to the employee now; it is not shown again, and they must change it at first sign-in." },
};

type Props = { value: string; onChange: (value: string) => void; locale?: string; invalid?: boolean; className?: string };

export default function PasswordInput({ value, onChange, locale = "ar", invalid, className }: Props) {
  const text = TEXT[locale === "ar" ? "ar" : "en"];
  const [visible, setVisible] = useState(false);
  const [generated, setGenerated] = useState(false);
  const [copied, setCopied] = useState(false);

  function generate() {
    onChange(randomPassword());
    setVisible(true);
    setGenerated(true);
    setCopied(false);
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
    } catch {
      setVisible(true); // بلا صلاحية النسخ (http): تُعرض لتُنسخ يدوياً
    }
  }

  const button = { display: "inline-flex", alignItems: "center", gap: 4, padding: "4px 10px", borderRadius: 8,
    border: "1px solid var(--border, #ccc)", background: "transparent", cursor: "pointer", fontSize: 13 } as const;

  return (
    <span style={{ display: "grid", gap: 6 }}>
      <input type={visible ? "text" : "password"} value={value} dir="ltr" autoComplete="new-password" className={className}
        aria-invalid={invalid || undefined} onChange={(event) => { onChange(event.target.value); setGenerated(false); setCopied(false); }} />
      <span style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
        <button type="button" style={button} onClick={generate}><Dices size={14} aria-hidden /> {text.generate}</button>
        <button type="button" style={button} onClick={() => setVisible(!visible)} aria-label={visible ? text.hide : text.show}>
          {visible ? <EyeOff size={14} aria-hidden /> : <Eye size={14} aria-hidden />} {visible ? text.hide : text.show}
        </button>
        {value ? (
          <button type="button" style={button} onClick={() => void copy()}>
            {copied ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />} {copied ? text.copied : text.copy}
          </button>
        ) : null}
      </span>
      {generated ? <small style={{ color: "var(--gold, #a8873a)" }}>{text.note}</small> : null}
    </span>
  );
}
