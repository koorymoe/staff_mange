"use client";

import Link from "next/link";
import { useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { money, qty } from "@/inventory/lib/format";
import type { Page, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

type Move = {
  id: number;
  date: string;
  document: string;
  document_id: number;
  doc_type: string;
  item_code: string;
  item_name: string;
  holder: string | null;
  batch: string | null;
  is_damaged: boolean;
  quantity: string;
  unit_cost: string;
  value: string;
};

type Journal = {
  warehouse_name: string;
  from: string;
  to: string;
  generated_at: string;
  generated_by: string;
  moves: Move[];
  count: number;
  total_in: string;
  total_out: string;
  value_in: string;
  value_out: string;
  fingerprint: string;
};

const iso = (date: Date) => date.toISOString().slice(0, 10);
const monthStart = () => { const d = new Date(); return iso(new Date(d.getFullYear(), d.getMonth(), 1)); };

/** A CSV Excel opens in Arabic: a byte-order mark first, and every field quoted. */
function downloadCsv(journal: Journal) {
  const head = ["التاريخ", "المستند", "النوع", "كود المادة", "المادة", "الموظف", "الدفعة", "تالفة", "الكمية", "سعر الوحدة", "القيمة"];
  const rows = journal.moves.map((m) => [m.date, m.document, m.doc_type, m.item_code, m.item_name, m.holder ?? "", m.batch ?? "", m.is_damaged ? "نعم" : "", m.quantity, m.unit_cost, m.value]);
  const footer = [[], ["البصمة", journal.fingerprint], ["عدد الحركات", String(journal.count)], ["أُعدّ في", journal.generated_at], ["أعدّه", journal.generated_by]];
  const csv = [head, ...rows, ...footer].map((row) => row.map((cell) => `"${String(cell).replace(/"/g, '""')}"`).join(",")).join("\r\n");
  const link = document.createElement("a");
  link.href = URL.createObjectURL(new Blob(["﻿" + csv], { type: "text/csv;charset=utf-8" }));
  link.download = `سجل-${journal.warehouse_name}-${journal.from}-${journal.to}.csv`;
  link.click();
  URL.revokeObjectURL(link.href);
}

export default function JournalPage() {
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const [form, setForm] = useState({ warehouse: "", from: monthStart(), to: iso(new Date()) });
  const [asked, setAsked] = useState<typeof form | null>(null);
  const [check, setCheck] = useState("");
  const journal = useApi<Journal>(asked ? `inventory/warehouses/${asked.warehouse}/journal` : null, asked ? { from: asked.from, to: asked.to } : undefined);
  const j = journal.data;
  const clean = (text: string) => text.replace(/[^0-9A-F]/gi, "").toUpperCase();
  const matches = check.trim() && j ? clean(check) === clean(j.fingerprint) : null;

  return (
    <>
      <div className="no-print">
        <PageHeader
          title="سجل الحركات للأرشيف"
          description="يُطبع لكل فترة ويُوقَّع ويُحفظ ورقيًا. البصمة المطبوعة تكشف لاحقًا أي تغيير في سجلات تلك الفترة."
          actions={
            j && (
              <>
                <button className="btn" type="button" onClick={() => downloadCsv(j)}><Icon name="file" /> تصدير Excel</button>
                <button className="btn primary" type="button" onClick={() => window.print()}><Icon name="printer" /> طباعة</button>
              </>
            )
          }
        />
        <Card>
          <form className="form-grid" onSubmit={(event) => { event.preventDefault(); setAsked({ ...form }); }}>
            <label className="form-field">
              <span>المخزن</span>
              <select value={form.warehouse} onChange={(e) => setForm({ ...form, warehouse: e.target.value })} required>
                <option value="">— اختر —</option>
                {warehouses.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
            <label className="form-field">
              <span>من</span>
              <input type="date" value={form.from} onChange={(e) => setForm({ ...form, from: e.target.value })} required />
            </label>
            <label className="form-field">
              <span>إلى</span>
              <input type="date" value={form.to} onChange={(e) => setForm({ ...form, to: e.target.value })} required />
            </label>
            <div className="form-field" style={{ alignSelf: "end" }}>
              <button className="btn primary" type="submit"><Icon name="file" /> إعداد السجل</button>
            </div>
          </form>
        </Card>
      </div>

      {journal.loading && <Loading rows={6} />}
      {journal.error ? <ErrorBox error={journal.error} /> : null}

      {j && (
        <div className="stack" style={{ marginTop: 20 }}>
          <Card title="التحقق من نسخة ورقية سابقة" description="اكتب البصمة المطبوعة على الورقة للفترة نفسها والمخزن نفسه." >
            <div className="no-print verify-row">
              <label className="field grow">
                <input value={check} onChange={(e) => setCheck(e.target.value)} placeholder="مثال: 3F2A 91C0 ..." dir="ltr" aria-label="البصمة المطبوعة" />
              </label>
              {matches === true && <Badge tone="green">مطابقة: لم يتغير شيء في سجلات هذه الفترة</Badge>}
              {matches === false && <Badge tone="red">غير مطابقة: سجلات هذه الفترة تغيّرت بعد الطباعة</Badge>}
            </div>
          </Card>

          <section className="archive">
            <header className="archive-head">
              <img src="/brand/asbat-mark.png" alt="" />
              <div>
                <div className="archive-org">كلية الأسباط الجامعة · نظام إدارة المخزن</div>
                <h1>سجل حركات المخزن</h1>
                <div>{j.warehouse_name} · من <bdi>{j.from}</bdi> إلى <bdi>{j.to}</bdi></div>
              </div>
              <div className="archive-meta">
                <div>أُعدّ في: <bdi>{j.generated_at.slice(0, 16).replace("T", " ")}</bdi></div>
                <div>أعدّه: {j.generated_by}</div>
                <div>عدد الحركات: {qty(j.count)}</div>
              </div>
            </header>

            {j.count === 0 ? (
              <Empty icon="file">لا توجد حركات في هذه الفترة.</Empty>
            ) : (
              <table className="archive-table">
                <thead>
                  <tr>
                    <th>#</th><th>التاريخ</th><th>المستند</th><th>النوع</th><th>المادة</th><th>الموظف</th>
                    <th className="num">وارد</th><th className="num">صادر</th><th className="num">سعر الوحدة</th><th className="num">القيمة</th>
                  </tr>
                </thead>
                <tbody>
                  {j.moves.map((m, index) => (
                    <tr key={m.id}>
                      <td>{index + 1}</td>
                      <td><bdi>{m.date}</bdi></td>
                      <td><Link href={`/inventory/documents/${m.document_id}`}><Code>{m.document}</Code></Link></td>
                      <td>{m.doc_type}{m.is_damaged ? " (تالف)" : ""}</td>
                      <td><Code>{m.item_code}</Code> {m.item_name}{m.batch ? ` · دفعة ${m.batch}` : ""}</td>
                      <td>{m.holder ?? "—"}</td>
                      <td className="num">{Number(m.quantity) > 0 ? qty(m.quantity) : ""}</td>
                      <td className="num">{Number(m.quantity) < 0 ? qty(-Number(m.quantity)) : ""}</td>
                      <td className="num">{money(m.unit_cost)}</td>
                      <td className="num">{money(Math.abs(Number(m.value)))}</td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <td colSpan={6}>المجموع</td>
                    <td className="num">{qty(j.total_in)}</td>
                    <td className="num">{qty(j.total_out)}</td>
                    <td />
                    <td className="num">وارد {money(j.value_in)} · صادر {money(j.value_out)}</td>
                  </tr>
                </tfoot>
              </table>
            )}

            <div className="archive-fingerprint">
              <span>بصمة السجل (SHA-256)</span>
              <code dir="ltr">{j.fingerprint}</code>
              <small>عند الشك، يُعاد إعداد السجل للفترة نفسها وتُقارن البصمة. أي اختلاف يعني أن السجلات تغيّرت بعد هذا التاريخ.</small>
            </div>

            <div className="archive-signatures">
              {["أمين المخزن", "المدقق", "مدير القسم"].map((role) => (
                <div key={role}>
                  <div className="sig-line" />
                  <b>{role}</b>
                  <span>الاسم: ............................</span>
                  <span>التاريخ: ......../......../........</span>
                </div>
              ))}
            </div>
          </section>
        </div>
      )}
    </>
  );
}
