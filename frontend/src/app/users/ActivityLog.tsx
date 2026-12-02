"use client";

import GeoStatsMap from "@/components/GeoStatsMap";
import {
  Activity, BarChart3, CalendarDays, CalendarRange, ChevronsLeft, ChevronsRight, Eye, Layers, LogIn, MapPinned, Clock3, Columns3, Globe, Monitor, Pencil, Plus,
  Power, Target, TrendingUp, UserRound, Download, FileDown, Filter, Search, Trash2, UsersRound, X, type LucideIcon,
} from "lucide-react";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { activityApi, saveBlob, type ActivityFilters, type ActivityPage } from "@/lib/activity";
import { usersApi, type ManagedUser } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import styles from "./activity.module.css";

type Content = Dictionary["users"]["activityLog"];
const ACTION_ICONS: Record<string, LucideIcon> = {
  LOGIN: LogIn, LOGOUT: LogIn, CREATE: Plus, UPDATE: Pencil, RESTORE: Pencil, SOFT_DELETE: Power, DELETE: Trash2, READ: Eye,
};
const ACTIONS = ["", "LOGIN", "LOGOUT", "CREATE", "UPDATE", "SOFT_DELETE", "DELETE", "RESTORE", "READ"] as const;

// --- سجل الحركة الكلي: إحصائيات، فلاتر، جدول قابل للتحديد، وتصدير CSV ---

export default function ActivityLog({ content, locale, geoMap }: { content: Content; locale: Locale; geoMap: Dictionary["geoMap"] }) {
  const [showMap, setShowMap] = useState(false);
  const [showFilters, setShowFilters] = useState(false);
  const [filters, setFilters] = useState<ActivityFilters>({});
  const [searchText, setSearchText] = useState("");
  const [page, setPage] = useState(1);
  const [data, setData] = useState<ActivityPage | "error" | null>(null);
  const [users, setUsers] = useState<ManagedUser[]>([]);
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [exporting, setExporting] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [scope, setScope] = useState<"all" | "page" | "picked">("all");
  const [columns, setColumns] = useState<Set<string> | null>(null);
  const [error, setError] = useState("");
  const day = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });
  const time = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { timeStyle: "short" });

  useEffect(() => {
    void usersApi.page({ page: 1, page_size: 100 }).then((result) => result.ok && setUsers(result.data.results));
  }, []);

  // --- البحث أثناء الكتابة: يُطبَّق بعد توقف قصير ---
  useEffect(() => {
    const next = searchText.trim() || undefined;
    if (next === filters.search) return;
    const timer = window.setTimeout(() => {
      setPage(1);
      setPicked(new Set());
      setFilters((current) => ({ ...current, search: next }));
    }, 350);
    return () => window.clearTimeout(timer);
  }, [searchText, filters.search]);

  useEffect(() => {
    let live = true;
    void activityApi.page(filters, page).then((result) => live && setData(result.ok ? result.data : "error"));
    return () => {
      live = false;
    };
  }, [filters, page]);

  const apply = (next: ActivityFilters) => {
    setPage(1);
    setPicked(new Set());
    setFilters(next);
  };

  function preset(days: number | null) {
    if (days === null) return apply({ ...filters, date_from: undefined, date_to: undefined });
    const end = new Date();
    const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - (days - 1));
    const iso = (date: Date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
    apply({ ...filters, date_from: iso(start), date_to: iso(end) });
  }

  async function exportCsv() {
    setExporting(true);
    setError("");
    const ids = scope === "picked" ? [...picked] : scope === "page" ? rows.map((row) => row.id) : undefined;
    const result = await activityApi.exportCsv(filters, ids, chosen);
    setExporting(false);
    if (!result.ok) {
      setError(result.error.kind === "validation" ? Object.values(result.error.fields)[0]?.[0] ?? content.failed : content.failed);
      return;
    }
    saveBlob(result.data.blob, result.data.filename ?? "activity.csv");
  }

  const rows = data && data !== "error" ? data.results : [];
  const pages = data && data !== "error" ? Math.max(1, Math.ceil(data.count / 25)) : 1;
  const allPicked = rows.length > 0 && rows.every((row) => picked.has(row.id));
  const summary = data && data !== "error" ? data.summary : null;
  const peak = Math.max(1, ...(summary?.per_day.map((day) => day.count) ?? [1]));
  const filtered = Object.values(filters).some((value) => value !== undefined && value !== "");
  const allColumns = data && data !== "error" ? data.columns : [];
  const chosen = columns ? allColumns.map((column) => column.key).filter((key) => columns.has(key))
    : allColumns.map((column) => column.key).filter((key) => key !== "details");
  const scopeCount = scope === "picked" ? picked.size : scope === "page" ? rows.length : summary?.total ?? 0;
  const presets: [string, number | null][] = [[content.today, 1], [content.days7, 7], [content.days30, 30], [content.anyTime, null]];

  return (
    <section className={styles.wrap}>
      {summary ? (() => {
        const active = summary.per_day.filter((row) => row.count > 0);
        const busiest = active.reduce<{ day: string; count: number } | null>((best, row) => (!best || row.count > best.count ? row : best), null);
        const first = summary.per_day[0]?.day;
        const last = summary.per_day[summary.per_day.length - 1]?.day;
        const average = summary.per_day.length ? (summary.total / summary.per_day.length).toFixed(1) : "0";
        const ticks = [peak, Math.round(peak * 0.75), Math.round(peak / 2), Math.round(peak / 4), 0];
        return (
          <>
            <div className={styles.topBar}>
              <div className={styles.pills}>
                <span><Layers size={18} aria-hidden /><b>{summary.total}</b> {content.total}</span>
                {summary.by_action.slice(0, 4).map((item) => {
                  const Icon = ACTION_ICONS[item.action] ?? Activity;
                  return <span key={item.action} data-action={item.action}><Icon size={18} aria-hidden /><b>{item.count}</b> {item.label}</span>;
                })}
              </div>
              <div className={styles.topActions}>
                <button type="button" className={styles.ghostButton} aria-expanded={showMap} onClick={() => setShowMap((open) => !open)}>
                  <MapPinned size={16} aria-hidden /> {showMap ? geoMap.hide : geoMap.show}</button>
                <button type="button" className={styles.ghostButton} aria-expanded={showFilters} onClick={() => setShowFilters((open) => !open)}>
                  <Filter size={16} aria-hidden /> {locale === "ar" ? "فلاتر متقدمة" : "Advanced filters"}</button>
                <button type="button" className={styles.exportButton} aria-expanded={exportOpen} disabled={!summary.total}
                  onClick={() => { setScope(picked.size ? "picked" : "all"); setExportOpen((open) => !open); }}>
                  <Download size={16} aria-hidden /> {content.exportCsv}
                </button>
              </div>
            </div>

            <div className={styles.overview}>
              <section className={styles.chartCard}>
                <header>
                  <div>
                    <h3><BarChart3 size={20} aria-hidden /> {content.last30}</h3>
                  </div>
                  <div className={styles.miniStats}>
                    <span><Layers size={18} aria-hidden /><b>{summary.total}</b><small>{content.total}</small></span>
                    <span><TrendingUp size={18} aria-hidden /><b>{average}</b><small>{locale === "ar" ? "معدل يومي" : "Daily average"}</small></span>
                  </div>
                </header>
                <div className={styles.plot}>
                  <div className={styles.axis} aria-hidden>{ticks.map((tick, index) => <span key={index}>{tick}</span>)}</div>
                  <div className={styles.columns}>
                    {summary.per_day.map((row, index) => (
                      <span key={row.day} className={styles.column} title={`${row.day}: ${row.count}`}>
                        <i style={{ height: `${(row.count / peak) * 100}%` }}>{row.count ? <b>{row.count}</b> : null}</i>
                        {index % 7 === 0 ? <small>{day.format(new Date(row.day))}</small> : null}
                      </span>
                    ))}
                  </div>
                </div>
              </section>

              <section className={styles.periodCard}>
                <h3><CalendarDays size={20} aria-hidden /> {locale === "ar" ? "ملخص الفترة" : "Period summary"}</h3>
                <div className={styles.range}>
                  <CalendarRange size={16} aria-hidden />
                  <span>{filters.date_from ?? first ?? "—"}</span><em>{content.to}</em><span>{filters.date_to ?? last ?? "—"}</span>
                </div>
                <dl className={styles.periodGrid}>
                  <div><dt><CalendarDays size={16} aria-hidden /> {locale === "ar" ? "أيام النشاط" : "Active days"}</dt><dd>{active.length}</dd></div>
                  <div><dt><TrendingUp size={16} aria-hidden /> {locale === "ar" ? "أكثر يوم نشاطاً" : "Busiest day"}</dt>
                    <dd>{busiest ? day.format(new Date(busiest.day)) : "—"}{busiest ? <small>{busiest.count}</small> : null}</dd></div>
                  <div><dt><UsersRound size={16} aria-hidden /> {content.accounts}</dt><dd>{summary.accounts}</dd></div>
                  <div><dt><UserRound size={16} aria-hidden /> {content.topActors}</dt>
                    <dd>{summary.top_actors[0] ? <bdi dir="ltr">@{summary.top_actors[0].username}</bdi> : "—"}{summary.top_actors[0] ? <small>{summary.top_actors[0].count}</small> : null}</dd></div>
                </dl>
              </section>
            </div>
          </>
        );
      })() : null}

      {showMap ? <GeoStatsMap source="activity" content={geoMap} locale={locale} /> : null}

      <form className={styles.filters} hidden={!showFilters} onSubmit={(event) => { event.preventDefault(); apply({ ...filters, search: searchText.trim() || undefined }); }} role="search">
        <select value={filters.user ?? ""} onChange={(event) => apply({ ...filters, user: event.target.value ? Number(event.target.value) : undefined })} aria-label={content.user}>
          <option value="">{content.allUsers}</option>
          {users.map((user) => <option key={user.id} value={user.id}>{user.display_name || user.username}</option>)}
        </select>
        <label className={styles.date}><span>{content.from}</span>
          <input type="date" value={filters.date_from ?? ""} onChange={(event) => apply({ ...filters, date_from: event.target.value || undefined })} />
        </label>
        <label className={styles.date}><span>{content.to}</span>
          <input type="date" value={filters.date_to ?? ""} onChange={(event) => apply({ ...filters, date_to: event.target.value || undefined })} />
        </label>
        {filtered ? (
          <button type="button" className={forms.linkButton} onClick={() => { setSearchText(""); apply({}); }}><X size={14} aria-hidden /> {content.clear}</button>
        ) : null}
        <div className={styles.presets}>
          <CalendarRange size={14} aria-hidden />
          {presets.map(([label, days]) => (
            <button key={label} type="button" onClick={() => preset(days)}>{label}</button>
          ))}
        </div>
      </form>

      {exportOpen ? (
        <div className={styles.exportPanel}>
          <div className={styles.exportCol}>
            <h4><FileDown size={15} aria-hidden /> {content.whatToExport}</h4>
            {([
              ["all", filtered ? content.scopeFiltered : content.scopeAll, summary?.total ?? 0],
              ["page", content.scopePage, rows.length],
              ["picked", content.scopePicked, picked.size],
            ] as const).map(([key, label, count]) => (
              <label key={key} className={styles.radio} data-disabled={count === 0 || undefined}>
                <input type="radio" name="export-scope" checked={scope === key} disabled={count === 0} onChange={() => setScope(key)} />
                <span>{label}</span><em>{count}</em>
              </label>
            ))}
            {filtered ? <p className={styles.exportNote}>{content.filtersApply}</p> : null}
          </div>
          <div className={styles.exportCol}>
            <h4><Columns3 size={15} aria-hidden /> {content.columnsTitle}</h4>
            <div className={styles.columnGrid}>
              {allColumns.map((column) => (
                <label key={column.key} className={styles.check}>
                  <input type="checkbox" checked={chosen.includes(column.key)}
                    onChange={() => setColumns(() => {
                      const next = new Set(chosen);
                      if (next.has(column.key)) next.delete(column.key);
                      else next.add(column.key);
                      return next;
                    })} />
                  <span>{column.label}</span>
                </label>
              ))}
            </div>
          </div>
          <div className={styles.exportActions}>
            <button type="button" className={styles.exportButton} disabled={exporting || !scopeCount || !chosen.length} onClick={() => void exportCsv()}>
              <Download size={15} aria-hidden /> {exporting ? content.exporting : content.exportNow.replace("{count}", String(scopeCount))}
            </button>
            <button type="button" className={forms.linkButton} onClick={() => setExportOpen(false)}>{content.close}</button>
            <small>{content.excelNote}</small>
          </div>
        </div>
      ) : null}
      {error ? <p className={forms.error} role="alert">{error}</p> : null}

      <div className={styles.tableCard}>
      <div className={styles.tableTools}>
        <label className={styles.search}>
          <Search size={16} aria-hidden />
          <input type="search" value={searchText} placeholder={content.search} onChange={(event) => setSearchText(event.target.value)} />
          {searchText ? <button type="button" className={styles.clearSearch} onClick={() => setSearchText("")} aria-label={content.clear}><X size={14} /></button> : null}
        </label>
        <label className={styles.actionPick}><Layers size={16} aria-hidden />
          <select value={filters.action ?? ""} onChange={(event) => apply({ ...filters, action: event.target.value || undefined })} aria-label={content.action}>
            {ACTIONS.map((action) => <option key={action} value={action}>{action ? content.actions[action] : content.allActions}</option>)}
          </select>
        </label>
        <span className={styles.count}>{content.matching.replace("{count}", String(summary?.total ?? 0))}
          {picked.size ? <em className={styles.pickedChip}>{content.pickedCount.replace("{count}", String(picked.size))}
            <button type="button" onClick={() => setPicked(new Set())} aria-label={content.clearPicked}><X size={12} /></button></em> : null}
        </span>
      </div>
      {data === null ? <p className={forms.hint}>{content.loading}</p> : data === "error" ? <p className={forms.error}>{content.failed}</p> : rows.length ? (
        <div className={styles.scroll}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th scope="col" className={styles.pick}>
                  <input type="checkbox" checked={allPicked} aria-label={content.pickPage}
                    onChange={() => setPicked((current) => {
                      const next = new Set(current);
                      rows.forEach((row) => (allPicked ? next.delete(row.id) : next.add(row.id)));
                      return next;
                    })} />
                </th>
                <th scope="col"><span className={styles.head}><Clock3 size={14} aria-hidden />{content.when}</span></th>
                <th scope="col"><span className={styles.head}><UserRound size={14} aria-hidden />{content.actor}</span></th>
                <th scope="col"><span className={styles.head}><Activity size={14} aria-hidden />{content.action}</span></th>
                <th scope="col"><span className={styles.head}><Target size={14} aria-hidden />{content.target}</span></th>
                <th scope="col"><span className={styles.head}><Monitor size={14} aria-hidden />{content.device}</span></th>
                <th scope="col"><span className={styles.head}><Globe size={14} aria-hidden />IP</span></th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.id} data-picked={picked.has(row.id) || undefined}>
                  <td className={styles.pick}>
                    <input type="checkbox" checked={picked.has(row.id)} aria-label={content.pickRow}
                      onChange={() => setPicked((current) => {
                        const next = new Set(current);
                        if (next.has(row.id)) next.delete(row.id);
                        else next.add(row.id);
                        return next;
                      })} />
                  </td>
                  <td className={styles.nowrap}>
                    <span className={styles.stack}><strong>{day.format(new Date(row.created_at))}</strong><small>{time.format(new Date(row.created_at))}</small></span>
                  </td>
                  <td>
                    <span className={styles.stack}><strong>{row.actor}</strong>{row.actor_username ? <small className={styles.handle}><bdi dir="ltr">@{row.actor_username}</bdi></small> : null}</span>
                  </td>
                  <td><span className={styles.action} data-action={row.action}>{(() => { const Icon = ACTION_ICONS[row.action] ?? Activity; return <Icon size={14} aria-hidden />; })()} {row.action_label}</span></td>
                  <td className={styles.target} title={row.target_label || row.target_type || undefined}><bdi>{row.target_label || row.target_type || "—"}</bdi></td>
                  <td>{row.os || row.browser ? <span className={styles.stack}><bdi className={styles.deviceMain}>{row.os || "—"}</bdi><small className={styles.handle}><bdi>{row.browser}</bdi></small></span> : <span className={styles.dim}>—</span>}</td>
                  <td><bdi dir="ltr" className={styles.dim}>{row.ip_address ?? "—"}</bdi></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className={styles.empty}>{content.empty}</p>}

      {pages > 1 ? (
        <nav className={styles.pager} aria-label={content.next}>
          <button type="button" disabled={page <= 1} onClick={() => setPage(page - 1)} aria-label={content.previous}><ChevronsRight size={16} /></button>
          {Array.from({ length: pages }, (_, index) => index + 1)
            .filter((number) => number === 1 || number === pages || Math.abs(number - page) <= 2)
            .map((number, index, list) => (
              <span key={number} className={styles.pageGroup}>
                {index > 0 && number - list[index - 1] > 1 ? <em>…</em> : null}
                <button type="button" aria-current={number === page ? "page" : undefined} onClick={() => setPage(number)}>{number}</button>
              </span>
            ))}
          <button type="button" disabled={page >= pages} onClick={() => setPage(page + 1)} aria-label={content.next}><ChevronsLeft size={16} /></button>
        </nav>
      ) : null}
      </div>
    </section>
  );
}
