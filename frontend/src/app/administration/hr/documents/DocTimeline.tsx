"use client";

import {
  BadgeCheck, CheckCircle2, FilePlus2, History, LoaderCircle, Pencil, RefreshCw, Send, ShieldX, Trash2, UserRound, type LucideIcon,
} from "lucide-react";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { documentsApi, type HistoryArea, type HistoryEvent } from "@/lib/hr";
import styles from "./timeline.module.css";

// --- السجل الزمني للملف: كل ما حدث على ملف الموظف — وثائق، شهادات، بيانات، طلبات تعديل — ومن فعله ومتى ---

const T = {
  ar: {
    title: "السجل الزمني للملف", more: "عرض المزيد", by: "بواسطة", reason: "السبب:", self: "بنفسه",
    empty: "لم يحدث شيء على هذا الملف بعد.", emptyHint: "كل رفع أو تعديل أو توثيق أو طلب تعديل يُسجَّل هنا تلقائياً، مع من فعله ومتى.",
    areas: { all: "الكل", documents: "الوثائق", education: "الشهادات", record: "البيانات الشخصية", request: "طلبات التعديل", profile: "التفصيلي" },
    kinds: {
      added: "أُضيفت", updated: "عُدّلت", replaced: "استُبدل ملفها (حُفظت النسخة السابقة)", verified: "وُثّقت", rejected: "رُفضت",
      deleted: "حُذفت", requested: "أُرسل للموافقة", approved: "قُبل",
    },
  },
  en: {
    title: "Record timeline", more: "Show more", by: "by", reason: "Reason:", self: "self",
    empty: "Nothing has happened on this record yet.", emptyHint: "Every upload, edit, verification or change request is logged here automatically.",
    areas: { all: "All", documents: "Documents", education: "Qualifications", record: "Personal data", request: "Change requests", profile: "Details" },
    kinds: {
      added: "Added", updated: "Edited", replaced: "File replaced (previous kept)", verified: "Verified", rejected: "Rejected",
      deleted: "Deleted", requested: "Sent for approval", approved: "Approved",
    },
  },
};

const ICONS: Record<HistoryEvent["kind"], LucideIcon> = {
  added: FilePlus2, updated: Pencil, replaced: RefreshCw, verified: BadgeCheck, rejected: ShieldX, deleted: Trash2, requested: Send, approved: CheckCircle2,
};
const AREAS: ("all" | HistoryArea)[] = ["all", "documents", "education", "record", "request"];

export default function DocTimeline({ userId, locale, refresh }: { userId: number | "me"; locale: Locale; refresh: number }) {
  const text = T[locale];
  const [area, setArea] = useState<"all" | HistoryArea>("all");
  const [rows, setRows] = useState<HistoryEvent[] | null>(null);
  const [limit, setLimit] = useState(8);
  const stamp = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" });

  useEffect(() => {
    let live = true;
    void documentsApi.history(userId, area === "all" ? undefined : area).then((result) => { if (live) setRows(result.ok ? result.data : []); });
    return () => { live = false; };
  }, [userId, refresh, area]);

  return (
    <section className={styles.box} aria-labelledby="doc-timeline-title">
      <header className={styles.head}>
        <h3 id="doc-timeline-title" className={styles.title}><History size={18} aria-hidden /> {text.title}</h3>
        <div className={styles.areas} role="tablist">
          {AREAS.map((key) => (
            <button key={key} type="button" role="tab" aria-selected={area === key} onClick={() => { setRows(null); setLimit(8); setArea(key); }}>
              {text.areas[key]}
            </button>
          ))}
        </div>
      </header>

      {rows === null ? <LoaderCircle size={18} className={styles.spin} aria-hidden /> : rows.length === 0 ? (
        <div className={styles.empty}>
          <span className={styles.emptyIcon} aria-hidden><History size={30} strokeWidth={1.6} /></span>
          <strong>{text.empty}</strong>
          <span>{text.emptyHint}</span>
        </div>
      ) : (
        <>
          <ol className={styles.line}>
            {rows.slice(0, limit).map((row) => {
              const Icon = ICONS[row.kind];
              return (
                <li key={row.id} data-kind={row.kind}>
                  <span className={styles.dot} aria-hidden><Icon size={14} /></span>
                  <div className={styles.event}>
                    <strong>{row.title} — {text.kinds[row.kind]}</strong>
                    <span>
                      {stamp.format(new Date(row.at))}
                      {row.actor ? <> · {text.by} {row.actor.name}{row.self ? <em className={styles.selfTag}><UserRound size={11} aria-hidden /> {text.self}</em> : null}</> : null}
                    </span>
                    <span className={styles.areaTag}>{text.areas[row.area]}</span>
                    {row.reason ? <span className={styles.reason}>{text.reason} {row.reason}</span> : null}
                  </div>
                </li>
              );
            })}
          </ol>
          {rows.length > limit ? <button type="button" className={styles.more} onClick={() => setLimit(limit + 10)}>{text.more}</button> : null}
        </>
      )}
    </section>
  );
}
