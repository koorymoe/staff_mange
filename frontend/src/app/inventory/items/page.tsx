"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useMemo, useState } from "react";

import { useInventoryAccess } from "@/app/inventory/locale";
import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading, YesNo } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { canAddItem, canSeeCost } from "@/inventory/lib/access";
import { money, qty } from "@/inventory/lib/format";
import type { Category, Item, Page, ReorderRow } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

function ItemsList() {
  const router = useRouter();
  const params = useSearchParams();
  const access = useInventoryAccess();
  const prices = canSeeCost(access);
  // The filters live in the address bar, so a filtered list can be bookmarked or shared.
  const search = params.get("search") ?? "";
  const category = params.get("category") ?? "";
  const page = Number(params.get("page") ?? "1");
  const [typed, setTyped] = useState(search);

  const categories = useApi<Page<Category>>("inventory/categories", { page_size: 100 });
  const items = useApi<Page<Item>>("inventory/items", { search, category, page });
  const reorder = useApi<{ items: ReorderRow[] }>("inventory/items/reorder");
  const low = useMemo(() => new Set(reorder.data?.items.map((row) => row.item)), [reorder.data]);
  const kinds = useMemo(
    () => new Map(categories.data?.results.map((row) => [row.id, row.kind_name])),
    [categories.data],
  );

  function go(next: Record<string, string | number>) {
    const query = new URLSearchParams({ search, category, page: String(page) });
    for (const [key, value] of Object.entries(next)) query.set(key, String(value));
    for (const key of [...query.keys()]) if (!query.get(key) || (key === "page" && query.get(key) === "1")) query.delete(key);
    router.push(`/inventory/items${query.size ? `?${query}` : ""}`);
  }

  return (
    <>
      <PageHeader
        title="المواد"
        description="كل المواد، وأرصدتها، ونوعها"
        actions={
          canAddItem(access) ? (
            <Link className="btn primary" href="/inventory/items/new">
              <Icon name="plus" /> إضافة مادة
            </Link>
          ) : null
        }
      />
      <StatCards path="inventory/items" params={{ search, category }} />
      <Card flush>
        <form
          className="toolbar"
          onSubmit={(event) => {
            event.preventDefault();
            go({ search: typed.trim(), page: 1 });
          }}
        >
          <label className="field grow">
            <Icon name="search" />
            <input
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
              placeholder="ابحث بالاسم أو الكود أو الباركود"
              aria-label="بحث"
            />
          </label>
          <label className="field">
            <select value={category} onChange={(event) => go({ category: event.target.value, page: 1 })} aria-label="الفئة">
              <option value="">كل الفئات</option>
              {categories.data?.results.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.code} · {option.name_ar}
                </option>
              ))}
            </select>
          </label>
          <button className="btn" type="submit">بحث</button>
        </form>

        {items.loading && <Loading rows={5} />}
        {items.error ? <div style={{ padding: 20 }}><ErrorBox error={items.error} /></div> : null}
        {items.data && items.data.count === 0 && <Empty>لا توجد مواد مطابقة للبحث.</Empty>}
        {items.data && items.data.count > 0 && (
          <>
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>الكود</th>
                    <th>المادة</th>
                    <th>الفئة</th>
                    <th>النوع</th>
                    <th>الوحدة</th>
                    <th className="num">حد الطلب</th>
                    {prices ? <th className="num">متوسط الكلفة</th> : null}
                    <th>الرصيد</th>
                    <th>معتمدة</th>
                  </tr>
                </thead>
                <tbody>
                  {items.data.results.map((item) => (
                    <tr key={item.id}>
                      <td><Code>{item.code}</Code></td>
                      <td>
                        <Link href={`/inventory/items/${item.id}`}>{item.name_ar}</Link>
                        {!item.is_active && <> <Badge tone="gray">موقوفة</Badge></>}
                      </td>
                      <td>{item.category_name}</td>
                      <td className="muted">{kinds.get(item.category) ?? "—"}</td>
                      <td>{item.unit_display}</td>
                      <td className="num">{qty(item.reorder_level)}</td>
                      {prices ? <td className="num">{money(item.average_cost)}</td> : null}
                      <td>{low.has(item.id) ? <Badge tone="red">منخفض</Badge> : <Badge tone="green">متوفر</Badge>}</td>
                      <td><YesNo value={item.is_approved} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <div className="pager">
              <span>
                صفحة {page} · {qty(items.data.count)} مادة
              </span>
              <div>
                <button className="btn small" type="button" disabled={!items.data.previous} onClick={() => go({ page: page - 1 })}>
                  السابق
                </button>
                <button className="btn small" type="button" disabled={!items.data.next} onClick={() => go({ page: page + 1 })}>
                  التالي
                </button>
              </div>
            </div>
          </>
        )}
      </Card>
    </>
  );
}

export default function ItemsPage() {
  // useSearchParams needs a Suspense boundary so Next can build this page.
  return (
    <Suspense fallback={<Loading />}>
      <ItemsList />
    </Suspense>
  );
}
