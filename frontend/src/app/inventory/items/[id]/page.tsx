"use client";

import Link from "next/link";
import { use } from "react";

import { useInventoryAccess } from "@/app/inventory/locale";
import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading, YesNo } from "@/inventory/components/Status";
import { Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { canAddItem, canSeeCost } from "@/inventory/lib/access";
import { money, qty } from "@/inventory/lib/format";
import type { Item, ItemStock } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

export default function ItemPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const access = useInventoryAccess();
  const item = useApi<Item>(`inventory/items/${id}`);
  const stock = useApi<ItemStock>(`inventory/items/${id}/stock`);

  const facts = item.data
    ? [
        ["الفئة", item.data.category_name],
        ["وحدة القياس", item.data.unit_display],
        ["حد إعادة الطلب", qty(item.data.reorder_level)],
        ["الحد الأعلى", qty(item.data.max_level)],
        ...(canSeeCost(access) ? [["متوسط الكلفة", money(item.data.average_cost)]] : []),
        ["الباركود", item.data.barcode ? <Code key="b">{item.data.barcode}</Code> : "—"],
        ["العلامة التجارية", item.data.brand || "—"],
        ["الموديل", item.data.model_number || "—"],
        ["نشطة", <YesNo key="a" value={item.data.is_active} />],
        ["معتمدة", <YesNo key="p" value={item.data.is_approved} />],
      ]
    : [];

  return (
    <>
      <Link className="back" href="/inventory/items">
        <Icon name="chevron" size={16} /> المواد
      </Link>
      {item.loading && <Loading rows={4} />}
      {item.error ? <ErrorBox error={item.error} /> : null}
      {item.data && (
        <div className="stack">
          <PageHeader
            title={item.data.name_ar}
            description={<>الكود <Code>{item.data.code}</Code></>}
            actions={
              canAddItem(access) ? (
                <Link className="btn" href={`/inventory/items/${id}/edit`}>
                  تعديل
                </Link>
              ) : null
            }
          />
          <Card title="المعلومات">
            <div className="facts">
              {facts.map(([label, value]) => (
                <div key={String(label)}>
                  <span className="label">{label}</span>
                  <span className="value">{value}</span>
                </div>
              ))}
            </div>
            {item.data.description && <p style={{ marginTop: 18, color: "var(--text-2)" }}>{item.data.description}</p>}
          </Card>
          <Card title="الرصيد في المخازن" flush>
            {stock.loading && <Loading rows={2} />}
            {stock.error ? <div style={{ padding: 20 }}><ErrorBox error={stock.error} /></div> : null}
            {stock.data && stock.data.stock.length === 0 && (
              <Empty icon="warehouse">لا تملك صلاحية عرض أي مخزن، أو لا توجد مخازن فعالة.</Empty>
            )}
            {stock.data && stock.data.stock.length > 0 && (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>المخزن</th>
                      <th className="num">الموجود</th>
                    </tr>
                  </thead>
                  <tbody>
                    {stock.data.stock.map((row) => (
                      <tr key={row.warehouse}>
                        <td>{row.warehouse_name}</td>
                        <td className="num">{qty(row.on_hand)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>
      )}
    </>
  );
}
