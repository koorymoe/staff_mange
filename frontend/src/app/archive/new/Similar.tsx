"use client";

import { Copy } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { archiveApi, type SimilarLetter } from "@/lib/archive";
import styles from "../archive.module.css";
import { useDates, type Content } from "../shared";
import track from "../tracking.module.css";

/** كتب مسجّلة تشبه ما يُدخَل الآن (رقم كتاب الجهة أو الموضوع)، لتجنّب تسجيل الكتاب مرتين. */
export default function SimilarLetters({ subject, reference, party, date, exclude, content, locale }: {
  subject: string; reference: string; party: string; date: string; exclude?: number | null; content: Content; locale: Locale;
}) {
  const dates = useDates(locale);
  const [rows, setRows] = useState<SimilarLetter[]>([]);

  useEffect(() => {
    const words = subject.trim();
    const ref = reference.trim();
    if (words.length < 6 && !ref) {
      const timer = window.setTimeout(() => setRows([]), 0);
      return () => window.clearTimeout(timer);
    }
    let live = true;
    const timer = window.setTimeout(() => {
      void archiveApi.similar({
        subject: words || undefined, external_reference: ref || undefined, party: party ? Number(party) : undefined,
        letter_date: date || undefined, exclude: exclude ?? undefined,
      }).then((result) => live && setRows(result.ok ? result.data : []));
    }, 450);
    return () => { live = false; window.clearTimeout(timer); };
  }, [subject, reference, party, date, exclude]);

  if (!rows.length) return null;
  return (
    <aside className={`${styles.notice} ${styles.wide}`} data-tone="warn" aria-live="polite">
      <strong><Copy size={15} aria-hidden /> {content.tracking.similarTitle}</strong>
      <span className={track.meta}>{content.tracking.similarHint}</span>
      <ul className={track.list} style={{ marginTop: 8 }}>
        {rows.map((row) => (
          <li key={row.id} className={track.head}>
            <Link className={track.letterLink} href={`/archive/${row.id}`} target="_blank">
              {row.registry_number ?? content.unnumbered} — {row.subject}
            </Link>
            <span className={track.meta}>
              {content.direction[row.direction]} · {dates.day(row.letter_date)}{row.party ? ` · ${row.party}` : ""}
              {row.reasons.map((reason) => <span key={reason} className={track.state} data-state="REFERRED">{content.tracking.reasons[reason]}</span>)}
            </span>
          </li>
        ))}
      </ul>
    </aside>
  );
}
