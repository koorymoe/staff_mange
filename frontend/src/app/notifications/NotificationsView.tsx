"use client";

import GeoStatsMap from "@/components/GeoStatsMap";
import RichText from "@/components/RichText";
import { Bell, BellRing, ChartColumn, CalendarClock, CalendarDays, Check, CheckCheck, ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight, CircleCheck, Ellipsis, ExternalLink, Eye, FileText, Filter, FolderOpen, ImageIcon, Info, Layers, LoaderCircle, Mail, Megaphone, PenLine, RotateCcw, Search, Undo2, UserRound, UsersRound, X } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import college from "../../../public/home/college.jpg";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { Paginated } from "@/lib/api";
import { fileSize, notificationsApi, readRate, type Attachment, type Category, type InboxItem, type InboxView, type Recipient, type SentNotice } from "@/lib/notifications";
import { relativeTime } from "@/lib/relative-time";
import { safeLink } from "@/lib/notification-links";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import { NOTIFICATIONS_CHANGED } from "../home/NotificationsMenu";
import SummaryCards from "../home/SummaryCards";
import styles from "./notifications.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import ref from "../system/reference-data/reference.module.css";

type Content = Dictionary["notificationsCenter"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "notificationsCenter" | "geoMap"> };
type Load<T> = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; page: Paginated<T> };

const VIEWS: InboxView[] = ["all", "unread", "important", "acknowledge"];

export default function NotificationsView({ locale, dictionary }: Props) {
  const { notificationsCenter: content, home } = dictionary;
  const params = useSearchParams();
  const router = useRouter();
  const tab = params.get("tab") === "sent" ? "sent" : params.get("tab") === "map" ? "map" : "inbox";
  const [canSend, setCanSend] = useState(false);

  useEffect(() => {
    void notificationsApi.options().then((result) => {
      if (result.ok) setCanSend(result.data.can_send);
    });
  }, []);

  const mapOnly = tab === "map" && canSend;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={`${shell.systemPage} ${styles.page}`}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              {mapOnly ? (
                <>
                  <li><Link href="/notifications">{content.title}</Link></li>
                  <li aria-current="page">{dictionary.geoMap.tab}</li>
                </>
              ) : <li aria-current="page">{content.title}</li>}
            </ol>
          </nav>
          {/* الخريطة تُعرض وحدها مكان أجزاء التبليغات، والعودة من المسار */}
          {mapOnly ? null : (<>
          {/* البانر: العنوان على الأخضر وصورة الكلية تتلاشى فيه */}
          <PageBanner title={content.title} subtitle={content.tagline} icon={Bell} />
          {canSend ? (
            <div className={styles.bannerTools}>
              <Link href="/notifications/compose" className={forms.primaryButton}>
                <PenLine size={16} aria-hidden /> {content.compose}
              </Link>
            </div>
          ) : null}

          <SummaryCards content={home} locale={locale} />

          {canSend ? (
            <nav className={`${ref.tabs} ${styles.slimTabs}`} role="tablist">
              {(["inbox", "sent", "map"] as const).map((key) => (
                <button key={key} type="button" role="tab" className={ref.tab} aria-selected={tab === key}
                  onClick={() => router.push(key === "inbox" ? "/notifications" : `/notifications?tab=${key}`, { scroll: false })}>
                  {key === "map" ? dictionary.geoMap.tab : content[key]}
                </button>
              ))}
            </nav>
          ) : null}
          </>)}
          {mapOnly ? (
            <GeoStatsMap source="notifications" content={dictionary.geoMap} locale={locale} />
          ) : tab === "sent" && canSend ? (
            <SentBox key="sent" content={content} locale={locale} />
          ) : (
            <InboxBox key="inbox" content={content} locale={locale} openId={Number(params.get("open")) || null} initialView={params.get("view")} />
          )}
        </div>
      )}
    </AppShell>
  );
}

function useTime(locale: Locale) {
  return new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" });
}

function initials(name: string) {
  return name.trim().slice(0, 1).toUpperCase() || "؟";
}

const PAGE_SIZE = 20;
const CATEGORIES: Category[] = ["ANNOUNCEMENT", "CIRCULAR", "MEETING", "REMINDER", "SYSTEM"];
const PERIODS = ["all", "7", "30", "90"] as const;
type Period = (typeof PERIODS)[number];
const CATEGORY_ICONS: Record<Category, typeof Bell> = {
  ANNOUNCEMENT: Megaphone,
  CIRCULAR: FileText,
  MEETING: UsersRound,
  REMINDER: BellRing,
  SYSTEM: Info,
};
type Filters = { view: InboxView; category: "" | Category; period: Period; source: string };

/** بداية الفترة الزمنية (YYYY-MM-DD) أو لا شيء. */
function sinceOf(period: Period) {
  if (period === "all") return undefined;
  const date = new Date(Date.now() - Number(period) * 86_400_000);
  return date.toISOString().slice(0, 10);
}

// --- صندوق الوارد: فلاتر جانبية وجدول (تبليغات صاحب الحساب فقط، يحددها الخادم) ---

function InboxBox({ content, locale, openId, initialView }: { content: Content; locale: Locale; openId: number | null; initialView: string | null }) {
  const startView = (VIEWS as string[]).includes(initialView ?? "") ? (initialView as InboxView) : "all";
  const empty: Filters = { view: "all", category: "", period: "all", source: "" };
  const [draft, setDraft] = useState<Filters>({ ...empty, view: startView });
  const [applied, setApplied] = useState<Filters>({ ...empty, view: startView });
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [load, setLoad] = useState<Load<InboxItem>>({ status: "loading" });
  const [current, setCurrent] = useState<InboxItem | null>(null);
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [menu, setMenu] = useState<number | null>(null);
  const time = useTime(locale);
  const reader = useRef<HTMLElement>(null);

  const reload = useCallback(async () => {
    const result = await notificationsApi.inbox({
      page, view: applied.view, search: search.trim() || undefined, source: applied.source || undefined,
      category: applied.category || undefined, since: sinceOf(applied.period),
    });
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    setLoad({ status: "error", message: userMessage(result.error, content.errors) });
  }, [page, applied, search, content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), search ? 250 : 0);
    window.addEventListener(NOTIFICATIONS_CHANGED, reload);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener(NOTIFICATIONS_CHANGED, reload);
    };
  }, [reload, search]);

  useEffect(() => {
    if (menu === null) return;
    const close = () => setMenu(null);
    document.addEventListener("click", close);
    return () => document.removeEventListener("click", close);
  }, [menu]);

  useEffect(() => {
    if (load.status !== "ready" || !openId || current?.id === openId) return;
    const found = load.page.results.find((item) => item.id === openId);
    if (found) void select(found);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [load, openId]);

  function replace(item: InboxItem) {
    setCurrent((shown) => (shown?.id === item.id ? item : shown));
    setLoad((state) => state.status === "ready"
      ? { ...state, page: { ...state.page, results: state.page.results.map((row) => (row.id === item.id ? item : row)) } }
      : state);
    window.dispatchEvent(new Event(NOTIFICATIONS_CHANGED));
  }

  async function markRead(item: InboxItem) {
    if (item.read_at) return;
    const result = await notificationsApi.read(item.id);
    if (result.ok) replace(result.data);
  }

  async function select(item: InboxItem) {
    setCurrent(item);
    window.setTimeout(() => reader.current?.scrollIntoView({ behavior: "smooth", block: "start" }), 50);
    await markRead(item);
  }

  async function acknowledge(item: InboxItem) {
    const result = await notificationsApi.acknowledge(item.id);
    if (result.ok) replace(result.data);
  }

  async function readAll() {
    await notificationsApi.readAll();
    window.dispatchEvent(new Event(NOTIFICATIONS_CHANGED));
  }

  async function readPicked() {
    const rows = load.status === "ready" ? load.page.results.filter((row) => picked.has(row.id) && !row.read_at) : [];
    await Promise.all(rows.map((row) => notificationsApi.read(row.id)));
    setPicked(new Set());
    window.dispatchEvent(new Event(NOTIFICATIONS_CHANGED));
  }

  function apply(next: Filters) {
    setApplied(next);
    setPage(1);
    setPicked(new Set());
  }

  // احتياط: إن لم يطبّق الخادم فلتر النوع أو الفترة بعد، نطبقه على الصفحة المعروضة.
  const since = sinceOf(applied.period);
  const results = load.status === "ready"
    ? load.page.results.filter((row) => (!applied.category || row.notification.category === applied.category)
      && (!since || row.notification.publish_at.slice(0, 10) >= since))
    : [];
  const allPicked = results.length > 0 && results.every((row) => picked.has(row.id));
  const toggle = (id: number) => setPicked((set) => {
    const next = new Set(set);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
  });
  const first = (page - 1) * PAGE_SIZE;
  const shownLoad: Load<InboxItem> = load.status === "ready" ? { ...load, page: { ...load.page, results } } : load;

  return (
    <>
      <div className={styles.inboxGrid}>
        <aside className={styles.filters} aria-labelledby="filters-title">
          <h2 id="filters-title" className={styles.filtersHead}><Filter size={18} aria-hidden /> {content.filtersTitle}</h2>
          <form className={styles.filtersBody} onSubmit={(event) => { event.preventDefault(); apply(draft); }}>
            <label className={styles.filterField}>
              <span><Layers size={16} aria-hidden /> {content.typeLabel}</span>
              <select value={draft.category} onChange={(event) => setDraft({ ...draft, category: event.target.value as Filters["category"] })}>
                <option value="">{content.views.all}</option>
                {CATEGORIES.map((key) => <option key={key} value={key}>{content.category[key]}</option>)}
              </select>
            </label>
            <label className={styles.filterField}>
              <span><Check size={16} aria-hidden /> {content.statusLabel}</span>
              <select value={draft.view} onChange={(event) => setDraft({ ...draft, view: event.target.value as InboxView })}>
                {VIEWS.map((key) => <option key={key} value={key}>{content.views[key]}</option>)}
              </select>
            </label>
            <label className={styles.filterField}>
              <span><CalendarDays size={16} aria-hidden /> {content.periodLabel}</span>
              <select value={draft.period} onChange={(event) => setDraft({ ...draft, period: event.target.value as Period })}>
                {PERIODS.map((key) => <option key={key} value={key}>{content.periods[key]}</option>)}
              </select>
            </label>
            <label className={styles.filterField}>
              <span><FolderOpen size={16} aria-hidden /> {content.sourceLabel}</span>
              <select value={draft.source} onChange={(event) => setDraft({ ...draft, source: event.target.value })}>
                <option value="">{content.sources.all}</option>
                <option value="halls">{content.sources.halls}</option>
              </select>
            </label>
            <button type="submit" className={styles.applyButton}><Search size={16} aria-hidden /> {content.find}</button>
            <button type="button" className={styles.resetButton} onClick={() => { setSearch(""); setDraft(empty); apply(empty); }}>
              <RotateCcw size={15} aria-hidden /> {content.reset}
            </button>
          </form>
          <span className={styles.filtersArt} aria-hidden>
            <Image src={college} alt="" fill sizes="260px" className={styles.heroImage} />
          </span>
        </aside>

        <section className={`${shell.panel} ${styles.tablePanel}`} aria-label={content.inbox}>
          <div className={styles.tableTools}>
            <label className={styles.searchBox}>
              <Search size={17} aria-hidden />
              <input type="search" value={search} placeholder={content.search} aria-label={content.search}
                onChange={(event) => { setSearch(event.target.value); setPage(1); }} />
            </label>
            <button type="button" className={styles.toolButton} disabled={!picked.size} onClick={() => void readPicked()}>
              <Eye size={15} aria-hidden /> {content.markSelected}
            </button>
            <button type="button" className={styles.toolPrimary} onClick={() => void readAll()}>
              <CheckCheck size={15} aria-hidden /> {content.markAllRead}
            </button>
          </div>

          <ListState load={shownLoad} content={content} empty={content.empty}>
            {(rows) => (
              <div className={styles.tableWrap}>
                <table className={styles.table}>
                  <thead>
                    <tr>
                      <th scope="col" className={styles.checkCell}>
                        <input type="checkbox" checked={allPicked} aria-label={content.selectAll}
                          onChange={() => setPicked(allPicked ? new Set() : new Set(rows.map((row) => row.id)))} />
                      </th>
                      <th scope="col">{content.columns.n}</th>
                      <th scope="col">{content.columns.type}</th>
                      <th scope="col">{content.columns.subject}</th>
                      <th scope="col">{content.columns.sender}</th>
                      <th scope="col">{content.columns.date}</th>
                      <th scope="col">{content.columns.state}</th>
                      <th scope="col">{content.columns.actions}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((item, index) => {
                      const notice = item.notification;
                      const TypeIcon = CATEGORY_ICONS[notice.category] ?? Bell;
                      const link = safeLink(notice.link);
                      return (
                        <tr key={item.id} data-unread={!item.read_at || undefined} aria-current={current?.id === item.id || undefined}>
                          <td className={styles.checkCell}>
                            <input type="checkbox" checked={picked.has(item.id)} aria-label={`${content.selectRow} ${notice.title}`} onChange={() => toggle(item.id)} />
                          </td>
                          <td className={styles.numCell}>{first + index + 1}</td>
                          <td>
                            <span className={styles.typeChip} data-category={notice.category}>
                              <TypeIcon size={15} aria-hidden /> {content.category[notice.category] ?? notice.category}
                            </span>
                          </td>
                          <td className={styles.subjectCell}>
                            <button type="button" onClick={() => void select(item)}>{notice.title}</button>
                            {notice.priority !== "NORMAL" ? <span className={styles.chip} data-tone={notice.priority}>{content.priority[notice.priority]}</span> : null}
                          </td>
                          <td className={styles.senderCell}><UserRound size={15} aria-hidden /> {notice.sender_title || notice.sender_name}</td>
                          <td className={styles.dateCell}><CalendarDays size={14} aria-hidden /> <time dateTime={notice.publish_at}>{time.format(new Date(notice.publish_at))}</time></td>
                          <td>
                            <span className={styles.statePill} data-read={item.read_at ? "yes" : "no"}>
                              {item.read_at ? content.readState : content.unreadState}
                            </span>
                          </td>
                          <td className={styles.actionsCell}>
                            <button type="button" className={styles.rowAction} onClick={() => void select(item)} aria-label={content.openRow} title={content.openRow}>
                              <FileText size={16} aria-hidden />
                            </button>
                            <span className={styles.moreWrap}>
                              <button type="button" className={styles.rowMore} aria-label={content.more} aria-expanded={menu === item.id}
                                onClick={(event) => { event.stopPropagation(); setMenu(menu === item.id ? null : item.id); }}>
                                <Ellipsis size={16} aria-hidden />
                              </button>
                              {menu === item.id ? (
                                <span className={styles.moreMenu} role="menu">
                                  <button type="button" role="menuitem" onClick={() => void select(item)}><FileText size={15} aria-hidden /> {content.openRow}</button>
                                  {!item.read_at ? (
                                    <button type="button" role="menuitem" onClick={() => void markRead(item)}><Eye size={15} aria-hidden /> {content.markRead}</button>
                                  ) : null}
                                  {link ? <Link href={link} role="menuitem"><ExternalLink size={15} aria-hidden /> {content.openLink}</Link> : null}
                                </span>
                              ) : null}
                            </span>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </ListState>

          {load.status === "ready" && load.page.count ? (
            <div className={styles.tableFoot}>
              <span>
                {content.showing
                  .replace("{from}", String(first + 1))
                  .replace("{to}", String(first + load.page.results.length))
                  .replace("{count}", String(load.page.count))}
              </span>
              <NumberPager page={page} count={load.page.count} onPage={(next) => { setPage(next); setPicked(new Set()); }} />
            </div>
          ) : null}
        </section>
      </div>

      {current ? (
        <section ref={reader} className={`${shell.panel} ${styles.readerPanel}`} aria-live="polite">
          <button type="button" className={styles.readerClose} onClick={() => setCurrent(null)} aria-label={content.close}><X size={18} aria-hidden /></button>
          <Reader key={current.id} item={current} content={content} locale={locale} onAcknowledge={() => void acknowledge(current)} />
        </section>
      ) : null}
    </>
  );
}

/** ترقيم الصفحات: الأولى، السابقة، الأرقام، التالية، الأخيرة. */
function NumberPager({ page, count, onPage }: { page: number; count: number; onPage: (page: number) => void }) {
  const last = Math.max(1, Math.ceil(count / PAGE_SIZE));
  const start = Math.max(1, Math.min(page - 2, last - 4));
  const pages = Array.from({ length: Math.min(5, last) }, (_, index) => start + index);
  return (
    <nav className={styles.numberPager} aria-label="pages">
      <button type="button" disabled={page === 1} onClick={() => onPage(1)} aria-label="1"><ChevronsRight size={16} aria-hidden /></button>
      <button type="button" disabled={page === 1} onClick={() => onPage(page - 1)} aria-label={String(page - 1)}><ChevronRight size={16} aria-hidden /></button>
      {pages.map((number) => (
        <button key={number} type="button" aria-current={number === page ? "page" : undefined} onClick={() => onPage(number)}>{number}</button>
      ))}
      <button type="button" disabled={page === last} onClick={() => onPage(page + 1)} aria-label={String(page + 1)}><ChevronLeft size={16} aria-hidden /></button>
      <button type="button" disabled={page === last} onClick={() => onPage(last)} aria-label={String(last)}><ChevronsLeft size={16} aria-hidden /></button>
    </nav>
  );
}

function Badges({ notice, item, content }: { notice: InboxItem["notification"]; item?: InboxItem; content: Content }) {
  return (
    <span className={styles.chips}>
      <span className={styles.chip}>{content.category[notice.category]}</span>
      {notice.priority !== "NORMAL" ? <span className={styles.chip} data-tone={notice.priority}>{content.priority[notice.priority]}</span> : null}
      {notice.requires_acknowledgement ? (
        <span className={styles.chip} data-tone={item?.acknowledged_at ? "ok" : undefined}>
          {item?.acknowledged_at ? content.acknowledged : content.requiresAck}
        </span>
      ) : null}
    </span>
  );
}

function Reader({ item, content, locale, onAcknowledge }: { item: InboxItem; content: Content; locale: Locale; onAcknowledge: () => void }) {
  const notice = item.notification;
  const time = useTime(locale);
  const link = safeLink(notice.link);
  return (
    <article className={styles.reader}>
      <Badges notice={notice} item={item} content={content} />
      <h2 className={styles.readerTitle}>{notice.title}</h2>
      <div className={styles.sender}>
        <span className={styles.avatar} aria-hidden>{initials(notice.sender_name)}</span>
        <span>
          <span className={styles.senderName}>{notice.sender_name}</span>
          {notice.sender_title ? `${notice.sender_title} · ` : ""}
          <time dateTime={notice.publish_at}>{time.format(new Date(notice.publish_at))}</time>
        </span>
      </div>
      <RichText className={styles.message} text={notice.body} />
      <Attachments files={notice.attachments} content={content} locale={locale} />
      {link ? (
        <Link href={link} className={forms.primaryButton} style={{ justifySelf: "start" }}>
          <ExternalLink size={16} aria-hidden /> {content.openLink}
        </Link>
      ) : null}
      {notice.requires_acknowledgement ? (
        item.acknowledged_at ? (
          <div className={`${styles.ackBar} ${styles.ackDone}`}>
            <span><CircleCheck size={16} aria-hidden /> {content.acknowledged} · {time.format(new Date(item.acknowledged_at))}</span>
          </div>
        ) : (
          <div className={styles.ackBar}>
            <span>{content.requiresAck}</span>
            <button type="button" className={forms.primaryButton} onClick={onAcknowledge}>
              <CircleCheck size={16} aria-hidden />
              {content.acknowledge}
            </button>
          </div>
        )
      ) : null}
    </article>
  );
}

// --- المرسَلة ---

function SentBox({ content, locale }: { content: Content; locale: Locale }) {
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState("");
  const [load, setLoad] = useState<Load<SentNotice>>({ status: "loading" });
  const [current, setCurrent] = useState<number | null>(null);

  const [draft, setDraft] = useState<{ category: "" | Category; status: "" | SentNotice["status"] }>({ category: "", status: "" });
  const [applied, setApplied] = useState(draft);
  const time = useTime(locale);
  const reader = useRef<HTMLElement>(null);

  const reload = useCallback(async () => {
    const result = await notificationsApi.sent({ page, search: search.trim() || undefined });
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    setLoad({ status: "error", message: userMessage(result.error, content.errors) });
  }, [page, search, content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), search ? 250 : 0);
    return () => window.clearTimeout(timer);
  }, [reload, search]);

  function open(id: number) {
    setCurrent(id);
    window.setTimeout(() => reader.current?.scrollIntoView({ behavior: "smooth", block: "start" }), 50);
  }

  const results = load.status === "ready"
    ? load.page.results.filter((row) => (!applied.category || row.category === applied.category) && (!applied.status || row.status === applied.status))
    : [];
  const shownLoad: Load<SentNotice> = load.status === "ready" ? { ...load, page: { ...load.page, results } } : load;
  const first = (page - 1) * PAGE_SIZE;
  const STATUSES: SentNotice["status"][] = ["PUBLISHED", "SCHEDULED", "EXPIRED", "WITHDRAWN"];

  return (
    <>
      <div className={styles.inboxGrid}>
        <aside className={styles.filters} aria-labelledby="sent-filters">
          <h2 id="sent-filters" className={styles.filtersHead}><Filter size={18} aria-hidden /> {content.filtersTitle}</h2>
          <form className={styles.filtersBody} onSubmit={(event) => { event.preventDefault(); setApplied(draft); }}>
            <label className={styles.filterField}>
              <span><Layers size={16} aria-hidden /> {content.typeLabel}</span>
              <select value={draft.category} onChange={(event) => setDraft({ ...draft, category: event.target.value as "" | Category })}>
                <option value="">{content.views.all}</option>
                {CATEGORIES.map((key) => <option key={key} value={key}>{content.category[key]}</option>)}
              </select>
            </label>
            <label className={styles.filterField}>
              <span><Check size={16} aria-hidden /> {content.statusLabel}</span>
              <select value={draft.status} onChange={(event) => setDraft({ ...draft, status: event.target.value as "" | SentNotice["status"] })}>
                <option value="">{content.views.all}</option>
                {STATUSES.map((key) => <option key={key} value={key}>{content.status[key]}</option>)}
              </select>
            </label>
            <button type="submit" className={styles.applyButton}><Search size={16} aria-hidden /> {content.find}</button>
            <button type="button" className={styles.resetButton} onClick={() => { const none = { category: "" as const, status: "" as const }; setSearch(""); setDraft(none); setApplied(none); }}>
              <RotateCcw size={15} aria-hidden /> {content.reset}
            </button>
          </form>
        </aside>

        <section className={`${shell.panel} ${styles.tablePanel}`} aria-label={content.sent}>
          <div className={styles.tableTools}>
            <label className={styles.searchBox}>
              <Search size={17} aria-hidden />
              <input type="search" value={search} placeholder={content.search} aria-label={content.search}
                onChange={(event) => { setSearch(event.target.value); setPage(1); }} />
            </label>
            <Link href="/notifications/compose" className={styles.toolPrimary}><PenLine size={15} aria-hidden /> {content.compose}</Link>
          </div>
          <ListState load={shownLoad} content={content} empty={content.sentEmpty}>
            {(rows) => (
              <div className={styles.tableWrap}>
                <table className={styles.table}>
                  <thead>
                    <tr>
                      <th scope="col">{content.columns.n}</th>
                      <th scope="col">{content.columns.type}</th>
                      <th scope="col">{content.columns.subject}</th>
                      <th scope="col">{content.columns.date}</th>
                      <th scope="col">{content.columns.state}</th>
                      <th scope="col">{content.readRate}</th>
                      <th scope="col">{content.columns.actions}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((notice, index) => {
                      const TypeIcon = CATEGORY_ICONS[notice.category] ?? Bell;
                      return (
                        <tr key={notice.id} aria-current={current === notice.id || undefined}>
                          <td className={styles.numCell}>{first + index + 1}</td>
                          <td>
                            <span className={styles.typeChip} data-category={notice.category}>
                              <TypeIcon size={15} aria-hidden /> {content.category[notice.category] ?? notice.category}
                            </span>
                          </td>
                          <td className={styles.subjectCell}>
                            <button type="button" onClick={() => open(notice.id)}>{notice.title}</button>
                            {notice.priority !== "NORMAL" ? <span className={styles.chip} data-tone={notice.priority}>{content.priority[notice.priority]}</span> : null}
                          </td>
                          <td className={styles.dateCell}>
                            {notice.status === "SCHEDULED" ? <CalendarClock size={14} aria-hidden /> : <CalendarDays size={14} aria-hidden />}{" "}
                            <time dateTime={notice.publish_at}>{time.format(new Date(notice.publish_at))}</time>
                          </td>
                          <td><span className={styles.statePill} data-sent={notice.status}>{content.status[notice.status]}</span></td>
                          <td className={styles.rateCell}>
                            <span className={styles.rateBar} aria-hidden><i style={{ inlineSize: `${readRate(notice)}%` }} /></span>
                            <small>{notice.read}/{notice.total}</small>
                          </td>
                          <td>
                            <button type="button" className={styles.rowAction} onClick={() => open(notice.id)} aria-label={content.report} title={content.report}>
                              <ChartColumn size={16} aria-hidden />
                            </button>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </ListState>
          {load.status === "ready" && load.page.count ? (
            <div className={styles.tableFoot}>
              <span>
                {content.showing
                  .replace("{from}", String(first + 1))
                  .replace("{to}", String(first + load.page.results.length))
                  .replace("{count}", String(load.page.count))}
              </span>
              <NumberPager page={page} count={load.page.count} onPage={setPage} />
            </div>
          ) : null}
        </section>
      </div>

      {current ? (
        <section ref={reader} className={`${shell.panel} ${styles.readerPanel}`}>
          <button type="button" className={styles.readerClose} onClick={() => setCurrent(null)} aria-label={content.close}><X size={18} aria-hidden /></button>
          <Report key={current} id={current} content={content} locale={locale} onChanged={() => void reload()} />
        </section>
      ) : null}
    </>
  );
}

function Report({ id, content, locale, onChanged }: { id: number; content: Content; locale: Locale; onChanged: () => void }) {
  const [notice, setNotice] = useState<SentNotice | null>(null);
  const [state, setState] = useState("all");
  const [people, setPeople] = useState<Paginated<Recipient> | null>(null);
  const [page, setPage] = useState(1);
  const [error, setError] = useState("");
  const time = useTime(locale);

  useEffect(() => {
    void notificationsApi.sentOne(id).then((result) => {
      if (result.ok) setNotice(result.data);
      else setError(userMessage(result.error, content.errors));
    });
  }, [id, content]);

  useEffect(() => {
    void notificationsApi.recipients(id, { page, state: state === "all" ? undefined : state }).then((result) => {
      if (result.ok) setPeople(result.data);
    });
  }, [id, page, state]);

  async function withdraw() {
    if (!window.confirm(content.withdrawConfirm)) return;
    const result = await notificationsApi.withdraw(id);
    if (!result.ok) return setError(userMessage(result.error, content.errors));
    setNotice({ ...notice!, ...result.data });
    onChanged();
  }

  if (error) return <p className={forms.error} role="alert">{error}</p>;
  if (!notice) return <p className={forms.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>;

  const emailRows = Object.entries(notice.email ?? {}).filter(([key]) => key !== "NONE") as [keyof Content["email"], number][];

  return (
    <article className={styles.reader}>
      <span className={styles.chips}>
        <span className={styles.chip}>{content.status[notice.status]}</span>
        <span className={styles.chip}>{content.category[notice.category]}</span>
        {notice.priority !== "NORMAL" ? <span className={styles.chip} data-tone={notice.priority}>{content.priority[notice.priority]}</span> : null}
      </span>
      <h2 className={styles.readerTitle}>{notice.title}</h2>
      <p className={forms.hint} style={{ margin: 0 }}>
        {time.format(new Date(notice.publish_at))} · {notice.audiences.map((row) => `${content.kinds[row.kind]}: ${row.label}`).join("، ")}
      </p>
      <div className={styles.metrics}>
        <div className={styles.metric}><strong>{notice.total}</strong><span>{content.recipients}</span></div>
        <div className={styles.metric}><strong>{readRate(notice)}%</strong><span>{content.readRate}</span></div>
        {notice.requires_acknowledgement ? (
          <div className={styles.metric}><strong>{notice.acknowledged}</strong><span>{content.acknowledgedCount}</span></div>
        ) : null}
        {emailRows.map(([key, value]) => (
          <div key={key} className={styles.metric}><strong>{value}</strong><span><Mail size={12} aria-hidden /> {content.email[key]}</span></div>
        ))}
      </div>
      <RichText className={styles.message} text={notice.body} />
      <Attachments files={notice.attachments} content={content} locale={locale} />
      <div className={forms.tabs} role="tablist" style={{ margin: 0 }}>
        {(["all", "unread", ...(notice.requires_acknowledgement ? ["unacknowledged"] : [])] as (keyof Content["states"])[]).map((key) => (
          <button key={key} type="button" role="tab" className={forms.tab} aria-selected={state === key} onClick={() => { setState(key); setPage(1); }}>
            {content.states[key]}
          </button>
        ))}
      </div>
      {people ? (
        <>
          <ul className={styles.people}>
            {people.results.map((person) => (
              <li key={person.id} className={styles.person}>
                <span>{person.name} <span className={styles.itemTime} dir="ltr">@{person.username}</span></span>
                <span className={styles.chips}>
                  {person.acknowledged_at ? <span className={styles.chip} data-tone="ok">{content.acknowledged}</span> : null}
                  <span className={styles.chip}>{person.read_at ? `${content.readAt} ${relativeTime(person.read_at, locale)}` : content.notRead}</span>
                </span>
              </li>
            ))}
          </ul>
          <Pager page={page} data={people} onPage={setPage} />
        </>
      ) : null}
      {notice.status !== "WITHDRAWN" ? (
        <div>
          <button type="button" className={`${forms.linkButton} ${styles.danger}`} onClick={() => void withdraw()}>
            <Undo2 size={15} aria-hidden /> {content.withdraw}
          </button>
        </div>
      ) : null}
    </article>
  );
}

// --- عناصر مشتركة ---

function Attachments({ files, content, locale }: { files: Attachment[]; content: Content; locale: Locale }) {
  const [busy, setBusy] = useState<number | null>(null);
  if (!files.length) return null;

  async function open(file: Attachment) {
    setBusy(file.id);
    const result = await notificationsApi.attachment(file.id);
    setBusy(null);
    if (!result.ok) return;
    const url = URL.createObjectURL(result.data.blob);
    window.open(url, "_blank", "noopener");
    window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  }

  return (
    <div>
      <h3 className={styles.groupTitle}>{content.attachments}</h3>
      <div className={styles.attachments}>
        {files.map((file) => {
          const Icon = file.is_image ? ImageIcon : FileText;
          return (
            <button key={file.id} type="button" className={styles.attachmentButton} onClick={() => void open(file)} disabled={busy === file.id}>
              {busy === file.id ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Icon size={16} aria-hidden />}
              <span>{file.name}</span>
              <small className={styles.itemTime}>{fileSize(file.size, locale)}</small>
            </button>
          );
        })}
      </div>
    </div>
  );
}

function ListState<T>({ load, content, empty, children }: { load: Load<T>; content: Content; empty: string; children: (results: T[]) => React.ReactNode }) {
  if (load.status === "loading") return <p className={forms.hint} role="status"><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>;
  if (load.status === "error") return <p className={forms.error} role="alert">{load.message}</p>;
  if (!load.page.results.length) return <p className={forms.empty}>{empty}</p>;
  return <>{children(load.page.results)}</>;
}

function Pager<T>({ page, data, onPage }: { page: number; data: Paginated<T>; onPage: (page: number) => void }) {
  if (!data.next && !data.previous) return null;
  return (
    <div className={styles.pager}>
      <button type="button" className={forms.linkButton} disabled={!data.previous} onClick={() => onPage(page - 1)}>‹</button>
      <span>{page} / {Math.max(1, Math.ceil(data.count / 20))}</span>
      <button type="button" className={forms.linkButton} disabled={!data.next} onClick={() => onPage(page + 1)}>›</button>
    </div>
  );
}
