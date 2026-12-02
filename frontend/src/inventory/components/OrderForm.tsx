"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { money } from "@/inventory/lib/format";
import type { Item, Page, PurchaseOrder, ReceiptMethod, Supplier, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

import { Icon } from "./Icon";
import { Card, PageHeader } from "./ui";

type Row = { key: number; item: string; quantity: string; unit_price: string };
let nextKey = 1;
const emptyRow = (): Row => ({ key: nextKey++, item: "", quantity: "", unit_price: "" });
const today = () => new Date().toISOString().slice(0, 10);
const LABELS = {
  supplier: "المورِّد", warehouse: "المخزن", receipt_method: "طريقة الإدخال", date: "التاريخ",
  expected_date: "تاريخ التجهيز المتوقع", lines: "الأسطر", item: "المادة", quantity: "الكمية", unit_price: "سعر الوحدة",
};

export function OrderForm() {
  const router = useRouter();
  const suppliers = useApi<Page<Supplier>>("inventory/suppliers", { page_size: 100 });
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const methods = useApi<Page<ReceiptMethod>>("inventory/receipt-methods", { active: "true", page_size: 100 });
  const items = useApi<Page<Item>>("inventory/items", { page_size: 100 });
  const [head, setHead] = useState({ supplier: "", warehouse: "", receipt_method: "", date: today(), expected_date: "", notes: "" });
  const [rows, setRows] = useState<Row[]>(() => [emptyRow()]);
  const [errors, setErrors] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const total = rows.reduce((sum, row) => sum + (Number(row.quantity) || 0) * (Number(row.unit_price) || 0), 0);

  // A purchase is most often entered as "شراء": choose it when it exists.
  useEffect(() => {
    const purchase = methods.data?.results.find((row) => row.code === "PURCHASE");
    if (purchase && !head.receipt_method) setHead((value) => ({ ...value, receipt_method: String(purchase.id) }));
  }, [methods.data, head.receipt_method]);

  const setRow = (key: number, change: Partial<Row>) => setRows((list) => list.map((row) => (row.key === key ? { ...row, ...change } : row)));

  async function save(approve: boolean) {
    setErrors([]);
    setSaving(true);
    try {
      const order = await apiSend<PurchaseOrder>("POST", "procurement/orders", {
        supplier: head.supplier ? Number(head.supplier) : null,
        warehouse: head.warehouse ? Number(head.warehouse) : null,
        receipt_method: head.receipt_method ? Number(head.receipt_method) : null,
        date: head.date,
        expected_date: head.expected_date || null,
        notes: head.notes,
        lines: rows.filter((row) => row.item).map((row) => ({ item: Number(row.item), quantity: row.quantity, unit_price: row.unit_price || "0" })),
      });
      if (approve) {
        try {
          await apiSend("POST", `procurement/orders/${order.id}/approve`);
        } catch (error) {
          // Saved as a draft, but approval refused: show the order, where the reason can be read and fixed.
          router.push(`/inventory/procurement/orders/${order.id}`);
          throw error;
        }
      }
      router.push(`/inventory/procurement/orders/${order.id}`);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, LABELS) : [String(error)]);
      setSaving(false);
    }
  }

  return (
    <>
      <PageHeader
        title="أمر شراء جديد"
        description="بعد الاعتماد يُستلم الأمر على دفعات، وكل استلام ينشئ سند إدخال معتمدًا بأسعار الأمر"
        actions={<Link className="btn" href="/inventory/procurement/orders">أوامر الشراء</Link>}
      />
      <form className="stack" onSubmit={(event) => { event.preventDefault(); save(false); }}>
        <Card title="بيانات الأمر">
          <div className="form-grid">
            <label className="form-field">
              <span>المورِّد <b className="req">*</b></span>
              <select value={head.supplier} onChange={(e) => setHead({ ...head, supplier: e.target.value })} required>
                <option value="">— اختر —</option>
                {suppliers.data?.results.filter((row) => row.is_active).map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
            <label className="form-field">
              <span>المخزن المستلم <b className="req">*</b></span>
              <select value={head.warehouse} onChange={(e) => setHead({ ...head, warehouse: e.target.value })} required>
                <option value="">— اختر —</option>
                {warehouses.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
            <label className="form-field">
              <span>طريقة الإدخال <b className="req">*</b></span>
              <select value={head.receipt_method} onChange={(e) => setHead({ ...head, receipt_method: e.target.value })} required>
                <option value="">— اختر —</option>
                {methods.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </label>
            <label className="form-field">
              <span>تاريخ الأمر</span>
              <input type="date" value={head.date} onChange={(e) => setHead({ ...head, date: e.target.value })} required />
            </label>
            <label className="form-field">
              <span>تاريخ التجهيز المتوقع</span>
              <input type="date" value={head.expected_date} onChange={(e) => setHead({ ...head, expected_date: e.target.value })} />
            </label>
            <label className="form-field wide">
              <span>ملاحظات</span>
              <input value={head.notes} onChange={(e) => setHead({ ...head, notes: e.target.value })} />
            </label>
          </div>
        </Card>

        <Card title="المواد المطلوبة" flush actions={<button className="btn small" type="button" onClick={() => setRows([...rows, emptyRow()])}><Icon name="plus" /> سطر</button>}>
          <div className="table-wrap">
            <table className="lines">
              <thead>
                <tr>
                  <th>#</th>
                  <th>المادة</th>
                  <th className="num">الكمية</th>
                  <th className="num">سعر الوحدة</th>
                  <th className="num">المبلغ</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {rows.map((row, index) => (
                  <tr key={row.key}>
                    <td className="muted">{index + 1}</td>
                    <td>
                      <select value={row.item} onChange={(e) => setRow(row.key, { item: e.target.value })} aria-label="المادة">
                        <option value="">— اختر المادة —</option>
                        {items.data?.results.map((item) => <option key={item.id} value={item.id}>{item.code} · {item.name_ar}</option>)}
                      </select>
                    </td>
                    <td className="num"><input inputMode="decimal" value={row.quantity} onChange={(e) => setRow(row.key, { quantity: e.target.value })} aria-label="الكمية" /></td>
                    <td className="num"><input inputMode="decimal" value={row.unit_price} onChange={(e) => setRow(row.key, { unit_price: e.target.value })} aria-label="سعر الوحدة" /></td>
                    <td className="num">{money((Number(row.quantity) || 0) * (Number(row.unit_price) || 0))}</td>
                    <td>
                      <button className="icon-btn" type="button" aria-label="حذف السطر" disabled={rows.length === 1} onClick={() => setRows(rows.filter((other) => other.key !== row.key))}>
                        <Icon name="close" size={16} />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr>
                  <td colSpan={4}>المجموع</td>
                  <td className="num"><b>{money(total)}</b></td>
                  <td />
                </tr>
              </tfoot>
            </table>
          </div>
        </Card>

        {errors.length > 0 && (
          <div className="alert" role="alert">
            <Icon name="alert" />
            <div><b>لم يُحفظ الأمر:</b><ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul></div>
          </div>
        )}
        <div className="form-actions">
          <button className="btn" type="submit" disabled={saving}>حفظ كمسودة</button>
          <button className="btn primary" type="button" disabled={saving} onClick={() => save(true)}><Icon name="check" /> حفظ واعتماد</button>
        </div>
      </form>
    </>
  );
}
