"use client";

import {
  ArrowDown, ArrowLeft, ArrowLeftRight, ArrowUp, ArrowUpFromLine, Boxes, ClipboardCheck, Clock3, Layers, LoaderCircle, Package, Printer,
  ShieldCheck, Undo2, Zap, type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { api } from "@/lib/api";
import { fetchCurrentUser } from "@/lib/auth";
import styles from "./custody.module.css";

type Held = { item: number; code: string; name: string; quantity: string };
type Move = {
  id: number; date: string; document_number: string; doc_type_label: string; warehouse: string;
  code: string; name: string; quantity: string; is_damaged: boolean;
};
type Mine = { items: Held[]; history: Move[] };

const qty = (value: string | number) => String(Math.abs(Number(value)));
const SLICES = ["var(--brand-from)", "#8cc79b", "#c9a44e", "#d9d9d9"];

// ذمتي: ما في ذمة الموظف من مواد المخزن وآخر حركاتها. يراها دائمًا ولو لم يملك صلاحية مخزن؛
// والإجراءات (صرف، تحويل، إعادة) تظهر فقط لمن يملك إنشاء مستندات المخزن.
export default function CustodyPanel({ locale }: { locale: Locale }) {
  const ar = locale === "ar";
  const [state, setState] = useState<{ status: "loading" } | { status: "error" } | { status: "ready"; data: Mine }>({ status: "loading" });
  const [canMove, setCanMove] = useState(false);
  const [all, setAll] = useState(false);

  useEffect(() => {
    let live = true;
    api.get<Mine>("/api/inventory/custody/mine").then((result) => {
      if (live) setState(result.ok ? { status: "ready", data: result.data } : { status: "error" });
    });
    void fetchCurrentUser().then((result) => {
      if (live && result.status === "ok") setCanMove(result.user.is_superuser === true || (result.user.permissions ?? []).includes("inventory.create_document"));
    });
    return () => { live = false; };
  }, []);

  if (state.status === "loading") return <p className={styles.note}><LoaderCircle size={16} className={styles.spin} aria-hidden /> {ar ? "جارٍ التحميل…" : "Loading…"}</p>;
  if (state.status === "error") return <p className={styles.note}>{ar ? "تعذّر جلب الذمة." : "Could not load your custody."}</p>;
  const { items, history } = state.data;

  const year = String(new Date().getFullYear());
  const returned = history.filter((move) => Number(move.quantity) < 0).reduce((sum, move) => sum + Math.abs(Number(move.quantity)), 0);
  const total = items.reduce((sum, row) => sum + Number(row.quantity), 0);
  const stats: { icon: LucideIcon; value: number; label: string; note: string; tone: string }[] = [
    { icon: ShieldCheck, value: returned, label: ar ? "مواد مُعادة" : "Returned", note: ar ? "إلى المخزن" : "To the warehouse", tone: "green" },
    { icon: Package, value: items.length, label: ar ? "مواد في الذمة" : "Items held", note: ar ? "حالياً" : "Now", tone: "blue" },
    { icon: ClipboardCheck, value: total, label: ar ? "إجمالي الكمية" : "Total quantity", note: ar ? "مادة" : "Units", tone: "gold" },
    { icon: ArrowLeftRight, value: history.filter((move) => String(move.date).startsWith(year)).length, label: ar ? "حركات مسجّلة" : "Movements", note: ar ? "هذا العام" : "This year", tone: "mint" },
  ];

  // التوزيع حسب المادة (لا تصنيف للمواد في بيانات الذمة): أكبر ثلاث، والباقي «أخرى»
  const sorted = [...items].sort((a, b) => Number(b.quantity) - Number(a.quantity));
  const slices = [...sorted.slice(0, 3).map((row) => ({ label: row.name, value: Number(row.quantity) })),
    ...(sorted.length > 3 ? [{ label: ar ? "أخرى" : "Other", value: sorted.slice(3).reduce((sum, row) => sum + Number(row.quantity), 0) }] : [])];
  let start = 0;
  const donut = slices.map((slice, index) => {
    const end = start + (total ? (slice.value / total) * 360 : 0);
    const part = `${SLICES[index]} ${start}deg ${end}deg`;
    start = end;
    return part;
  }).join(", ");

  const moves = all ? history : history.slice(0, 5);
  const actions: { href?: string; icon: LucideIcon; label: string; primary?: boolean }[] = [
    ...(canMove ? [
      { href: "/inventory/documents/issue", icon: ArrowUpFromLine, label: ar ? "صرف مادة (سند إخراج)" : "Issue goods", primary: true },
      { href: "/inventory/documents/custody-transfer", icon: ArrowLeftRight, label: ar ? "تحويل ذمة" : "Custody transfer" },
      { href: "/inventory/documents/return", icon: Undo2, label: ar ? "إعادة للمخزن" : "Return to stock" },
    ] : []),
    { icon: Printer, label: ar ? "طباعة كشف الذمة" : "Print custody statement" },
  ];

  return (
    <div className={styles.panel}>
      <div className={styles.stats}>
        {stats.map(({ icon: Icon, value, label, note, tone }) => (
          <div key={label} className={styles.stat} data-tone={tone}>
            <span aria-hidden><Icon size={28} /></span>
            <div><strong>{value}</strong><b>{label}</b><small>{note}</small></div>
          </div>
        ))}
      </div>

      <div className={styles.row}>
        <section className={styles.card}>
          <h3 className={styles.title}><Layers size={22} aria-hidden /> {ar ? "توزيع المواد في الذمة" : "Items in custody"}</h3>
          {items.length === 0 ? <p className={styles.note}>{ar ? "لا توجد مواد في ذمتك." : "Nothing is in your custody."}</p> : (
            <div className={styles.split}>
              <ul className={styles.legend}>
                {slices.map((slice, index) => (
                  <li key={slice.label}><i style={{ background: SLICES[index] }} aria-hidden /> <span>{slice.label}</span> <b>{slice.value}</b></li>
                ))}
              </ul>
              <div className={styles.donut} style={{ background: `conic-gradient(${donut})` }} role="img" aria-label={slices.map((slice) => `${slice.label}: ${slice.value}`).join("، ")}>
                <span><strong>{items.length}</strong><small>{ar ? "مواد في الذمة" : "items held"}</small></span>
              </div>
            </div>
          )}
        </section>

        <section className={styles.card}>
          <header className={styles.cardHead}>
            <h3 className={styles.title}><Clock3 size={22} aria-hidden /> {ar ? "آخر الحركات على الذمة" : "Latest movements"}</h3>
            {history.length > 5 ? <button type="button" className={styles.link} onClick={() => setAll(!all)}>{all ? (ar ? "الأحدث فقط" : "Latest only") : (ar ? "عرض الكل" : "Show all")} <ArrowLeft size={15} aria-hidden /></button> : null}
          </header>
          {history.length === 0 ? <p className={styles.note}>{ar ? "لا حركات بعد." : "No movements yet."}</p> : (
            <table className={styles.table}>
              <thead><tr><th>#</th><th>{ar ? "المادة" : "Item"}</th><th>{ar ? "نوع الحركة" : "Type"}</th><th className={styles.num}>{ar ? "الكمية" : "Qty"}</th><th>{ar ? "التاريخ" : "Date"}</th></tr></thead>
              <tbody>
                {moves.map((move, index) => {
                  const out = Number(move.quantity) < 0;
                  return (
                    <tr key={move.id}>
                      <td className={styles.muted}>{index + 1}</td>
                      <td>{move.name}{move.is_damaged ? (ar ? " (تالف)" : " (damaged)") : ""}</td>
                      <td><span className={styles.kind} data-out={out || undefined} title={`${move.document_number} · ${move.warehouse}`}>
                        {out ? <ArrowUp size={14} aria-hidden /> : <ArrowDown size={14} aria-hidden />} {move.doc_type_label}</span></td>
                      <td className={styles.num}>{qty(move.quantity)}</td>
                      <td><bdi>{move.date}</bdi></td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </section>

        <section className={styles.card}>
          <h3 className={styles.title}><Zap size={22} aria-hidden /> {ar ? "إجراءات سريعة" : "Quick actions"}</h3>
          <div className={styles.actions}>
            {actions.map(({ href, icon: Icon, label, primary }) => href ? (
              <Link key={label} href={href} data-primary={primary || undefined}><Icon size={20} aria-hidden /> {label}</Link>
            ) : (
              <button key={label} type="button" onClick={() => window.print()}><Icon size={20} aria-hidden /> {label}</button>
            ))}
          </div>
          {items.length ? (
            <details className={styles.heldList}>
              <summary><Boxes size={16} aria-hidden /> {ar ? `كل المواد في ذمتي (${items.length})` : `All items held (${items.length})`}</summary>
              <ul>{items.map((row) => <li key={row.item}><bdi>{row.code}</bdi> {row.name} <b>{qty(row.quantity)}</b></li>)}</ul>
            </details>
          ) : null}
        </section>
      </div>
    </div>
  );
}
