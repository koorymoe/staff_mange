"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import Link from "next/link";
import { use, useEffect, useState } from "react";

import { Attachments } from "@/inventory/components/Attachments";
import { Icon } from "@/inventory/components/Icon";
import { OrderForm } from "@/inventory/components/OrderForm";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, PageHeader } from "@/inventory/components/ui";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { money, orderTone, qty } from "@/inventory/lib/format";
import type { PurchaseOrder } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

const today = () => new Date().toISOString().slice(0, 10);

function OrderView({ id }: { id: string }) {
  const access = useInventoryAccess();
  const [version, setVersion] = useState(0);
  const order = useApi<PurchaseOrder>(`procurement/orders/${id}`, { v: version || undefined });
  const [receiving, setReceiving] = useState<Record<number, string>>({});
  const [receipt, setReceipt] = useState({ date: today(), reference_number: "", reference_date: "" });
  const [errors, setErrors] = useState<string[]>([]);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  // Offer what is still due on each line; the storekeeper lowers it for a partial delivery.
  useEffect(() => {
    if (order.data) setReceiving(Object.fromEntries(order.data.lines.map((line) => [line.id, Number(line.remaining) > 0 ? line.remaining : ""])));
  }, [order.data]);

  if (order.loading && !order.data) return <Loading rows={6} />;
  if (order.error || !order.data) return <ErrorBox error={order.error} />;
  const o = order.data;
  const open = o.state === "APPROVED";
  // الاستلام (الأعمدة والنموذج) لمن يملك procurement.receive_order فقط.
  const canReceive = open && can(access, "procurement.receive_order");
  const total = o.lines.reduce((sum, line) => sum + Number(line.quantity) * Number(line.unit_price), 0);
  const anyReceived = o.lines.some((line) => Number(line.received_quantity) > 0);

  async function run(step: () => Promise<unknown>, done: string) {
    setBusy(true);
    setErrors([]);
    setNotice("");
    try {
      await step();
      setNotice(done);
      setVersion((value) => value + 1);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, { lines: "الأسطر", reason: "السبب", date: "التاريخ" }) : [String(error)]);
    } finally {
      setBusy(false);
    }
  }

  const ask = (question: string) => prompt(question);
  const approve = () => run(() => apiSend("POST", `procurement/orders/${id}/approve`), "اعتُمد الأمر.");
  const cancel = () => {
    const reason = ask("سبب إلغاء الأمر:");
    if (reason !== null) run(() => apiSend("POST", `procurement/orders/${id}/cancel`, { reason }), "أُلغي الأمر.");
  };
  const close = () => {
    const reason = ask("سبب غلق الأمر قبل اكتمال التجهيز:");
    if (reason !== null) run(() => apiSend("POST", `procurement/orders/${id}/close`, { reason }), "أُغلق الأمر.");
  };
  const receive = () =>
    run(
      () =>
        apiSend("POST", `procurement/orders/${id}/receive`, {
          ...receipt,
          reference_date: receipt.reference_date || null,
          lines: Object.entries(receiving)
            .filter(([, value]) => Number(value) > 0)
            .map(([line, quantity]) => ({ line: Number(line), quantity })),
        }),
      "سُجّل الاستلام وأُنشئ سند إدخال معتمد.",
    );
  const cancelReceipt = (receiptId: number) => {
    const reason = ask("سبب إلغاء الاستلام (يُلغى سند الإدخال بمستند عكسي):");
    if (reason !== null) run(() => apiSend("POST", `procurement/receipts/${receiptId}/cancel`, { reason }), "أُلغي الاستلام.");
  };

  return (
    <>
      <Link className="back" href="/inventory/procurement/orders">
        <Icon name="chevron" size={16} /> أوامر الشراء
      </Link>
      <PageHeader
        title={<>أمر شراء {o.number ? <Code>{o.number}</Code> : `(مسودة #${o.id})`} <Badge tone={orderTone(o.state)}>{o.state_display}</Badge></>}
        description={`${o.supplier_name} ← ${o.warehouse_name}`}
        actions={
          <>
            {o.state === "DRAFT" && can(access, "procurement.approve_order") && <button className="btn primary" type="button" onClick={approve} disabled={busy}><Icon name="check" /> اعتماد</button>}
            {(o.state === "DRAFT" || (open && !anyReceived)) && can(access, "procurement.cancel_order") && <button className="btn" type="button" onClick={cancel} disabled={busy}>إلغاء الأمر</button>}
            {open && anyReceived && can(access, "procurement.cancel_order") && <button className="btn" type="button" onClick={close} disabled={busy}><Icon name="lock" /> غلق الأمر</button>}
            <button className="btn" type="button" onClick={() => window.print()}><Icon name="printer" /> طباعة</button>
          </>
        }
      />
      {notice && <div className="notice" role="status"><Icon name="check" /> {notice}</div>}
      {errors.length > 0 && (
        <div className="alert" role="alert" style={{ marginBottom: 20 }}>
          <Icon name="alert" />
          <div><b>رُفض الطلب:</b><ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul></div>
        </div>
      )}

      <div className="stack">
        <Card>
          <div className="facts">
            <div><span className="label">تاريخ الأمر</span><span className="value"><bdi>{o.date}</bdi></span></div>
            <div><span className="label">التجهيز المتوقع</span><span className="value">{o.expected_date ? <bdi>{o.expected_date}</bdi> : "—"}</span></div>
            <div><span className="label">المبلغ الكلي</span><span className="value">{money(total)}</span></div>
            {o.close_reason && <div><span className="label">سبب الغلق / الإلغاء</span><span className="value">{o.close_reason}</span></div>}
            {o.notes && <div><span className="label">ملاحظات</span><span className="value">{o.notes}</span></div>}
          </div>
        </Card>

        <Card title={open ? "المواد والاستلام" : "المواد"} description={open ? "عدّل الكمية المستلمة لكل سطر إذا وصل جزء منه فقط، واترك الصفر لما لم يصل." : undefined} flush>
          <div className="table-wrap">
            <table className="lines">
              <thead>
                <tr>
                  <th>المادة</th>
                  <th className="num">المطلوب</th>
                  <th className="num">سعر الوحدة</th>
                  <th className="num">المستلم</th>
                  <th className="num">المتبقي</th>
                  {canReceive && <th className="num">يُستلم الآن</th>}
                </tr>
              </thead>
              <tbody>
                {o.lines.map((line) => (
                  <tr key={line.id}>
                    <td><Link href={`/inventory/items/${line.item}`}>{line.item_name}</Link></td>
                    <td className="num">{qty(line.quantity)}</td>
                    <td className="num">{money(line.unit_price)}</td>
                    <td className="num">{qty(line.received_quantity)}</td>
                    <td className="num">{Number(line.remaining) > 0 ? qty(line.remaining) : <Badge tone="green">مكتمل</Badge>}</td>
                    {canReceive && (
                      <td className="num">
                        {Number(line.remaining) > 0 ? (
                          <input inputMode="decimal" value={receiving[line.id] ?? ""} onChange={(e) => setReceiving({ ...receiving, [line.id]: e.target.value })} aria-label={`الكمية المستلمة من ${line.item_name}`} />
                        ) : "—"}
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {canReceive && (
            <div className="receive-bar">
              <label className="form-field">
                <span>تاريخ الاستلام</span>
                <input type="date" value={receipt.date} onChange={(e) => setReceipt({ ...receipt, date: e.target.value })} />
              </label>
              <label className="form-field">
                <span>رقم الفاتورة / الكتاب</span>
                <input value={receipt.reference_number} onChange={(e) => setReceipt({ ...receipt, reference_number: e.target.value })} />
              </label>
              <label className="form-field">
                <span>تاريخ الفاتورة</span>
                <input type="date" value={receipt.reference_date} onChange={(e) => setReceipt({ ...receipt, reference_date: e.target.value })} />
              </label>
              <button className="btn primary" type="button" onClick={receive} disabled={busy}><Icon name="in" /> تسجيل الاستلام</button>
            </div>
          )}
        </Card>

        {o.receipts.length > 0 && (
          <Card title="الاستلامات" flush>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr><th>سند الإدخال</th><th>تاريخ التسجيل</th><th>الحالة</th><th /></tr>
                </thead>
                <tbody>
                  {o.receipts.map((row) => (
                    <tr key={row.id}>
                      <td><Link href={`/inventory/documents/${row.document}`}><Code>{row.document_number}</Code></Link></td>
                      <td><bdi>{row.created_at.slice(0, 16).replace("T", " ")}</bdi></td>
                      <td>{row.is_cancelled ? <Badge tone="red">ملغى</Badge> : <Badge tone="green">معتمد</Badge>}</td>
                      <td>{!row.is_cancelled && can(access, "procurement.receive_order") && <button className="btn small" type="button" onClick={() => cancelReceipt(row.id)} disabled={busy}>إلغاء الاستلام</button>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>
        )}

        {o.receipts.filter((row) => !row.is_cancelled).map((row) => (
          <Attachments
            key={row.id}
            documentId={row.document}
            state="APPROVED"
            title={`وصل الاستلام ${row.document_number}`}
          />
        ))}
      </div>
    </>
  );
}

export default function OrderPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return id === "new" ? <OrderForm /> : <OrderView id={id} />;
}
