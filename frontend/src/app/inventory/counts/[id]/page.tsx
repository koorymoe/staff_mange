"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import { can } from "@/inventory/lib/access";
import { useInventoryAccess } from "@/app/inventory/locale";
import Link from "next/link";
import { use, useEffect, useState } from "react";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader } from "@/inventory/components/ui";
import { ApiWriteError, apiSend, errorLines } from "@/inventory/lib/api";
import { qty } from "@/inventory/lib/format";
import type { StockCount } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";

export default function CountPage({ params }: { params: Promise<{ id: string }> }) {
  const access = useInventoryAccess();
  const { id } = use(params);
  const [version, setVersion] = useState(0);
  const count = useApi<StockCount>(`inventory/counts/${id}`, { v: version || undefined });
  const [typed, setTyped] = useState<Record<number, string>>({});
  const [errors, setErrors] = useState<string[]>([]);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  // Start from what is already recorded, so saving twice does not lose earlier counts.
  useEffect(() => {
    if (!count.data) return;
    setTyped(Object.fromEntries(count.data.lines.map((line) => [line.item, line.counted_quantity ?? ""])));
  }, [count.data]);

  if (count.loading && !count.data) return <Loading rows={6} />;
  if (count.error || !count.data) return <ErrorBox error={count.error} />;
  const c = count.data;
  const posted = c.state === "POSTED";
  const missing = c.lines.filter((line) => !String(typed[line.item] ?? "").trim()).length;

  async function run(step: () => Promise<unknown>, done: string) {
    setBusy(true);
    setErrors([]);
    setNotice("");
    try {
      await step();
      setNotice(done);
      setVersion((value) => value + 1);
    } catch (error) {
      setErrors(error instanceof ApiWriteError ? errorLines(error.body, { counts: "العدد" }) : [String(error)]);
    } finally {
      setBusy(false);
    }
  }

  const save = () =>
    run(
      () =>
        apiSend("POST", `inventory/counts/${id}/counts`, {
          counts: Object.entries(typed)
            .filter(([, value]) => String(value).trim() !== "")
            .map(([item, value]) => ({ item: Number(item), counted_quantity: String(value).trim() })),
        }),
      "حُفظ العدد.",
    );
  const post = () => {
    if (!confirm("ترحيل الجرد؟ يُنشأ مستند تسوية معتمد بالفروقات، ولا يمكن تعديل الجرد بعده.")) return;
    run(() => apiSend("POST", `inventory/counts/${id}/post`), "رُحّل الجرد.");
  };

  return (
    <>
      <Link className="back" href="/inventory/counts">
        <Icon name="chevron" size={16} /> الجرد
      </Link>
      <PageHeader
        title={
          <>
            جرد {c.warehouse_name} · <bdi>{c.date}</bdi> · {c.scope_display} {c.is_annual && <Badge tone="blue">سنوي {c.year}</Badge>} <Badge tone={posted ? "green" : "gold"}>{c.state_display}</Badge>
          </>
        }
        description={
          posted
            ? c.adjustment_number
              ? <>رُحّل بمستند التسوية <Link href={`/inventory/documents/${c.adjustment}`}><Code>{c.adjustment_number}</Code></Link>.</>
              : "رُحّل دون فروقات."
            : "أدخل الكمية الفعلية لكل مادة واحفظ، ثم رحّل الجرد عند اكتماله."
        }
        actions={
          !posted && can(access, "inventory.count_stock") && (
            <>
              <button className="btn" type="button" onClick={save} disabled={busy}>حفظ العدد</button>
              <button className="btn primary" type="button" onClick={post} disabled={busy || missing > 0} title={missing ? `باقي ${missing} مادة دون عدد` : undefined}>
                <Icon name="check" /> ترحيل
              </button>
            </>
          )
        }
      />
      {notice && <div className="notice" role="status"><Icon name="check" /> {notice}</div>}
      {errors.length > 0 && (
        <div className="alert" role="alert" style={{ marginBottom: 20 }}>
          <Icon name="alert" />
          <div>
            <b>رُفض الطلب:</b>
            <ul className="error-list">{errors.map((line) => <li key={line}>{line}</li>)}</ul>
          </div>
        </div>
      )}
      <Card flush title="المواد" description={posted ? undefined : missing ? `باقي ${missing} مادة دون عدد.` : "عُدّت كل المواد."}>
        {c.lines.length === 0 && <Empty icon="clipboard">لا توجد مواد في هذا المخزن.</Empty>}
        {c.lines.length > 0 && (
          <div className="table-wrap">
            <table className="lines">
              <thead>
                <tr>
                  <th>المادة</th>
                  <th className="num">الرصيد في النظام</th>
                  <th className="num">العدد الفعلي</th>
                  <th className="num">الفرق</th>
                </tr>
              </thead>
              <tbody>
                {c.lines.map((line) => {
                  const value = typed[line.item] ?? "";
                  const diff = String(value).trim() === "" ? null : Number(value) - Number(line.system_quantity);
                  return (
                    <tr key={line.id}>
                      <td><Link href={`/inventory/items/${line.item}`}>{line.item_name}</Link></td>
                      <td className="num">{qty(line.system_quantity)}</td>
                      <td className="num">
                        {posted ? qty(line.counted_quantity) : (
                          <input
                            inputMode="decimal"
                            value={value}
                            onChange={(e) => setTyped({ ...typed, [line.item]: e.target.value })}
                            aria-label={`العدد الفعلي لـ ${line.item_name}`}
                          />
                        )}
                      </td>
                      <td className="num">
                        {diff === null || Number.isNaN(diff) ? "—" : diff === 0 ? <Badge tone="green">مطابق</Badge> : (
                          <Badge tone={diff < 0 ? "red" : "blue"}><bdi dir="ltr">{diff > 0 ? "+" : ""}{qty(diff)}</bdi></Badge>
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
    </>
  );
}
