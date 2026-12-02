"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { qty } from "@/inventory/lib/format";
import type { CatalogueRow, Page, PurchaseRequest } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

type Line = { key: string; item: number | null; label: string; quantity: string };

export default function NewRequestPage() {
  const router = useRouter();
  const warehouses = useApi<{ id: number; name_ar: string }[]>("procurement/requests/warehouses");
  const [warehouse, setWarehouse] = useState("");
  const [search, setSearch] = useState("");
  const [available, setAvailable] = useState("false");
  const catalogue = useApi<Page<CatalogueRow>>(warehouse ? "procurement/requests/catalogue" : null, {
    warehouse,
    search: search.trim() || undefined,
    available: available || undefined,
    page_size: 50,
  });
  const [lines, setLines] = useState<Line[]>([]);
  const [described, setDescribed] = useState("");
  const [reason, setReason] = useState("");
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  // One warehouse: choose it so the list shows at once.
  useEffect(() => {
    if (!warehouse && warehouses.data?.length === 1) setWarehouse(String(warehouses.data[0].id));
  }, [warehouses.data, warehouse]);

  const add = (row: CatalogueRow) =>
    setLines((list) => (list.some((line) => line.item === row.item) ? list : [...list, { key: `i${row.item}`, item: row.item, label: `${row.code} · ${row.name}`, quantity: "1" }]));
  const addDescribed = () => {
    const text = described.trim();
    if (!text) return;
    setLines((list) => [...list, { key: `d${Date.now()}`, item: null, label: text, quantity: "1" }]);
    setDescribed("");
  };
  const setQuantity = (key: string, quantity: string) => setLines((list) => list.map((line) => (line.key === key ? { ...line, quantity } : line)));
  const remove = (key: string) => setLines((list) => list.filter((line) => line.key !== key));

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setErrors([]);
    try {
      const created = await apiSend<PurchaseRequest>("POST", "procurement/requests", {
        warehouse: Number(warehouse),
        reason,
        lines: lines.map((line) => (line.item ? { item: line.item, quantity: line.quantity } : { item: null, description: line.label, quantity: line.quantity })),
      });
      router.push(`/inventory/procurement/requests/${created.id}`);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, { warehouse: "المخزن", reason: "سبب الطلب", lines: "المواد", quantity: "الكمية" }) : [String(error)]);
      setBusy(false);
    }
  }

  return (
    <>
      <PageHeader title="طلب شراء جديد" description="ابحث في قائمة الموجودات: إذا لم تجد المادة أو كان رصيدها صفرًا، أضفها إلى الطلب" />
      <div className="stack">
        <Card title="قائمة الموجودات" flush>
          <div className="toolbar">
            <label className="field">
              <select value={warehouse} onChange={(e) => setWarehouse(e.target.value)} aria-label="المخزن">
                <option value="">— اختر المخزن —</option>
                {warehouses.data?.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
            <label className="field grow">
              <Icon name="search" />
              <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="ابحث باسم المادة أو كودها أو الباركود" aria-label="بحث" />
            </label>
            <label className="field">
              <select value={available} onChange={(e) => setAvailable(e.target.value)} aria-label="التوفر">
                <option value="false">غير المتوفرة فقط</option>
                <option value="true">المتوفرة فقط</option>
                <option value="">الكل</option>
              </select>
            </label>
          </div>
          {warehouses.error ? <div style={{ padding: 20 }}><ErrorBox error={warehouses.error} /></div> : null}
          {warehouses.data?.length === 0 && <Empty icon="lock">لا تملك صلاحية طلب الشراء لأي مخزن (procurement.request_purchase).</Empty>}
          {!warehouse && warehouses.data && warehouses.data.length > 0 && <Empty icon="warehouse">اختر المخزن لعرض موجوداته.</Empty>}
          {catalogue.loading && <Loading rows={4} />}
          {catalogue.error ? <div style={{ padding: 20 }}><ErrorBox error={catalogue.error} /></div> : null}
          {catalogue.data && catalogue.data.count === 0 && <Empty icon="search">لا توجد مواد مطابقة. إذا لم تكن المادة في الكتالوج، اكتب وصفها في الطلب بالأسفل.</Empty>}
          {catalogue.data && catalogue.data.count > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr><th>الكود</th><th>المادة</th><th>الفئة</th><th className="num">الرصيد</th><th /></tr>
                </thead>
                <tbody>
                  {catalogue.data.results.map((row) => {
                    const empty = Number(row.on_hand) <= 0;
                    const chosen = lines.some((line) => line.item === row.item);
                    return (
                      <tr key={row.item}>
                        <td><Code>{row.code}</Code></td>
                        <td>{row.name}</td>
                        <td className="muted">{row.category}</td>
                        <td className="num">{empty ? <Badge tone="red">غير متوفرة</Badge> : qty(row.on_hand)}</td>
                        <td>
                          <button className="btn small" type="button" onClick={() => add(row)} disabled={chosen}>
                            {chosen ? "مضافة" : "أضف للطلب"}
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card title="الطلب">
          <form className="stack" onSubmit={submit}>
            {lines.length === 0 && <p className="muted" style={{ margin: 0 }}>لم تُضف أي مادة بعد.</p>}
            {lines.length > 0 && (
              <div className="table-wrap">
                <table>
                  <thead><tr><th>المادة</th><th className="num">الكمية</th><th /></tr></thead>
                  <tbody>
                    {lines.map((line) => (
                      <tr key={line.key}>
                        <td>{line.label} {!line.item && <Badge tone="gold">غير موجودة في الكتالوج</Badge>}</td>
                        <td className="num">
                          <label className="field" style={{ width: 110, marginInlineStart: "auto" }}>
                            <input inputMode="decimal" value={line.quantity} onChange={(e) => setQuantity(line.key, e.target.value)} aria-label="الكمية" required />
                          </label>
                        </td>
                        <td><button className="btn small" type="button" onClick={() => remove(line.key)}>حذف</button></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
              <label className="field grow">
                <input value={described} onChange={(e) => setDescribed(e.target.value)} placeholder="مادة غير موجودة في الكتالوج؟ اكتب وصفها هنا" aria-label="وصف مادة غير موجودة" />
              </label>
              <button className="btn" type="button" onClick={addDescribed} disabled={!described.trim()}>
                <Icon name="plus" /> أضف الوصف
              </button>
            </div>
            <label className="form-field">
              <span>سبب الطلب <span className="req">*</span></span>
              <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={3} required placeholder="مثلًا: نفدت الكمية، أو للقاعة الجديدة" />
            </label>
            {errors.length > 0 && (
              <div className="alert" role="alert">
                <Icon name="alert" />
                <ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul>
              </div>
            )}
            <div>
              <button className="btn primary" type="submit" disabled={busy || !warehouse || lines.length === 0}>
                <Icon name="check" /> تقديم الطلب
              </button>
            </div>
          </form>
        </Card>
      </div>
    </>
  );
}
