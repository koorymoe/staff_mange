"use client";

import { Archive as ArchiveIcon, Building2, CalendarDays, Download, FilePen, FileText, Filter, Hash, Inbox, Layers, Paperclip, Plus, Search, Shapes, Tags, Upload, Activity, Route } from "lucide-react";
import list from "./letters.module.css";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import type { Paginated } from "@/lib/api";
import { ARCHIVE, archiveApi, archiveMessage, holds, type LetterQuery, type LetterRow, type Options } from "@/lib/archive";
import forms from "../contact-methods/contact-methods.module.css";
import styles from "./archive.module.css";
import { ArchiveFrame, LevelChip, Loading, Pager, StateChip, rowName, useDates, useLookups, type Content, type PageProps } from "./shared";
import { DueBadge, TrackingChip } from "./[id]/Tracking";

type Tab = "IN" | "OUT" | "DRAFT" | "ARCHIVED";
type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; page: Paginated<LetterRow> };
type Filters = { search: string; date_from: string; date_to: string; party: string; letter_type: string; category: string; case: string };

const TABS: Tab[] = ["IN", "OUT", "DRAFT", "ARCHIVED"];
const EMPTY: Filters = { search: "", date_from: "", date_to: "", party: "", letter_type: "", category: "", case: "" };

function tabQuery(tab: Tab): LetterQuery {
  if (tab === "DRAFT" || tab === "ARCHIVED") return { state: tab, ordering: "-created_at" };
  return { direction: tab, state: "REGISTERED" };
}

// --- بطاقات العدّ: الوارد والصادر والمسودات والمؤرشفة (أعداد حقيقية) ---

const COUNT_ICONS = { IN: Download, OUT: Upload, DRAFT: FilePen, ARCHIVED: ArchiveIcon } as const;

function Counts({ content, active, onSelect }: { content: Content; active: Tab; onSelect: (tab: Tab) => void }) {
  const [counts, setCounts] = useState<Record<Tab, number> | null>(null);

  useEffect(() => {
    let live = true;
    void Promise.all(TABS.map((tab) => archiveApi.letters({ ...tabQuery(tab), page: 1 }))).then((results) => {
      if (!live) return;
      setCounts(Object.fromEntries(TABS.map((tab, index) => {
        const result = results[index];
        return [tab, result.ok ? result.data.count : 0];
      })) as Record<Tab, number>);
    });
    return () => {
      live = false;
    };
  }, []);

  return (
    <div className={styles.counts}>
      {TABS.map((tab, index) => {
        const Icon = COUNT_ICONS[tab];
        return (
          <button key={tab} type="button" className={styles.countCard} aria-pressed={active === tab} onClick={() => onSelect(tab)}
            style={{ "--i": index } as React.CSSProperties}>
            <span className={styles.countIcon} data-tone={tab} aria-hidden><Icon size={19} strokeWidth={1.8} /></span>
            <span className={styles.countText}>
              <span>{content.countLabels[tab]}</span>
              <strong>{counts ? counts[tab] : "…"}</strong>
            </span>
          </button>
        );
      })}
    </div>
  );
}

export default function ArchiveView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} title={content.title} description={content.description}>
      {(options) => (
        <>
          <Dashboard {...props} content={content} options={options} />
        </>
      )}
    </ArchiveFrame>
  );
}


function Dashboard({ locale, content, options }: PageProps & { content: Content; options: Options }) {
  const params = useSearchParams();
  const router = useRouter();
  const tab = (TABS as string[]).includes(params.get("tab") ?? "") ? (params.get("tab") as Tab) : "IN";
  const [filters, setFilters] = useState<Filters>(EMPTY);
  const [page, setPage] = useState(1);
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const lookups = useLookups();
  const dates = useDates(locale);
  const canRegister = holds(options.codes, ARCHIVE.registerIn, ARCHIVE.registerOut);

  const reload = useCallback(async () => {
    const query: LetterQuery = { ...tabQuery(tab), page };
    for (const [key, value] of Object.entries(filters)) {
      if (key !== "case" && value.trim()) (query as Record<string, unknown>)[key] = value.trim();
    }
    // حالة المعاملة: المتأخرة، العاجلة، أو مرحلة من مسار التتبّع.
    if (filters.case === "overdue") query.overdue = 1;
    else if (filters.case === "urgent") query.urgent = 1;
    else if (filters.case) query.tracking = filters.case as LetterQuery["tracking"];
    const result = await archiveApi.letters(query);
    setLoad(result.ok ? { status: "ready", page: result.data } : { status: "error", message: archiveMessage(result.error, content.errors) });
  }, [tab, page, filters, content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), filters.search ? 300 : 0);
    return () => window.clearTimeout(timer);
  }, [reload, filters.search]);

  function change(key: keyof Filters, value: string) {
    setFilters((current) => ({ ...current, [key]: value }));
    setPage(1);
  }

  function select(next: Tab) {
    setPage(1);
    router.push(next === "IN" ? "/archive/letters" : `/archive/letters?tab=${next}`, { scroll: false });
  }

  return (
    <>
      <Counts content={content} active={tab} onSelect={select} />

      <section key={tab} className={`${list.panel} ${styles.enter}`}>
        <div className={list.top}>
          {canRegister ? (
            <Link href={`/archive/new${tab === "OUT" ? "?direction=OUT" : ""}`} className={forms.primaryButton}>
              <Plus size={17} aria-hidden /> {content.newLetter}
            </Link>
          ) : null}
          <strong className={list.heading}>{content.tabs[tab]}</strong>
          <label className={list.search}>
            <Search size={16} aria-hidden />
            <input type="search" value={filters.search} maxLength={100} placeholder={content.search} aria-label={content.search}
              onChange={(event) => change("search", event.target.value)} />
          </label>
        </div>
        <div className={list.filters}>
          <Filter size={16} className={list.filterIcon} aria-hidden />
          <label className={list.field}>
            <span><CalendarDays size={13} aria-hidden /> {content.dateFrom}</span>
            <input type="date" value={filters.date_from} onChange={(event) => change("date_from", event.target.value)} />
          </label>
          <label className={list.field}>
            <span><CalendarDays size={13} aria-hidden /> {content.dateTo}</span>
            <input type="date" value={filters.date_to} onChange={(event) => change("date_to", event.target.value)} />
          </label>
          <label className={list.field}>
            <span><Building2 size={13} aria-hidden /> {content.fields.party}</span>
            <select value={filters.party} onChange={(event) => change("party", event.target.value)}>
              <option value="">{content.any}</option>
              {lookups.parties.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
            </select>
          </label>
          <label className={list.field}>
            <span><Shapes size={13} aria-hidden /> {content.fields.letter_type}</span>
            <select value={filters.letter_type} onChange={(event) => change("letter_type", event.target.value)}>
              <option value="">{content.any}</option>
              {lookups.types.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
            </select>
          </label>
          {tab === "IN" ? (
            <label className={list.field}>
              <span><Route size={13} aria-hidden /> {content.tracking.title}</span>
              <select value={filters.case} onChange={(event) => change("case", event.target.value)}>
                <option value="">{content.any}</option>
                <option value="overdue">{content.tracking.onlyLate}</option>
                <option value="urgent">{content.tracking.onlyUrgent}</option>
                {(["NEW", "REFERRED", "IN_PROGRESS", "ANSWERED", "CLOSED"] as const).map((key) => <option key={key} value={key}>{content.tracking.state[key]}</option>)}
              </select>
            </label>
          ) : null}
          <label className={list.field}>
            <span><Tags size={13} aria-hidden /> {content.fields.category}</span>
            <select value={filters.category} onChange={(event) => change("category", event.target.value)}>
              <option value="">{content.any}</option>
              {lookups.categories.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
            </select>
          </label>
        </div>
        {Object.values(filters).some(Boolean) ? (
          <button type="button" className={list.clear} onClick={() => { setFilters(EMPTY); setPage(1); }}>{content.clearFilters}</button>
        ) : null}

        {load.status === "loading" ? <Loading content={content} /> : null}
        {load.status === "error" ? <p className={forms.error} role="alert">{load.message}</p> : null}
        {load.status === "ready" && !load.page.results.length ? (
          <div className={styles.emptyState}>
            <span className={styles.emptyIcon} aria-hidden><Inbox size={30} strokeWidth={1.5} /></span>
            <strong>{content.noData}</strong>
            <span>{content.empty}</span>
          </div>
        ) : null}
        {load.status === "ready" && load.page.results.length ? (
          <>
            <div className={list.tableWrap}>
              <table className={list.table}>
                <thead>
                  <tr>
                    <th scope="col">#</th>
                    <th scope="col"><Hash size={15} aria-hidden /> {content.columns.number}</th>
                    <th scope="col"><FileText size={15} aria-hidden /> {content.columns.subject}</th>
                    <th scope="col"><CalendarDays size={15} aria-hidden /> {content.columns.date}</th>
                    <th scope="col"><Building2 size={15} aria-hidden /> {content.columns.party}</th>
                    <th scope="col"><Layers size={15} aria-hidden /> {content.columns.unit}</th>
                    <th scope="col"><Paperclip size={15} aria-hidden /> {content.columns.files}</th>
                    <th scope="col"><Activity size={15} aria-hidden /> {content.columns.state}</th>
                  </tr>
                </thead>
                <tbody>
                  {load.page.results.map((letter, index) => (
                    <tr key={letter.id} className={styles.rowIn} style={{ "--i": index } as React.CSSProperties}>
                      <td><span className={list.num}>{index + 1}</span></td>
                      <td>
                        {letter.registry_number ? <span className={list.code}>{letter.registry_number}</span> : <span className={styles.muted}>{content.unnumbered}</span>}
                      </td>
                      <td>
                        <span className={list.subject}>
                          <i aria-hidden>{letter.direction === "OUT" ? <Upload size={15} /> : <Download size={15} />}</i>
                          <Link href={`/archive/${letter.id}`} className={styles.rowLink}>{letter.subject}</Link>
                        </span>
                        {letter.confidentiality.rank > 1 ? <> <LevelChip level={letter.confidentiality} /></> : null}
                        {letter.urgent ? <> <span className={styles.chip} data-rank="2">{content.tracking.urgent}</span></> : null}
                        {letter.restricted ? <> <span className={styles.chip}>{content.tracking.policy.restricted}</span></> : null}
                        {letter.match ? <span className={styles.match}>{letter.match}</span> : null}
                      </td>
                      <td className={list.muted}>{dates.day(letter.letter_date)}</td>
                      <td>{letter.party?.name ?? content.none}</td>
                      <td>{letter.owning_unit?.name ?? content.none}</td>
                      <td>{letter.files_count ? <><Paperclip size={13} aria-hidden /> {letter.files_count}</> : content.none}</td>
                      <td className={list.states}>
                        <StateChip state={letter.state} content={content} /> <TrackingChip state={letter.tracking} content={content} />
                        {letter.tracking && letter.tracking !== "CLOSED" ? <> <DueBadge due={letter.due_date} content={content} /></> : null}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <Pager page={page} data={load.page} onPage={setPage} />
          </>
        ) : null}
      </section>
    </>
  );
}
