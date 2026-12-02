"use client";

import { Ban, CalendarClock, Check, CircleDashed, CircleEllipsis, ClipboardCheck, ClipboardList, Eye, FilePen, FolderOpen, Inbox, Layers, Network, Pause, Plus, Repeat, RotateCcw, Send, TimerReset, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, SearchBox } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { assignmentsApi, cleanFilters, type Box, type Filters, type Options, type Page, type Priority } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import shell from "../home.module.css";
import AssignmentForm from "./AssignmentForm";
import styles from "./assignments.module.css";
import { AssignmentsFrame, BASE, Failed, Loading, Row, useOptions, type Content, type PageProps } from "./shared";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; page: Page };

export default function BoxView({ box, ...props }: PageProps & { box: Box }) {
  const content = props.dictionary.assignments;
  return (
    <AssignmentsFrame {...props} crumb={content.tabs[box === "watching" ? "mine" : box]}>
      <Gate box={box} content={content} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ box, content, locale }: { box: Box; content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  if (box === "unit" && !load.options.can_view_unit) return <Failed message={content.denied} />;
  return <List box={box} content={content} locale={locale} options={load.options} />;
}

const CHIP_ICONS: Record<string, LucideIcon> = {
  open: FolderOpen, DRAFT: FilePen, ACKNOWLEDGED: Eye, IN_PROGRESS: CircleDashed, ON_HOLD: Pause, IN_REVIEW: CircleEllipsis,
  RETURNED: RotateCcw, DONE: Check, CANCELLED: Ban, "": Layers,
};
const BOX_ICONS: Partial<Record<Box, LucideIcon>> = { unit: Network, mine: Inbox, watching: Inbox, outgoing: Send, review: ClipboardCheck };

const STATUS_CHIPS = ["open", "DRAFT", "ACKNOWLEDGED", "IN_PROGRESS", "ON_HOLD", "IN_REVIEW", "RETURNED", "DONE", "CANCELLED", ""] as const;

function List({ box, content, locale, options }: { box: Box; content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [query, setQuery] = useState("");
  const [filters, setFilters] = useState<Filters>({ status: box === "review" ? "" : "open", order: "due" });
  const [page, setPage] = useState(1);
  const [creating, setCreating] = useState(false);
  const key = JSON.stringify(cleanFilters({ ...filters, q: query }));

  const reload = useCallback(async () => {
    const result = await assignmentsApi.list(box, { page, ...JSON.parse(key) });
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [box, page, key, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 200);
    return () => clearTimeout(timer);
  }, [reload]);

  if (creating) {
    return (
      <section className={shell.panel}>
        <AssignmentForm content={content} locale={locale} options={options} onCancel={() => setCreating(false)}
          onSaved={(id) => router.push(`${BASE}/${id}`)} />
      </section>
    );
  }

  const put = (patch: Filters) => { setFilters({ ...filters, ...patch }); setPage(1); };
  const statusLabel = (value: (typeof STATUS_CHIPS)[number]) =>
    value === "open" ? content.open : value === "" ? content.all : content.status[value];

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <div className={styles.titled}>
          {(() => { const Icon = BOX_ICONS[box] ?? ClipboardList; return <Icon className={styles.topIcon} size={28} aria-hidden />; })()}
          <h2>{content.tabs[box === "watching" ? "mine" : box]}</h2>
          <p>{content.boxes[box]}</p>
        </div>
        {box === "outgoing" ? (
          <Link href={`${BASE}/recurring`} className={kit.ghost}><Repeat size={16} aria-hidden /> {content.recurring.open}</Link>
        ) : null}
        {box !== "review" ? (
          <button type="button" className={kit.primary} onClick={() => setCreating(true)}>
            <Plus size={18} aria-hidden /> {content.add}
          </button>
        ) : null}
      </div>
      {box !== "review" ? (
        <div className={styles.chips} role="group" aria-label={content.fields.members}>
          {STATUS_CHIPS.filter((value) => value !== "DRAFT" || box === "outgoing").map((value) => (
            <button key={value || "all"} type="button" className={styles.chip} aria-pressed={(filters.status ?? "") === value && filters.overdue !== "true"}
              onClick={() => put({ status: value, overdue: "" })} data-status={value || "all"}>
              {(() => { const Icon = CHIP_ICONS[value]; return <Icon size={15} aria-hidden />; })()}
              {statusLabel(value)}
            </button>
          ))}
          <button type="button" className={styles.chip} aria-pressed={filters.overdue === "true"}
            onClick={() => put({ overdue: filters.overdue === "true" ? "" : "true", status: "open" })} data-status="late">
            <TimerReset size={15} aria-hidden />
            {content.overdue}
          </button>
        </div>
      ) : null}
      <div className={styles.tools}>
        <SearchBox value={query} onChange={(value) => { setQuery(value); setPage(1); }} placeholder={content.search} />
        <select className={kit.select} style={{ maxWidth: 170 }} aria-label={content.fields.priority} value={filters.priority ?? ""}
          onChange={(event) => put({ priority: event.target.value as Priority | "" })}>
          <option value="">{content.fields.priority}: {content.all}</option>
          {(["URGENT", "HIGH", "NORMAL", "LOW"] as const).map((value) => <option key={value} value={value}>{content.priority[value]}</option>)}
        </select>
        <span className={styles.selectIcon}><CalendarClock size={16} aria-hidden />
        <select className={kit.select} style={{ maxWidth: 190 }} aria-label={content.fields.due_date} value={filters.order ?? "due"}
          onChange={(event) => put({ order: event.target.value })}>
          <option value="due">↑ {content.fields.due_date}</option>
          <option value="priority">↓ {content.fields.priority}</option>
          <option value="recent">↓ {content.detail.createdAt}</option>
        </select></span>
      </div>
      {load.status === "loading" ? <Loading content={content} /> : load.status === "error" ? (
        <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />
      ) : load.page.results.length === 0 ? (
        <Empty icon={ClipboardList} title={query || key !== "{}" ? content.noResults : content.empty}
          text={box === "mine" || box === "outgoing" ? content.emptyHint : undefined}
          action={box !== "review" ? <button type="button" className={kit.ghost} onClick={() => setCreating(true)}><Plus size={16} aria-hidden /> {content.add}</button> : undefined} />
      ) : (
        <>
          <ul className={styles.list}>
            {load.page.results.map((row, index) => <Row key={row.id} row={row} content={content} locale={locale} index={index} />)}
          </ul>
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
