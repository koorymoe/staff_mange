"use client";

import { ExportTable } from "@/inventory/components/ExportTable";
import Link from "next/link";

import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { qty } from "@/inventory/lib/format";
import type { ReorderRow } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatGrid } from "@/inventory/components/StatCards";

export default function ReorderPage() {
  const report = useApi<{ items: ReorderRow[] }>("inventory/items/reorder");
  return (
    <>
      <PageHeader title="تنبيهات النفاد" description="مواد بلغ رصيدها حد إعادة الطلب أو نزل عنه، مع الكمية المقترحة للطلب" actions={<ExportTable filename="تنبيهات-النفاد" />} />
      <StatGrid charts={report.data ? [
        { key: "items", title: "المواد الناقصة", total: report.data.items.length, slices: [
          { key: "empty", label: "نفدت تمامًا", value: report.data.items.filter((row) => Number(row.stock) <= 0).length, tone: "danger" },
          { key: "low", label: "تحت حد الطلب", value: report.data.items.filter((row) => Number(row.stock) > 0).length, tone: "gold" },
        ] },
        { key: "quantities", title: "الكميات", total: report.data.items.reduce((sum, row) => sum + Number(row.suggested_order), 0), slices: [
          { key: "shortage", label: "النقص عن الحد", value: report.data.items.reduce((sum, row) => sum + Number(row.shortage), 0), tone: "danger" },
          { key: "extra", label: "إضافة حتى الحد الأعلى", value: report.data.items.reduce((sum, row) => sum + Math.max(Number(row.suggested_order) - Number(row.shortage), 0), 0), tone: "primary" },
        ] },
      ] : null} />
      <Card flush>
        {report.loading && <Loading rows={5} />}
        {report.error ? <div style={{ padding: 20 }}><ErrorBox error={report.error} /></div> : null}
        {report.data && report.data.items.length === 0 && <Empty icon="bell">لا توجد مواد تحت حد إعادة الطلب.</Empty>}
        {report.data && report.data.items.length > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>الكود</th>
                  <th>المادة</th>
                  <th className="num">الرصيد</th>
                  <th className="num">حد الطلب</th>
                  <th className="num">النقص</th>
                  <th className="num">الكمية المقترحة</th>
                </tr>
              </thead>
              <tbody>
                {report.data.items.map((row) => (
                  <tr key={row.item}>
                    <td><Code>{row.code}</Code></td>
                    <td><Link href={`/inventory/items/${row.item}`}>{row.name}</Link></td>
                    <td className="num">{Number(row.stock) <= 0 ? <Badge tone="red">نفد</Badge> : qty(row.stock)}</td>
                    <td className="num">{qty(row.reorder_level)}</td>
                    <td className="num">{qty(row.shortage)}</td>
                    <td className="num"><b>{qty(row.suggested_order)}</b></td>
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
