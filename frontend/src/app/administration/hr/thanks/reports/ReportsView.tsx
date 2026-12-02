"use client";

import { FileSpreadsheet, LoaderCircle, Printer } from "lucide-react";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, Notice, Section, StatRing, Stats } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { commendationsApi, localName, type Options, type Report } from "@/lib/commendations";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import { SoftSelect, ThanksFrame, type Content, type PageProps } from "../shared";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: Report };
type Bar = { key: string; label: string; count: number };

export default function ReportsView(props: PageProps) {
  return (
    <ThanksFrame {...props} crumb={props.dictionary.commendations.reports.title}>
      <Reports content={props.dictionary.commendations} locale={props.locale} />
    </ThanksFrame>
  );
}

function Reports({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const text = content.reports;
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [filters, setFilters] = useState({ year: "", kind: "", state: "" });
  const [kinds, setKinds] = useState<Options["kinds"]>([]);
  const [notice, setNotice] = useState<string | null>(null);
  const query = Object.fromEntries(Object.entries(filters).filter(([, value]) => value)) as Record<string, string>;
  const key = JSON.stringify(query);

  const reload = useCallback(async () => {
    const result = await commendationsApi.report(JSON.parse(key));
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: result.error.kind === "forbidden" ? content.denied : userMessage(result.error, content) });
  }, [key, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  // أنواع التقدير للمرشح (متاحة لمن يملك التسجيل؛ غيره يرى المرشح بلا أنواع).
  useEffect(() => {
    void commendationsApi.options().then((result) => setKinds(result.ok ? result.data.kinds : []));
  }, []);

  async function exportCsv() {
    const file = await commendationsApi.exportCsv(query);
    if (!file.ok) return setNotice(userMessage(file.error, content));
    const link = document.createElement("a");
    link.href = URL.createObjectURL(file.data.blob);
    link.download = file.data.filename ?? "commendations.csv";
    link.click();
  }

  if (load.status === "loading") {
    return <section className={shell.panel}><p className={kit.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p></section>;
  }
  if (load.status === "error") return <section className={shell.panel}><Notice tone="error">{load.message}</Notice></section>;

  const { data } = load;
  const groups: { title: string; rows: Bar[] }[] = [
    { title: text.byYear, rows: data.by_year.map((row) => ({ key: String(row.year), label: String(row.year), count: row.count })) },
    { title: text.byKind, rows: data.by_kind.map((row) => ({ key: String(row.id), label: localName(row, locale), count: row.count })) },
    { title: text.byIssuer, rows: data.by_issuer.map((row) => ({ key: row.key, label: localName({ name_en: row.name_en ?? "", name_ar: row.name_ar }, locale), count: row.count })) },
    { title: text.byUnit, rows: data.by_unit.map((row) => ({ key: String(row.id), label: row.id ? localName({ name_en: row.name_en ?? "", name_ar: row.name_ar }, locale) : text.noUnit, count: row.count })) },
    { title: text.byEmployee, rows: data.by_employee.map((row) => ({ key: String(row.id), label: row.employee_number ? `${row.name} · ${row.employee_number}` : row.name, count: row.count })) },
  ];

  function print() {
    // صفحة طباعة مستقلة نظيفة؛ «حفظ كـ PDF» من نافذة الطباعة.
    const escape = (value: string) => value.replace(/[&<>"]/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[ch] ?? ch);
    const tables = groups.filter((group) => group.rows.length).map((group) =>
      `<h2>${escape(group.title)}</h2><table>${group.rows.map((row) => `<tr><td>${escape(row.label)}</td><td>${row.count}</td></tr>`).join("")}</table>`).join("");
    const html = `<!doctype html><html lang="${locale}" dir="${locale === "ar" ? "rtl" : "ltr"}"><head><meta charset="utf-8"><title>${escape(text.title)}</title>
      <style>body{font-family:system-ui,sans-serif;margin:32px;color:#17261e}h1{font-size:20px}h2{font-size:15px;margin-top:22px}
      table{width:100%;border-collapse:collapse}td{border-bottom:1px solid #ddd;padding:6px 4px}td:last-child{width:80px;text-align:center;font-weight:700}
      .totals{display:flex;gap:24px;margin:12px 0}</style></head><body><h1>${escape(content.title)} — ${escape(text.title)}</h1>
      <div class="totals"><div>${data.totals.letters} ${escape(text.letters)}</div><div>${data.totals.recipients} ${escape(text.recipients)}</div>
      <div>${data.totals.employees} ${escape(text.employees)}</div></div>${tables}</body></html>`;
    const win = window.open("", "_blank");
    if (!win) return;
    win.document.write(html);
    win.document.close();
    win.focus();
    win.print();
  }

  const select = (name: "year" | "kind" | "state", label: string, options: { value: string; label: string }[], first: string) => (
    <SoftSelect label={label} value={filters[name]} options={[{ value: "", label: first }, ...options]}
      onChange={(value) => setFilters({ ...filters, [name]: value })} />
  );

  return (
    <section className={shell.panel}>
      <p className={kit.hint}>{text.hint}</p>
      {notice ? <Notice tone="error">{notice}</Notice> : null}
      <div className={kit.toolbar} style={{ alignItems: "flex-end" }}>
        {select("year", text.year, data.years.map((year) => ({ value: String(year), label: String(year) })), text.allYears)}
        {select("kind", text.kind, kinds.map((kind) => ({ value: String(kind.id), label: localName(kind, locale) })), text.allKinds)}
        {select("state", text.state, [{ value: "all", label: text.allStates }], text.approvedOnly)}
        <span className={kit.spacer} />
        <button type="button" className={kit.ghost} onClick={() => void exportCsv()} title={text.excelHint}>
          <FileSpreadsheet size={16} aria-hidden /> {text.excel}
        </button>
        <button type="button" className={kit.ghost} onClick={print}>
          <Printer size={16} aria-hidden /> {text.pdf}
        </button>
      </div>
      <Stats>
        <StatRing value={data.totals.letters} total={data.totals.letters} label={text.letters} />
        <StatRing value={data.totals.recipients} total={data.totals.recipients} label={text.recipients} tone="success" />
        <StatRing value={data.totals.employees} total={data.totals.employees} label={text.employees} tone="primary" />
      </Stats>
      {data.totals.letters === 0 ? <Empty icon={FileSpreadsheet} title={text.empty} /> : (
        <div className={kit.grid}>
          {groups.map((group) => <Bars key={group.title} title={group.title} rows={group.rows} />)}
        </div>
      )}
    </section>
  );
}

function Bars({ title, rows }: { title: string; rows: Bar[] }) {
  const top = Math.max(1, ...rows.map((row) => row.count));
  return (
    <Section icon={FileSpreadsheet} title={title}>
      <ul className={kit.rows}>
        {rows.slice(0, 12).map((row) => (
          <li key={row.key} style={{ display: "grid", gap: 4 }}>
            <span style={{ display: "flex", justifyContent: "space-between", gap: 8, fontSize: "0.9rem" }}>
              <span>{row.label}</span>
              <strong>{row.count}</strong>
            </span>
            <span style={{ height: 8, borderRadius: 999, background: "var(--border)", overflow: "hidden" }}>
              <span style={{ display: "block", height: "100%", width: `${(row.count / top) * 100}%`, background: "var(--primary)", borderRadius: 999 }} />
            </span>
          </li>
        ))}
      </ul>
    </Section>
  );
}
