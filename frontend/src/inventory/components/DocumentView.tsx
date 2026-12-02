"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { useInventoryAccess } from "@/app/inventory/locale";
import { can, canEditDraft } from "@/inventory/lib/access";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { FIELD_LABELS, kindByType } from "@/inventory/lib/documents";
import { docTone, money, qty } from "@/inventory/lib/format";
import type { Page, Person, StockDocument, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

import { Attachments } from "./Attachments";
import { Icon } from "./Icon";
import { ErrorBox, Loading } from "./Status";
import { Badge, Card, Code, PageHeader } from "./ui";

export function DocumentView({ id }: { id: string }) {
  const router = useRouter();
  const access = useInventoryAccess();
  const [version, setVersion] = useState(0);
  const doc = useApi<StockDocument>(`inventory/documents/${id}`, { v: version || undefined });
  const people = useApi<Page<Person>>("inventory/people", { page_size: 100 });
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 100 });
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  if (doc.loading && !doc.data) return <Loading rows={6} />;
  if (doc.error || !doc.data) return <ErrorBox error={doc.error} />;
  const d = doc.data;
  const kind = kindByType(d.doc_type);
  const name = (personId?: number | null) =>
    personId ? people.data?.results.find((person) => person.id === personId)?.name ?? `#${personId}` : "—";
  const hasCost = d.lines.some((line) => Number(line.unit_cost) > 0);
  const total = d.lines.reduce((sum, line) => sum + Number(line.quantity) * Number(line.unit_cost), 0);
  const hasHolder = d.lines.some((line) => line.holder);
  const hasLocation = d.lines.some((line) => line.location);
  const hasToHolder = d.lines.some((line) => line.to_holder);
  const hasCondition = d.lines.some((line) => line.condition === "DAMAGED");

  async function run(step: () => Promise<unknown>, after?: () => void) {
    setErrors([]);
    setBusy(true);
    try {
      await step();
      if (after) after();
      else setVersion((value) => value + 1);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, FIELD_LABELS) : [String(error)]);
    } finally {
      setBusy(false);
    }
  }

  const approve = () => run(() => apiSend("POST", `inventory/documents/${id}/approve`));
  const submit = () => run(() => apiSend("POST", `inventory/documents/${id}/submit`));
  const flow = d.approval;
  const remove = () => {
    if (!confirm("حذف هذه المسودة نهائيًا؟")) return;
    run(() => apiSend("DELETE", `inventory/documents/${id}`), () => router.push("/inventory/documents"));
  };
  const cancel = () => {
    const reason = prompt("سبب الإلغاء (يُكتب على المستند العكسي):");
    if (reason === null) return;
    run(
      () => apiSend<StockDocument>("POST", `inventory/documents/${id}/cancel`, { reason }),
      () => setVersion((value) => value + 1),
    );
  };

  const facts: [string, React.ReactNode][] = [
    ["النوع", d.doc_type_display],
    ["الرقم", d.number ? <Code key="n">{d.number}</Code> : "يُعطى عند الاعتماد"],
    ["التاريخ", <bdi key="d">{d.date}</bdi>],
    ["المخزن", d.warehouse_name],
  ];
  if (d.to_warehouse) {
    facts.push(["إلى مخزن", warehouses.data?.results.find((row) => row.id === d.to_warehouse)?.name_ar ?? `#${d.to_warehouse}`]);
  }
  if (d.reference_number) facts.push(["رقم الفاتورة / الكتاب", <Code key="r">{d.reference_number}</Code>]);
  if (d.source) facts.push(["صادر من", d.source]);
  if (d.reversal_of) facts.push(["عكس للمستند", <Link key="o" href={`/inventory/documents/${d.reversal_of}`}>#{d.reversal_of}</Link>]);
  if (d.approved_at) facts.push(["تاريخ الاعتماد", <bdi key="a">{d.approved_at.slice(0, 16).replace("T", " ")}</bdi>]);
  if (d.notes) facts.push(["ملاحظات", d.notes]);

  return (
    <>
      <Link className="back" href="/inventory/documents">
        <Icon name="chevron" size={16} /> سجل المستندات
      </Link>
      <PageHeader
        title={
          <>
            {d.doc_type_display} {d.number && <Code>{d.number}</Code>} <Badge tone={docTone(d.state)}>{d.state_display}</Badge>
          </>
        }
        actions={
          <>
            {/* التعديل والحذف لكاتب المسودة وحده؛ المعتمِد يعتمد أو يعيد فقط. */}
            {canEditDraft(d, access) && kind && (
              <>
                <Link className="btn" href={`/inventory/documents/${kind.slug}?edit=${d.id}`}>تعديل</Link>
                <button className="btn" type="button" onClick={remove} disabled={busy}>
                  <Icon name="trash" /> حذف
                </button>
              </>
            )}
            {d.state === "DRAFT" && !flow?.has_workflow && can(access, "inventory.approve_document") && (
              <button className="btn primary" type="button" onClick={approve} disabled={busy}>
                <Icon name="check" /> اعتماد
              </button>
            )}
            {((d.state === "DRAFT" && flow?.has_workflow && d.created_by === access.id) || flow?.can_resubmit) && (
              <button className="btn primary" type="button" onClick={submit} disabled={busy}>
                <Icon name="out" /> {flow?.can_resubmit ? "إعادة الإرسال للموافقة" : "إرسال للموافقة"}
              </button>
            )}
            {d.state === "APPROVED" && !d.source && d.doc_type !== "ADJUSTMENT" && can(access, "inventory.cancel_document") && (
              <button className="btn" type="button" onClick={cancel} disabled={busy}>
                <Icon name="undo" /> إلغاء بمستند عكسي
              </button>
            )}
            <button className="btn" type="button" onClick={() => window.print()}>
              <Icon name="printer" /> طباعة
            </button>
          </>
        }
      />

      {d.state === "SUBMITTED" && flow?.waiting && flow.waiting.length > 0 && (
        <div className="alert info" role="status" style={{ marginBottom: 20 }}>
          <Icon name="clock" />
          <div>
            <b>بانتظار الموافقة:</b> {flow.waiting.map((row) => row.step).join("، ")}
            {flow.waiting.some((row) => row.status === "BLOCKED") ? " — المقعد شاغر، راجع مسار العمل." : null}
            {" "}<Link href="/assignments/workflow">معاملات تنتظرني</Link>
          </div>
        </div>
      )}

      {errors.length > 0 && (
        <div className="alert" role="alert" style={{ marginBottom: 20 }}>
          <Icon name="alert" />
          <div>
            <b>رُفض الطلب:</b>
            <ul className="error-list">
              {errors.map((line) => (
                <li key={line}>{line}</li>
              ))}
            </ul>
          </div>
        </div>
      )}

      <div className="stack">
        <Card>
          <div className="facts">
            {facts.map(([label, value]) => (
              <div key={label}>
                <span className="label">{label}</span>
                <span className="value">{value}</span>
              </div>
            ))}
          </div>
        </Card>
        <Card title="المواد" flush>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>#</th>
                  <th>المادة</th>
                  <th className="num">الكمية</th>
                  {hasLocation && <th>الموقع</th>}
                  {hasHolder && <th>الموظف</th>}
                  {hasToHolder && <th>إلى الموظف</th>}
                  {hasCondition && <th>الحالة</th>}
                  {hasCost && <th className="num">سعر الوحدة</th>}
                  {hasCost && <th className="num">المبلغ</th>}
                </tr>
              </thead>
              <tbody>
                {d.lines.map((line, index) => (
                  <tr key={line.id ?? index}>
                    <td className="muted">{index + 1}</td>
                    <td><Link href={`/inventory/items/${line.item}`}>{line.item_name}</Link></td>
                    <td className="num">{qty(line.quantity)}</td>
                    {hasLocation && <td>{line.location_name ?? "—"}</td>}
                    {hasHolder && <td>{name(line.holder)}</td>}
                    {hasToHolder && <td>{name(line.to_holder)}</td>}
                    {hasCondition && (
                      <td>{line.condition === "DAMAGED" ? <Badge tone="red">تالفة</Badge> : <Badge tone="green">سليمة</Badge>}</td>
                    )}
                    {hasCost && <td className="num">{money(line.unit_cost)}</td>}
                    {hasCost && <td className="num">{money(Number(line.quantity) * Number(line.unit_cost))}</td>}
                  </tr>
                ))}
              </tbody>
              {hasCost && (
                <tfoot>
                  <tr>
                    <td colSpan={2 + 1 + (hasHolder ? 1 : 0) + (hasToHolder ? 1 : 0) + (hasCondition ? 1 : 0) + 1}>المجموع</td>
                    <td className="num"><b>{money(total)}</b></td>
                  </tr>
                </tfoot>
              )}
            </table>
          </div>
        </Card>
        <Attachments documentId={d.id} state={d.state} scanName={d.number ?? `draft-${d.id}`} />
      </div>
    </>
  );
}
