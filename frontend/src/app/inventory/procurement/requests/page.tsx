"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import Link from "next/link";
import { useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { requestTone } from "@/inventory/lib/format";
import type { Page, PurchaseRequest } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

const STATES: [string, string][] = [
  ["", "كل الحالات"],
  ["SUBMITTED", "بانتظار المراجعة"],
  ["APPROVED", "موافق عليه"],
  ["ORDERED", "حُوِّل إلى أمر شراء"],
  ["REJECTED", "مرفوض"],
  ["WITHDRAWN", "مسحوب"],
];

export default function RequestsPage() {
  const access = useInventoryAccess();
  const [state, setState] = useState("");
  const [mine, setMine] = useState(false);
  const list = useApi<Page<PurchaseRequest>>("procurement/requests", {
    state: state || undefined,
    mine: mine ? "true" : undefined,
    page_size: 50,
  });

  return (
    <>
      <PageHeader
        title="طلبات الشراء"
        description="يطلب الموظف ما لا يجده في المخزن، فيوافق المسؤول أو يرفض، ويُحوَّل الطلب الموافق عليه إلى أمر شراء"
        actions={can(access, "procurement.request_purchase") ? <Link className="btn primary" href="/inventory/procurement/requests/new"><Icon name="plus" /> طلب شراء جديد</Link> : null}
      />
      <StatCards path="procurement/requests" params={{ mine: mine ? "true" : undefined }} />
      <Card flush>
        <div className="toolbar">
          <label className="field">
            <select value={state} onChange={(e) => setState(e.target.value)} aria-label="الحالة">
              {STATES.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
          </label>
          <label style={{ display: "flex", alignItems: "center", gap: 6 }}>
            <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} />
            طلباتي فقط
          </label>
        </div>
        {list.loading && <Loading rows={4} />}
        {list.error ? <div style={{ padding: 20 }}><ErrorBox error={list.error} /></div> : null}
        {list.data && list.data.count === 0 && <Empty icon="cart">لا توجد طلبات شراء.</Empty>}
        {list.data && list.data.count > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr><th>الطلب</th><th>المخزن</th><th>قدّمه</th><th>التاريخ</th><th>المواد</th><th>الحالة</th><th>أمر الشراء</th></tr>
              </thead>
              <tbody>
                {list.data.results.map((row) => (
                  <tr key={row.id}>
                    <td><Link href={`/inventory/procurement/requests/${row.id}`}>طلب #{row.id}</Link></td>
                    <td>{row.warehouse_name}</td>
                    <td>{row.requested_by_name}</td>
                    <td><bdi>{row.created_at.slice(0, 10)}</bdi></td>
                    <td>{row.lines.map((line) => line.item_name ?? line.description).join("، ")}</td>
                    <td><Badge tone={requestTone(row.state)}>{row.state_display}</Badge></td>
                    <td>{row.order ? <Link href={`/inventory/procurement/orders/${row.order}`}><Code>{row.order_number ?? `#${row.order}`}</Code></Link> : "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </>
  );
}
