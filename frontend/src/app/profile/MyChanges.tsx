"use client";

import { CircleCheck, CircleX, Clock3, History } from "lucide-react";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { hrApi, type ChangeStatus, type MyChanges as Data } from "@/lib/hr";
import styles from "./my-changes.module.css";

// --- طلبات تعديل ملفي: كل طلب وحالته (جاري المصادقة / معتمد / مرفوض وسببه)، والقديم مقابل الجديد ---

const TEXT = {
  ar: {
    title: "طلبات تعديل ملفي", loading: "جارٍ التحميل…", failed: "تعذّر تحميل الطلبات.",
    empty: "لا توجد طلبات تعديل على ملفك.", hint: "التعديل الذي يحتاج موافقة الموارد البشرية يظهر هنا حتى تُقرّه أو ترفضه. المرفوض لا يغيّر شيئاً في ملفك.",
    status: { PENDING: "جاري المصادقة", APPROVED: "معتمد", REJECTED: "مرفوض" },
    sent: "أُرسل", by: "طلبه", decided: "قرّر", reason: "سبب الرفض:", none: "—", hidden: "تفاصيله غير متاحة لك.", show: "عرض", hide: "إخفاء",
  },
  en: {
    title: "My profile change requests", loading: "Loading…", failed: "Could not load your requests.",
    empty: "No change requests on your profile.", hint: "Changes that need HR approval show here until approved or rejected. A rejected change leaves your profile as it was.",
    status: { PENDING: "Awaiting approval", APPROVED: "Approved", REJECTED: "Rejected" },
    sent: "Sent", by: "Requested by", decided: "Decided by", reason: "Reason:", none: "—", hidden: "Details are not available to you.", show: "Show", hide: "Hide",
  },
} as const;

const ICON: Record<ChangeStatus, typeof Clock3> = { PENDING: Clock3, APPROVED: CircleCheck, REJECTED: CircleX };

function when(value: string | null, locale: Locale) {
  return value ? new Date(value).toLocaleString(locale === "ar" ? "ar-IQ" : "en-GB", { dateStyle: "medium", timeStyle: "short" }) : "";
}

export default function MyChanges({ locale }: { locale: Locale }) {
  const text = TEXT[locale === "ar" ? "ar" : "en"];
  const [data, setData] = useState<Data | "error" | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    let live = true;
    void hrApi.myChanges().then((result) => { if (live) setData(result.ok ? result.data : "error"); });
    return () => { live = false; };
  }, []);

  if (data === null || data === "error" || !data.results.length) {
    // لا طلبات: لا نشغل الصفحة ببطاقة فارغة
    return data === "error" ? <p className={styles.empty}>{text.failed}</p> : null;
  }
  const pending = data.counts.PENDING > 0;
  const expanded = open || pending;

  return (
    <section className={styles.card} aria-labelledby="my-changes-title">
      <button type="button" className={styles.head} onClick={() => setOpen(!expanded)} aria-expanded={expanded}>
        <h3 id="my-changes-title"><History size={18} aria-hidden /> {text.title}</h3>
        <span className={styles.counts}>
          {(["PENDING", "APPROVED", "REJECTED"] as const).filter((key) => data.counts[key]).map((key) => (
            <span key={key} className={styles.badge} data-state={key}>{text.status[key]}: {data.counts[key]}</span>
          ))}
        </span>
      </button>
      {expanded ? (
        <>
          <p className={styles.hint}>{text.hint}</p>
          <ul className={styles.list}>
            {data.results.map((row) => {
              const Icon = ICON[row.status];
              return (
                <li key={row.id} className={styles.item} data-state={row.status}>
                  <div className={styles.meta}>
                    <span className={styles.badge} data-state={row.status}><Icon size={13} aria-hidden /> {text.status[row.status]}</span>
                    <span>{text.sent}: {when(row.created_at, locale)}</span>
                    {!row.self_request && row.requested_by ? <span>{text.by}: {row.requested_by}</span> : null}
                    {row.reviewed_by ? <span>{text.decided}: {row.reviewed_by} · {when(row.reviewed_at, locale)}</span> : null}
                  </div>
                  {row.fields.length ? (
                    <dl className={styles.fields}>
                      {row.fields.map((field) => (
                        <div key={field.key}>
                          <dt>{field.label}:</dt>
                          <dd><span className={styles.old}>{field.old || text.none}</span> ← <b>{field.new || text.none}</b></dd>
                        </div>
                      ))}
                    </dl>
                  ) : <p className={styles.empty}>{text.hidden}</p>}
                  {row.status === "REJECTED" && row.rejection_reason ? <p className={styles.reason}><b>{text.reason}</b> {row.rejection_reason}</p> : null}
                </li>
              );
            })}
          </ul>
        </>
      ) : null}
    </section>
  );
}
