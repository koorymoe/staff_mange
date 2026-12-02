"use client";

import { CircleCheck, Clock3, ListTodo } from "lucide-react";
import type { Locale } from "@/i18n/dictionaries";
import type { RecordResponse } from "@/lib/hr";
import styles from "./self-status.module.css";

// --- حالة ملفي: نسبة الاكتمال وما ينقص، وطلب تعديلي المعلّق إن وُجد ---

const T = {
  ar: { complete: "اكتمال ملفك", missing: "ينقص:", done: "ملفك مكتمل", pending: "طلب تعديلك بانتظار موافقة الموارد البشرية", fields: "حقل" },
  en: { complete: "Profile completeness", missing: "Missing:", done: "Your profile is complete", pending: "Your change request awaits HR approval", fields: "fields" },
};

export default function SelfStatus({ data, locale }: { data: RecordResponse; locale: Locale }) {
  const text = T[locale];
  const done = data.completeness;
  return (
    <div className={styles.wrap}>
      {done ? (
        <section className={styles.card} aria-label={text.complete}>
          <div className={styles.head}>
            {done.percent === 100 ? <CircleCheck size={18} aria-hidden /> : <ListTodo size={18} aria-hidden />}
            <strong>{done.percent === 100 ? text.done : text.complete}</strong>
            <span className={styles.percent}>{done.percent}%</span>
          </div>
          <div className={styles.bar} role="progressbar" aria-valuenow={done.percent} aria-valuemin={0} aria-valuemax={100}>
            <span style={{ width: `${done.percent}%` }} />
          </div>
          {done.missing.length ? (
            <p className={styles.missing}>{text.missing} {done.missing.map((row) => row.label).join("، ")}</p>
          ) : null}
        </section>
      ) : null}
      {data.pending ? (
        <p className={styles.pending}>
          <Clock3 size={16} aria-hidden /> {text.pending} ({Object.keys(data.pending.changes).length} {text.fields})
        </p>
      ) : null}
    </div>
  );
}
