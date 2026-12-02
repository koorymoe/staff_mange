"use client";

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import { useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Empty, PageHeader } from "@/inventory/components/ui";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import type { Page, PeriodClose, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { StatCards } from "@/inventory/components/StatCards";

const yesterday = () => new Date(Date.now() - 86400000).toISOString().slice(0, 10);
const LABELS = { warehouse: "المخزن", closed_until: "مغلق لغاية", reason: "السبب" };

export default function PeriodsPage() {
  const access = useInventoryAccess();
  const [version, setVersion] = useState(0);
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const periods = useApi<Page<PeriodClose>>("inventory/periods", { v: version || undefined });
  const [form, setForm] = useState({ warehouse: "", closed_until: yesterday(), notes: "" });
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  async function run(step: () => Promise<unknown>) {
    setBusy(true);
    setErrors([]);
    try {
      await step();
      setVersion((value) => value + 1);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, LABELS) : [String(error)]);
    } finally {
      setBusy(false);
    }
  }

  const close = (event: React.FormEvent) => {
    event.preventDefault();
    if (!confirm(`إغلاق الفترة لغاية ${form.closed_until}؟ لن يُسجَّل بعدها أي مستند بتاريخ سابق.`)) return;
    run(() => apiSend("POST", "inventory/periods", { ...form, warehouse: Number(form.warehouse) }));
  };
  const reopen = (warehouse: number) => {
    const reason = prompt("سبب فتح الفترة:");
    if (reason === null) return;
    run(() => apiSend("POST", "inventory/periods/reopen", { warehouse, reason }));
  };

  // Only the latest open close of each warehouse can be reopened.
  const latest = new Map<number, number>();
  for (const row of periods.data?.results ?? []) {
    if (!row.reopened_at && !latest.has(row.warehouse)) latest.set(row.warehouse, row.id);
  }

  return (
    <>
      <PageHeader title="إغلاق الفترات" description="بعد الإغلاق لا يُسجَّل أي مستند بتاريخ يقع ضمن الفترة المغلقة" />
      <StatCards path="inventory/periods" version={version} />
      <div className="stack">
        {can(access, "inventory.close_period") ? (
        <Card title="إغلاق فترة">
          <form className="form-grid" onSubmit={close}>
            <label className="form-field">
              <span>المخزن</span>
              <select value={form.warehouse} onChange={(e) => setForm({ ...form, warehouse: e.target.value })} required>
                <option value="">— اختر —</option>
                {warehouses.data?.results.map((row) => (
                  <option key={row.id} value={row.id}>{row.name_ar}</option>
                ))}
              </select>
            </label>
            <label className="form-field">
              <span>مغلق لغاية</span>
              <input type="date" value={form.closed_until} onChange={(e) => setForm({ ...form, closed_until: e.target.value })} required />
            </label>
            <label className="form-field">
              <span>ملاحظات</span>
              <input value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} />
            </label>
            <div className="form-field" style={{ alignSelf: "end" }}>
              <button className="btn primary" type="submit" disabled={busy}>
                <Icon name="lock" /> إغلاق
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
        ) : null}

        <Card title="سجل الإغلاق" flush>
          {periods.loading && !periods.data && <Loading rows={4} />}
          {periods.error ? <div style={{ padding: 20 }}><ErrorBox error={periods.error} /></div> : null}
          {periods.data && periods.data.count === 0 && <Empty icon="lock">لم تُغلق أي فترة بعد.</Empty>}
          {periods.data && periods.data.count > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>المخزن</th>
                    <th>مغلق لغاية</th>
                    <th>ملاحظات</th>
                    <th>تاريخ الإغلاق</th>
                    <th>الحالة</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {periods.data.results.map((row) => (
                    <tr key={row.id}>
                      <td>{row.warehouse_name}</td>
                      <td><bdi>{row.closed_until}</bdi></td>
                      <td>{row.notes || "—"}</td>
                      <td><bdi>{row.created_at.slice(0, 10)}</bdi></td>
                      <td>
                        {row.reopened_at ? (
                          <span title={row.reopen_reason}><Badge tone="gray">فُتحت: {row.reopen_reason}</Badge></span>
                        ) : (
                          <Badge tone="green">مغلقة</Badge>
                        )}
                      </td>
                      <td>
                        {latest.get(row.warehouse) === row.id && can(access, "inventory.reopen_period") && (
                          <button className="btn small" type="button" onClick={() => reopen(row.warehouse)} disabled={busy}>
                            فتح
                          </button>
                        )}
                      </td>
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
