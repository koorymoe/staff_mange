"use client";

import { ExportTable } from "@/inventory/components/ExportTable";
import Link from "next/link";
import { useState } from "react";

import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { docTone, qty } from "@/inventory/lib/format";
import type { Page, StockDocument } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatGrid } from "@/inventory/components/StatCards";

const today = () => new Date().toISOString().slice(0, 10);

export default function DailyPage() {
  const [day, setDay] = useState(today());
  const documents = useApi<Page<StockDocument>>("inventory/documents", { from: day, to: day, page_size: 100 });

  return (
    <>
      <PageHeader title="السجل اليومي" description="كل المستندات بتاريخ اليوم المختار، مع موادها" actions={<ExportTable filename="السجل-اليومي" />} />
      <StatGrid charts={documents.data ? [
        { key: "state", title: "مستندات اليوم", total: documents.data.count, slices: [
          { key: "approved", label: "معتمدة", value: documents.data.results.filter((doc) => doc.state === "APPROVED").length, tone: "primary" },
          { key: "draft", label: "مسودات", value: documents.data.results.filter((doc) => doc.state === "DRAFT").length, tone: "gold" },
          { key: "cancelled", label: "ملغاة", value: documents.data.results.filter((doc) => doc.state === "CANCELLED").length, tone: "muted" },
        ] },
      ] : null} />
      <Card flush>
        <div className="toolbar">
          <label className="field">
            اليوم <input type="date" value={day} onChange={(e) => setDay(e.target.value || today())} aria-label="اليوم" />
          </label>
        </div>
        {documents.loading && <Loading rows={5} />}
        {documents.error ? <div style={{ padding: 20 }}><ErrorBox error={documents.error} /></div> : null}
        {documents.data && documents.data.count === 0 && <Empty icon="calendar">لا توجد حركات في هذا اليوم.</Empty>}
        {documents.data && documents.data.count > 0 && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>المستند</th>
                  <th>النوع</th>
                  <th>المخزن</th>
                  <th>المواد</th>
                  <th>الحالة</th>
                </tr>
              </thead>
              <tbody>
                {documents.data.results.map((doc) => (
                  <tr key={doc.id}>
                    <td><Link href={`/inventory/documents/${doc.id}`}>{doc.number ? <Code>{doc.number}</Code> : `مسودة #${doc.id}`}</Link></td>
                    <td>{doc.doc_type_display}</td>
                    <td>{doc.warehouse_name}</td>
                    <td>{doc.lines.map((line) => `${line.item_name} × ${qty(line.quantity)}`).join("، ") || "—"}</td>
                    <td><Badge tone={docTone(doc.state)}>{doc.state_display}</Badge></td>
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
