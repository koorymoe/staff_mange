"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { use, useEffect, useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, PageHeader } from "@/inventory/components/ui";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { qty, requestTone } from "@/inventory/lib/format";
import type { Item, Page, PurchaseRequest, ReceiptMethod, Supplier } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

function OrderFromRequest({ request }: { request: PurchaseRequest }) {
  const router = useRouter();
  const suppliers = useApi<Page<Supplier>>("inventory/suppliers", { page_size: 100 });
  const methods = useApi<Page<ReceiptMethod>>("inventory/receipt-methods", { active: "true", page_size: 100 });
  const needsItem = request.lines.some((line) => !line.item);
  const items = useApi<Page<Item>>(needsItem ? "inventory/items" : null, { page_size: 100 });
  const [supplier, setSupplier] = useState("");
  const [method, setMethod] = useState("");
  const [prices, setPrices] = useState<Record<number, string>>({});
  const [picked, setPicked] = useState<Record<number, string>>({});
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const purchase = methods.data?.results.find((row) => row.code === "PURCHASE");
    if (purchase && !method) setMethod(String(purchase.id));
  }, [methods.data, method]);

  async function create(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setErrors([]);
    try {
      const result = await apiSend<{ order: number }>("POST", `procurement/requests/${request.id}/order`, {
        supplier: Number(supplier),
        receipt_method: Number(method),
        lines: request.lines.map((line) => ({
          line: line.id,
          unit_price: prices[line.id] ?? "",
          item: line.item ?? (picked[line.id] ? Number(picked[line.id]) : undefined),
        })),
      });
      router.push(`/inventory/procurement/orders/${result.order}`);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body) : [String(error)]);
      setBusy(false);
    }
  }

  return (
    <Card title="تحويل إلى أمر شراء" description="يُنشأ أمر شراء مسودة بهذه المواد، ويُعتمد بعدها من صفحة الأمر كالمعتاد.">
      <form className="stack" onSubmit={create}>
        <div className="form-grid">
          <label className="form-field">
            <span>المورِّد <span className="req">*</span></span>
            <select value={supplier} onChange={(e) => setSupplier(e.target.value)} required>
              <option value="">— اختر —</option>
              {suppliers.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
            </select>
          </label>
          <label className="form-field">
            <span>طريقة الإدخال <span className="req">*</span></span>
            <select value={method} onChange={(e) => setMethod(e.target.value)} required>
              <option value="">— اختر —</option>
              {methods.data?.results.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
            </select>
          </label>
        </div>
        <div className="table-wrap">
          <table>
            <thead><tr><th>المادة</th><th className="num">الكمية</th><th className="num">سعر الوحدة</th></tr></thead>
            <tbody>
              {request.lines.map((line) => (
                <tr key={line.id}>
                  <td>
                    {line.item ? (
                      line.item_name
                    ) : (
                      <div className="stack" style={{ gap: 6 }}>
                        <span>{line.description} <Badge tone="gold">اختر مادتها من الكتالوج</Badge></span>
                        <label className="field">
                          <select value={picked[line.id] ?? ""} onChange={(e) => setPicked({ ...picked, [line.id]: e.target.value })} required aria-label="المادة">
                            <option value="">— اختر المادة —</option>
                            {items.data?.results.map((item) => <option key={item.id} value={item.id}>{item.code} · {item.name_ar}</option>)}
                          </select>
                        </label>
                        <Link className="muted" href="/inventory/items/new" target="_blank">غير موجودة؟ أضفها مادةً جديدة</Link>
                      </div>
                    )}
                  </td>
                  <td className="num">{qty(line.quantity)}</td>
                  <td className="num">
                    <label className="field" style={{ width: 130, marginInlineStart: "auto" }}>
                      <input inputMode="decimal" value={prices[line.id] ?? ""} onChange={(e) => setPrices({ ...prices, [line.id]: e.target.value })} required aria-label="سعر الوحدة" />
                    </label>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {errors.length > 0 && (
          <div className="alert" role="alert">
            <Icon name="alert" />
            <ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul>
          </div>
        )}
        <div>
          <button className="btn primary" type="submit" disabled={busy}><Icon name="cart" /> إنشاء أمر الشراء</button>
        </div>
      </form>
    </Card>
  );
}

function RequestView({ id }: { id: string }) {
  const access = useInventoryAccess();
  const [version, setVersion] = useState(0);
  const data = useApi<PurchaseRequest>(`procurement/requests/${id}`, { v: version || undefined });
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  async function run(path: string, body: object = {}) {
    setBusy(true);
    setErrors([]);
    try {
      await apiSend("POST", `procurement/requests/${id}/${path}`, body);
      setVersion((v) => v + 1);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body) : [String(error)]);
    } finally {
      setBusy(false);
    }
  }

  if (data.loading && !data.data) return <Loading rows={5} />;
  if (data.error) return <ErrorBox error={data.error} />;
  if (!data.data) return null;
  const r = data.data;
  const submitted = r.state === "SUBMITTED";

  const approve = () => run("approve", { note: prompt("ملاحظة (اختياري):") ?? "" });
  const reject = () => {
    const note = prompt("سبب الرفض:");
    if (note !== null) run("reject", { note });
  };
  const withdraw = () => confirm("سحب هذا الطلب؟") && run("withdraw");

  const facts: [string, React.ReactNode][] = [
    ["المخزن", r.warehouse_name],
    ["قدّمه", r.requested_by_name],
    ["تاريخ التقديم", <bdi key="d">{r.created_at.slice(0, 16).replace("T", " ")}</bdi>],
    ["سبب الطلب", r.reason],
  ];
  if (r.reviewed_by) {
    facts.push(["راجعه", r.reviewed_by_name]);
    if (r.review_note) facts.push(["ملاحظة المراجعة", r.review_note]);
  }
  if (r.order) {
    facts.push(["أمر الشراء", <Link key="o" href={`/inventory/procurement/orders/${r.order}`}><Code>{r.order_number ?? `#${r.order}`}</Code></Link>]);
  }

  return (
    <>
      <PageHeader
        title={<>طلب شراء #{r.id} <Badge tone={requestTone(r.state)}>{r.state_display}</Badge></>}
        description="طلب من موظف لمواد غير متوفرة في المخزن"
        actions={
          submitted ? (
            <>
              {can(access, "procurement.review_request") ? (
                <>
                  <button className="btn primary" type="button" onClick={approve} disabled={busy}><Icon name="check" /> موافقة</button>
                  <button className="btn" type="button" onClick={reject} disabled={busy}>رفض</button>
                </>
              ) : null}
              {/* يسحب الطلبَ مقدّمه فقط */}
              {r.requested_by === access.id ? <button className="btn" type="button" onClick={withdraw} disabled={busy}>سحب الطلب</button> : null}
            </>
          ) : undefined
        }
      />
      {errors.length > 0 && (
        <div className="alert" role="alert" style={{ marginBottom: 20 }}>
          <Icon name="alert" />
          <ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul>
        </div>
      )}
      <div className="stack">
        <Card>
          <div className="facts">
            {facts.map(([label, value]) => (
              <div key={label}><span className="label">{label}</span><span className="value">{value}</span></div>
            ))}
          </div>
        </Card>
        <Card title="المواد المطلوبة" flush>
          <div className="table-wrap">
            <table>
              <thead><tr><th>#</th><th>المادة</th><th className="num">الكمية</th></tr></thead>
              <tbody>
                {r.lines.map((line, index) => (
                  <tr key={line.id}>
                    <td className="muted">{index + 1}</td>
                    <td>
                      {line.item ? <Link href={`/inventory/items/${line.item}`}>{line.item_name}</Link> : line.description}
                      {!line.item && <> <Badge tone="gold">غير موجودة في الكتالوج</Badge></>}
                    </td>
                    <td className="num">{qty(line.quantity)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        {r.state === "APPROVED" && <OrderFromRequest request={r} />}
      </div>
    </>
  );
}

export default function RequestPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return <RequestView id={id} />;
}
