"use client";

import { CalendarDays, Megaphone, UserRound } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, Pill, StatRing, Stats, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { activitiesApi, localName, type PersonRecord } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../../../home.module.css";
import { ActivitiesFrame, BASE, Failed, Loading, fill, type Content, type PageProps } from "../../shared";

type Load = { status: "loading" } | { status: "missing" } | { status: "error"; message: string } | { status: "ready"; data: PersonRecord };

export default function PersonView({ id, ...props }: PageProps & { id: number }) {
  return (
    <ActivitiesFrame {...props} crumb={props.dictionary.activities.person.title}>
      <Record id={id} content={props.dictionary.activities} locale={props.locale} />
    </ActivitiesFrame>
  );
}

function Record({ id, content, locale }: { id: number; content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });

  const reload = useCallback(async () => {
    const result = await activitiesApi.person(id);
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "not_found") return setLoad({ status: "missing" });
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [id, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "missing") return <Failed message={content.notFound} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />;
  const { person, yearly, results } = load.data;
  const total = yearly.reduce((sum, row) => sum + row.activities, 0);

  return (
    <section className={shell.panel}>
      <div className={kit.cardHead} style={{ marginBlockEnd: 12 }}>
        <span className={kit.avatar} aria-hidden><UserRound size={20} /></span>
        <div style={{ flex: 1 }}>
          <h2 className={kit.cardTitle}>{person.name}</h2>
          {person.employee_number ? <span className={kit.code}>{person.employee_number}</span> : null}
        </div>
      </div>
      {results.length === 0 ? <Empty icon={Megaphone} title={content.person.none} /> : (
        <>
          <h3 className={kit.sectionTitle}>{content.person.yearly}</h3>
          <Stats>
            {yearly.map((row) => (
              <StatRing key={row.year} value={row.activities} total={total} label={`${row.year}${row.hours ? ` · ${fill(content.hours, row.hours)}` : ""}`} />
            ))}
          </Stats>
          <ul className={kit.rows}>
            {results.map((row) => (
              <li key={row.id} className={kit.rowItem} data-muted={row.state === "CANCELLED" || undefined}>
                <div className={kit.rowMain}>
                  <span className={kit.rowTitle}><Link href={`${BASE}/${row.id}`}>{row.title}</Link></span>
                  <span className={kit.rowMeta}>
                    <Pill tone="primary">{localName(row.type, locale)}</Pill>
                    {row.role ? <Pill>{content.roles[row.role]}</Pill> : null}
                    <Pill><CalendarDays size={13} aria-hidden /> {formatDate(row.start_date, locale)}</Pill>
                    {row.state === "CANCELLED" ? <Pill tone="warning">{content.state.CANCELLED}</Pill> : null}
                    {!row.attachments_count ? <Pill tone="warning">{content.noEvidence}</Pill> : null}
                  </span>
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}
