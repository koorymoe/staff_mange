"use client";

import Link from "next/link";

import { ErrorBox, Loading, YesNo } from "@/inventory/components/Status";
import { Badge, Card, Code, PageHeader } from "@/inventory/components/ui";
import type { Category, Page } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

const TRACKING_TONE = { NONE: "gray", BATCH: "gold", SERIAL: "blue" } as const;

export default function CategoriesPage() {
  const { data, error, loading } = useApi<Page<Category>>("inventory/categories", { page_size: 100 });

  return (
    <>
      <PageHeader title="الفئات" description="دليل رموز فئات مخزن الكلية. اضغط على فئة لعرض موادها." />
      <StatCards path="inventory/categories" />
      <Card flush>
        {loading && <Loading rows={6} />}
        {error ? <div style={{ padding: 20 }}><ErrorBox error={error} /></div> : null}
        {data && (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>الرمز</th>
                  <th>الفئة</th>
                  <th>النوع</th>
                  <th>التتبع</th>
                  <th>الفئة الأب</th>
                  <th>نشطة</th>
                  <th>معتمدة</th>
                </tr>
              </thead>
              <tbody>
                {data.results.map((category) => (
                  <tr key={category.id}>
                    <td><Code>{category.code}</Code></td>
                    <td><Link href={`/inventory/items?category=${category.id}`}>{category.name_ar}</Link></td>
                    <td>{category.kind_name}</td>
                    <td><Badge tone={TRACKING_TONE[category.tracking]}>{category.tracking_display}</Badge></td>
                    <td className="muted">{category.parent_name ?? "—"}</td>
                    <td><YesNo value={category.is_active} /></td>
                    <td><YesNo value={category.is_approved} /></td>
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
