"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { KINDS } from "@/inventory/lib/documents";
import { docTone, qty } from "@/inventory/lib/format";
import type { Page, StockDocument, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

const FILTERS = ["doc_type", "state", "warehouse", "from", "to", "page"] as const;

function Register() {
  const access = useInventoryAccess();
  const router = useRouter();
  const params = useSearchParams();
  const current = Object.fromEntries(FILTERS.map((name) => [name, params.get(name) ?? ""]));
  const page = Number(current.page || "1");
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const documents = useApi<Page<StockDocument>>("inventory/documents", current);

  function go(change: Partial<Record<(typeof FILTERS)[number], string | number>>) {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries({ ...current, page: 1, ...change })) {
      if (value && !(key === "page" && String(value) === "1")) query.set(key, String(value));
    }
    router.push(`/inventory/documents${query.size ? `?${query}` : ""}`);
  }

  return (
    <>
      <PageHeader
        title="سجل المستندات"
        description="كل المستندات، واعتماد المسودات، وإلغاء المعتمد بمستند عكسي"
        actions={
          can(access, "inventory.create_document") ? (
            <Link className="btn primary" href="/inventory/documents/receipt">
              <Icon name="plus" /> سند إدخال
            </Link>
          ) : null
        }
      />
      <StatCards path="inventory/documents" params={{ doc_type: current.doc_type, warehouse: current.warehouse, from: current.from, to: current.to }} />
      <Card flush>
        <div className="toolbar">
          <label className="field">
            <select value={current.doc_type} onChange={(e) => go({ doc_type: e.target.value })} aria-label="النوع">
              <option value="">كل الأنواع</option>
              {KINDS.map((kind) => (
                <option key={kind.docType} value={kind.docType}>{kind.title}</option>
              ))}
              <option value="ADJUSTMENT">تسوية جرد</option>
            </select>
          </label>
          <label className="field">
            <select value={current.state} onChange={(e) => go({ state: e.target.value })} aria-label="الحالة">
              <option value="">كل الحالات</option>
              <option value="DRAFT">مسودة</option>
              <option value="APPROVED">معتمد</option>
              <option value="CANCELLED">ملغى</option>
            </select>
          </label>
          <label className="field">
            <select value={current.warehouse} onChange={(e) => go({ warehouse: e.target.value })} aria-label="المخزن">
              <option value="">كل المخازن</option>
              {warehouses.data?.results.map((row) => (
                <option key={row.id} value={row.id}>{row.name_ar}</option>
              ))}
            </select>
          </label>
          <label className="field">
            من <input type="date" value={current.from} onChange={(e) => go({ from: e.target.value })} aria-label="من تاريخ" />
          </label>
          <label className="field">
            إلى <input type="date" value={current.to} onChange={(e) => go({ to: e.target.value })} aria-label="إلى تاريخ" />
          </label>
        </div>

        {documents.loading && <Loading rows={5} />}
        {documents.error ? <div style={{ padding: 20 }}><ErrorBox error={documents.error} /></div> : null}
        {documents.data && documents.data.count === 0 && <Empty icon="file">لا توجد مستندات بهذه الشروط.</Empty>}
        {documents.data && documents.data.count > 0 && (
          <>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>الرقم</th>
                    <th>النوع</th>
                    <th>التاريخ</th>
                    <th>المخزن</th>
                    <th className="num">الأسطر</th>
                    <th>الحالة</th>
                  </tr>
                </thead>
                <tbody>
                  {documents.data.results.map((doc) => (
                    <tr key={doc.id}>
                      <td>
                        <Link href={`/inventory/documents/${doc.id}`}>{doc.number ? <Code>{doc.number}</Code> : `مسودة #${doc.id}`}</Link>
                      </td>
                      <td>{doc.doc_type_display}</td>
                      <td><bdi>{doc.date}</bdi></td>
                      <td>{doc.warehouse_name}</td>
                      <td className="num">{qty(doc.lines.length)}</td>
                      <td><Badge tone={docTone(doc.state)}>{doc.state_display}</Badge></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="pager">
              <span>صفحة {page} · {qty(documents.data.count)} مستند</span>
              <div>
                <button className="btn small" type="button" disabled={!documents.data.previous} onClick={() => go({ page: page - 1 })}>السابق</button>
                <button className="btn small" type="button" disabled={!documents.data.next} onClick={() => go({ page: page + 1 })}>التالي</button>
              </div>
            </div>
          </>
        )}
      </Card>
    </>
  );
}

export default function DocumentsPage() {
  return (
    <Suspense fallback={<Loading />}>
      <Register />
    </Suspense>
  );
}
