"use client";

import {
  AlertTriangle, CalendarCheck, CalendarClock, CalendarDays, CalendarRange, Clock, FileSpreadsheet, Hourglass, LoaderCircle, Plus,
  Printer, RefreshCw, Search, UserRoundCheck, UsersRound,
} from "lucide-react";
import Link from "next/link";
import { useCallback, useMemo, useState, type ReactNode } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { amount, dashboardApi, exportDashboard, matches, monthGrid, type DashRow, type Dashboard, type Period } from "@/lib/leaves";
import { userMessage } from "@/lib/users";
import styles from "./dashboard.module.css";
import { Failure, Loading, RoutingBadge, useLoad, type Content } from "./shared";

const PERIODS: Period[] = ["today", "week", "month"];

export function DashboardTab({ content, locale, onNewRequest, onOpenTeam }: {
  content: Content; locale: Locale; onNewRequest: () => void; onOpenTeam: () => void;
}) {
  const [period, setPeriod] = useState<Period>("today");
  const [unit, setUnit] = useState<number | null>(null);
  const fetcher = useCallback(() => dashboardApi(period, unit), [period, unit]);
  const { load, reload } = useLoad(fetcher, content);

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "failed") return <Failure message={load.message} onRetry={() => void reload()} content={content} />;
  const data = load.data;
  return data.mode === "team" ? (
    <Team data={data} content={content} locale={locale} period={period} setPeriod={setPeriod} unit={unit} setUnit={setUnit}
      onNewRequest={onNewRequest} onOpenTeam={onOpenTeam} onRefresh={() => void reload()} />
  ) : (
    <Personal data={data} content={content} locale={locale} onNewRequest={onNewRequest} />
  );
}

function fmt(value: string, locale: Locale, options: Intl.DateTimeFormatOptions = { day: "numeric", month: "short" }) {
  return new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", options).format(new Date(value));
}

function initials(name: string) {
  return name.trim().split(/\s+/).slice(0, 2).map((part) => part[0]).join("");
}

function Stat({ icon, value, label, hint, tone, onClick }: {
  icon: ReactNode; value: ReactNode; label: string; hint?: string; tone: string; onClick?: () => void;
}) {
  const body = (
    <>
      <span className={styles.statIcon} aria-hidden>{icon}</span>
      <span className={styles.statText}>
        <span className={styles.statValue}>{value}</span>
        <span className={styles.statLabel}>{label}</span>
        {hint ? <span className={styles.statHint}>{hint}</span> : null}
      </span>
    </>
  );
  return onClick ? (
    <button type="button" className={styles.stat} data-tone={tone} onClick={onClick}>{body}</button>
  ) : (
    <div className={styles.stat} data-tone={tone}>{body}</div>
  );
}

function Team({ data, content, locale, period, setPeriod, unit, setUnit, onNewRequest, onOpenTeam, onRefresh }: {
  data: Dashboard; content: Content; locale: Locale; period: Period; setPeriod: (value: Period) => void;
  unit: number | null; setUnit: (value: number | null) => void; onNewRequest: () => void; onOpenTeam: () => void; onRefresh: () => void;
}) {
  const text = content.dashboard;
  const [query, setQuery] = useState("");
  const [exporting, setExporting] = useState(false);
  const [problem, setProblem] = useState("");
  const rows = useMemo(() => data.on_leave.filter((row) => matches(row, query)), [data.on_leave, query]);
  const top = Math.max(1, ...data.by_type.map((row) => row.requests));

  async function exportExcel() {
    setExporting(true);
    setProblem("");
    const result = await exportDashboard(period, unit, query);
    setExporting(false);
    if (!result.ok) return setProblem(userMessage(result.error, content));
    const link = document.createElement("a");
    link.href = URL.createObjectURL(result.data.blob);
    link.download = result.data.filename ?? `leaves-${period}.xlsx`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  }

  return (
    <section className={styles.wrap}>
      <header className={styles.head}>
        <div>
          <p className={styles.eyebrow}>{fmt(data.today, locale, { weekday: "long", day: "numeric", month: "long", year: "numeric" })}</p>
          <h2 className={styles.title}>{text.title}</h2>
        </div>
        <div className={styles.actions} data-print="hide">
          <button type="button" className={styles.ghost} onClick={onRefresh} title={text.refresh}><RefreshCw size={16} aria-hidden /></button>
          <button type="button" className={styles.ghost} onClick={() => window.print()}><Printer size={16} aria-hidden /> {text.print}</button>
          <button type="button" className={styles.ghost} onClick={() => void exportExcel()} disabled={exporting}>
            {exporting ? <LoaderCircle size={16} className={styles.spin} aria-hidden /> : <FileSpreadsheet size={16} aria-hidden />} {text.export}
          </button>
          <button type="button" className={styles.primary} onClick={onNewRequest}><Plus size={17} aria-hidden /> {content.newRequest}</button>
        </div>
      </header>
      {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}

      <div className={styles.stats}>
        <Stat tone="green" icon={<UserRoundCheck size={20} />} value={data.stats.on_leave_today} label={text.stats.onLeaveToday}
          onClick={() => setPeriod("today")} />
        <Stat tone="teal" icon={<CalendarCheck size={20} />} value={data.stats.back_tomorrow} label={text.stats.backTomorrow} />
        <Stat tone="gold" icon={<CalendarClock size={20} />} value={data.stats.starting_week} label={text.stats.startingWeek}
          onClick={() => setPeriod("week")} />
        <Stat tone="blue" icon={<Hourglass size={20} />} value={data.stats.pending} label={text.stats.pending} onClick={onOpenTeam}
          hint={data.stats.needs_attention ? `${data.stats.needs_attention} ${text.stats.attention}` : undefined} />
        <Stat tone="plum" icon={<CalendarDays size={20} />} value={amount(data.stats.month_days)} label={text.stats.monthDays}
          hint={`${data.stats.month_requests} ${text.leaves}`} onClick={() => setPeriod("month")} />
      </div>

      {data.stats.needs_attention ? (
        <button type="button" className={styles.alert} onClick={onOpenTeam} data-print="hide">
          <AlertTriangle size={18} aria-hidden /> {text.attentionBanner.replace("{n}", String(data.stats.needs_attention))}
        </button>
      ) : null}

      <div className={styles.grid}>
        <div className={styles.card}>
          <div className={styles.cardHead}>
            <h3 className={styles.cardTitle}><UsersRound size={18} aria-hidden /> {text.onLeaveTitle[data.period]}
              <span className={styles.count}>{rows.length}</span></h3>
            <div className={styles.filters} data-print="hide">
              <div className={styles.segment} role="group" aria-label={text.period}>
                {PERIODS.map((key) => (
                  <button key={key} type="button" aria-pressed={period === key} onClick={() => setPeriod(key)}>{text.periods[key]}</button>
                ))}
              </div>
              {data.units.length > 1 ? (
                <select className={styles.select} aria-label={text.unit} value={unit ?? ""}
                  onChange={(event) => setUnit(event.target.value ? Number(event.target.value) : null)}>
                  <option value="">{text.allUnits}</option>
                  {data.units.map((row) => <option key={row.id} value={row.id}>{row.name}</option>)}
                </select>
              ) : null}
              <label className={styles.search}>
                <Search size={15} aria-hidden />
                <input type="search" aria-label={text.search} placeholder={text.search} value={query} onChange={(event) => setQuery(event.target.value)} />
              </label>
            </div>
          </div>
          {rows.length === 0 ? (
            <div className={styles.empty}>
              <span className={styles.emptyIcon} aria-hidden><CalendarRange size={26} /></span>
              <strong>{text.nobody}</strong>
              <span>{text.nobodyHint}</span>
            </div>
          ) : (
            <div className={styles.tableWrap}>
              <table className={styles.table}>
                <thead>
                  <tr>
                    <th>{text.columns.person}</th><th>{text.columns.type}</th><th>{text.columns.period}</th>
                    <th>{text.columns.left}</th><th>{text.columns.since}</th>
                  </tr>
                </thead>
                <tbody>{rows.map((row) => <Row key={row.id} row={row} content={content} locale={locale} />)}</tbody>
              </table>
            </div>
          )}
        </div>

        <aside className={styles.side}>
          <MonthCalendar data={data} content={content} locale={locale} />
          <div className={styles.card}>
            <h3 className={styles.cardTitle}><Hourglass size={17} aria-hidden /> {text.pendingTitle}
              <span className={styles.count}>{data.stats.pending}</span></h3>
            {data.pending.length === 0 ? <p className={styles.muted}>{text.noPending}</p> : (
              <ul className={styles.list}>
                {data.pending.map((row) => (
                  <li key={row.id}>
                    <span className={styles.avatar} aria-hidden>{initials(row.person.name)}</span>
                    <span className={styles.listText}>
                      <Link href={`/leaves/${row.id}`}>{row.person.name}</Link>
                      <span className={styles.muted}>{row.leave_type} · {fmt(row.start_date, locale)}</span>
                    </span>
                    <RoutingBadge row={row} content={content} />
                  </li>
                ))}
              </ul>
            )}
          </div>
          <div className={styles.card}>
            <h3 className={styles.cardTitle}><CalendarClock size={17} aria-hidden /> {text.upcomingTitle}</h3>
            {data.upcoming.length === 0 ? <p className={styles.muted}>{text.noUpcoming}</p> : (
              <ul className={styles.list}>
                {data.upcoming.map((row) => (
                  <li key={row.id}>
                    <span className={styles.dateBadge}>
                      <strong>{fmt(row.start_date, locale, { day: "numeric" })}</strong>
                      <span>{fmt(row.start_date, locale, { month: "short" })}</span>
                    </span>
                    <span className={styles.listText}>
                      <Link href={`/leaves/${row.id}`}>{row.person.name}</Link>
                      <span className={styles.muted}>{row.leave_type} · {amount(row.amount)} {content.unit[row.kind_unit]}</span>
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
          {data.by_type.length ? (
            <div className={styles.card}>
              <h3 className={styles.cardTitle}>{text.byTypeTitle}</h3>
              <div className={styles.bars}>
                {data.by_type.map((row) => (
                  <div key={row.name} className={styles.bar}>
                    <div className={styles.barHead}><span>{row.name}</span>
                      <span className={styles.muted}>{row.requests} · {amount(row.amount)} {content.unit[row.unit]}</span></div>
                    <div className={styles.barTrack}><div className={styles.barFill} style={{ width: `${(row.requests / top) * 100}%` }} /></div>
                  </div>
                ))}
              </div>
            </div>
          ) : null}
        </aside>
      </div>
    </section>
  );
}

function MonthCalendar({ data, content, locale, mine = false }: { data: Dashboard; content: Content; locale: Locale; mine?: boolean }) {
  const text = content.dashboard;
  const cells = monthGrid(data.calendar);
  const peak = Math.max(1, ...data.calendar.map((day) => day.count));
  if (!cells.length) return null;
  return (
    <div className={styles.card}>
      <h3 className={styles.cardTitle}><CalendarDays size={17} aria-hidden /> {text.calendarTitle}
        <span className={styles.muted}>{fmt(data.calendar[0].date, locale, { month: "long", year: "numeric" })}</span></h3>
      <div className={styles.calendar} role="grid" aria-label={text.calendarTitle}>
        {text.weekdays.map((name) => <span key={name} className={styles.weekday}>{name}</span>)}
        {cells.map((day, index) => day === null ? <span key={`x${index}`} /> : (
          <span key={day.date} className={styles.day} data-today={day.date === data.today || undefined}
            data-high={day.count / peak > 0.5 || undefined}
            style={{ "--level": day.count / peak } as React.CSSProperties}
            title={day.count ? `${day.count} — ${day.names.join("، ")}${day.count > day.names.length ? "…" : ""}` : text.free}>
            <span className={styles.dayNumber}>{fmt(day.date, locale, { day: "numeric" })}</span>
            {day.count ? <span className={styles.dayCount}>{day.count}</span> : null}
          </span>
        ))}
      </div>
      <p className={styles.legend}><span className={styles.legendSwatch} /> {mine ? text.calendarHintMine : text.calendarHint}</p>
    </div>
  );
}

function Row({ row, content, locale }: { row: DashRow; content: Content; locale: Locale }) {
  const text = content.dashboard;
  const since = row.since_appointment;
  const total = (Date.parse(row.end_date) - Date.parse(row.start_date)) / 86400000 + 1;
  const progress = row.days_left ? Math.min(100, Math.max(0, ((total - row.days_left + 1) / total) * 100)) : row.state === "past" ? 100 : 0;
  return (
    <tr>
      <td>
        <div className={styles.person}>
          <span className={styles.avatar} aria-hidden>{initials(row.person.name)}</span>
          <span className={styles.listText}><Link href={`/leaves/${row.id}`}>{row.person.name}</Link><span className={styles.muted}>{row.unit}</span></span>
        </div>
      </td>
      <td><span className={styles.typeTag}>{row.leave_type}</span></td>
      <td>
        <span>{fmt(row.start_date, locale)} — {fmt(row.end_date, locale)}</span>
        <span className={styles.progress} aria-hidden><span style={{ width: `${progress}%` }} /></span>
        <span className={styles.muted}>{amount(row.amount)} {content.unit[row.kind_unit]}</span>
      </td>
      <td>
        {row.days_left ? <span className={styles.chip} data-tone="now">{text.daysLeft.replace("{n}", String(row.days_left))}</span>
          : <span className={styles.chip}>{row.state === "upcoming" ? text.notStarted : text.ended}</span>}
      </td>
      <td>
        {since ? (
          <span className={styles.listText}>
            <span><strong>{since.requests}</strong> {text.leaves} · <strong>{amount(since.days)}</strong> {content.unit.DAY}</span>
            <span className={styles.muted}>{since.since ? `${text.sinceDate} ${fmt(since.since, locale, { month: "short", year: "numeric" })}` : text.noStart}</span>
          </span>
        ) : "—"}
      </td>
    </tr>
  );
}

function Personal({ data, content, locale, onNewRequest }: { data: Dashboard; content: Content; locale: Locale; onNewRequest: () => void }) {
  const text = content.dashboard;
  const me = data.me;
  return (
    <section className={styles.wrap}>
      <div className={styles.hero}>
        <div>
          <p className={styles.eyebrow}>{fmt(data.today, locale, { weekday: "long", day: "numeric", month: "long" })}</p>
          <h2 className={styles.title}>{me?.next ? text.nextLeave : text.noNextLeave}</h2>
          {me?.next ? <span className={styles.heroSub}>{me.next.leave_type}: {fmt(me.next.start_date, locale)} — {fmt(me.next.end_date, locale)}</span> : null}
        </div>
        <button type="button" className={styles.primary} onClick={onNewRequest}><Plus size={17} aria-hidden /> {content.newRequest}</button>
      </div>
      <div className={styles.stats}>
        {(me?.balances ?? []).map((row) => (
          <Stat key={row.name} tone="green" icon={<CalendarDays size={20} />} value={amount(row.available)}
            label={`${row.name} — ${content.balance.available}`} hint={`${content.balance.used}: ${amount(row.used)} ${content.unit[row.unit]}`} />
        ))}
        <Stat tone="gold" icon={<CalendarCheck size={20} />} value={me?.approved_since ?? 0}
          label={me?.since ? `${text.mySince} ${fmt(me.since, locale, { month: "short", year: "numeric" })}` : text.myTotal} />
        <Stat tone="teal" icon={<Clock size={20} />} value={amount(me?.days_since)} label={text.myDays} />
        <Stat tone="blue" icon={<Hourglass size={20} />} value={me?.pending ?? 0} label={text.stats.pending} />
      </div>
      {!me?.balances.length ? <p className={styles.muted}>{content.noBalances}</p> : null}
      <MonthCalendar data={data} content={content} locale={locale} mine />
    </section>
  );
}
