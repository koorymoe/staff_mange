"use client";

import { Award, CalendarCheck, FileText, ListChecks, LoaderCircle, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { api } from "@/lib/api";
import styles from "../home.module.css";

// --- نتائج المحتوى في بحث الشريط العلوي: كتب الأرشيف والمهام والنشاطات وكتب الشكر، كلٌّ بما يراه الشخص فقط (الفهرس الموحّد) ---

type Source = "archive" | "tasks" | "activities" | "commendations";
type Hit = { source: Source; id: number; title: string; number: string | null; date: string | null; url: string };

const SOURCES: { key: Source; icon: LucideIcon; ar: string; en: string }[] = [
  { key: "archive", icon: FileText, ar: "كتب الأرشيف", en: "Archive letters" },
  { key: "tasks", icon: ListChecks, ar: "المهام", en: "Tasks" },
  { key: "activities", icon: CalendarCheck, ar: "النشاطات", en: "Activities" },
  { key: "commendations", icon: Award, ar: "كتب الشكر", en: "Commendations" },
];

export default function ContentSearch({ query, locale, onPick }: { query: string; locale: Locale; onPick: () => void }) {
  const text = query.trim();
  const [found, setFound] = useState<{ text: string; hits: Hit[] } | null>(null);

  useEffect(() => {
    if (text.length < 2) return;
    let live = true;
    const timer = window.setTimeout(() => {
      void api.get<{ results: Record<Source, Hit[]> }>("/api/finder/", { q: text }).then((result) => {
        if (!live) return;
        const hits = result.ok ? SOURCES.flatMap(({ key }) => (result.data.results[key] ?? []).slice(0, 4)) : [];
        setFound({ text, hits });
      });
    }, 300);
    return () => { live = false; window.clearTimeout(timer); };
  }, [text]);

  if (text.length < 2) return null;
  const ar = locale === "ar";
  if (!found || found.text !== text) {
    return <li className={styles.searchEmpty}><LoaderCircle size={14} className={styles.spinner} aria-hidden /> {ar ? "يبحث في المحتوى…" : "Searching content…"}</li>;
  }
  if (!found.hits.length) return null;
  return (
    <>
      {SOURCES.map(({ key, icon: Icon, ar: labelAr, en }) => {
        const rows = found.hits.filter((hit) => hit.source === key);
        if (!rows.length) return null;
        return [
          <li key={`${key}-head`} className={styles.searchGroup} role="presentation">{ar ? labelAr : en}</li>,
          ...rows.map((hit) => (
            <li key={`${key}-${hit.id}`} role="option" aria-selected={false}>
              <Link href={hit.url} onClick={onPick}>
                <Icon size={17} strokeWidth={1.8} aria-hidden />
                <span className={styles.searchHit}>
                  {hit.title}
                  {hit.number || hit.date ? <small>{[hit.number, hit.date].filter(Boolean).join(" · ")}</small> : null}
                </span>
              </Link>
            </li>
          )),
        ];
      })}
    </>
  );
}
