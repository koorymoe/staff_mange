"use client";

import { useState } from "react";

import { Barcode } from "@/inventory/components/Barcode";
import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import type { Item, Page } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

// Common thermal label rolls. The page is sized to one label, so the printer feeds one label per page.
const SIZES = { "50x30": "50 × 30 مم", "40x25": "40 × 25 مم", "60x40": "60 × 40 مم" } as const;
type Size = keyof typeof SIZES;

export default function BarcodesPage() {
  const [search, setSearch] = useState("");
  const items = useApi<Page<Item>>("inventory/items", { search, page_size: 100 });
  const [copies, setCopies] = useState<Record<number, number>>({});
  const [size, setSize] = useState<Size>("50x30");
  const [showPrice, setShowPrice] = useState(false);

  const chosen = (items.data?.results ?? []).filter((item) => (copies[item.id] ?? 0) > 0);
  const labels = chosen.flatMap((item) => Array.from({ length: copies[item.id] }, (_, index) => ({ item, key: `${item.id}-${index}` })));
  const [width, height] = size.split("x");

  return (
    <>
      <style>{`@media print { @page { size: ${width}mm ${height}mm; margin: 0; } .label { width: ${width}mm; height: ${height}mm; } }`}</style>
      <PageHeader
        title="طباعة الباركود"
        description="ملصقات للطابعة الحرارية. يُطبع الباركود إن وُجد، وإلا كود المادة."
        actions={
          <button className="btn primary" type="button" disabled={labels.length === 0} onClick={() => window.print()}>
            <Icon name="printer" /> طباعة {labels.length > 0 && `(${labels.length})`}
          </button>
        }
      />
      <div className="two-col no-print">
        <Card flush title="المواد" description="اكتب عدد الملصقات لكل مادة">
          <div className="toolbar">
            <label className="field grow">
              <Icon name="search" />
              <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="ابحث بالاسم أو الكود أو الباركود" aria-label="بحث" />
            </label>
          </div>
          {items.loading && <Loading rows={4} />}
          {items.error ? <div style={{ padding: 20 }}><ErrorBox error={items.error} /></div> : null}
          {items.data && items.data.count === 0 && <Empty>لا توجد مواد.</Empty>}
          {items.data && items.data.count > 0 && (
            <div className="table-wrap">
              <table className="lines">
                <thead>
                  <tr><th>الكود</th><th>المادة</th><th>يُطبع</th><th className="num">العدد</th></tr>
                </thead>
                <tbody>
                  {items.data.results.map((item) => (
                    <tr key={item.id}>
                      <td><Code>{item.code}</Code></td>
                      <td>{item.name_ar}</td>
                      <td><Code>{item.barcode || item.code}</Code></td>
                      <td className="num">
                        <input
                          inputMode="numeric"
                          value={copies[item.id] ?? ""}
                          onChange={(e) => setCopies({ ...copies, [item.id]: Math.min(500, Number(e.target.value.replace(/\D/g, "")) || 0) })}
                          aria-label={`عدد ملصقات ${item.name_ar}`}
                        />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card title="الملصق">
          <div className="stack">
            <div className="form-grid">
              <label className="form-field">
                <span>حجم الملصق</span>
                <select value={size} onChange={(e) => setSize(e.target.value as Size)}>
                  {Object.entries(SIZES).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                </select>
              </label>
              <label className="check-field">
                <input type="checkbox" checked={showPrice} onChange={(e) => setShowPrice(e.target.checked)} />
                <span>إظهار متوسط الكلفة</span>
              </label>
            </div>
            {chosen[0] ? (
              <div className="label-preview" style={{ aspectRatio: `${width} / ${height}` }}>
                <LabelBody item={chosen[0]} showPrice={showPrice} />
              </div>
            ) : (
              <Empty icon="barcode">اكتب عددًا بجانب مادة لمعاينة ملصقها.</Empty>
            )}
            <p className="muted" style={{ fontSize: 13.5 }}>
              في نافذة الطباعة: اختر الطابعة الحرارية، واجعل الهوامش «بلا»، والحجم «الفعلي» (100%).
            </p>
          </div>
        </Card>
      </div>

      <div className="labels" aria-hidden>
        {labels.map(({ item, key }) => (
          <div className="label" key={key}>
            <LabelBody item={item} showPrice={showPrice} />
          </div>
        ))}
      </div>
    </>
  );
}

function LabelBody({ item, showPrice }: { item: Item; showPrice: boolean }) {
  const value = item.barcode || item.code;
  return (
    <>
      <div className="label-name">{item.name_ar}</div>
      <Barcode value={value} />
      <div className="label-code">
        <bdi>{value}</bdi>
        {showPrice && Number(item.average_cost) > 0 && <span> · {Number(item.average_cost).toLocaleString("en-US")} د.ع</span>}
      </div>
    </>
  );
}
