"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import { ExportTable } from "@/inventory/components/ExportTable";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense } from "react";

import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { qty } from "@/inventory/lib/format";
import type { Page, Person } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatGrid } from "@/inventory/components/StatCards";

type Custody = { holder: number; holder_name: string; items: { item: number; code: string; name: string; quantity: string }[] };
type Movement = {
  id: number;
  date: string;
  document: number;
  document_number: string | null;
  doc_type: string;
  doc_type_label: string;
  item: number;
  code: string;
  name: string;
  quantity: string;
  is_damaged: boolean;
  other: number | null;
  other_name: string;
};

function CustodyView() {
  const access = useInventoryAccess();
  const router = useRouter();
  const holder = useSearchParams().get("holder") ?? "";
  const people = useApi<Page<Person>>("inventory/people", { page_size: 100 });
  const custody = useApi<Custody>(holder ? "inventory/custody" : null, { holder });
  const history = useApi<Movement[]>(holder ? "inventory/custody/history" : null, { holder });

  // The employee is kept in the address (?holder=3), so the page can be linked from the employee's file.
  const choose = (id: string) => router.replace(id ? `/inventory/reports/custody?holder=${id}` : "/inventory/reports/custody");

  return (
    <>
      <PageHeader title="ذمة الموظف" description="ما في ذمة الموظف الآن، وسجل كل ما دخل ذمته وخرج منها" actions={<ExportTable filename="ذمة-الموظف" />} />
      {holder ? (
        <StatGrid charts={custody.data && history.data ? [
          { key: "items", title: "المواد في الذمة", total: custody.data.items.reduce((sum, row) => sum + Number(row.quantity), 0),
            slices: custody.data.items.map((row) => ({ key: String(row.item), label: row.name, value: Number(row.quantity) })) },
          { key: "moves", title: "حركات الذمة", total: history.data.length, slices: [
            { key: "in", label: "وصلت إليه", value: history.data.filter((move) => Number(move.quantity) > 0 && !move.is_damaged).length, tone: "primary" },
            { key: "out", label: "خرجت منه", value: history.data.filter((move) => Number(move.quantity) < 0 && !move.is_damaged).length, tone: "gold" },
            { key: "damaged", label: "تالفة", value: history.data.filter((move) => move.is_damaged).length, tone: "danger" },
          ] },
        ] : null} />
      ) : null}
      <div className="stack">
        <Card flush>
          <div className="toolbar">
            <label className="field grow">
              <select value={holder} onChange={(e) => choose(e.target.value)} aria-label="الموظف">
                <option value="">— اختر الموظف —</option>
                {people.data?.results.map((person) => (
                  <option key={person.id} value={person.id}>{person.name}</option>
                ))}
              </select>
            </label>
            {holder && can(access, "inventory.create_document") && <Link className="btn" href="/inventory/documents/custody-transfer">تحويل ذمة</Link>}
            {holder && can(access, "inventory.create_document") && <Link className="btn" href="/inventory/documents/return">إعادة مواد من ذمته</Link>}
          </div>
          {!holder && <Empty icon="users">اختر موظفًا لعرض ذمته.</Empty>}
          {custody.loading && <Loading rows={4} />}
          {custody.error ? <div style={{ padding: 20 }}><ErrorBox error={custody.error} /></div> : null}
          {custody.data && custody.data.items.length === 0 && <Empty icon="users">لا توجد مواد في ذمة {custody.data.holder_name}.</Empty>}
          {custody.data && custody.data.items.length > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>الكود</th>
                    <th>المادة</th>
                    <th className="num">الكمية في ذمته</th>
                  </tr>
                </thead>
                <tbody>
                  {custody.data.items.map((row) => (
                    <tr key={row.item}>
                      <td><Code>{row.code}</Code></td>
                      <td><Link href={`/inventory/items/${row.item}`}>{row.name}</Link></td>
                      <td className="num">{qty(row.quantity)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {holder && (
          <Card title="سجل الذمة" description="كل حركة على ذمة الموظف من المستندات المعتمدة، الأحدث أولًا" flush>
            {history.loading && <Loading rows={3} />}
            {history.error ? <div style={{ padding: 20 }}><ErrorBox error={history.error} /></div> : null}
            {history.data && history.data.length === 0 && <Empty icon="clock">لا توجد حركات على ذمة هذا الموظف.</Empty>}
            {history.data && history.data.length > 0 && (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>التاريخ</th>
                      <th>المستند</th>
                      <th>النوع</th>
                      <th>المادة</th>
                      <th className="num">الكمية</th>
                      <th>من / إلى</th>
                    </tr>
                  </thead>
                  <tbody>
                    {history.data.map((row) => {
                      const incoming = Number(row.quantity) > 0;
                      return (
                        <tr key={row.id}>
                          <td><bdi>{row.date}</bdi></td>
                          <td><Link href={`/inventory/documents/${row.document}`}><Code>{row.document_number ?? row.document}</Code></Link></td>
                          <td>{row.doc_type_label}</td>
                          <td><Link href={`/inventory/items/${row.item}`}>{row.name}</Link></td>
                          <td className="num">
                            <Badge tone={incoming ? "green" : "red"}>{incoming ? "+" : "−"}{qty(String(Math.abs(Number(row.quantity))))}</Badge>
                            {row.is_damaged && <> <Badge tone="gray">تالفة</Badge></>}
                          </td>
                          <td>
                            {row.other ? (
                              <Link href={`/inventory/reports/custody?holder=${row.other}`}>
                                {incoming ? "من " : "إلى "}{row.other_name}
                              </Link>
                            ) : (
                              <span className="muted">{incoming ? "من المخزن" : "إلى المخزن"}</span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        )}
      </div>
    </>
  );
}

export default function CustodyPage() {
  // useSearchParams needs a Suspense boundary so Next can build this page.
  return (
    <Suspense fallback={<Loading />}>
      <CustodyView />
    </Suspense>
  );
}
