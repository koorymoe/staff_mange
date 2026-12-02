"use client";

import { Building2, Hash, Pencil, PhoneCall, Printer, Search } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { api } from "@/lib/api";
import { shownExtensions, type ExtensionOrder, type ExtensionRow } from "@/lib/extensions";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import list from "../archive/letters.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import x from "./extensions.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";

// --- دليل التحويلات الداخلية: لكل موظف، بحث بالاسم أو الرقم، وطباعة. التعديل من «جداول الحسابات ← التحويلات» ---

type Row = ExtensionRow;

const TEXT = {
  ar: { title: "دليل التحويلات الداخلية", description: "أرقام التحويل الداخلي لمكاتب الكلية وأقسامها.", search: "ابحث باسم الجهة أو الرقم",
    name: "الجهة", number: "الرقم", print: "طباعة", empty: "لا تحويلات مسجلة بعد.", none: "لا نتيجة.", failed: "تعذّر التحميل.",
    edit: "تعديل الدليل", loading: "جارٍ التحميل…", sort: "الترتيب", byNumber: "حسب الرقم", byName: "حسب الاسم", count: "تحويلة" },
  en: { title: "Internal phone extensions", description: "Extension numbers for college offices and departments.", search: "Search by office or number",
    name: "Office", number: "Ext.", print: "Print", empty: "No extensions yet.", none: "No match.", failed: "Could not load.",
    edit: "Edit directory", loading: "Loading…", sort: "Sort", byNumber: "By number", byName: "By name", count: "extensions" },
};

function printDirectory() {
  document.body.classList.add("printing-extensions");
  window.print();
  document.body.classList.remove("printing-extensions");
}


export default function ExtensionsView({ locale, dictionary }: { locale: Locale; dictionary: ShellDictionary }) {
  const text = TEXT[locale === "ar" ? "ar" : "en"];
  const [rows, setRows] = useState<Row[] | "failed" | null>(null);
  const [query, setQuery] = useState("");
  const [order, setOrder] = useState<ExtensionOrder>("number");

  useEffect(() => {
    void api.get<Row[]>("/api/accounts/extensions/directory").then((result) => setRows(result.ok ? result.data : "failed"));
  }, []);

  const shown = useMemo(() => (Array.isArray(rows) ? shownExtensions(rows, query, order) : []), [rows, query, order]);

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user }) => (
        <div className={shell.systemPage}>
          <div className="no-print"><PageBanner title={text.title} subtitle={text.description} icon={PhoneCall} /></div>
          <section className={`${list.panel} ${x.panel} extensions-print`}>
            <div className={`${list.top} no-print`}>
              <label className={list.search}>
                <Search size={16} aria-hidden />
                <input type="search" placeholder={text.search} value={query} onChange={(event) => setQuery(event.target.value)} aria-label={text.search} />
              </label>
              <span className={x.sort} role="radiogroup" aria-label={text.sort}>
                <button type="button" role="radio" aria-checked={order === "number"} onClick={() => setOrder("number")}>{text.byNumber}</button>
                <button type="button" role="radio" aria-checked={order === "name"} onClick={() => setOrder("name")}>{text.byName}</button>
              </span>
              {Array.isArray(rows) ? <span className={x.count}>{shown.length} {text.count}</span> : null}
              <span className={x.spacer} />
              <button type="button" className={x.action} onClick={printDirectory}><Printer size={15} aria-hidden /> {text.print}</button>
              {user.is_superuser ? <Link href="/users?tab=tables&table=extensions" className={x.action}><Pencil size={15} aria-hidden /> {text.edit}</Link> : null}
            </div>
            {rows === null ? <p className={forms.hint}>{text.loading}</p>
              : rows === "failed" ? <p className={forms.error}>{text.failed}</p>
                : rows.length === 0 ? <p className={forms.empty}>{text.empty}</p>
                  : shown.length === 0 ? <p className={forms.empty}>{text.none}</p> : (
                    <div className={list.tableWrap}><table className={`${list.table} ${x.table} extensions-table`}>
                      <caption>{text.title}</caption>
                      <thead><tr><th>#</th><th><Hash size={15} aria-hidden /> {text.number}</th><th><Building2 size={15} aria-hidden /> {text.name}</th></tr></thead>
                      <tbody>
                        {shown.map((row, index) => (
                          <tr key={row.id}>
                            <td><span className={list.num}>{index + 1}</span></td>
                            <td><a className={`${x.number} extensions-number`} href={`tel:${row.number}`} dir="ltr"><PhoneCall size={13} aria-hidden /> {row.number}</a></td>
                            <td><b className={x.name}>{row.name}</b>{row.notes ? <small className={list.muted}> — {row.notes}</small> : null}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table></div>
                  )}
          </section>
        </div>
      )}
    </AppShell>
  );
}
