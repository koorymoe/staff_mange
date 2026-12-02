"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import Link from "next/link";
import { useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { money, orderTone, qty } from "@/inventory/lib/format";
import type { Page, PurchaseOrder } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

const orderTotal = (order: PurchaseOrder) =>
  order.lines.reduce((sum, line) => sum + Number(line.quantity) * Number(line.unit_price), 0);
const progress = (order: PurchaseOrder) => {
  const ordered = order.lines.reduce((sum, line) => sum + Number(line.quantity), 0);
  const received = order.lines.reduce((sum, line) => sum + Number(line.received_quantity), 0);
  return ordered ? Math.round((received / ordered) * 100) : 0;
};

export default function OrdersPage() {
  const access = useInventoryAccess();
  const [state, setState] = useState("");
  const [page, setPage] = useState(1);
  const orders = useApi<Page<PurchaseOrder>>("procurement/orders", { state, page });

  return (
    <>
      <PageHeader
        title="أوامر الشراء"
        description="أمر شراء يُعتمد، ثم يُستلم على دفعات أو مرة واحدة، وكل استلام ينشئ سند إدخال معتمدًا"
        actions={
          can(access, "procurement.approve_order", "procurement.review_request") ? (
            <Link className="btn primary" href="/inventory/procurement/orders/new">
              <Icon name="plus" /> أمر شراء
            </Link>
          ) : null
        }
      />
      <StatCards path="procurement/orders" />
      <Card flush>
        <div className="toolbar">
          <label className="field">
            <select value={state} onChange={(e) => { setState(e.target.value); setPage(1); }} aria-label="الحالة">
              <option value="">كل الحالات</option>
              <option value="DRAFT">مسودة</option>
              <option value="APPROVED">معتمد (مفتوح)</option>
              <option value="CLOSED">مغلق</option>
              <option value="CANCELLED">ملغى</option>
            </select>
          </label>
        </div>
        {orders.loading && <Loading rows={5} />}
        {orders.error ? <div style={{ padding: 20 }}><ErrorBox error={orders.error} /></div> : null}
        {orders.data && orders.data.count === 0 && <Empty icon="cart">لا توجد أوامر شراء.</Empty>}
        {orders.data && orders.data.count > 0 && (
          <>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>الرقم</th>
                    <th>التاريخ</th>
                    <th>المورِّد</th>
                    <th>المخزن</th>
                    <th className="num">المبلغ</th>
                    <th>الاستلام</th>
                    <th>الحالة</th>
                  </tr>
                </thead>
                <tbody>
                  {orders.data.results.map((order) => (
                    <tr key={order.id}>
                      <td><Link href={`/inventory/procurement/orders/${order.id}`}>{order.number ? <Code>{order.number}</Code> : `مسودة #${order.id}`}</Link></td>
                      <td><bdi>{order.date}</bdi></td>
                      <td>{order.supplier_name}</td>
                      <td>{order.warehouse_name}</td>
                      <td className="num">{money(orderTotal(order))}</td>
                      <td>
                        <span className="progress" title={`${progress(order)}%`}>
                          <span style={{ width: `${progress(order)}%` }} />
                        </span>{" "}
                        <small className="muted">{qty(progress(order))}%</small>
                      </td>
                      <td><Badge tone={orderTone(order.state)}>{order.state_display}</Badge></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="pager">
              <span>صفحة {page} · {qty(orders.data.count)} أمر</span>
              <div>
                <button className="btn small" type="button" disabled={!orders.data.previous} onClick={() => setPage(page - 1)}>السابق</button>
                <button className="btn small" type="button" disabled={!orders.data.next} onClick={() => setPage(page + 1)}>التالي</button>
              </div>
            </div>
          </>
        )}
      </Card>
    </>
  );
}
