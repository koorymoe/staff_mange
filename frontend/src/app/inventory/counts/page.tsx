"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { qty } from "@/inventory/lib/format";
import type { Page, StockCount, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

const today = () => new Date().toISOString().slice(0, 10);

type Cell = { count: number; state: "DRAFT" | "POSTED" } | null;
type AnnualStatus = { year: number; warehouses: { warehouse: number; warehouse_name: string; consumable: Cell; fixed: Cell }[] };

function AnnualCell({ cell }: { cell: Cell }) {
  if (!cell) return <Badge tone="red">لم يبدأ</Badge>;
  return (
    <Link href={`/inventory/counts/${cell.count}`}>
      <Badge tone={cell.state === "POSTED" ? "green" : "gold"}>{cell.state === "POSTED" ? "منجز" : "قيد الجرد"}</Badge>
    </Link>
  );
}

export default function CountsPage() {
  const router = useRouter();
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const counts = useApi<Page<StockCount>>("inventory/counts");
  const annual = useApi<AnnualStatus>("inventory/counts/annual-status");
  const [warehouse, setWarehouse] = useState("");
  const [date, setDate] = useState(today());
  const [scope, setScope] = useState<StockCount["scope"]>("ALL");
  const [isAnnual, setIsAnnual] = useState(true);
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  async function start(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setErrors([]);
    try {
      const count = await apiSend<StockCount>("POST", "inventory/counts", {
        warehouse: Number(warehouse),
        date,
        scope,
        is_annual: isAnnual,
      });
      router.push(`/inventory/counts/${count.id}`);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, { warehouse: "المخزن", date: "التاريخ", scope: "نوع الجرد" }) : [String(error)]);
      setBusy(false);
    }
  }

  return (
    <>
      <PageHeader title="الجرد" description="يأخذ النظام صورة من الرصيد، فتُدخل العدد الفعلي، ويُرحَّل الفرق بمستند تسوية معتمد" />
      <StatCards path="inventory/counts" />
      <div className="stack">
        <Card title="بدء جرد جديد">
          <form className="form-grid" onSubmit={start}>
            <label className="form-field">
              <span>المخزن</span>
              <select value={warehouse} onChange={(e) => setWarehouse(e.target.value)} required>
                <option value="">— اختر —</option>
                {warehouses.data?.results.map((row) => (
                  <option key={row.id} value={row.id}>{row.name_ar}</option>
                ))}
              </select>
            </label>
            <label className="form-field">
              <span>تاريخ الجرد</span>
              <input type="date" value={date} onChange={(e) => setDate(e.target.value)} required />
            </label>
            <label className="form-field">
              <span>نوع الجرد</span>
              <select value={scope} onChange={(e) => setScope(e.target.value as StockCount["scope"])}>
                <option value="ALL">شامل (كل المواد)</option>
                <option value="CONSUMABLE">المواد الاستهلاكية</option>
                <option value="FIXED">المواد غير الاستهلاكية (الثابتة)</option>
              </select>
            </label>
            <label className="form-field" style={{ alignSelf: "end", display: "flex", alignItems: "center", gap: 8 }}>
              <input type="checkbox" checked={isAnnual} onChange={(e) => setIsAnnual(e.target.checked)} />
              <span>جرد سنوي (مرة واحدة في السنة لكل مخزن ولكل نوع)</span>
            </label>
            <div className="form-field" style={{ alignSelf: "end" }}>
              <button className="btn primary" type="submit" disabled={busy}>
                <Icon name="clipboard" /> بدء الجرد
              </button>
            </div>
          </form>
          {errors.length > 0 && (
            <div className="alert" role="alert" style={{ marginTop: 16 }}>
              <Icon name="alert" />
              <ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul>
            </div>
          )}
        </Card>

        <Card
          title={`الجرد السنوي لسنة ${annual.data?.year ?? new Date().getFullYear()}`}
          description="لكل مخزن جردان في السنة: المواد الاستهلاكية وغير الاستهلاكية. الجرد الشامل يغطي الاثنين."
          flush
        >
          {annual.loading && <Loading rows={2} />}
          {annual.error ? <div style={{ padding: 20 }}><ErrorBox error={annual.error} /></div> : null}
          {annual.data && annual.data.warehouses.length === 0 && <Empty icon="warehouse">لا توجد مخازن.</Empty>}
          {annual.data && annual.data.warehouses.length > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr><th>المخزن</th><th>المواد الاستهلاكية</th><th>المواد غير الاستهلاكية</th></tr>
                </thead>
                <tbody>
                  {annual.data.warehouses.map((row) => (
                    <tr key={row.warehouse}>
                      <td>{row.warehouse_name}</td>
                      <td><AnnualCell cell={row.consumable} /></td>
                      <td><AnnualCell cell={row.fixed} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card title="عمليات الجرد" flush>
          {counts.loading && <Loading rows={4} />}
          {counts.error ? <div style={{ padding: 20 }}><ErrorBox error={counts.error} /></div> : null}
          {counts.data && counts.data.count === 0 && <Empty icon="clipboard">لم يُجرَ أي جرد بعد.</Empty>}
          {counts.data && counts.data.count > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>الجرد</th>
                    <th>المخزن</th>
                    <th>التاريخ</th>
                    <th>النوع</th>
                    <th className="num">المواد</th>
                    <th className="num">المعدود</th>
                    <th>التسوية</th>
                    <th>الحالة</th>
                  </tr>
                </thead>
                <tbody>
                  {counts.data.results.map((count) => (
                    <tr key={count.id}>
                      <td><Link href={`/inventory/counts/${count.id}`}>جرد #{count.id}</Link></td>
                      <td>{count.warehouse_name}</td>
                      <td><bdi>{count.date}</bdi></td>
                      <td>
                        {count.scope_display}
                        {count.is_annual && <> <Badge tone="blue">سنوي {count.year}</Badge></>}
                      </td>
                      <td className="num">{qty(count.lines.length)}</td>
                      <td className="num">{qty(count.lines.filter((line) => line.counted_quantity !== null).length)}</td>
                      <td>{count.adjustment_number ? <Link href={`/inventory/documents/${count.adjustment}`}><Code>{count.adjustment_number}</Code></Link> : "—"}</td>
                      <td><Badge tone={count.state === "POSTED" ? "green" : "gold"}>{count.state_display}</Badge></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      </div>
    </>
  );
}
