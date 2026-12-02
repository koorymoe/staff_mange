"use client";

import { ExportTable } from "@/inventory/components/ExportTable";
import Link from "next/link";
import { useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import type { Item, Page, Person } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

type Piece = {
  id: number;
  item: number;
  item_code: string;
  item_name: string;
  serial_number: string;
  status: string;
  status_display: string;
  holder_name: string | null;
  is_damaged: boolean;
};

type Movement = {
  id: number;
  date: string;
  document: string;
  doc_type: string;
  before_status: string;
  after_status: string;
  after_holder: number | null;
  after_damaged: boolean;
  reversed: boolean;
};

const STATUS: Record<string, string> = {
  IN_STOCK: "بالمخزن",
  WITH_HOLDER: "بذمة موظف",
  CONSUMED: "مستهلكة",
  MISSING: "مفقودة (جرد)",
  WRITTEN_OFF: "مشطوبة",
  VOID: "ملغاة",
};
const tone = (status: string) =>
  status === "IN_STOCK" ? "green" : status === "WITH_HOLDER" ? "blue" : status === "MISSING" || status === "WRITTEN_OFF" ? "red" : "gray";

export default function SerialsPage() {
  const [filters, setFilters] = useState({ search: "", item: "", status: "", holder: "" });
  const [page, setPage] = useState(1);
  const [chosen, setChosen] = useState<Piece | null>(null);
  const items = useApi<Page<Item>>("inventory/items", { page_size: 100 });
  const people = useApi<Page<Person>>("inventory/people", { page_size: 100 });
  const pieces = useApi<Page<Piece>>("inventory/serials", { ...filters, page });
  const history = useApi<Movement[]>(chosen ? `inventory/serials/${chosen.id}/history` : null);
  const name = (id: number | null) => (id ? people.data?.results.find((person) => person.id === id)?.name ?? `#${id}` : "—");
  const set = (change: Partial<typeof filters>) => {
    setFilters({ ...filters, ...change });
    setPage(1);
  };

  return (
    <>
      <PageHeader title="القطع بالأرقام التسلسلية" description="أين كل قطعة برقمها التسلسلي الآن، وكل ما مرّت به" actions={<ExportTable filename="القطع-بالأرقام" />} />
      <StatCards path="inventory/serials" params={{ search: filters.search, item: filters.item, holder: filters.holder }} />
      <div className="two-col">
        <Card flush>
          <div className="toolbar">
            <label className="field grow">
              <Icon name="search" />
              <input value={filters.search} onChange={(e) => set({ search: e.target.value })} placeholder="ابحث بالرقم التسلسلي" aria-label="بحث" dir="ltr" />
            </label>
            <label className="field">
              <select value={filters.item} onChange={(e) => set({ item: e.target.value })} aria-label="المادة">
                <option value="">كل المواد</option>
                {items.data?.results.map((item) => <option key={item.id} value={item.id}>{item.name_ar}</option>)}
              </select>
            </label>
            <label className="field">
              <select value={filters.status} onChange={(e) => set({ status: e.target.value })} aria-label="الحالة">
                <option value="">كل الحالات</option>
                {Object.entries(STATUS).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
              </select>
            </label>
            <label className="field">
              <select value={filters.holder} onChange={(e) => set({ holder: e.target.value })} aria-label="الموظف">
                <option value="">كل الموظفين</option>
                {people.data?.results.map((person) => <option key={person.id} value={person.id}>{person.name}</option>)}
              </select>
            </label>
          </div>
          {pieces.loading && <Loading rows={5} />}
          {pieces.error ? <div style={{ padding: 20 }}><ErrorBox error={pieces.error} /></div> : null}
          {pieces.data && pieces.data.count === 0 && <Empty icon="barcode">لا توجد قطع بهذه الشروط.</Empty>}
          {pieces.data && pieces.data.count > 0 && (
            <>
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>الرقم التسلسلي</th>
                      <th>المادة</th>
                      <th>الحالة</th>
                      <th>بذمة</th>
                    </tr>
                  </thead>
                  <tbody>
                    {pieces.data.results.map((piece) => (
                      <tr key={piece.id} className={chosen?.id === piece.id ? "selected clickable" : "clickable"} onClick={() => setChosen(piece)}>
                        <td><Code>{piece.serial_number}</Code></td>
                        <td>{piece.item_name}</td>
                        <td>
                          <Badge tone={tone(piece.status)}>{piece.status_display}</Badge>
                          {piece.is_damaged && <> <Badge tone="red">تالفة</Badge></>}
                        </td>
                        <td>{piece.holder_name ?? "—"}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <div className="pager">
                <span>صفحة {page} · {pieces.data.count} قطعة</span>
                <div>
                  <button className="btn small" type="button" disabled={!pieces.data.previous} onClick={() => setPage(page - 1)}>السابق</button>
                  <button className="btn small" type="button" disabled={!pieces.data.next} onClick={() => setPage(page + 1)}>التالي</button>
                </div>
              </div>
            </>
          )}
        </Card>

        <Card title={chosen ? <>تاريخ القطعة <Code>{chosen.serial_number}</Code></> : "تاريخ القطعة"} description={chosen?.item_name}>
          {!chosen && <Empty icon="clock">اختر قطعة من الجدول لعرض تاريخها.</Empty>}
          {chosen && history.loading && <Loading rows={3} />}
          {chosen && history.error ? <ErrorBox error={history.error} /> : null}
          {chosen && history.data && (
            <ol className="timeline">
              {history.data.map((move) => (
                <li key={move.id} className={move.reversed ? "reversed" : undefined}>
                  <div className="timeline-head">
                    <bdi>{move.date}</bdi> · {move.doc_type} <Code>{move.document}</Code>
                    {move.reversed && <> <Badge tone="gray">أُلغيت</Badge></>}
                  </div>
                  <div>
                    {move.before_status ? STATUS[move.before_status] : "جديدة"} ← <b>{STATUS[move.after_status]}</b>
                    {move.after_holder && <> · بذمة {name(move.after_holder)}</>}
                    {move.after_damaged && <> · تالفة</>}
                  </div>
                </li>
              ))}
            </ol>
          )}
          {chosen && (
            <p style={{ marginTop: 14 }}>
              <Link href={`/inventory/items/${chosen.item}`}>صفحة المادة</Link>
            </p>
          )}
        </Card>
      </div>
    </>
  );
}
