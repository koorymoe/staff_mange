"use client";

import { ClipboardList, Clock3, FileCheck2, FileWarning, MapPin, Megaphone, Paperclip, Plus, SlidersHorizontal, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, Notice, SearchBox, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { activitiesApi, cleanFilters, localName, type ActivitySummary, type Filters, type Options, type Page } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../home.module.css";
import styles from "./activities.module.css";
import ActivityForm from "./ActivityForm";
import { ActivitiesFrame, BASE, Failed, FiltersPanel, Loading, fill, useOptions, type Content, type PageProps } from "./shared";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; page: Page };

export default function ActivitiesView(props: PageProps) {
  return (
    <ActivitiesFrame {...props}>
      <Registry content={props.dictionary.activities} locale={props.locale} />
    </ActivitiesFrame>
  );
}

function Registry({ content, locale }: { content: Content; locale: Locale }) {
  const { load: options, reload: reloadOptions } = useOptions(content);
  if (options.status === "loading") return <Loading content={content} />;
  if (options.status === "denied") return <Failed message={content.denied} />;
  if (options.status === "error") return <Failed message={options.message} onRetry={reloadOptions} retry={content.retry} />;
  return <List content={content} locale={locale} options={options.options} />;
}

function List({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [query, setQuery] = useState("");
  const [filters, setFilters] = useState<Filters>({});
  const [advanced, setAdvanced] = useState(false);
  const [page, setPage] = useState(1);
  const [creating, setCreating] = useState(false);
  const key = JSON.stringify(cleanFilters({ ...filters, q: query }));
  const filtering = key !== "{}";
  const activeFilters = Object.keys(cleanFilters(filters)).length;

  const reload = useCallback(async () => {
    const result = await activitiesApi.list({ page, ...JSON.parse(key) });
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [page, key, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 250);
    return () => clearTimeout(timer);
  }, [reload]);

  const activeTypes = options.types.filter((row) => row.is_active);
  if (creating) {
    return (
      <section className={shell.panel}>
        <ActivityForm content={content} locale={locale} options={options} onCancel={() => setCreating(false)}
          onSaved={(id) => router.push(`${BASE}/${id}`)} />
      </section>
    );
  }
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />;

  const { stats, results } = load.page;
  const addButton = options.can_register ? (
    <button type="button" className={kit.primary} disabled={!activeTypes.length} onClick={() => setCreating(true)}>
      <Plus size={18} aria-hidden /> {content.add}
    </button>
  ) : null;

  return (
    <section className={shell.panel}>
      {options.can_register && !activeTypes.length ? <Notice tone="warning">{content.noTypes}</Notice> : null}
      {stats.total === 0 && !filtering ? (
        <Empty icon={Megaphone} title={content.empty} text={options.can_register ? content.emptyHint : undefined} action={addButton} />
      ) : (
        <>
          <div className={styles.top}>
            <span><i className={styles.topIcon} aria-hidden><ClipboardList size={20} /></i> {content.registry}</span>
            {addButton}
          </div>
          <div className={styles.summary}>
            <div className={styles.metric}><i aria-hidden><Megaphone size={20} /></i><b>{stats.total}</b><span>{content.tabs.list}</span></div>
            <div className={styles.metric} data-tone="violet"><i aria-hidden><FileCheck2 size={20} /></i><b>{stats.ACTIVE}</b><span>{content.state.ACTIVE}</span></div>
            <div className={styles.metric} data-tone="muted"><i aria-hidden><Users size={20} /></i><b>{stats.CANCELLED}</b><span>{content.state.CANCELLED}</span></div>
            {filtering ? <div className={styles.metric} data-tone="gold"><i aria-hidden><SlidersHorizontal size={20} /></i><b>{load.page.count}</b><span>{content.matching}</span></div> : null}
          </div>
          <div className={styles.tools}>
            <SearchBox value={query} onChange={(value) => { setQuery(value); setPage(1); }} placeholder={content.search} />
            <button type="button" className={`${kit.ghost} ${styles.toggle}`} aria-expanded={advanced} onClick={() => setAdvanced(!advanced)}>
              <SlidersHorizontal size={16} aria-hidden /> {content.filters.title}{activeFilters ? ` (${activeFilters})` : ""}
            </button>
          </div>
          {advanced ? (
            <div className={styles.filters}>
              <FiltersPanel content={content} locale={locale} options={options} value={filters} onChange={(next) => { setFilters(next); setPage(1); }} />
            </div>
          ) : null}
          {results.length === 0 ? <p className={kit.hint}>{content.noResults}</p> : (
            <ul className={styles.list}>
              {results.map((row) => <Row key={row.id} row={row} content={content} locale={locale} />)}
            </ul>
          )}
          {load.page.previous || load.page.next ? (
            <div className={kit.toolbar} style={{ marginBlockStart: 14 }}>
              <button type="button" className={kit.ghost} disabled={!load.page.previous} onClick={() => setPage(page - 1)}>‹</button>
              <button type="button" className={kit.ghost} disabled={!load.page.next} onClick={() => setPage(page + 1)}>›</button>
            </div>
          ) : null}
        </>
      )}
    </section>
  );
}

function Row({ row, content, locale }: { row: ActivitySummary; content: Content; locale: Locale }) {
  const [year, month, day] = row.start_date.split("-").map(Number);
  const cancelled = row.state === "CANCELLED";
  return (
    <li className={styles.item} data-cancelled={cancelled || undefined}>
      <div className={styles.dateBox} aria-label={formatDate(row.start_date, locale)}>
        <b>{day}</b>
        <small>{content.months[month - 1]}</small>
        <span>{year}</span>
      </div>
      <div className={styles.main}>
        <div className={styles.titleLine}>
          <Link href={`${BASE}/${row.id}`} title={row.title}>{row.title}</Link>
          <span className={styles.type}>{localName(row.type, locale)}</span>
        </div>
        <div className={styles.meta}>
          <span><Users size={14} aria-hidden /> {fill(content.participantsCount, row.participants_count ?? 0)}</span>
          {row.days > 1 ? <span><Clock3 size={14} aria-hidden /> {fill(content.days, row.days)}{row.end_date ? ` · ${formatDate(row.end_date, locale)}` : ""}</span>
            : row.hours ? <span><Clock3 size={14} aria-hidden /> {fill(content.hours, row.hours)}</span> : null}
          {row.location ? <span><MapPin size={14} aria-hidden /> {row.location}</span> : null}
          {row.attachments_count ? <span><Paperclip size={14} aria-hidden /> {fill(content.attachmentsCount, row.attachments_count)}</span>
            : <span data-warn><FileWarning size={14} aria-hidden /> {content.noEvidence}</span>}
        </div>
      </div>
      <div className={styles.side}>
        <span className={styles.state} data-cancelled={cancelled || undefined}><i aria-hidden />{content.state[row.state]}</span>
        <span>{localName(row.organizing_unit, locale)}</span>
      </div>
    </li>
  );
}
