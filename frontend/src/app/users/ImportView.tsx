"use client";

import { Download, FileUp, LoaderCircle, UserPlus } from "lucide-react";
import { useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { api, download } from "@/lib/api";
import { saveBlob } from "@/lib/activity";
import forms from "../contact-methods/contact-methods.module.css";
import list from "../archive/letters.module.css";

// --- استيراد الحسابات من ملف (للمدير العام): الإلزامي الاسم فقط، وأي نقص ملاحظة تُكمَّل يدوياً لاحقاً.
// فحص أولاً، ثم إنشاء يولّد كلمات المرور ويعطي ملف النتائج مرة واحدة (لا تُحفظ في النظام). ---

type Row = {
  line: number; name: string; number: string; email: string; types: string; unit: string; username: string; login: string;
  status: "ready" | "skip" | "created" | "failed"; status_label: string; notes: string; password?: string;
};
type Result = { confirmed: boolean; counts: Record<string, number>; rows: Row[]; file?: string };

const TEXT = {
  ar: {
    title: "استيراد حسابات من ملف", intro: "ارفع ملف CSV (أو Excel). الإلزامي الاسم فقط؛ أي معلومة ناقصة تُكمَّل يدوياً لاحقاً. " +
      "يولّد النظام كلمة مرور لكل حساب، ويجب على صاحبها تغييرها أول دخول.",
    template: "تنزيل القالب", file: "الملف", check: "فحص الملف", create: "إنشاء الحسابات", busy: "جارٍ العمل…",
    checked: "نتيجة الفحص — لم يُكتب شيء بعد", created: "تم الإنشاء. نزّل ملف كلمات المرور الآن: لا يُعرض مرة ثانية.",
    results: "تنزيل ملف كلمات المرور", line: "السطر", name: "الاسم", login: "يدخل بـ", password: "كلمة المرور", types: "النوع",
    unit: "الوحدة", status: "النتيجة", notes: "ملاحظات", failed: "تعذّر قراءة الملف.", confirmCreate: "إنشاء {n} حساباً؟",
    count: { ready: "جاهز", skip: "تُخطّي", created: "أُنشئ", failed: "لم يُنشأ" },
  },
  en: {
    title: "Import accounts from a file", intro: "Upload a CSV (or Excel) file. Only the name is required; anything missing is completed by hand later. " +
      "The system makes a password for each account, which its owner must change at first sign-in.",
    template: "Download template", file: "File", check: "Check file", create: "Create accounts", busy: "Working…",
    checked: "Check result — nothing written yet", created: "Done. Download the passwords file now: it is not shown again.",
    results: "Download passwords file", line: "Line", name: "Name", login: "Signs in with", password: "Password", types: "Type",
    unit: "Unit", status: "Result", notes: "Notes", failed: "Could not read the file.", confirmCreate: "Create {n} accounts?",
    count: { ready: "Ready", skip: "Skipped", created: "Created", failed: "Failed" },
  },
};

export default function ImportView({ locale }: { locale: Locale }) {
  const text = TEXT[locale === "ar" ? "ar" : "en"];
  const [file, setFile] = useState<File | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function send(confirm: boolean) {
    if (!file) return;
    if (confirm && !window.confirm(text.confirmCreate.replace("{n}", String(result?.counts.ready ?? 0)))) return;
    const form = new FormData();
    form.append("file", file);
    if (confirm) form.append("confirm", "1");
    setBusy(true);
    setError(null);
    const answer = await api.post<Result>("/api/accounts/import", form);
    setBusy(false);
    if (!answer.ok) {
      const detail = answer.error.kind === "validation" ? Object.values(answer.error.fields ?? {}).flat()[0] ?? answer.error.detail
        : answer.error.kind === "forbidden" ? answer.error.detail : undefined;
      return setError(detail ?? text.failed);
    }
    setResult(answer.data);
    if (confirm) saveResults(answer.data);
  }

  // ملف Excel بأعمدة عريضة يصل مع رد الإنشاء نفسه (مرة واحدة، لا يُحفظ في النظام)
  function saveResults(data: Result) {
    if (!data.file) return;
    const bytes = Uint8Array.from(atob(data.file), (char) => char.charCodeAt(0));
    saveBlob(new Blob([bytes], { type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" }),
      `passwords-${new Date().toISOString().slice(0, 10)}.xlsx`);
  }

  async function template() {
    const answer = await download("/api/accounts/import/template");
    if (answer.ok) saveBlob(answer.data.blob, "employees-template.csv");
  }

  function check(event: FormEvent) {
    event.preventDefault();
    void send(false);
  }

  return (
    <section className={list.panel}>
      <h2 className={list.heading}><UserPlus size={18} aria-hidden /> {text.title}</h2>
      <p className={forms.hint}>{text.intro}</p>
      <form className={forms.form} onSubmit={check}>
        <div className={forms.formActions}>
          <button type="button" className={forms.linkButton} onClick={() => void template()}><Download size={15} aria-hidden /> {text.template}</button>
        </div>
        <label className={forms.field}>
          <span>{text.file}</span>
          <input type="file" accept=".csv,.xlsx,text/csv" onChange={(event) => { setFile(event.target.files?.[0] ?? null); setResult(null); }} />
        </label>
        {error ? <p className={forms.error} role="alert">{error}</p> : null}
        <div className={forms.formActions}>
          <button type="submit" className={forms.primaryButton} disabled={!file || busy}>
            {busy ? <LoaderCircle size={15} aria-hidden /> : <FileUp size={15} aria-hidden />} {busy ? text.busy : text.check}
          </button>
          {result && !result.confirmed && (result.counts.ready ?? 0) > 0 ? (
            <button type="button" className={forms.primaryButton} disabled={busy} onClick={() => void send(true)}>
              <UserPlus size={15} aria-hidden /> {text.create} ({result.counts.ready})
            </button>
          ) : null}
          {result?.confirmed ? (
            <button type="button" className={forms.primaryButton} onClick={() => saveResults(result)}>
              <Download size={15} aria-hidden /> {text.results}
            </button>
          ) : null}
        </div>
      </form>
      {result ? (
        <>
          <p className={result.confirmed ? forms.success : forms.hint}>
            {result.confirmed ? text.created : text.checked} —{" "}
            {Object.entries(result.counts).map(([key, n]) => `${text.count[key as keyof typeof text.count] ?? key}: ${n}`).join("، ")}
          </p>
          <div className={list.tableWrap}><table className={list.table}>
            <thead><tr><th>{text.line}</th><th>{text.name}</th><th>{text.login}</th>{result.confirmed ? <th>{text.password}</th> : null}
              <th>{text.types}</th><th>{text.unit}</th><th>{text.status}</th><th>{text.notes}</th></tr></thead>
            <tbody>
              {result.rows.map((row) => (
                <tr key={row.line}>
                  <td>{row.line}</td><td><b>{row.name || "—"}</b></td><td dir="ltr">{row.login || row.username}</td>
                  {result.confirmed ? <td dir="ltr"><code>{row.password}</code></td> : null}
                  <td>{row.types}</td><td>{row.unit}</td>
                  <td><span className={row.status === "failed" ? forms.badgeInactive : forms.badgeActive}>{row.status_label}</span></td>
                  <td><small className={list.muted}>{row.notes}</small></td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </>
      ) : null}
    </section>
  );
}
