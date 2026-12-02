"use client";

import { ExportTable } from "@/inventory/components/ExportTable";
import Link from "next/link";
import { useState } from "react";

import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Empty, PageHeader } from "@/inventory/components/ui";
import { qty } from "@/inventory/lib/format";
import type { ExpiringLot } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatGrid } from "@/inventory/components/StatCards";

export default function ExpiryPage() {
  const [days, setDays] = useState("30");
  const report = useApi<{ days: number; lots: ExpiringLot[] }>("inventory/batches/expiring", { days });
  return (
    <>
      <PageHeader title="قرب الانتهاء" description="دفعات تنتهي صلاحيتها خلال المدة المختارة، أو انتهت" actions={<ExportTable filename="قرب-الانتهاء" />} />
      <StatGrid charts={report.data ? [
        { key: "lots", title: "الدفعات", total: report.data.lots.length, slices: [
          { key: "expired", label: "منتهية", value: report.data.lots.filter((lot) => lot.expired).length, tone: "danger" },
          { key: "soon", label: `تنتهي خلال ${report.data.days} يوم`, value: report.data.lots.filter((lot) => !lot.expired).length, tone: "gold" },
        ] },
        { key: "quantity", title: "الكميات", total: report.data.lots.reduce((sum, lot) => sum + Number(lot.quantity), 0), slices: [
          { key: "expired", label: "كمية منتهية", value: report.data.lots.filter((lot) => lot.expired).reduce((sum, lot) => sum + Number(lot.quantity), 0), tone: "danger" },
          { key: "soon", label: "كمية تنتهي قريبًا", value: report.data.lots.filter((lot) => !lot.expired).reduce((sum, lot) => sum + Number(lot.quantity), 0), tone: "gold" },
        ] },
      ] : null} />
      <Card flush>
        <div className="toolbar">
          <label className="field">
            خلال
            <select value={days} onChange={(e) => setDays(e.target.value)} aria-label="المدة">
              {[["7", "أسبوع"], ["30", "شهر"], ["60", "شهرين"], ["90", "3 أشهر"], ["180", "6 أشهر"]].map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </select>
          </label>
        </div>
        {report.loading && <Loading rows={5} />}
        {report.error ? <div style={{ padding: 20 }}><ErrorBox error={report.error} /></div> : null}
        {report.data && report.data.lots.length === 0 && <Empty icon="clock">لا توجد دفعات تنتهي خلال هذه المدة.</Empty>}
        {report.data && report.data.lots.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>المادة</th>
                  <th>رقم الدفعة</th>
                  <th>تاريخ الانتهاء</th>
                  <th className="num">الكمية</th>
                  <th>الحالة</th>
                </tr>
              </thead>
              <tbody>
                {report.data.lots.map((lot) => (
                  <tr key={lot.batch}>
                    <td><Link href={`/inventory/items/${lot.item}`}>{lot.item_name}</Link></td>
                    <td><bdi>{lot.batch_number}</bdi></td>
                    <td><bdi>{lot.expiry_date}</bdi></td>
                    <td className="num">{qty(lot.quantity)}</td>
                    <td>{lot.expired ? <Badge tone="red">منتهية</Badge> : <Badge tone="gold">قريبة</Badge>}</td>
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
