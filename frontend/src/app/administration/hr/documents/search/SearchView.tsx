"use client";

import { Activity, AlertTriangle, BadgeCheck, CalendarDays, Clock3, ExternalLink, FileSearch, FileText, FileWarning, Filter, ListFilter, LoaderCircle, RefreshCw, Search, ShieldCheck, ShieldX, UserRound } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { DOCUMENT_KINDS, documentsApi, type DocumentSearch } from "@/lib/hr";
import shell from "../../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../../home/AppShell";
import { PageBanner } from "../../../../profile/DocumentsHome";
import { HR_PATH } from "../../sections";
import styles from "./search.module.css";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };

const MISSING = [
  ["identity", "البطاقة الوطنية (أو هوية الأحوال المدنية)"], ["nationality", "شهادة الجنسية"], ["residence", "بطاقة السكن"],
  ["photo", "صورة شخصية"], ["graduation", "وثيقة التخرج أو تأييده"], ["appointment", "أمر التعيين"],
] as const;

const T = {
  ar: {
    title: "بحث الوثائق", crumb: "بحث الوثائق",
    intro: "ابحث في وثائق الموظفين الذين تصل إليهم صلاحيتك فقط، أو اعرض من ينقصه وثيقة أساسية.",
    modes: { documents: "الوثائق", missing: "النواقص" },
    q: "اسم الموظف…", kind: "نوع الوثيقة", status: "الحالة", expiry: "الصلاحية", from: "حُدّثت من", to: "إلى", any: "الكل",
    statuses: { PENDING: "بانتظار التوثيق", VERIFIED: "موثّقة", REJECTED: "مرفوضة" },
    expiries: { expired: "منتهية", soon: "تنتهي خلال 60 يوماً" },
    missingItem: "من تنقصه", results: "{n} نتيجة", none: "لا نتائج.", person: "الموظف", doc: "الوثيقة", updated: "آخر تحديث", expires: "النفاذ",
    open: "فتح الملف", denied: "هذه الصفحة لمن يملك صلاحية على ملفات الموارد البشرية.",
  },
  en: {
    title: "Document search", crumb: "Document search",
    intro: "Search the documents of staff within your permission only, or list who lacks an essential document.",
    modes: { documents: "Documents", missing: "Missing" },
    q: "Employee name…", kind: "Document type", status: "Status", expiry: "Validity", from: "Updated from", to: "to", any: "All",
    statuses: { PENDING: "Pending", VERIFIED: "Verified", REJECTED: "Rejected" },
    expiries: { expired: "Expired", soon: "Expires within 60 days" },
    missingItem: "Who lacks", results: "{n} results", none: "No results.", person: "Employee", doc: "Document", updated: "Updated", expires: "Expires",
    open: "Open record", denied: "This page needs an HR records permission.",
  },
};

const STATUS_ICONS = { PENDING: Clock3, VERIFIED: BadgeCheck, REJECTED: ShieldX } as const;

export default function SearchView({ locale, dictionary }: Props) {
  const { home, administration } = dictionary;
  const text = T[locale];
  const kinds = home.hr.docs.kinds as Record<string, string>;
  const [mode, setMode] = useState<"documents" | "missing">("documents");
  const [filters, setFilters] = useState({ q: "", kind: "", status: "", expiry: "", from: "", to: "", missing: "identity" });
  const [data, setData] = useState<DocumentSearch | null>(null);
  const [denied, setDenied] = useState(false);
  const [busy, setBusy] = useState(false);
  const [page, setPage] = useState(1);
  const PAGE_SIZE = 50;
  const date = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });
  const set = (key: keyof typeof filters, value: string) => { setPage(1); setFilters((current) => ({ ...current, [key]: value })); };

  useEffect(() => {
    let live = true;
    const timer = window.setTimeout(() => {
      setBusy(true);
      const query = {
        ...(mode === "missing" ? { q: filters.q || undefined, missing: filters.missing }
          : Object.fromEntries(Object.entries(filters).filter(([key, value]) => key !== "missing" && value))),
        page, page_size: PAGE_SIZE,
      };
      void documentsApi.search(query).then((result) => {
        if (!live) return;
        setBusy(false);
        if (result.ok) setData(result.data);
        else if (result.error.kind === "forbidden") setDenied(true);
      });
    }, 250);
    return () => { live = false; window.clearTimeout(timer); };
  }, [mode, filters, page]);

  const LABEL_ICONS = { kind: FileText, status: Activity, expiry: ShieldCheck };
  const select = (key: "kind" | "status" | "expiry", options: [string, string][]) => {
    const Icon = LABEL_ICONS[key];
    return (
    <label className={styles.field}>
      <span><Icon size={15} aria-hidden /> {text[key]}</span>
      <select value={filters[key]} onChange={(event) => set(key, event.target.value)}>
        <option value="">{text.any}</option>
        {options.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
    </label>
    );
  };

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{home.hr.title}</Link></li>
              <li><Link href={`${HR_PATH}/documents`}>{home.hr.sections.documents.title}</Link></li>
              <li aria-current="page">{text.crumb}</li>
            </ol>
          </nav>
          <PageBanner title={text.title} subtitle={text.intro} icon={FileSearch} />

          {denied ? <p className={styles.denied}>{text.denied}</p> : (
            <>
            <section className={`${styles.panel} ${styles.filterCard}`}>
              <div className={styles.filterHead}>
              <div className={styles.modes} role="tablist">
                {(["documents", "missing"] as const).map((key) => (
                  <button key={key} type="button" role="tab" aria-selected={mode === key} onClick={() => { setData(null); setPage(1); setMode(key); }}>
                    {key === "documents" ? <FileSearch size={16} aria-hidden /> : <FileWarning size={16} aria-hidden />} {text.modes[key]}
                  </button>
                ))}
              </div>
              <h2 className={styles.cardTitle}><Filter size={18} aria-hidden /> {locale === "ar" ? "تصفية البحث" : "Filter"}</h2>
              </div>

              <div className={styles.filters} data-mode={mode}>
                <label className={`${styles.field} ${styles.grow}`}>
                  <span>&nbsp;</span>
                  <span className={styles.search}><Search size={16} aria-hidden />
                    <input type="search" value={filters.q} placeholder={text.q} onChange={(event) => set("q", event.target.value)} /></span>
                </label>
                {mode === "documents" ? (
                  <>
                    {select("kind", DOCUMENT_KINDS.map((kind) => [kind, kinds[kind] ?? kind]))}
                    {select("status", Object.entries(text.statuses))}
                    {select("expiry", Object.entries(text.expiries))}
                    <label className={styles.field}><span><CalendarDays size={15} aria-hidden /> {text.from}</span><input type="date" value={filters.from} onChange={(event) => set("from", event.target.value)} /></label>
                    <label className={styles.field}><span><CalendarDays size={15} aria-hidden /> {text.to}</span><input type="date" value={filters.to} onChange={(event) => set("to", event.target.value)} /></label>
                  </>
                ) : (
                  <label className={styles.field}>
                    <span><FileWarning size={15} aria-hidden /> {text.missingItem}</span>
                    <select value={filters.missing} onChange={(event) => set("missing", event.target.value)}>
                      {MISSING.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                    </select>
                  </label>
                )}
              </div>

            </section>

            <section className={`${styles.panel} ${styles.resultsCard}`}>
              <div className={styles.meta}>
                <h2 className={styles.cardTitle}><ListFilter size={20} aria-hidden /> {locale === "ar" ? "نتائج البحث" : "Results"}</h2>
                {data ? <span className={styles.countPill}>{text.results.replace("{n}", String(data.count))}</span> : null}
                {busy ? <LoaderCircle size={16} className={styles.spin} aria-hidden /> : null}
                {data && data.count > PAGE_SIZE ? (
                  <span className={styles.pager}>
                    <button type="button" disabled={page <= 1 || busy} onClick={() => setPage(page - 1)}>{locale === "ar" ? "السابقة" : "Previous"}</button>
                    <em>{page} / {Math.ceil(data.count / PAGE_SIZE)}</em>
                    <button type="button" disabled={page >= Math.ceil(data.count / PAGE_SIZE) || busy} onClick={() => setPage(page + 1)}>{locale === "ar" ? "التالية" : "Next"}</button>
                  </span>
                ) : null}
              </div>

              {data === null ? null : data.results.length === 0 ? <p className={styles.none}>{text.none}</p> : data.mode === "missing" ? (
                <ul className={styles.people}>
                  {data.results.map((row) => (
                    <li key={row.person.id}>
                      <span className={styles.avatar} aria-hidden>{(row.person.name || row.person.username).slice(0, 1)}</span>
                      <span className={styles.who}><strong>{row.person.name || row.person.username}</strong><small>@{row.person.username}</small></span>
                      <span className={styles.missingTag}><AlertTriangle size={13} aria-hidden /> {data.item}</span>
                      <Link className={styles.open} href={`${HR_PATH}/documents?person=${row.person.id}`}>{text.open}</Link>
                    </li>
                  ))}
                </ul>
              ) : (
                <div className={styles.tableWrap}>
                  <table className={styles.table}>
                    <thead><tr><th><UserRound size={15} aria-hidden /> {text.person}</th><th><FileText size={15} aria-hidden /> {text.doc}</th><th><Activity size={15} aria-hidden /> {text.status}</th><th><CalendarDays size={15} aria-hidden /> {text.expires}</th><th><RefreshCw size={15} aria-hidden /> {text.updated}</th><th /></tr></thead>
                    <tbody>
                      {data.results.map((row) => {
                        const Icon = STATUS_ICONS[row.status];
                        const expired = row.expiry_date && new Date(`${row.expiry_date}T00:00:00`) < new Date();
                        return (
                          <tr key={row.id}>
                            <td><span className={styles.personCell}><span className={styles.personIcon} aria-hidden><UserRound size={18} /></span><span><strong>{row.person.name || row.person.username}</strong><small>@{row.person.username}</small></span></span></td>
                            <td>{row.kind === "other" ? row.title : kinds[row.kind] ?? row.kind_label}{row.has_file ? "" : " ·  —"}</td>
                            <td><span className={styles.status} data-status={row.status}><Icon size={13} aria-hidden /> {text.statuses[row.status]}</span></td>
                            <td data-expired={expired || undefined}>{row.expiry_date ? date.format(new Date(row.expiry_date)) : "—"}</td>
                            <td>{date.format(new Date(row.updated_at))}</td>
                            <td><Link className={styles.open} href={`${HR_PATH}/documents?person=${row.person.id}`}><ExternalLink size={14} aria-hidden /> {text.open}</Link></td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
            </>
          )}
        </div>
      )}
    </AppShell>
  );
}
