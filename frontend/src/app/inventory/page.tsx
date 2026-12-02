"use client";

import { ArrowDownToLine, ArrowLeftRight, ArrowUpFromLine, ClipboardCheck, ListChecks, ShoppingCart, Undo2, Zap } from "lucide-react";
import Link from "next/link";

import shell from "@/app/home.module.css";
import dash from "./dashboard.module.css";

import { Icon } from "@/inventory/components/Icon";
import { ErrorBox, Loading } from "@/inventory/components/Status";
import { Badge, Card, Code, Empty, PageHeader, Stat } from "@/inventory/components/ui";
import { docTone, qty } from "@/inventory/lib/format";
import type { Category, ExpiringLot, Item, Page, ReorderRow, StockDocument, Warehouse } from "@/inventory/lib/types";
import { useApi } from "@/inventory/lib/useApi";
import { fetchCurrentUser } from "@/lib/auth";
import { hasPermission, permissionsOf, type Permissions } from "@/lib/permissions";
import { useEffect, useState } from "react";

// الخدمات السريعة بشكل الصفحة الرئيسية للأسباط: لوحة جانبية بمربعات.
// كل خدمة تظهر لمن يملك صلاحيتها فقط (code)؛ الخادم يرفض على كل حال، لكن الزر بلا صلاحية يربك المستخدم.
const QUICK = [
  { href: "/inventory/documents/receipt", label: "سند إدخال جديد", icon: ArrowDownToLine, code: "inventory.create_document" },
  { href: "/inventory/documents/issue", label: "سند إخراج / تسليم ذمة", icon: ArrowUpFromLine, code: "inventory.create_document" },
  { href: "/inventory/documents/custody-transfer", label: "تحويل ذمة", icon: ArrowLeftRight, code: "inventory.create_document" },
  { href: "/inventory/documents/return", label: "إعادة للمخزن", icon: Undo2, code: "inventory.create_document" },
  { href: "/inventory/procurement/requests/new", label: "طلب شراء", icon: ListChecks, code: "procurement.request_purchase" },
  { href: "/inventory/procurement/orders", label: "أمر شراء", icon: ShoppingCart, code: "procurement.view_order" },
  { href: "/inventory/counts", label: "جرد جديد", icon: ClipboardCheck, code: "inventory.count_stock" },
] as const;

export default function Dashboard() {
  const items = useApi<Page<Item>>("inventory/items", { page_size: 1 });
  const categories = useApi<Page<Category>>("inventory/categories", { page_size: 1 });
  const warehouses = useApi<Page<Warehouse>>("inventory/warehouses", { page_size: 1 });
  const reorder = useApi<{ items: ReorderRow[] }>("inventory/items/reorder");
  const expiring = useApi<{ lots: ExpiringLot[] }>("inventory/batches/expiring", { days: 30 });
  const documents = useApi<Page<StockDocument>>("inventory/documents", { page_size: 6 });

  // صلاحيات المستخدم لإظهار الخدمات المسموحة فقط؛ إلى أن تصل لا يظهر أي زر.
  const [access, setAccess] = useState<{ permissions: Permissions; superuser: boolean } | null>(null);
  useEffect(() => {
    let alive = true;
    fetchCurrentUser().then((result) => {
      if (alive && result.status === "ok") {
        setAccess({ permissions: permissionsOf(result.user), superuser: result.user.is_superuser === true });
      }
    });
    return () => {
      alive = false;
    };
  }, []);
  const quick = QUICK.filter(({ code }) => access && (access.superuser || hasPermission(access.permissions, code)));

  // One sign-in error is enough: every card would say the same thing.
  const blocking = items.error;

  return (
    <>
      <PageHeader title="لوحة التحكم" description="نظرة سريعة على المخزن، وأهم ما يحتاج إلى متابعتك اليوم" />
      {blocking ? (
        <ErrorBox error={blocking} />
      ) : (
        <div className="stack">
          <div className="stats">
            <Stat label="أصناف المواد" icon="box" value={items.data ? qty(items.data.count) : "…"} href="/inventory/items" />
            <Stat label="الفئات" icon="grid" tone="blue" value={categories.data ? qty(categories.data.count) : "…"} href="/inventory/categories" />
            <Stat label="المخازن" icon="warehouse" tone="gold" value={warehouses.data ? qty(warehouses.data.count) : "…"} href="/inventory/settings/warehouses" />
            <Stat
              label="تنبيهات النفاد"
              icon="bell"
              tone={reorder.data?.items.length ? "red" : "green"}
              value={reorder.data ? qty(reorder.data.items.length) : "…"}
              href="/inventory/reports/reorder"
            />
          </div>

          <div className={dash.layout}>
            <aside className={dash.side}>
              <section className={`${shell.panel} ${shell.quickPanel}`} aria-labelledby="inventory-quick-title">
                <header className={shell.panelHeader}>
                  <h2 id="inventory-quick-title" className={shell.panelTitle}>
                    <Zap className={shell.goldIcon} size={20} strokeWidth={1.8} aria-hidden />
                    الخدمات السريعة
                  </h2>
                </header>
                <ul className={shell.serviceGrid}>
                  {quick.map(({ href, label, icon: QuickIcon }) => (
                    <li key={href}>
                      <Link href={href} className={shell.serviceTile}>
                        <QuickIcon size={20} strokeWidth={1.8} aria-hidden />
                        <span>{label}</span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            </aside>

            <div className={dash.main}>
            <Card
              title="أحدث المستندات"
              description="آخر حركات الإدخال والإخراج والتحويل"
              actions={<Link className="btn small" href="/inventory/documents">الكل</Link>}
              flush
            >
              {documents.loading && <Loading />}
              {documents.error ? <ErrorBox error={documents.error} /> : null}
              {documents.data && documents.data.results.length === 0 && (
                <Empty icon="file">لا توجد مستندات بعد. ابدأ بسند إدخال.</Empty>
              )}
              {documents.data && documents.data.results.length > 0 && (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>الرقم</th>
                        <th>النوع</th>
                        <th>التاريخ</th>
                        <th>المخزن</th>
                        <th className="num">الأسطر</th>
                        <th>الحالة</th>
                      </tr>
                    </thead>
                    <tbody>
                      {documents.data.results.map((document) => (
                        <tr key={document.id}>
                          <td>{document.number ? <Code>{document.number}</Code> : <span className="muted">مسودة</span>}</td>
                          <td>{document.doc_type_display}</td>
                          <td><Code>{document.date}</Code></td>
                          <td>{document.warehouse_name}</td>
                          <td className="num">{document.lines.length}</td>
                          <td><Badge tone={docTone(document.state)}>{document.state_display}</Badge></td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>

            <div className={dash.pair}>
              <Card title="تنبيهات النفاد" description="مواد بلغت حد إعادة الطلب" flush>
                {reorder.loading && <Loading rows={2} />}
                {reorder.data && reorder.data.items.length === 0 && <Empty icon="check">كل المواد فوق حد الطلب.</Empty>}
                {reorder.data && reorder.data.items.length > 0 && (
                  <div className="list">
                    {reorder.data.items.slice(0, 5).map((row) => (
                      <Link className="list-row" key={row.item} href={`/inventory/items/${row.item}`}>
                        <span className="stat-icon red" style={{ margin: 0, width: 30, height: 30 }}>
                          <Icon name="alert" size={16} />
                        </span>
                        <span className="grow">
                          <span className="title">{row.name}</span>
                          <span className="sub" style={{ display: "block" }}>
                            الموجود {qty(row.stock)} · الحد {qty(row.reorder_level)}
                          </span>
                        </span>
                        <Badge tone="gold">اطلب {qty(row.suggested_order)}</Badge>
                      </Link>
                    ))}
                  </div>
                )}
              </Card>

              <Card title="قرب الانتهاء" description="دفعات تنتهي خلال 30 يوم" flush>
                {expiring.loading && <Loading rows={2} />}
                {expiring.data && expiring.data.lots.length === 0 && <Empty icon="clock">لا توجد دفعات قريبة الانتهاء.</Empty>}
                {expiring.data && expiring.data.lots.length > 0 && (
                  <div className="list">
                    {expiring.data.lots.slice(0, 5).map((lot) => (
                      <div className="list-row" key={`${lot.batch}-${lot.expiry_date}`}>
                        <span className="grow">
                          <span className="title">{lot.item_name}</span>
                          <span className="sub" style={{ display: "block" }}>
                            دفعة <Code>{lot.batch_number}</Code> · {qty(lot.quantity)}
                          </span>
                        </span>
                        <Badge tone={lot.expired ? "red" : "gold"}>{lot.expired ? "منتهية" : <Code>{lot.expiry_date}</Code>}</Badge>
                      </div>
                    ))}
                  </div>
                )}
              </Card>
            </div>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
