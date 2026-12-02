"use client";

import { Award, CalendarClock, CalendarDays, Eye, LoaderCircle, Medal, Star } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, Notice, Pill, StatRing, Stats, formatDate } from "@/components/admin/Kit";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { commendationsApi, localName, type Mine } from "@/lib/commendations";
import shell from "../home.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import a from "./achievements.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "achievements" | "commendations"> };
type Load = { status: "loading" } | { status: "unavailable" } | { status: "ready"; data: Mine };

export default function AchievementsView({ locale, dictionary }: Props) {
  const { achievements: content, commendations, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={commendations.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Award} />
          <div className={kit.themed}><List content={content} letters={commendations} locale={locale} /></div>
        </div>
      )}
    </AppShell>
  );
}

function List({ content, letters, locale }: { content: Dictionary["achievements"]; letters: Dictionary["commendations"]; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });

  const reload = useCallback(async () => {
    const result = await commendationsApi.mine();
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "unavailable" });
  }, [router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (load.status === "loading") {
    return <section className={shell.panel}><p className={kit.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p></section>;
  }
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{content.unavailable}</Notice>
        <button type="button" className={kit.ghost} onClick={() => void reload()}>{content.retry}</button>
      </section>
    );
  }
  const { results, stats } = load.data;
  if (results.length === 0) return <section className={shell.panel}><Empty icon={Award} title={content.empty} /></section>;

  return (
    <section className={`${shell.panel} ${a.panel}`}>
      <Stats>
        <StatRing value={stats.total} total={stats.total} label={content.total} icon={Award} />
        {stats.by_kind.map((kind) => (
          <StatRing key={kind.id} value={kind.count} total={stats.total} label={localName(kind, locale)} tone="success" icon={Medal} />
        ))}
        {stats.recorded_months ? <StatRing value={stats.recorded_months} total={stats.recorded_months} label={content.months} tone="warning" icon={CalendarClock} /> : null}
      </Stats>
      {stats.recorded_months ? <p className={kit.hint}>{content.monthsHint}</p> : null}
      <ul className={a.grid}>
        {results.map((row) => (
          <li key={row.id} className={a.card}>
            <div className={kit.cardHead}>
              <span className={kit.avatar} aria-hidden><Star size={20} /></span>
              <div style={{ flex: 1, minWidth: 0 }}>
                <h3 className={kit.cardTitle}><Link href={`/achievements/${row.id}`}>{row.title}</Link></h3>
                <span className={kit.code}>{row.reference_number || letters.noNumber}</span>
              </div>
              <Pill tone="primary">{localName(row.kind, locale)}</Pill>
            </div>
            <p className={a.reason}>{row.reason}</p>
            <div className={kit.cardBody}>
              <Pill>{letters.sections.issuer}: {localName(row.issuer, locale)}</Pill>
            </div>
            <div className={kit.cardFoot}>
              <span className={kit.date}><CalendarDays size={13} aria-hidden /> {formatDate(row.letter_date, locale)}</span>
              {row.has_file ? (
                <button type="button" className={kit.ghost} onClick={async () => {
                  const file = await commendationsApi.file(row.id);
                  if (file.ok) window.open(URL.createObjectURL(file.data.blob), "_blank", "noopener");
                }}>
                  <Eye size={16} aria-hidden /> {content.download}
                </button>
              ) : null}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
