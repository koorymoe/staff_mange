"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";

import { ApiWriteError, apiGet, apiSend, errorLines } from "@/inventory/lib/api";
import { FIELD_LABELS, usableLocations, type DocumentKind, type LineColumn, type Place } from "@/inventory/lib/documents";
import { money } from "@/inventory/lib/format";
import type { DocumentLine, Item, Page, Person, ReceiptMethod, StockDocument, Supplier, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

import { Icon } from "./Icon";
import { ScanBar } from "./ScanBar";
import { ErrorBox, Loading } from "./Status";
import { Card, PageHeader } from "./ui";

type Row = { key: number; item: string; quantity: string; location: string; unit_cost: string; holder: string; to_holder: string; condition: string };

const today = () => new Date().toISOString().slice(0, 10);
let nextKey = 1;
const emptyRow = (): Row => ({ key: nextKey++, item: "", quantity: "", location: "", unit_cost: "", holder: "", to_holder: "", condition: "INTACT" });

const COLUMN_TITLES: Record<LineColumn, string> = {
  location: "الموقع",
  unit_cost: "سعر الوحدة",
  holder: "الموظف",
  to_holder: "إلى الموظف",
  condition: "الحالة",
};

/** Turn a document from the API back into editable rows. */
function rowsOf(document: StockDocument): Row[] {
  return document.lines.map((line) => ({
    key: nextKey++,
    item: String(line.item),
    quantity: line.quantity ?? "",
    location: line.location ? String(line.location) : "",
    unit_cost: line.unit_cost ?? "",
    holder: line.holder ? String(line.holder) : "",
    to_holder: line.to_holder ? String(line.to_holder) : "",
    condition: line.condition ?? "INTACT",
  }));
}

export function DocumentForm({ kind, editId }: { kind: DocumentKind; editId?: string | null }) {
  const router = useRouter();
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const items = useApi<Page<Item>>("inventory/items", { page_size: 100 });
  const needsPeople = kind.columns.includes("holder");
  const people = useApi<Page<Person>>(needsPeople ? "inventory/people" : null, { page_size: 100 });
  const methods = useApi<Page<ReceiptMethod>>(kind.receipt ? "inventory/receipt-methods" : null, { active: "true", page_size: 100 });
  const suppliers = useApi<Page<Supplier>>(kind.receipt ? "inventory/suppliers" : null, { page_size: 100 });
  const needsPlaces = kind.columns.includes("location");
  const places = useApi<Page<Place>>(needsPlaces ? "inventory/locations" : null, { active: "true", page_size: 200 });
  const existing = useApi<StockDocument>(editId ? `inventory/documents/${editId}` : null);

  const [head, setHead] = useState({
    date: today(),
    warehouse: "",
    to_warehouse: "",
    receipt_method: "",
    supplier: "",
    reference_number: "",
    reference_date: "",
    notes: "",
  });
  const [rows, setRows] = useState<Row[]>(() => [emptyRow()]);
  const [errors, setErrors] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  // The draft being edited: the one in the address bar, or the one this form just saved.
  const [draftId, setDraftId] = useState(editId ?? null);

  // Editing a draft: fill the form once the draft arrives.
  useEffect(() => {
    const doc = existing.data;
    if (!doc) return;
    setHead({
      date: doc.date,
      warehouse: String(doc.warehouse),
      to_warehouse: doc.to_warehouse ? String(doc.to_warehouse) : "",
      receipt_method: doc.receipt_method ? String(doc.receipt_method) : "",
      supplier: doc.supplier ? String(doc.supplier) : "",
      reference_number: doc.reference_number,
      reference_date: doc.reference_date ?? "",
      notes: doc.notes,
    });
    setRows(rowsOf(doc));
  }, [existing.data]);

  // One warehouse only: choose it for the user.
  useEffect(() => {
    const list = warehouses.data?.results;
    if (list?.length === 1 && !head.warehouse) setHead((value) => ({ ...value, warehouse: String(list[0].id) }));
  }, [warehouses.data, head.warehouse]);

  const method = methods.data?.results.find((row) => String(row.id) === head.receipt_method);
  // مواد جاءت بالمسح ولم تكن في أول 100 مادة: تُضاف إلى الخيارات.
  const [scanned, setScanned] = useState<Item[]>([]);
  const [scanMessage, setScanMessage] = useState<{ tone: "ok" | "bad"; text: string } | null>(null);
  const itemOptions = useMemo(() => {
    const list = [...(items.data?.results ?? [])];
    for (const item of scanned) if (!list.some((row) => row.id === item.id)) list.push(item);
    return list;
  }, [items.data, scanned]);
  const units = useMemo(() => new Map(itemOptions.map((item) => [String(item.id), item.unit_display])), [itemOptions]);

  /** باركود ممسوح (سكنر أو كاميرا): المادة نفسها في سطر؟ تزيد كميتها 1، وإلا تأخذ أول سطر فارغ أو سطرًا جديدًا. */
  async function addScanned(code: string) {
    try {
      const found = await apiGet<Page<Item>>("inventory/items", { search: code, page_size: 5 });
      const item = found.results.find((row) => row.barcode === code || row.code === code) ?? (found.results.length === 1 ? found.results[0] : null);
      if (!item) {
        setScanMessage({ tone: "bad", text: `لا توجد مادة بالباركود ${code}` });
        return;
      }
      setScanned((list) => (list.some((row) => row.id === item.id) ? list : [...list, item]));
      setRows((list) => {
        const id = String(item.id);
        const same = list.find((row) => row.item === id);
        if (same) return list.map((row) => (row === same ? { ...row, quantity: String((Number(row.quantity) || 0) + 1) } : row));
        const blank = list.find((row) => !row.item);
        if (blank) return list.map((row) => (row === blank ? { ...row, item: id, quantity: row.quantity || "1" } : row));
        return [...list, { ...emptyRow(), item: id, quantity: "1" }];
      });
      setScanMessage({ tone: "ok", text: `أُضيفت: ${item.name_ar}` });
    } catch {
      setScanMessage({ tone: "bad", text: "تعذّر البحث عن الباركود." });
    }
  }
  const usable = usableLocations(places.data?.results ?? [], head.warehouse);
  const total = rows.reduce((sum, row) => sum + (Number(row.quantity) || 0) * (Number(row.unit_cost) || 0), 0);

  const setRow = (key: number, change: Partial<Row>) =>
    setRows((list) => list.map((row) => (row.key === key ? { ...row, ...change } : row)));

  function payload() {
    const lines: DocumentLine[] = rows
      .filter((row) => row.item)
      .map((row) => ({
        item: Number(row.item),
        quantity: row.quantity || null,
        location: needsPlaces && row.location ? Number(row.location) : null,
        unit_cost: kind.columns.includes("unit_cost") ? row.unit_cost || "0" : "0",
        holder: row.holder ? Number(row.holder) : null,
        to_holder: row.to_holder ? Number(row.to_holder) : null,
        condition: (kind.columns.includes("condition") ? row.condition : "INTACT") as DocumentLine["condition"],
      }));
    return {
      doc_type: kind.docType,
      date: head.date,
      warehouse: head.warehouse ? Number(head.warehouse) : null,
      to_warehouse: kind.toWarehouse && head.to_warehouse ? Number(head.to_warehouse) : null,
      receipt_method: kind.receipt && head.receipt_method ? Number(head.receipt_method) : null,
      supplier: kind.receipt && head.supplier ? Number(head.supplier) : null,
      reference_number: head.reference_number,
      reference_date: head.reference_date || null,
      notes: head.notes,
      lines,
    };
  }

  async function save(approve: boolean) {
    setErrors([]);
    setSaving(true);
    let saved: StockDocument | null = null;
    try {
      saved = draftId
        ? await apiSend<StockDocument>("PATCH", `inventory/documents/${draftId}`, payload())
        : await apiSend<StockDocument>("POST", "inventory/documents", payload());
      // للمستند مسار موافقات؟ يُرسل فيه بدل الاعتماد المباشر.
      if (approve) await apiSend("POST", `inventory/documents/${saved.id}/${saved.approval?.has_workflow ? "submit" : "approve"}`);
      router.push(`/inventory/documents/${saved.id}`);
    } catch (error) {
      const lines = error instanceof ApiWriteError ? errorLines(error.body, FIELD_LABELS) : [String(error)];
      // The draft was saved but approval refused it: say so, and keep editing that draft from now on.
      if (saved && !draftId) {
        lines.unshift(`حُفظت المسودة (رقم ${saved.id}) لكن الاعتماد رُفض، ويمكن تصحيحها هنا:`);
        setDraftId(String(saved.id));
        // Change the address without reloading the page, so a refresh opens the same draft.
        window.history.replaceState(null, "", `/inventory/documents/${kind.slug}?edit=${saved.id}`);
      }
      setErrors(lines);
      setSaving(false);
    }
  }

  if (editId && existing.loading) return <Loading rows={6} />;
  if (editId && existing.error) return <ErrorBox error={existing.error} />;
  const loadError = warehouses.error || items.error;

  return (
    <>
      <PageHeader
        title={draftId ? `تعديل مسودة · ${kind.title}` : kind.title}
        description={kind.hint}
        actions={
          <Link className="btn" href={`/inventory/documents?doc_type=${kind.docType}`}>
            <Icon name="file" /> مستندات هذا النوع
          </Link>
        }
      />
      {loadError ? <ErrorBox error={loadError} /> : null}

      <form
        className="stack"
        onSubmit={(event) => {
          event.preventDefault();
          save(false);
        }}
      >
        <Card title="بيانات المستند">
          <div className="form-grid">
            <label className="form-field">
              <span>التاريخ</span>
              <input type="date" value={head.date} onChange={(e) => setHead({ ...head, date: e.target.value })} required />
            </label>
            <label className="form-field">
              <span>{kind.toWarehouse ? "من مخزن" : "المخزن"}</span>
              <select value={head.warehouse} onChange={(e) => { setHead({ ...head, warehouse: e.target.value }); setRows((list) => list.map((row) => ({ ...row, location: "" }))); }} required>
                <option value="">— اختر —</option>
                {warehouses.data?.results.map((row) => (
                  <option key={row.id} value={row.id}>{row.name_ar}</option>
                ))}
              </select>
            </label>
            {kind.toWarehouse && (
              <label className="form-field">
                <span>إلى مخزن</span>
                <select value={head.to_warehouse} onChange={(e) => setHead({ ...head, to_warehouse: e.target.value })} required>
                  <option value="">— اختر —</option>
                  {warehouses.data?.results
                    .filter((row) => String(row.id) !== head.warehouse)
                    .map((row) => (
                      <option key={row.id} value={row.id}>{row.name_ar}</option>
                    ))}
                </select>
              </label>
            )}
            {kind.receipt && (
              <>
                <label className="form-field">
                  <span>طريقة الإدخال</span>
                  <select value={head.receipt_method} onChange={(e) => setHead({ ...head, receipt_method: e.target.value })} required>
                    <option value="">— اختر —</option>
                    {methods.data?.results.map((row) => (
                      <option key={row.id} value={row.id}>{row.name_ar}</option>
                    ))}
                  </select>
                </label>
                <label className="form-field">
                  <span>المورِّد {method?.requires_supplier && <b className="req">*</b>}</span>
                  <select value={head.supplier} onChange={(e) => setHead({ ...head, supplier: e.target.value })} required={method?.requires_supplier}>
                    <option value="">—</option>
                    {suppliers.data?.results.map((row) => (
                      <option key={row.id} value={row.id}>{row.name_ar}</option>
                    ))}
                  </select>
                </label>
                <label className="form-field">
                  <span>رقم الفاتورة / الكتاب {method?.requires_reference && <b className="req">*</b>}</span>
                  <input value={head.reference_number} onChange={(e) => setHead({ ...head, reference_number: e.target.value })} required={method?.requires_reference} />
                </label>
                <label className="form-field">
                  <span>تاريخ الفاتورة / الكتاب</span>
                  <input type="date" value={head.reference_date} onChange={(e) => setHead({ ...head, reference_date: e.target.value })} />
                </label>
              </>
            )}
            <label className="form-field wide">
              <span>ملاحظات</span>
              <input value={head.notes} onChange={(e) => setHead({ ...head, notes: e.target.value })} />
            </label>
          </div>
        </Card>

        <Card
          title="المواد"
          flush
          actions={
            <button className="btn small" type="button" onClick={() => setRows([...rows, emptyRow()])}>
              <Icon name="plus" /> سطر
            </button>
          }
        >
          <ScanBar onCode={addScanned} message={scanMessage} />
          <div className="table-wrap">
            <table className="lines">
              <thead>
                <tr>
                  <th>#</th>
                  <th>المادة</th>
                  <th className="num">الكمية</th>
                  {kind.columns.map((column) => (
                    <th key={column}>{COLUMN_TITLES[column]}</th>
                  ))}
                  {kind.columns.includes("unit_cost") && <th className="num">المبلغ</th>}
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
                        {itemOptions.map((item) => (
                          <option key={item.id} value={item.id}>{item.code} · {item.name_ar}</option>
                        ))}
                      </select>
                    </td>
                    <td className="num">
                      <span className="with-unit">
                        <input inputMode="decimal" value={row.quantity} onChange={(e) => setRow(row.key, { quantity: e.target.value })} aria-label="الكمية" />
                        <small>{units.get(row.item) ?? ""}</small>
                      </span>
                    </td>
                    {kind.columns.map((column) => (
                      <td key={column}>
                        {column === "location" && (
                          <select value={row.location} onChange={(e) => setRow(row.key, { location: e.target.value })} aria-label="الموقع" disabled={!head.warehouse}>
                            <option value="">{head.warehouse ? (usable.length ? "— بلا موقع —" : "لا مواقع معتمدة") : "اختر المخزن أولاً"}</option>
                            {usable.map((place) => (
                              <option key={place.id} value={place.id}>{place.code} · {place.name}</option>
                            ))}
                          </select>
                        )}
                        {column === "unit_cost" && (
                          <input inputMode="decimal" value={row.unit_cost} onChange={(e) => setRow(row.key, { unit_cost: e.target.value })} aria-label="سعر الوحدة" />
                        )}
                        {(column === "holder" || column === "to_holder") && (
                          <select value={row[column]} onChange={(e) => setRow(row.key, { [column]: e.target.value })} aria-label={COLUMN_TITLES[column]}>
                            <option value="">— اختر —</option>
                            {people.data?.results.map((person) => (
                              <option key={person.id} value={person.id}>{person.name}</option>
                            ))}
                          </select>
                        )}
                        {column === "condition" && (
                          <select value={row.condition} onChange={(e) => setRow(row.key, { condition: e.target.value })} aria-label="الحالة">
                            <option value="INTACT">سليمة</option>
                            <option value="DAMAGED">تالفة</option>
                          </select>
                        )}
                      </td>
                    ))}
                    {kind.columns.includes("unit_cost") && (
                      <td className="num">{money((Number(row.quantity) || 0) * (Number(row.unit_cost) || 0))}</td>
                    )}
                    <td>
                      <button
                        className="icon-btn"
                        type="button"
                        aria-label="حذف السطر"
                        disabled={rows.length === 1}
                        onClick={() => setRows(rows.filter((other) => other.key !== row.key))}
                      >
                        <Icon name="close" size={16} />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
              {kind.columns.includes("unit_cost") && (
                <tfoot>
                  <tr>
                    <td colSpan={4}>المجموع</td>
                    <td className="num"><b>{money(total)}</b></td>
                    <td />
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        </Card>

        {errors.length > 0 && (
          <div className="alert" role="alert">
            <Icon name="alert" />
            <div>
              <b>لم يكتمل الطلب:</b>
              <ul className="error-list">
                {errors.map((line) => (
                  <li key={line}>{line}</li>
                ))}
              </ul>
            </div>
          </div>
        )}

        <div className="form-actions">
          <button className="btn" type="submit" disabled={saving}>
            حفظ كمسودة
          </button>
          <button className="btn primary" type="button" disabled={saving} onClick={() => save(true)}>
            <Icon name="check" /> حفظ واعتماد / إرسال للموافقة
          </button>
          <span className="muted">المسودة لا تحرّك الرصيد. الاعتماد يحرّكه ويعطي المستند رقمه؛ وإن كان للمستندات مسار موافقات يُرسل فيه أولًا.</span>
        </div>
      </form>
    </>
  );
}
