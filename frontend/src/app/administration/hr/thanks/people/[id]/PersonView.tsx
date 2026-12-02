"use client";

import { CalendarDays, Eye, FileText, LoaderCircle, Star, UserRound } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, Notice, Pill, StatRing, Stats, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { commendationsApi, localName, STATE_TONE, type PersonRecord } from "@/lib/commendations";
import { userMessage } from "@/lib/users";
import shell from "../../../../../home.module.css";
import { HR_PATH } from "../../../sections";
import { ThanksFrame, type Content, type PageProps } from "../../shared";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: PersonRecord };

export default function PersonView({ id, ...props }: PageProps & { id: number }) {
  return (
    <ThanksFrame {...props} crumb={props.dictionary.commendations.people.title}>
      <Record id={id} content={props.dictionary.commendations} locale={props.locale} />
    </ThanksFrame>
  );
}

function Record({ id, content, locale }: { id: number; content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });

  const reload = useCallback(async () => {
    const result = await commendationsApi.person(id);
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: result.error.kind === "not_found" ? content.notFound : userMessage(result.error, content) });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (load.status === "loading") {
    return <section className={shell.panel}><p className={kit.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p></section>;
  }
  if (load.status === "error") {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{load.message}</Notice>
        <Link href={`${HR_PATH}/thanks/people`} className={kit.ghost}>{content.people.back}</Link>
      </section>
    );
  }
  const { person, stats, results } = load.data;

  return (
    <section className={shell.panel}>
      <div className={kit.toolbar}>
        <Link href={`${HR_PATH}/thanks/people`} className={kit.ghost}>{content.people.back}</Link>
      </div>
      <div className={kit.cardHead} style={{ marginBlockEnd: 14 }}>
        <span className={kit.avatar} aria-hidden><UserRound size={20} /></span>
        <div style={{ flex: 1 }}>
          <h2 className={kit.cardTitle}>{person.name}</h2>
          {person.employee_number ? <span className={kit.code}>{person.employee_number}</span> : null}
        </div>
      </div>
      <Stats>
        <StatRing value={stats.approved} total={stats.all || stats.approved} label={content.stats.APPROVED} tone="success" />
        <StatRing value={stats.all} total={stats.all} label={content.people.all} />
        {stats.by_kind.map((kind) => <StatRing key={kind.id} value={kind.count} total={stats.approved} label={localName(kind, locale)} tone="primary" />)}
        {stats.recorded_months ? <StatRing value={stats.recorded_months} total={stats.recorded_months} label={content.people.months} tone="warning" /> : null}
      </Stats>
      {results.length === 0 ? <Empty icon={Star} title={content.people.none} /> : null}
      <ul className={kit.grid}>
        {results.map((row) => (
          <li key={row.id} className={kit.card} data-muted={row.state === "CANCELLED" || undefined}>
            <div className={kit.cardHead}>
              <span className={kit.avatar} aria-hidden><Star size={20} /></span>
              <div style={{ flex: 1, minWidth: 0 }}>
                <h3 className={kit.cardTitle}><Link href={`${HR_PATH}/thanks/${row.id}`}>{row.title}</Link></h3>
                <span className={kit.code}>
                  {row.serial_number ? `${row.serial_number} · ` : ""}{row.reference_number || content.noNumber}
                </span>
              </div>
              <Pill tone={STATE_TONE[row.state]} dot>{content.state[row.state]}</Pill>
            </div>
            <p style={{ margin: 0, color: "var(--text-muted)", lineHeight: 1.7 }}>{row.reason}</p>
            <div className={kit.cardBody}>
              <Pill tone="primary">{localName(row.kind, locale)}</Pill>
              <Pill><FileText size={13} aria-hidden /> {localName(row.issuer, locale)}</Pill>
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
