"use client";

import { BookOpen, ChevronLeft, FileText, GraduationCap, History, UserRound, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { auditApi, type AuditEntry } from "@/lib/admin-records";
import { relativeTime } from "@/lib/relative-time";
import styles from "../home.module.css";

type Content = Dictionary["home"];
type Feed = { status: "loading" } | { status: "unavailable" } | { status: "ready"; entries: AuditEntry[]; labels: Record<string, string> };

const previewIcons: LucideIcon[] = [UserRound, GraduationCap, FileText, BookOpen];
const LIMIT = 3;

export default function RecentActivity({ content, locale, superuser }: { content: Content; locale: Locale; superuser: boolean }) {
  return (
    <section className={`${styles.panel} ${styles.activityPanel}`} aria-labelledby="activity-title">
      <header className={styles.panelHeader}>
        <h2 id="activity-title" className={styles.panelTitle}>
          <History size={20} strokeWidth={1.8} aria-hidden />
          {content.activity.title}
        </h2>
        {superuser ? (
          <Link href="/audit" className={styles.panelLink}>
            {content.activity.viewAll}
            <ChevronLeft className={styles.flip} size={16} aria-hidden />
          </Link>
        ) : (
          <span className={styles.previewBadge} title={content.previewNote}>
            {content.preview}
          </span>
        )}
      </header>
      {superuser ? <LiveFeed content={content} locale={locale} /> : <Preview content={content} />}
    </section>
  );
}

function LiveFeed({ content, locale }: { content: Content; locale: Locale }) {
  const [feed, setFeed] = useState<Feed>({ status: "loading" });

  useEffect(() => {
    let current = true;
    void Promise.all([auditApi.entries({ page: 1 }), auditApi.filters()]).then(([entries, filters]) => {
      if (!current) return;
      if (!entries.ok) return setFeed({ status: "unavailable" });
      const labels = filters.ok ? Object.fromEntries(filters.data.actions.map((row) => [row.value, row.label])) : {};
      setFeed({ status: "ready", entries: entries.data.results.slice(0, LIMIT), labels });
    });
    return () => {
      current = false;
    };
  }, []);

  if (feed.status === "loading") return <p className={styles.itemText}>{content.activity.loading}</p>;
  if (feed.status === "unavailable") return <p className={styles.itemText}>{content.activity.unavailable}</p>;
  if (feed.entries.length === 0) return <p className={styles.itemText}>{content.activity.empty}</p>;

  return (
    <ul className={styles.activityList}>
      {feed.entries.map((entry) => (
        <li key={entry.id} className={styles.activity}>
          <span className={styles.activityIcon} aria-hidden>
            <UserRound size={18} strokeWidth={1.7} />
          </span>
          <span className={styles.activityBody}>
            <span className={styles.itemTitle}>
              {entry.actor} · {feed.labels[entry.action] ?? entry.action}
            </span>
            <span className={styles.itemText}>
              {entry.target_type ? <span dir="ltr">{entry.target_type}</span> : null}
              {entry.target_type ? " · " : null}
              <time dateTime={entry.created_at}>{relativeTime(entry.created_at, locale)}</time>
            </span>
          </span>
        </li>
      ))}
    </ul>
  );
}

function Preview({ content }: { content: Content }) {
  return (
    <ul className={styles.activityList}>
      {content.activity.items.map((item, index) => {
        const Icon = previewIcons[index % previewIcons.length];
        return (
          <li key={item.title} className={styles.activity}>
            <span className={styles.activityIcon} aria-hidden>
              <Icon size={19} strokeWidth={1.7} />
            </span>
            <span>
              <span className={styles.itemTitle}>{item.title}</span>
              <span className={styles.itemText}>{item.text}</span>
            </span>
          </li>
        );
      })}
    </ul>
  );
}
