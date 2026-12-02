"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import { ExportTable } from "@/inventory/components/ExportTable";
import Link from "next/link";
import { useState } from "react";

import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Card, Code, Empty, PageHeader, Stat } from "@/inventory/components/ui";
import { money, qty } from "@/inventory/lib/format";
import { useApi } from "@/inventory/lib/useApi";
import { StatGrid } from "@/inventory/components/StatCards";

type Summary = { warehouses: { warehouse: number; name: string; items: number; value: string }[]; total_value: string };
type Balance = {
  warehouse: number;
  total_value: string;
  items: { item: number; code: string; name: string; on_hand: string; damaged: string; average_cost: string; value: string }[];
};

export default function AssetsPage() {
  const access = useInventoryAccess();
  const summary = useApi<Summary>("inventory/warehouses/summary");
  const [chosen, setChosen] = useState<number | null>(null);
  const warehouse = chosen ?? summary.data?.warehouses[0]?.warehouse ?? null;
  const balance = useApi<Balance>(warehouse ? `inventory/warehouses/${warehouse}/balance` : null);

  return (
    <>
      <PageHeader
        title="مجموع الممتلكات"
        description="قيمة الموجود في كل مخزن بمتوسط الكلفة، والمجموع الكلي"
        actions={<><ExportTable filename="مجموع-الممتلكات" />{can(access, "procurement.request_purchase") ? <Link className="btn" href="/inventory/procurement/requests/new">طلب شراء لمادة غير متوفرة</Link> : null}</>}
      />
      <StatGrid charts={summary.data ? [
        { key: "value", title: "القيمة حسب المخزن", total: Math.round(Number(summary.data.total_value)),
          slices: summary.data.warehouses.map((row) => ({ key: String(row.warehouse), label: row.name, value: Math.round(Number(row.value)) })) },
        { key: "items", title: "الأصناف حسب المخزن", total: summary.data.warehouses.reduce((sum, row) => sum + row.items, 0),
          slices: summary.data.warehouses.map((row) => ({ key: String(row.warehouse), label: row.name, value: row.items })) },
      ] : null} />
      {summary.loading && <Loading rows={3} />}
      {summary.error ? <ErrorBox error={summary.error} /> : null}
      {summary.data && (
        <div className="stack">
          <div className="stats">
            <Stat label="المجموع الكلي (دينار)" value={money(summary.data.total_value)} icon="home" />
            {summary.data.warehouses.map((row) => (
              <button key={row.warehouse} type="button" className="stat stat-button" onClick={() => setChosen(row.warehouse)} aria-pressed={row.warehouse === warehouse}>
                <span className="stat-value">{money(row.value)}</span>
                <span className="stat-label">{row.name} · {qty(row.items)} مادة</span>
              </button>
            ))}
          </div>
          <Card title="تفاصيل المخزن" flush>
            {balance.loading && <Loading rows={4} />}
            {balance.error ? <div style={{ padding: 20 }}><ErrorBox error={balance.error} /></div> : null}
            {balance.data && balance.data.items.length === 0 && <Empty>لا يوجد رصيد في هذا المخزن.</Empty>}
            {balance.data && balance.data.items.length > 0 && (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>الكود</th>
                      <th>المادة</th>
                      <th className="num">السليم</th>
                      <th className="num">التالف</th>
                      <th className="num">متوسط الكلفة</th>
                      <th className="num">القيمة</th>
                    </tr>
                  </thead>
                  <tbody>
                    {balance.data.items.map((row) => (
                      <tr key={row.item}>
                        <td><Code>{row.code}</Code></td>
                        <td>{row.name}</td>
                        <td className="num">{qty(row.on_hand)}</td>
                        <td className="num">{Number(row.damaged) ? qty(row.damaged) : "—"}</td>
                        <td className="num">{money(row.average_cost)}</td>
                        <td className="num"><b>{money(row.value)}</b></td>
                      </tr>
                    ))}
                  </tbody>
                  <tfoot>
                    <tr>
                      <td colSpan={5}>المجموع</td>
                      <td className="num"><b>{money(balance.data.total_value)}</b></td>
                    </tr>
                  </tfoot>
                </table>
              </div>
            )}
          </Card>
        </div>
      )}
    </>
  );
}
