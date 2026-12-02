"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import { ExportTable } from "@/inventory/components/ExportTable";
import { StatGrid } from "@/inventory/components/StatCards";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { qty } from "@/inventory/lib/format";
import type { Page, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

type Row = { location: number | null; location_name: string; item: number; code: string; name: string; on_hand: string; damaged: string };

// رصيد المخزن موزّعاً على مواقعه؛ الخادم يرجع المخازن التي يراها المستخدم فقط.
export default function LocationBalancePage() {
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const [warehouse, setWarehouse] = useState("");
  const report = useApi<{ warehouse: number; rows: Row[] }>(warehouse ? `inventory/warehouses/${warehouse}/location-balance` : null);

  // مخزن واحد: نختاره تلقائياً.
  useEffect(() => {
    const list = warehouses.data?.results;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- اختيار أول بعد وصول القائمة.
    if (list?.length === 1 && !warehouse) setWarehouse(String(list[0].id));
  }, [warehouses.data, warehouse]);

  const rows = report.data?.rows ?? [];
  const places = new Set(rows.map((row) => row.location ?? 0));
  const unplaced = rows.filter((row) => row.location === null);

  return (
    <>
      <PageHeader title="رصيد المواقع" description="كمية كل مادة في كل موقع (رف، غرفة…) من المخزن؛ الحركات المسجلة بلا موقع تظهر تحت «بلا موقع»."
        actions={rows.length ? <ExportTable filename="رصيد-المواقع" /> : null} />
      <Card>
        <label className="field" style={{ maxWidth: 360 }}>
          <span>المخزن</span>
          <select value={warehouse} onChange={(event) => setWarehouse(event.target.value)}>
            <option value="">— اختر المخزن —</option>
            {warehouses.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
          </select>
        </label>
      </Card>
      {warehouses.error ? <ErrorBox error={warehouses.error} /> : null}
      {warehouse && report.data ? (
        <StatGrid charts={[
          { key: "places", title: "المواقع", total: places.size, slices: [
            { key: "placed", label: "مواقع بها مواد", value: [...places].filter((id) => id !== 0).length, tone: "primary" },
            { key: "none", label: "بلا موقع", value: places.has(0) ? 1 : 0, tone: "gold" },
          ] },
          { key: "lines", title: "أسطر الرصيد", total: rows.length, slices: [
            { key: "placed", label: "بموقع", value: rows.length - unplaced.length, tone: "primary" },
            { key: "unplaced", label: "بلا موقع", value: unplaced.length, tone: "gold" },
          ] },
        ]} />
      ) : null}
      {warehouse ? (
        <Card flush>
          {report.loading && <Loading rows={5} />}
          {report.error ? <div style={{ padding: 20 }}><ErrorBox error={report.error} /></div> : null}
          {report.data && rows.length === 0 && <Empty icon="warehouse">لا رصيد في هذا المخزن.</Empty>}
          {rows.length > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>الموقع</th>
                    <th>الكود</th>
                    <th>المادة</th>
                    <th className="num">السليم</th>
                    <th className="num">التالف</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={`${row.location ?? 0}-${row.item}`}>
                      <td className={row.location === null ? "muted" : undefined}>{row.location_name}</td>
                      <td><Code>{row.code}</Code></td>
                      <td><Link href={`/inventory/items/${row.item}`}>{row.name}</Link></td>
                      <td className="num">{qty(row.on_hand)}</td>
                      <td className="num">{Number(row.damaged) ? qty(row.damaged) : "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      ) : null}
    </>
  );
}
