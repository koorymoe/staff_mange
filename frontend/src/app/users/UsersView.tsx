"use client";

import Denied from "@/components/status/Denied";
import GeoStatsMap from "@/components/GeoStatsMap";
import { useUrlChoice } from "@/lib/use-url-state";
import { Activity, AtSign, CalendarDays, CalendarRange, TrendingUp, Filter, Layers, Zap, Globe, Hash, IdCard, Phone, Save, Tags, UserRound, Check, MonitorSmartphone, type LucideIcon, ChevronDown, ChevronLeft, ChevronRight, Copy, Eye, History, KeyRound, LoaderCircle, LogIn, LogOut, Mail, Monitor, Pencil, Plus, Power, RotateCcw, Search, ShieldCheck, Smartphone, Tablet, Trash2, UserPlus, UsersRound, X, Download, FileUp, MapPinned } from "lucide-react";
import Link from "next/link";
import { createPortal } from "react-dom";
import { useRouter, useSearchParams } from "next/navigation";
import { Fragment, useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError, Paginated } from "@/lib/api";
import {
  canViewUsers,
  createPayload,
  userFieldErrors,
  userMessage,
  userOffers,
  isOnline,
  usersApi,
  type ManagedUser,
  type NewUser,
  type UserOffers,
  type UserHistoryEntry,
  type UserOverview,
  type UserType,
} from "@/lib/users";
import { relativeTime } from "@/lib/relative-time";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import TablesView from "./TablesView";
import ActivityLog from "./ActivityLog";
import ImportView from "./ImportView";
import PasswordInput from "@/components/PasswordInput";
import { activityApi, saveBlob } from "@/lib/activity";
import { hasPermission } from "@/lib/permissions";
import tableStyles from "./tables.module.css";
import { phonesApi, type PhoneCountry } from "@/lib/account-tables";
import styles from "./users.module.css";
import items from "../administration/hr/items.module.css";
import { PageBanner } from "../profile/DocumentsHome";

type Content = Dictionary["users"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "users" | "geoMap"> };

type Load =
  | { status: "loading" }
  | { status: "unavailable"; message: string }
  | { status: "ready"; page: Paginated<ManagedUser>; types: UserType[] };

type Notice = { tone: "success" | "error"; text: string } | null;

export default function UsersView({ locale, dictionary }: Props) {
  const { users: content, home } = dictionary;
  const mapOnly = useSearchParams().get("tab") === "map";

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              {mapOnly ? (
                <>
                  <li><Link href="/users">{content.title}</Link></li>
                  <li aria-current="page">{dictionary.geoMap.tab}</li>
                </>
              ) : <li aria-current="page">{content.title}</li>}
            </ol>
          </nav>

          {mapOnly ? null : <PageBanner title={content.title} subtitle={content.description} icon={UsersRound} />}

          {canViewUsers(permissions) ? (
            <Sections geoMap={dictionary.geoMap} content={content} locale={locale} offers={userOffers(permissions)} superuser={user.is_superuser === true}
              settings={user.is_superuser === true ? "manage" : hasPermission(permissions, "accounts.manage_settings") ? "manage"
                : hasPermission(permissions, "accounts.view_settings") ? "view" : null} />
          ) : (
            <Denied text={content.deniedList} />
          )}
        </div>
      )}
    </AppShell>
  );
}

// --- تبويبا الصفحة: المستخدمون، وجداول الحسابات لمدير النظام ---

function Sections({ content, locale, offers, superuser, settings, geoMap }: {
  content: Content; locale: Locale; offers: UserOffers; superuser: boolean; settings: "view" | "manage" | null; geoMap: Dictionary["geoMap"];
}) {
  const [tab, setTab] = useUrlChoice("tab", ["users", "map", "tables", "activity", "import"] as const, "users", ["table", "gov", "district"]);
  return (
    <>
      <div className={tableStyles.tabs} role="tablist" aria-label={content.title} hidden={tab === "map"}>
        <button type="button" role="tab" aria-selected={tab === "users"} onClick={() => setTab("users")}>
          <UsersRound size={16} aria-hidden /> {content.tabs.users}
        </button>
        <button type="button" role="tab" aria-selected={tab === "map"} onClick={() => setTab("map")}>
          <MapPinned size={16} aria-hidden /> {geoMap.tab}
        </button>
        {settings ? (
          <button type="button" role="tab" aria-selected={tab === "tables"} onClick={() => setTab("tables")}>
            <ShieldCheck size={16} aria-hidden /> {content.tabs.tables}
          </button>
        ) : null}
        {superuser ? (
          <button type="button" role="tab" aria-selected={tab === "import"} onClick={() => setTab("import")}>
            <FileUp size={16} aria-hidden /> {locale === "ar" ? "استيراد" : "Import"}
          </button>
        ) : null}
        {superuser ? (
          <button type="button" role="tab" aria-selected={tab === "activity"} onClick={() => setTab("activity")}>
            <History size={16} aria-hidden /> {content.tabs.activity}
          </button>
        ) : null}
      </div>
      {tab === "users" ? <Users content={content} locale={locale} offers={offers} superuser={superuser} />
        : tab === "map" ? <GeoStatsMap source="users" content={geoMap} locale={locale} />
        : tab === "import" && superuser ? <ImportView locale={locale} />
        : tab === "activity" && superuser ? <ActivityLog content={content.activityLog} locale={locale} geoMap={geoMap} />
        : tab === "tables" && settings ? <TablesView content={content.tables} canManage={settings === "manage"} />
        : <Users content={content} locale={locale} offers={offers} superuser={superuser} />}
    </>
  );
}

function Users({ content, locale, offers, superuser }: { content: Content; locale: Locale; offers: UserOffers; superuser: boolean }) {
  const router = useRouter();
  const params = useSearchParams();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [query, setQuery] = useState<{ page: number; search: string; status: Status; size: number; activity?: string; device?: string }>({ page: 1, search: "", status: "active", size: 10 });
  const [historyFor, setHistoryFor] = useState<ManagedUser | null>(null);
  const [searchText, setSearchText] = useState("");
  const [notice, setNotice] = useState<Notice>(null);
  const [adding, setAdding] = useState(() => offers.add && params.get("new") === "1");
  const [passwordFor, setPasswordFor] = useState<number | null>(null);
  const [busy, setBusy] = useState<number | null>(null);
  const [deleting, setDeleting] = useState<ManagedUser | null>(null);

  const signedOut = useCallback(
    (error: ApiError) => {
      if (error.kind !== "unauthenticated") return false;
      router.replace("/login");
      return true;
    },
    [router],
  );

  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const [page, types] = await Promise.all([
      usersApi.page({ page: query.page, page_size: query.size, search: query.search || undefined, is_active: query.status === "all" ? undefined : query.status === "active", activity: query.activity, device: query.device }),
      usersApi.types(),
    ]);
    for (const result of [page, types]) {
      if (result.ok) continue;
      if (signedOut(result.error)) return;
      return setLoad({ status: "unavailable", message: userMessage(result.error, content) });
    }
    if (page.ok && types.ok) setLoad({ status: "ready", page: page.data, types: types.data });
  }, [content, query, signedOut]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  function replaceRow(row: ManagedUser) {
    setLoad((current) =>
      current.status === "ready"
        ? { ...current, page: { ...current.page, results: current.page.results.map((user) => (user.id === row.id ? row : user)) } }
        : current,
    );
  }

  async function toggle(user: ManagedUser) {
    if (user.is_active && !window.confirm(content.confirmDeactivate.replace("{name}", user.username))) return;
    setBusy(user.id);
    setNotice(null);
    const result = user.is_active ? await usersApi.deactivate(user.id) : await usersApi.activate(user.id);
    setBusy(null);
    if (result.ok) {
      replaceRow(result.data);
      setNotice({ tone: "success", text: user.is_active ? content.deactivated : content.activated });
    } else if (!signedOut(result.error)) {
      setNotice({ tone: "error", text: userMessage(result.error, content) });
    }
  }

  useEffect(() => {
    const wanted = searchText.trim();
    const timer = window.setTimeout(() => {
      setQuery((current) => (current.search === wanted ? current : { ...current, page: 1, search: wanted }));
    }, 300);
    return () => window.clearTimeout(timer);
  }, [searchText]);

  function search(event: FormEvent) {
    event.preventDefault();
    setQuery((current) => ({ ...current, page: 1, search: searchText.trim() }));
  }


  const dayFormat = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" });

  return (
    <>
      {deleting ? (
        <DeleteAccount user={deleting} locale={locale} onClose={() => setDeleting(null)}
          onDeleted={() => {
            setLoad((current) => current.status === "ready"
              ? { ...current, page: { ...current.page, count: current.page.count - 1, results: current.page.results.filter((row) => row.id !== deleting.id) } }
              : current);
            setNotice({ tone: "success", text: locale === "ar" ? `حُذف الحساب «${deleting.username}» نهائياً.` : `Deleted ${deleting.username}.` });
            setDeleting(null);
          }} />
      ) : null}
      <Overview content={content} picked={{ activity: query.activity, devices: query.device, status: query.status === "all" ? undefined : query.status }}
        onPick={(chart, key) => setQuery((current) => {
          if (chart === "status") return { ...current, page: 1, status: current.status === key ? "all" : (key as Status) };
          const field = chart === "activity" ? "activity" : "device";
          return { ...current, page: 1, [field]: current[field] === key ? undefined : key };
        })} />

      <section className={shell.panel}>
        {notice ? (
          <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>
            {notice.text}
          </p>
        ) : null}

        <div className={styles.toolbar} hidden={adding}>
          <form onSubmit={search} className={styles.search} role="search">
            <Search size={18} aria-hidden />
            <label className={shell.srOnly} htmlFor="users-search">{content.search}</label>
            <input id="users-search" type="search" value={searchText} onChange={(event) => setSearchText(event.target.value)} placeholder={content.search} />
          </form>
          <div className={forms.tabs} role="tablist" style={{ margin: 0 }}>
            {STATUSES.map((key) => (
              <button key={key} type="button" role="tab" className={forms.tab} aria-selected={query.status === key}
                onClick={() => setQuery((current) => ({ ...current, page: 1, status: key }))}>
                {content.statusFilter[key]}
              </button>
            ))}
          </div>
          <label className={styles.sizeSelect}>
            <span className={shell.srOnly}>{content.perPage}</span>
            <select value={query.size} onChange={(event) => setQuery((current) => ({ ...current, page: 1, size: Number(event.target.value) }))}>
              {PAGE_SIZES.map((size) => <option key={size} value={size}>{content.perPageOption.replace("{count}", String(size))}</option>)}
            </select>
          </label>
          {offers.add && !adding ? (
            <button type="button" className={forms.primaryButton} onClick={() => { setAdding(true); setNotice(null); }}>
              <UserPlus size={17} aria-hidden />
              {content.add}
            </button>
          ) : null}
        </div>

        {!adding && (query.activity || query.device) ? (
          <div className={styles.activeFilters}>
            <span>{content.filteredBy}</span>
            {query.activity ? <span className={styles.filterChip}>{content.activity[query.activity as keyof Content["activity"]]}</span> : null}
            {query.device ? <span className={styles.filterChip}>{content.devices[query.device as keyof Content["devices"]]}</span> : null}
            <button type="button" className={forms.linkButton} onClick={() => setQuery((current) => ({ ...current, page: 1, activity: undefined, device: undefined }))}>
              <X size={14} aria-hidden /> {content.clearFilter}
            </button>
          </div>
        ) : null}

        {adding && load.status === "ready" ? (
          <div className={styles.createWrap}>
            <CreateForm
              content={content}
              types={load.types}
              signedOut={signedOut}
              onCancel={() => setAdding(false)}
              onCreated={(user) => {
                setAdding(false);
                setNotice({ tone: "success", text: content.created.replace("{name}", user.username) });
                setQuery((current) => ({ ...current, page: 1 }));
                void reload();
              }}
            />
          </div>
        ) : null}

        {passwordFor !== null && load.status === "ready" ? (
          <div className={styles.formCard}>
            <PasswordForm
              content={content}
              user={load.page.results.find((user) => user.id === passwordFor)!}
              signedOut={signedOut}
              onCancel={() => setPasswordFor(null)}
              onDone={() => {
                const user = load.page.results.find((row) => row.id === passwordFor);
                setPasswordFor(null);
                setNotice({ tone: "success", text: content.passwordSet.replace("{name}", user?.username ?? "") });
              }}
            />
          </div>
        ) : null}

        {adding ? null : load.status === "loading" ? (
          <div className={styles.list} role="status" aria-label={content.loading}>
            {[0, 1, 2, 3].map((key) => <div key={key} className={styles.skeleton} />)}
          </div>
        ) : load.status === "unavailable" ? (
          <div role="alert">
            <p className={forms.error}>{load.message}</p>
            <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
              {content.retry}
            </button>
          </div>
        ) : load.page.results.length === 0 ? (
          <div className={forms.state}>
            <UsersRound size={34} strokeWidth={1.4} aria-hidden />
            <p>{query.search ? content.noMatch : content.empty}</p>
          </div>
        ) : (
          <>
            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th scope="col" title={content.columns.serial}>{content.columns.serialShort}</th>
                    <th scope="col">{content.columns.user}</th>
                    <th scope="col">{content.columns.email}</th>
                    <th scope="col">{content.columns.status}</th>
                    <th scope="col">{content.columns.lastSeen}</th>
                    <th scope="col">{content.columns.device}</th>
                    <th scope="col">{content.columns.joined}</th>
                    <th scope="col"><span className={shell.srOnly}>{content.columns.actions}</span></th>
                    {superuser ? <th scope="col">{content.columns.history}</th> : null}
                  </tr>
                </thead>
                <tbody>
                  {load.page.results.map((user, index) => {
                    const online = isOnline(user.last_seen);
                    const DeviceIcon = DEVICE_ICONS[user.last_device as keyof typeof DEVICE_ICONS] ?? Monitor;
                    return (
                      <tr key={user.id} className={styles.row} data-inactive={!user.is_active || undefined} style={{ "--i": index } as React.CSSProperties}>
                        <td className={styles.serial}>{(query.page - 1) * query.size + index + 1}</td>
                        <td>
                          <span className={styles.person}>
                            <span className={styles.avatar} data-online={online || undefined} aria-hidden>
                              {(user.display_name || user.username).trim().slice(0, 1).toUpperCase()}
                            </span>
                            <span className={styles.identity}>
                              <span className={styles.name}>{user.display_name || user.username}</span>
                              <span className={styles.chips}>
                                {user.is_superuser ? <span className={styles.chip} data-tone="gold">{content.superuser}</span> : user.is_staff ? <span className={styles.chip} data-tone="gold">{content.staff}</span> : null}
                                {user.user_types.map((type) => <span key={type.code} className={styles.chip}>{type.name}</span>)}
                              </span>
                            </span>
                          </span>
                        </td>
                        <td className={styles.email}>
                          <EmailCell username={user.username} email={user.email} content={content} />
                        </td>
                        <td>
                          <span className={styles.status} data-off={!user.is_active || undefined}>{user.is_active ? content.active : content.inactive}</span>
                        </td>
                        <td>
                          {user.last_seen ? (
                            <span className={styles.seen} data-online={online || undefined} title={dayFormat.format(new Date(user.last_seen))}>
                              {online ? content.onlineNow : relativeTime(user.last_seen, locale)}
                            </span>
                          ) : <span className={styles.muted}>{content.never}</span>}
                        </td>
                        <td>
                          {user.last_device || user.last_browser ? (
                            <span className={styles.device}>
                              <DeviceIcon size={15} aria-hidden />
                              {user.last_browser || content.devices[(user.last_device as keyof Content["devices"])] || "—"}
                            </span>
                          ) : <span className={styles.muted}>—</span>}
                        </td>
                        <td className={styles.muted}>{dayFormat.format(new Date(user.date_joined))}</td>
                        <td>
                          <span className={styles.actionGroup}>
                            {offers.setPassword && user.is_active ? (
                              <button type="button" className={styles.iconButton} title={content.setPassword} aria-label={content.setPassword}
                                onClick={() => { setPasswordFor(user.id); setNotice(null); }}>
                                <KeyRound size={16} aria-hidden />
                              </button>
                            ) : null}
                            {superuser && !user.is_active && !user.is_superuser && !user.is_staff ? (
                              <button type="button" className={styles.iconButton} data-danger title={locale === "ar" ? "حذف الحساب نهائياً" : "Delete account"}
                                aria-label={locale === "ar" ? "حذف الحساب نهائياً" : "Delete account"} onClick={() => { setNotice(null); setDeleting(user); }}>
                                <Trash2 size={16} aria-hidden />
                              </button>
                            ) : null}
                            {offers.activation ? (
                              <button type="button" className={styles.iconButton} data-danger={user.is_active || undefined}
                                title={user.is_active ? content.deactivate : content.activate} aria-label={user.is_active ? content.deactivate : content.activate}
                                disabled={busy === user.id} onClick={() => void toggle(user)}>
                                {busy === user.id ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Power size={16} aria-hidden />}
                              </button>
                            ) : null}
                          </span>
                        </td>
                        {superuser ? (
                          <td>
                            <button type="button" className={styles.historyButton} onClick={() => setHistoryFor(user)}>
                              <History size={15} aria-hidden />
                              {content.history}
                            </button>
                          </td>
                        ) : null}
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <div className={styles.tableFooter}>
              <span className={styles.muted}>
                {content.showing.replace("{shown}", String(load.page.results.length)).replace("{count}", String(load.page.count))}
              </span>
              <Pages page={query.page} pages={Math.max(1, Math.ceil(load.page.count / query.size))} labels={content}
                onPage={(page) => setQuery((current) => ({ ...current, page }))} />
            </div>
          </>
        )}
      </section>

      {historyFor ? <HistoryPanel content={content} locale={locale} user={historyFor} onClose={() => setHistoryFor(null)} /> : null}
    </>
  );
}

// --- البريد في خانة مضغوطة يُفتح عند الضغط ---

function EmailCell({ username, email, content }: { username: string; email: string; content: Content }) {
  const [spot, setSpot] = useState<{ top: number; left: number } | null>(null);
  const [copied, setCopied] = useState(false);
  const ref = useRef<HTMLSpanElement>(null);
  const pop = useRef<HTMLSpanElement>(null);
  const open = spot !== null;

  useEffect(() => {
    if (!open) return;
    const close = () => setSpot(null);
    const outside = (event: MouseEvent) => {
      const target = event.target as Node;
      if (!ref.current?.contains(target) && !pop.current?.contains(target)) close();
    };
    const escape = (event: KeyboardEvent) => event.key === "Escape" && close();
    document.addEventListener("mousedown", outside);
    document.addEventListener("keydown", escape);
    window.addEventListener("scroll", close, true);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("mousedown", outside);
      document.removeEventListener("keydown", escape);
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("resize", close);
    };
  }, [open]);

  function toggle() {
    if (open) return setSpot(null);
    const box = ref.current?.getBoundingClientRect();
    if (box) setSpot({ top: box.bottom + 6, left: box.left + box.width / 2 });
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(email);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  }

  return (
    <span ref={ref} className={styles.emailCell}>
      <span className={styles.handleText} dir="ltr">@{username}</span>
      {email ? (
        <button type="button" className={styles.mailButton} aria-expanded={open} aria-label={content.showEmail} title={content.showEmail}
          onClick={toggle}>
          <Mail size={14} aria-hidden />
        </button>
      ) : null}
      {spot ? createPortal(
        <span ref={pop} className={styles.emailPop} role="dialog" aria-label={content.columns.email} style={{ top: spot.top, left: spot.left }}>
          <span dir="ltr">{email}</span>
          <button type="button" className={styles.copyButton} onClick={() => void copy()}>
            {copied ? <Check size={14} aria-hidden /> : <Copy size={14} aria-hidden />}
            {copied ? content.copied : content.copy}
          </button>
        </span>,
        document.body,
      ) : null}
    </span>
  );
}

// --- المخططات الدائرية: النشاط، والأجهزة، والحالة ---

type Slice = { key: string; label: string; value: number; color: string };

const STATUSES = ["all", "active", "inactive"] as const;
const PAGE_SIZES = [10, 20, 50];

function Pages({ page, pages, labels, onPage }: { page: number; pages: number; labels: Content; onPage: (page: number) => void }) {
  if (pages <= 1) return null;
  const first = Math.max(1, Math.min(page - 2, pages - 4));
  const numbers = Array.from({ length: Math.min(5, pages) }, (_, index) => first + index);
  return (
    <nav className={styles.pages} aria-label={labels.pageOf.replace("{page}", String(page)).replace("{count}", String(pages))}>
      <button type="button" className={styles.pageArrow} disabled={page <= 1} aria-label={labels.previous} onClick={() => onPage(page - 1)}>
        <ChevronRight className={shell.flip} size={16} aria-hidden />
      </button>
      {numbers.map((number) => (
        <button key={number} type="button" className={styles.pageNumber} aria-current={number === page ? "page" : undefined} onClick={() => onPage(number)}>
          {number}
        </button>
      ))}
      <button type="button" className={styles.pageArrow} disabled={page >= pages} aria-label={labels.next} onClick={() => onPage(page + 1)}>
        <ChevronLeft className={shell.flip} size={16} aria-hidden />
      </button>
    </nav>
  );
}
type Status = (typeof STATUSES)[number];

const DEVICE_ICONS = { desktop: Monitor, mobile: Smartphone, tablet: Tablet };

type Picked = Partial<Record<"activity" | "devices" | "status", string>>;

function Overview({ content, picked, onPick }: { content: Content; picked: Picked; onPick: (chart: keyof Picked, key: string) => void }) {
  const [data, setData] = useState<UserOverview | "error" | null>(null);

  useEffect(() => {
    let current = true;
    void usersApi.overview().then((result) => current && setData(result.ok ? result.data : "error"));
    return () => {
      current = false;
    };
  }, []);

  if (data === "error") return null;
  const charts: { key: string; title: string; icon: LucideIcon; slices: Slice[] }[] = data ? [
    {
      key: "activity", title: content.charts.activity, icon: Activity, slices: [
        { key: "online", label: content.activity.online, value: data.activity.online, color: "var(--brand-from)" },
        { key: "today", label: content.activity.today, value: data.activity.today, color: "#2f8f5b" },
        { key: "week", label: content.activity.week, value: data.activity.week, color: "#d4a73e" },
        { key: "older", label: content.activity.older, value: data.activity.older, color: "#b9a37c" },
        { key: "never", label: content.activity.never, value: data.activity.never, color: "#e8dcc0" },
      ],
    },
    {
      key: "devices", title: content.charts.devices, icon: MonitorSmartphone, slices: [
        { key: "desktop", label: content.devices.desktop, value: data.devices.desktop, color: "var(--brand-from)" },
        { key: "mobile", label: content.devices.mobile, value: data.devices.mobile, color: "#d4a73e" },
        { key: "tablet", label: content.devices.tablet, value: data.devices.tablet, color: "#8cc79b" },
        { key: "unknown", label: content.devices.unknown, value: data.devices.unknown, color: "#d9d9d9" },
      ],
    },
    {
      key: "status", title: content.charts.status, icon: UsersRound, slices: [
        { key: "active", label: content.active, value: data.status.active, color: "var(--brand-from)" },
        { key: "inactive", label: content.inactive, value: data.status.inactive, color: "#c0392b" },
      ],
    },
  ] : [];

  return (
    <div className={styles.charts}>
      {data === null
        ? [0, 1, 2].map((key) => <div key={key} className={`${styles.chartCard} ${styles.skeleton}`} />)
        : charts.map((chart, index) => (
          <Donut key={chart.key} title={chart.title} icon={chart.icon} slices={chart.slices} total={data.total} index={index}
            picked={picked[chart.key as keyof Picked]} onPick={(key) => onPick(chart.key as keyof Picked, key)} hint={content.pickHint} />
        ))}
    </div>
  );
}

function Donut({ title, icon: Icon, slices, total, index, picked, onPick, hint }: {
  title: string; icon: LucideIcon; slices: Slice[]; total: number; index: number; picked?: string; onPick: (key: string) => void; hint: string;
}) {
  const radius = 42;
  const circumference = 2 * Math.PI * radius;
  const sum = slices.reduce((value, slice) => value + slice.value, 0) || 1;
  const segments = slices.reduce<{ slice: Slice; length: number; offset: number }[]>((rows, slice) => {
    const used = rows.reduce((value, row) => value + row.length, 0);
    return [...rows, { slice, length: (slice.value / sum) * circumference, offset: used }];
  }, []);
  const lead = slices.find((slice) => slice.key === picked) ?? slices[0];

  return (
    <section className={styles.chartCard} style={{ "--i": index } as React.CSSProperties} aria-label={title}>
      <h2 className={styles.chartTitle}><span className={styles.chartIcon} aria-hidden><Icon size={22} /></span> {title}</h2>
      <div className={styles.chartBody}>
        <svg className={styles.donut} viewBox="0 0 100 100" role="img" aria-label={slices.map((slice) => `${slice.label}: ${slice.value}`).join("، ")}>
          <circle cx="50" cy="50" r={radius} className={styles.donutTrack} />
          {segments.filter(({ slice }) => slice.value > 0).map(({ slice, length, offset }) => (
            <circle key={slice.key} cx="50" cy="50" r={radius} fill="none" stroke={slice.color} strokeWidth="13"
              strokeDasharray={`${length} ${circumference - length}`} strokeDashoffset={-offset} className={styles.donutSegment}
              data-dim={picked && picked !== slice.key ? true : undefined} onClick={() => onPick(slice.key)}>
              <title>{`${slice.label}: ${slice.value}`}</title>
            </circle>
          ))}
          <text x="50" y="49" className={styles.donutValue}>{lead.value}</text>
          <text x="50" y="62" className={styles.donutLabel}>{`/ ${total}`}</text>
        </svg>
        <ul className={styles.legend}>
          {slices.map((slice) => (
            <li key={slice.key}>
              <button type="button" className={styles.legendButton} aria-pressed={picked === slice.key} title={hint} onClick={() => onPick(slice.key)}>
                <span className={styles.swatch} style={{ background: slice.color }} aria-hidden />
                <span>{slice.label}</span>
                <strong>{slice.value}</strong>
              </button>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

// --- سجل نشاط الحساب (لمدير النظام) ---

const ACTION_LOOK: Record<string, { icon: typeof History; tone: string }> = {
  LOGIN: { icon: LogIn, tone: "green" },
  LOGOUT: { icon: LogOut, tone: "soft" },
  CREATE: { icon: Plus, tone: "green" },
  UPDATE: { icon: Pencil, tone: "gold" },
  SOFT_DELETE: { icon: Power, tone: "red" },
  DELETE: { icon: Trash2, tone: "red" },
  RESTORE: { icon: RotateCcw, tone: "gold" },
  READ: { icon: Eye, tone: "soft" },
  default: { icon: History, tone: "soft" },
};

const HISTORY_ACTIONS = ["", "LOGIN", "LOGOUT", "CREATE", "UPDATE", "SOFT_DELETE", "RESTORE", "READ"] as const;

function changeText(value: unknown): string {
  if (value === null || value === undefined || value === "") return "—";
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

function HistoryPanel({ content, locale, user, onClose }: { content: Content; locale: Locale; user: ManagedUser; onClose: () => void }) {
  const [entries, setEntries] = useState<UserHistoryEntry[] | "error" | null>(null);
  const [action, setAction] = useState("");
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState<number | null>(null);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(10);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const time = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "full", timeStyle: "medium" });
  const clock = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { timeStyle: "medium" });
  const dayShort = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { year: "numeric", month: "2-digit", day: "2-digit" });

  useEffect(() => {
    let current = true;
    void usersApi.history(user.id, { action: action || undefined, limit: 300 }).then((result) => current && setEntries(result.ok ? result.data : "error"));
    return () => {
      current = false;
    };
  }, [user.id, action]);

  useEffect(() => {
    const escape = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    document.addEventListener("keydown", escape);
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", escape);
      document.body.style.overflow = "";
    };
  }, [onClose]);

  const wanted = query.trim().toLowerCase();
  const shown = Array.isArray(entries)
    ? entries.filter((entry) => !wanted || [entry.action_label, entry.target_label, entry.target_type, entry.actor, entry.ip_address, entry.browser, entry.os]
      .some((value) => String(value ?? "").toLowerCase().includes(wanted)))
    : [];
  const counts = Array.isArray(entries) ? entries.reduce<Record<string, number>>((all, entry) => ({ ...all, [entry.action]: (all[entry.action] ?? 0) + 1 }), {}) : {};
  const latest = Array.isArray(entries) && entries.length ? entries[0] : null;

  return createPortal(
    <div className={styles.historyPage} role="dialog" aria-modal="true" aria-labelledby="history-title">
      <header className={styles.historyHeader}>
        <span className={styles.historyAvatar} aria-hidden>{(user.display_name || user.username).trim().slice(0, 1).toUpperCase()}</span>
        <div className={styles.historyWho}>
          <h2 id="history-title"><History size={18} aria-hidden /> {content.history}</h2>
          <p>{user.display_name || user.username} · <span dir="ltr">@{user.username}</span>
            {latest ? <> · {content.lastActivity} {relativeTime(latest.created_at, locale)}</> : null}</p>
        </div>
        <button type="button" className={styles.historyClose} aria-label={content.cancel} onClick={onClose}><X size={18} aria-hidden /></button>
      </header>

      <div className={styles.historyBar}>
      <div className={styles.historyStats}>
        <span className={styles.historyStat}><strong>{Array.isArray(entries) ? entries.length : "…"}</strong>{content.statTotal}</span>
        {(["LOGIN", "CREATE", "UPDATE", "SOFT_DELETE"] as const).map((code) => {
          const look = ACTION_LOOK[code];
          const Icon = look.icon;
          return (
            <button key={code} type="button" className={styles.historyStat} data-tone={look.tone} aria-pressed={action === code}
              onClick={() => { setEntries(null); setAction(action === code ? "" : code); }}>
              <Icon size={14} aria-hidden /><strong>{counts[code] ?? 0}</strong>{content.actions[code]}
            </button>
          );
        })}
      </div>
      <div className={styles.historyActions}>
        <button type="button" className={styles.filterToggle} aria-expanded={filtersOpen} onClick={() => setFiltersOpen((value) => !value)}>
          <Filter size={16} aria-hidden /> {locale === "ar" ? "فلاتر متقدمة" : "Advanced filters"}</button>
        <button type="button" className={styles.historyExport} onClick={() => {
          void activityApi.exportCsv({ user: user.id }).then((result) => result.ok && saveBlob(result.data.blob, result.data.filename ?? `activity-${user.username}.csv`));
        }}><Download size={16} aria-hidden /> {content.activityLog.exportUser}</button>
      </div>
      </div>

      {Array.isArray(entries) && entries.length ? <ActivityInsights entries={entries} locale={locale} content={content} /> : null}

      <div className={styles.historyTools} data-open={filtersOpen || undefined}>
        <label className={styles.search}>
          <Search size={17} aria-hidden />
          <input type="search" value={query} placeholder={content.historySearch} aria-label={content.historySearch} onChange={(event) => { setQuery(event.target.value); setPage(1); }} />
        </label>
        <label className={styles.sizeSelect}>
          <span className={shell.srOnly}>{content.historyAction}</span>
          <select value={action} onChange={(event) => { setEntries(null); setAction(event.target.value); }}>
            {HISTORY_ACTIONS.map((code) => <option key={code} value={code}>{code ? content.actions[code] : content.allActions}</option>)}
          </select>
        </label>
        {Array.isArray(entries) ? <span className={styles.muted}>{content.historyCount.replace("{count}", String(shown.length))}</span> : null}
      </div>

      {entries === null ? (
        <div className={styles.list}>{[0, 1, 2, 3].map((key) => <div key={key} className={styles.skeleton} />)}</div>
      ) : entries === "error" ? (
        <p className={forms.error}>{content.failed}</p>
      ) : shown.length === 0 ? (
        <div className={forms.state}><History size={34} strokeWidth={1.4} aria-hidden /><p>{content.noHistory}</p></div>
      ) : (
        <div className={styles.historyTableCard}>
          <div className={styles.historyScroll}>
          <table className={styles.historyTable}>
            <thead>
              <tr>
                <th>#</th>
                <th><CalendarDays size={15} aria-hidden /> {locale === "ar" ? "الوقت والتاريخ" : "Time"}</th>
                <th><Globe size={15} aria-hidden /> {locale === "ar" ? "عنوان IP" : "IP"}</th>
                <th><Monitor size={15} aria-hidden /> {content.detailDevice}</th>
                <th><Zap size={15} aria-hidden /> {content.historyAction}</th>
                <th><Layers size={15} aria-hidden /> {content.detailTarget}</th>
                <th><UserRound size={15} aria-hidden /> {locale === "ar" ? "المستخدم" : "User"}</th>
                <th><span className={shell.srOnly}>{content.columns.actions}</span></th>
              </tr>
            </thead>
            <tbody>
              {shown.slice((page - 1) * size, page * size).map((entry, index) => {
                const changes = Object.entries(entry.changes ?? {});
                const look = ACTION_LOOK[entry.action] ?? ACTION_LOOK.default;
                const Icon = look.icon;
                const DeviceIcon = DEVICE_ICONS[entry.device as keyof typeof DEVICE_ICONS] ?? Monitor;
                const kind = content.targets[entry.target_type as keyof Content["targets"]] ?? entry.target_type;
                const at = new Date(entry.created_at);
                return (
                  <Fragment key={entry.id}>
                    <tr data-open={open === entry.id || undefined}>
                      <td className={styles.muted}>{(page - 1) * size + index + 1}</td>
                      <td className={styles.whenCell}><CalendarDays size={14} aria-hidden /> <span title={time.format(at)}>{clock.format(at)}</span> <span>{dayShort.format(at)}</span></td>
                      <td><bdi dir="ltr">{entry.ip_address || "—"}</bdi></td>
                      <td className={styles.deviceCell}>{entry.os || entry.browser ? <><span className={styles.deviceIcon} aria-hidden><DeviceIcon size={13} /></span>{[entry.os, entry.browser].filter(Boolean).join(" · ")}</> : "—"}</td>
                      <td><span className={styles.actionPill} data-tone={look.tone}><Icon size={14} aria-hidden /> {entry.action_label}</span></td>
                      <td className={styles.targetCell} title={entry.target_type ? `${content.onTarget.replace("{kind}", kind)} ${entry.target_label || ""}` : undefined}>
                        {entry.target_type ? <><Layers size={14} aria-hidden /> {entry.target_label || kind || `#${entry.target_id ?? ""}`}</> : "—"}</td>
                      <td className={styles.actorCell}><span className={styles.actorIcon} aria-hidden><UserRound size={13} /></span>
                        {entry.direction === "by" ? content.byThemselves : entry.actor || content.system}</td>
                      <td>
                        <button type="button" className={styles.rowMore} aria-expanded={open === entry.id} aria-label={content.showDetails.replace("{count}", String(changes.length))}
                          onClick={() => setOpen(open === entry.id ? null : entry.id)}>
                          {changes.length ? <span className={styles.rowCount}>{changes.length}</span> : null}
                          <ChevronDown size={16} aria-hidden />
                        </button>
                      </td>
                    </tr>
                    {open === entry.id ? (
                      <tr className={styles.detailRow}><td colSpan={8}>
                        <div className={styles.rowDetails}>
                          <dl className={styles.detailFacts}>
                            <div><dt>{content.detailTime}</dt><dd>{time.format(at)}</dd></div>
                            <div><dt>{content.detailTarget}</dt><dd><bdi dir="ltr">{entry.target_app ? `${entry.target_app}.${entry.target_type} #${entry.target_id ?? "—"}` : "—"}</bdi></dd></div>
                            <div><dt>{content.detailDevice}</dt><dd>{[content.devices[entry.device as keyof Content["devices"]], entry.os, entry.browser].filter(Boolean).join(" · ") || "—"}</dd></div>
                            <div><dt>IP</dt><dd><bdi dir="ltr">{entry.ip_address || "—"}</bdi></dd></div>
                          </dl>
                          {changes.length ? (
                            <table className={styles.changeTable}>
                              <colgroup><col className={styles.colField} /><col /><col /></colgroup>
                              <thead><tr><th>{content.changeField}</th><th>{content.changeOld}</th><th>{content.changeNew}</th></tr></thead>
                              <tbody>
                                {changes.map(([key, value]) => {
                                  const pair = value && typeof value === "object" && "old" in (value as object) && "new" in (value as object) ? (value as { old: unknown; new: unknown }) : null;
                                  return (
                                    <tr key={key}>
                                      <td><code dir="ltr">{key}</code></td>
                                      <td><del dir="auto">{pair ? changeText(pair.old) : "—"}</del></td>
                                      <td><ins dir="auto">{pair ? changeText(pair.new) : changeText(value)}</ins></td>
                                    </tr>
                                  );
                                })}
                              </tbody>
                            </table>
                          ) : null}
                          {entry.user_agent ? <p className={styles.agent} dir="ltr">{entry.user_agent}</p> : null}
                        </div>
                      </td></tr>
                    ) : null}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
          </div>
          <div className={styles.historyFoot}>
            <label className={styles.sizeSelect}>
              <span className={shell.srOnly}>{content.perPage}</span>
              <select value={size} onChange={(event) => { setSize(Number(event.target.value)); setPage(1); }}>
                {[10, 25, 50].map((option) => <option key={option} value={option}>{content.perPageOption.replace("{count}", String(option))}</option>)}
              </select>
            </label>
            <Pages page={page} pages={Math.max(1, Math.ceil(shown.length / size))} labels={content} onPage={setPage} />
          </div>
        </div>
      )}
    </div>,
    document.body,
  );
}

// --- إحصائيات الحركة وتواريخها: نشاط آخر 30 يوماً ---

const CHART_KINDS = [
  { key: "login", codes: ["LOGIN", "LOGOUT"] },
  { key: "create", codes: ["CREATE"] },
  { key: "update", codes: ["UPDATE", "RESTORE"] },
  { key: "remove", codes: ["SOFT_DELETE", "DELETE"] },
  { key: "other", codes: [] as string[] },
] as const;
type ChartKind = (typeof CHART_KINDS)[number]["key"];

function kindOf(action: string): ChartKind {
  return CHART_KINDS.find((kind) => (kind.codes as readonly string[]).includes(action))?.key ?? "other";
}

function ActivityInsights({ entries, locale, content }: { entries: UserHistoryEntry[]; locale: Locale; content: Content }) {
  const dayKey = (date: Date) => `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
  const perDay = new Map<string, Record<ChartKind, number>>();
  for (const entry of entries) {
    const key = dayKey(new Date(entry.created_at));
    const row = perDay.get(key) ?? { login: 0, create: 0, update: 0, remove: 0, other: 0 };
    row[kindOf(entry.action)] += 1;
    perDay.set(key, row);
  }
  const total = (row?: Record<ChartKind, number>) => (row ? Object.values(row).reduce((sum, value) => sum + value, 0) : 0);
  const today = new Date();
  const days = Array.from({ length: 30 }, (_, index) => {
    const date = new Date(today.getFullYear(), today.getMonth(), today.getDate() - (29 - index));
    const row = perDay.get(dayKey(date));
    return { date, row, count: total(row) };
  });
  const peak = Math.max(1, ...days.map((day) => day.count));
  const inPeriod = days.reduce((sum, day) => sum + day.count, 0);
  const short = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { day: "numeric", month: "short" });
  const long = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" });
  const busiest = [...perDay.entries()].sort((a, b) => total(b[1]) - total(a[1]))[0];
  const busiestDate = busiest ? (() => { const [y, m, d] = busiest[0].split("-").map(Number); return new Date(y, m, d); })() : null;
  const first = entries.length ? entries[entries.length - 1] : null;
  const last = entries.length ? entries[0] : null;
  const ips = new Set(entries.map((entry) => entry.ip_address).filter(Boolean)).size;
  const devices = new Set(entries.map((entry) => [entry.os, entry.browser].filter(Boolean).join(" ")).filter(Boolean)).size;

  const facts: [string, string, LucideIcon][] = [
    [content.factActiveDays, content.daysValue.replace("{count}", String(perDay.size)), CalendarDays],
    [content.factBusiest, busiestDate ? content.busiestValue.replace("{day}", short.format(busiestDate)).replace("{count}", String(total(busiest![1]))) : "—", TrendingUp],
    [content.factIps, String(ips), Globe],
    [content.factDevices, String(devices), Monitor],
  ];

  return (
    <section className={styles.insights}>
      <div className={styles.chartBox}>
        <div className={styles.chartHead}>
          <div>
            <h3>{content.chartTitle}</h3>
            <p>{content.chartNote}</p>
          </div>
          <div className={styles.chartTotals}>
            <span><strong>{inPeriod}</strong>{content.chartTotal}</span>
            <span><strong>{(inPeriod / 30).toFixed(1)}</strong>{content.chartAverage}</span>
          </div>
        </div>

        <div className={styles.chartArea}>
          <div className={styles.scale} aria-hidden>
            <span>{peak}</span>
            <span>{Math.round(peak / 2)}</span>
            <span>0</span>
          </div>
          <div className={styles.bars} role="img" aria-label={content.chartTitle}>
            {days.map(({ date, row, count }, index) => (
              <span key={index} className={styles.barCol}
                title={`${short.format(date)} — ${count} ${content.chartUnit}${row ? `\n${CHART_KINDS.filter((kind) => row[kind.key]).map((kind) => `${content.chartKinds[kind.key]}: ${row[kind.key]}`).join("\n")}` : ""}`}>
                {count ? <span className={styles.barValue}>{count}</span> : null}
                <span className={styles.stack} data-empty={count === 0 || undefined} style={{ height: `${(count / peak) * 100}%`, "--i": index } as React.CSSProperties}>
                  {row ? CHART_KINDS.filter((kind) => row[kind.key]).map((kind) => (
                    <span key={kind.key} className={styles.segment} data-kind={kind.key} style={{ flexGrow: row[kind.key] }} />
                  )) : null}
                </span>
              </span>
            ))}
          </div>
        </div>
        <div className={styles.barAxis}>
          <span>{short.format(days[0].date)}</span>
          <span>{short.format(days[14].date)}</span>
          <span>{content.today} · {short.format(days[29].date)}</span>
        </div>

        <ul className={styles.chartLegend}>
          {CHART_KINDS.map((kind) => (
            <li key={kind.key}><span className={styles.legendDot} data-kind={kind.key} aria-hidden />{content.chartKinds[kind.key]}</li>
          ))}
        </ul>
      </div>

      <div className={styles.factGrid}>
        <h3 className={styles.factTitle}><CalendarDays size={18} aria-hidden /> {locale === "ar" ? "ملخص الفترة" : "Period summary"}</h3>
        <div className={styles.factRange}>
          <CalendarRange size={16} aria-hidden />
          <span><small>{content.factFirst}</small>{first ? long.format(new Date(first.created_at)) : "—"}</span>
          <span><small>{content.factLast}</small>{last ? long.format(new Date(last.created_at)) : "—"}</span>
        </div>
        <dl className={styles.factTiles}>
          {facts.map(([label, value, Icon]) => (
            <div key={label}><span aria-hidden><Icon size={18} /></span><dt>{label}</dt><dd>{value}</dd></div>
          ))}
        </dl>
      </div>
    </section>
  );
}

const EMPTY: NewUser = {
  username: "",
  password: "",
  email: "",
  first_name: "",
  last_name: "",
  display_name: "",
  student_number: "",
  employee_number: "",
  user_types: [],
  phone: "",
  phone_country: null,
};

type TextField = Exclude<keyof NewUser, "user_types" | "phone" | "phone_country">;
const TEXT_FIELDS: { name: TextField; type?: string; ltr?: boolean }[] = [
  { name: "username", ltr: true },
  { name: "display_name" },
  { name: "first_name" },
  { name: "last_name" },
  { name: "email", type: "email", ltr: true },
  { name: "student_number", ltr: true },
  { name: "employee_number", ltr: true },
  { name: "password", type: "password", ltr: true },
];

// --- أقسام نموذج الإضافة؛ الأرقام تظهر حسب نوع المستخدم المختار ---
const GROUPS: { key: "account" | "name" | "numbers"; fields: TextField[] }[] = [
  { key: "account", fields: ["username", "email", "password"] },
  { key: "name", fields: ["first_name", "last_name", "display_name"] },
  { key: "numbers", fields: [] },
];

function numberFields(types: string[]): TextField[] {
  const fields: TextField[] = [];
  if (types.includes("student")) fields.push("student_number");
  if (types.includes("employee") || types.includes("teaching_staff")) fields.push("employee_number");
  return fields;
}

function CreateForm({
  content,
  types,
  signedOut,
  onCancel,
  onCreated,
}: {
  content: Content;
  types: UserType[];
  signedOut: (error: ApiError) => boolean;
  onCancel: () => void;
  onCreated: (user: ManagedUser) => void;
}) {
  const [input, setInput] = useState<NewUser>(EMPTY);
  const [countries, setCountries] = useState<PhoneCountry[]>([]);
  const [error, setError] = useState<ApiError | null>(null);

  useEffect(() => {
    let live = true;
    void phonesApi.countries().then((result) => {
      if (!live || !result.ok) return;
      setCountries(result.data);
      const fallback = result.data.find((row) => row.is_default) ?? result.data[0];
      if (fallback) setInput((current) => ({ ...current, phone_country: current.phone_country ?? fallback.id }));
    });
    return () => {
      live = false;
    };
  }, []);
  const [saving, setSaving] = useState(false);
  const { fields, general } = userFieldErrors(error);
  const generalMessages = error && error.kind !== "validation" ? [userMessage(error, content)] : general;

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    const result = await usersApi.create(createPayload(input));
    setSaving(false);
    if (result.ok) onCreated(result.data);
    else if (!signedOut(result.error)) setError(result.error);
  }

  const groupLook: Record<string, LucideIcon> = { account: AtSign, name: UserRound, numbers: Hash };
  const fieldLook: Record<string, LucideIcon> = {
    username: AtSign, email: Mail, password: KeyRound, first_name: UserRound, last_name: UserRound, display_name: IdCard, student_number: Hash, employee_number: Hash,
  };
  const groups = GROUPS.filter((group) => group.key !== "numbers" || numberFields(input.user_types).length);
  const ar = content.cancel === "إلغاء";

  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={submit} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><UserPlus size={18} /></span>
        <strong>{content.add}</strong>
        <button type="button" className={items.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
        <section className={items.formGroup}>
          <h4><b>1</b><span><UsersRound size={18} aria-hidden /> {ar ? "نوع الحساب" : "Account type"}</span></h4>
          <div className={items.grid3}>
            <div className={`${items.field} ${items.wide}`}>
              <span><i className={items.labelIcon} aria-hidden><Tags size={14} /></i> {content.fields.user_types} *</span>
              <div className={styles.typeChoices}>
                {types.map((type) => (
                  <label key={type.code} className={styles.typeChoice}>
                    {/* نوع واحد لكل حساب (توجيه الكلية): تدريسي أو موظف أو طالب؛ والصلاحيات تُعطى من النظام */}
                    <input type="radio" name="user-type" checked={input.user_types.includes(type.code)}
                      onChange={() => setInput({ ...input, user_types: [type.code] })} />
                    <span>{type.name}</span>
                  </label>
                ))}
              </div>
              {fields.user_types ? <small className={items.fieldError}>{fields.user_types}</small> : null}
            </div>
            <label className={items.field}>
              <span><i className={items.labelIcon} aria-hidden><Globe size={14} /></i> {content.fields.phone_country}</span>
              <select value={input.phone_country ?? ""} onChange={(event) => setInput({ ...input, phone_country: Number(event.target.value) })}>
                {countries.map((row) => <option key={row.id} value={row.id}>+{row.calling_code} {row.name}</option>)}
              </select>
              {fields.phone_country ? <small className={items.fieldError}>{fields.phone_country}</small> : null}
            </label>
            <label className={items.field}>
              <span><i className={items.labelIcon} aria-hidden><Phone size={14} /></i> {content.fields.phone} *</span>
              <input dir="ltr" inputMode="tel" autoComplete="off" placeholder="07XX XXX XXXX" value={input.phone}
                onChange={(event) => setInput({ ...input, phone: event.target.value })} aria-invalid={!!fields.phone || undefined} />
              {fields.phone ? <small className={items.fieldError}>{fields.phone}</small> : <small className={forms.hint}>{content.phoneHint}</small>}
            </label>
          </div>
        </section>

        {groups.map((group, index) => {
          const GroupIcon = groupLook[group.key];
          return (
            <section key={group.key} className={items.formGroup}>
              <h4><b>{index + 2}</b><span><GroupIcon size={18} aria-hidden /> {content.groups[group.key]}</span></h4>
              <div className={items.grid3}>
                {(group.key === "numbers" ? numberFields(input.user_types) : group.fields).map((name) => {
                  const meta = TEXT_FIELDS.find((field) => field.name === name)!;
                  const hint = name === "password" ? content.passwordHint : name === "display_name" ? content.displayNameHint : "";
                  const Icon = fieldLook[name] ?? UserRound;
                  return (
                    <label key={name} className={items.field}>
                      <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {content.fields[name]}{name === "username" ? " *" : ""}</span>
                      {name === "password" ? (
                        <PasswordInput value={input.password ?? ""} invalid={!!fields.password}
                          onChange={(password) => setInput({ ...input, password })} />
                      ) : (
                      <input type={meta.type ?? "text"} value={input[name] ?? ""} onChange={(event) => setInput({ ...input, [name]: event.target.value })}
                        dir={meta.ltr ? "ltr" : undefined} autoComplete="off" required={name === "username"}
                        placeholder={name === "display_name" ? [input.first_name, input.last_name].filter(Boolean).join(" ") || undefined : undefined}
                        aria-invalid={!!fields[name] || undefined} />
                      )}
                      {fields[name] ? <small className={items.fieldError}>{fields[name]}</small> : hint ? <small className={forms.hint}>{hint}</small> : null}
                    </label>
                  );
                })}
              </div>
            </section>
          );
        })}
      </div>

      {generalMessages.length ? <p className={forms.error} role="alert">{generalMessages.join(" ")}</p> : null}

      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={onCancel} disabled={saving}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton} disabled={saving || !input.username.trim() || !input.phone.trim() || !input.user_types.length}>
          <Save size={16} aria-hidden /> {saving ? content.saving : (ar ? "حفظ المستخدم" : content.create)}
        </button>
      </footer>
    </form>
  );
}

function PasswordForm({
  content,
  user,
  signedOut,
  onCancel,
  onDone,
}: {
  content: Content;
  user: ManagedUser;
  signedOut: (error: ApiError) => boolean;
  onCancel: () => void;
  onDone: () => void;
}) {
  const [password, setPassword] = useState("");
  const [error, setError] = useState<ApiError | null>(null);
  const [saving, setSaving] = useState(false);
  const { fields, general } = userFieldErrors(error);
  const generalMessages = error && error.kind !== "validation" ? [userMessage(error, content)] : general;

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    const result = await usersApi.setPassword(user.id, password);
    setSaving(false);
    if (result.ok) onDone();
    else if (!signedOut(result.error)) setError(result.error);
  }

  return (
    <form className={forms.form} onSubmit={submit} noValidate>
      <label className={forms.field}>
        <span>{content.newPasswordFor.replace("{name}", user.username)}</span>
        <PasswordInput value={password} onChange={setPassword} invalid={!!fields.password} />
        {fields.password ? <small className={forms.fieldError}>{fields.password}</small> : null}
      </label>
      {generalMessages.length ? (
        <p className={forms.error} role="alert">
          {generalMessages.join(" ")}
        </p>
      ) : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={saving || !password}>
          {saving ? content.saving : content.save}
        </button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel} disabled={saving}>
          {content.cancel}
        </button>
      </div>
    </form>
  );
}

// --- حذف حساب نهائياً (مدير النظام فقط): يعرض ما سيُحذف وما يمنع، ثم يطلب كتابة اسم المستخدم للتأكيد ---

function DeleteAccount({ user, locale, onClose, onDeleted }: { user: ManagedUser; locale: Locale; onClose: () => void; onDeleted: () => void }) {
  const ar = locale === "ar";
  const [plan, setPlan] = useState<{ deletes: Record<string, number>; blockers: Record<string, number> } | "error" | null>(null);
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");

  useEffect(() => {
    let live = true;
    void usersApi.deleteCheck(user.id).then((result) => {
      if (!live) return;
      if (result.ok) setPlan(result.data);
      else {
        setPlan("error");
        setProblem(result.error.kind === "validation" ? Object.values(result.error.fields).flat().join(" ") : (ar ? "تعذّر الفحص." : "Check failed."));
      }
    });
    return () => { live = false; };
  }, [user.id, ar]);

  async function remove() {
    setBusy(true);
    setProblem("");
    const result = await usersApi.remove(user.id, typed.trim());
    setBusy(false);
    if (result.ok) return onDeleted();
    setProblem(result.error.kind === "validation" ? Object.values(result.error.fields).flat().join(" ") : (ar ? "تعذّر الحذف." : "Delete failed."));
  }

  const blocked = plan && plan !== "error" && Object.keys(plan.blockers).length > 0;
  return createPortal(
    <div className={styles.deleteBackdrop} role="presentation" onClick={onClose}>
      <div className={styles.deleteDialog} role="dialog" aria-modal="true" aria-labelledby="delete-title" onClick={(event) => event.stopPropagation()}>
        <h2 id="delete-title"><Trash2 size={18} aria-hidden /> {ar ? `حذف الحساب «${user.username}» نهائياً` : `Delete ${user.username}`}</h2>
        <p>{ar ? "الحذف لا يُسترجع. يُحذف الحساب وملفه وما يخصه من بيانات التجربة، ويُسجَّل في سجل التدقيق."
          : "This cannot be undone. The account, its profile and its own test data are deleted and audited."}</p>
        {plan === null ? <p><LoaderCircle size={16} className={shell.spinner} aria-hidden /> {ar ? "يفحص ما يرتبط بالحساب…" : "Checking…"}</p> : null}
        {blocked ? (
          <div className={forms.error} role="alert">
            {ar ? "لا يُحذف: الحساب مرتبط بسجلات حقيقية في النظام، فيبقى معطّلاً حفاظاً على التاريخ:" : "Cannot delete — linked to real records:"}
            <ul>{Object.entries((plan as { blockers: Record<string, number> }).blockers).map(([label, n]) => <li key={label}>{label} × {n}</li>)}</ul>
          </div>
        ) : null}
        {plan && plan !== "error" && !blocked ? (
          <label className={styles.deleteConfirm}>
            {ar ? `اكتب اسم المستخدم «${user.username}» للتأكيد` : `Type “${user.username}” to confirm`}
            <input value={typed} dir="ltr" autoFocus onChange={(event) => setTyped(event.target.value)} />
          </label>
        ) : null}
        {problem ? <p className={forms.error} role="alert">{problem}</p> : null}
        <div className={styles.deleteActions}>
          <button type="button" className={forms.linkButton} onClick={onClose}>{ar ? "إلغاء" : "Cancel"}</button>
          {plan && plan !== "error" && !blocked ? (
            <button type="button" className={styles.deleteButton} disabled={busy || typed.trim() !== user.username} onClick={() => void remove()}>
              {busy ? <LoaderCircle size={16} className={shell.spinner} aria-hidden /> : <Trash2 size={16} aria-hidden />} {ar ? "احذف نهائياً" : "Delete permanently"}
            </button>
          ) : null}
        </div>
      </div>
    </div>,
    document.body,
  );
}
