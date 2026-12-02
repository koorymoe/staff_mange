"use client";

import { AlarmClock, FileChartColumn, CheckCheck, ClipboardList, Hourglass, Info, Timer, Undo2 } from "lucide-react";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type CSSProperties } from "react";
import { Empty, Notice } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { assignmentsApi, localName, type Options, type Report, type Status } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import look from "../../administration/hr/activities/reports/reports.module.css";
import { useCountUp } from "../../administration/hr/activities/reports/motion";
import UnitSelect from "../../administration/hr/activities/UnitSelect";
import shell from "../../home.module.css";
import styles from "../assignments.module.css";
import { AssignmentsFrame, Failed, Loading, fill, useOptions, type Content, type PageProps } from "../shared";
import grid from "./indicators.module.css";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: Report };
const STATUS_COLORS: Record<Status, string> = {
  DRAFT: "#cfd6d1", NEW: "#9fb3a6", ACKNOWLEDGED: "#6f8f7a", IN_PROGRESS: "var(--primary)", ON_HOLD: "#8d949b",
  IN_REVIEW: "var(--gold, #c9a24a)", RETURNED: "var(--danger)", DONE: "var(--success)", CANCELLED: "var(--border-strong, #bbb)",
};

export default function ReportsView(props: PageProps) {
  return (
    <AssignmentsFrame {...props} crumb={props.dictionary.assignments.reports.title}>
      <Gate content={props.dictionary.assignments} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  if (!load.options.can_report) return <Failed message={content.denied} />;
  return <Reports content={content} locale={locale} options={load.options} />;
}

function Count({ value }: { value: number }) {
  return <>{useCountUp(value)}</>;
}

function Reports({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const text = content.reports;
  const [unit, setUnit] = useState("");
  const [period, setPeriod] = useState<"month" | "half" | "year">("month");
  const [load, setLoad] = useState<Load>({ status: "loading" });

  const reload = useCallback(async () => {
    const result = await assignmentsApi.report({ ...(unit ? { unit } : {}), period });
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [unit, period, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 150);
    return () => clearTimeout(timer);
  }, [reload]);

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <h2><FileChartColumn className={styles.topIcon} size={24} aria-hidden /> {text.title}</h2>
        <div style={{ minWidth: 280 }}>
          <UnitSelect units={options.units} locale={locale} value={unit} onChange={setUnit} placeholder={content.unitSearch}
            emptyLabel={content.noMatch} clearLabel={content.remove} />
        </div>
      </div>
      <Notice tone="info"><Info size={15} aria-hidden style={{ verticalAlign: "-3px" }} /> {text.fairness}</Notice>
      {load.status === "loading" ? <Loading content={content} /> : load.status === "error" ? (
        <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />
      ) : <Indicators content={content} data={load.data} locale={locale} period={period} onPeriod={setPeriod} />}
    </section>
  );
}

function Indicators({ content, data, locale, period, onPeriod }: {
  content: Content; data: Report; locale: Locale; period: "month" | "half" | "year"; onPeriod: (value: "month" | "half" | "year") => void;
}) {
  const text = content.reports;
  const t = data.totals;
  if (t.all === 0) return <Empty icon={ClipboardList} title={text.empty} />;
  const of = (n: number) => fill(text.of, n);
  const days = (value: number | null) => (value === null ? "—" : fill(text.days, value));
  const unitName = (row: { name_ar: string | null; name_en: string | null }) => localName({ name_en: row.name_en ?? "", name_ar: row.name_ar }, locale);
  const statusTotal = data.by_status.reduce((sum, row) => sum + row.count, 0);

  return (
    <>
      <div className={look.kpis}>
        <div className={`${look.kpi} ${look.hero}`}>
          <span className={look.icon}><CheckCheck size={22} aria-hidden /></span>
          <div><b>{t.on_time_rate ?? "—"}{t.on_time_rate !== null ? "%" : ""}</b><span>{text.onTimeRate}</span><small>{of(t.with_deadline)}</small></div>
        </div>
        <div className={look.kpi} data-tone={t.late_rate ? "danger" : undefined}>
          <span className={look.icon}><AlarmClock size={20} aria-hidden /></span>
          <div><b>{t.late_rate ?? "—"}{t.late_rate !== null ? "%" : ""}</b><span>{text.lateRate}</span><small>{t.done_late} / {t.with_deadline}</small></div>
        </div>
        <div className={look.kpi} data-tone="gold">
          <span className={look.icon}><Timer size={20} aria-hidden /></span>
          <div><b>{days(t.avg_duration_days)}</b><span>{text.avgDuration}</span><small>{of(t.done)}</small></div>
        </div>
        <div className={look.kpi} data-tone={t.overdue ? "danger" : undefined}>
          <span className={look.icon}><Hourglass size={20} aria-hidden /></span>
          <div><b><Count value={t.overdue} /></b><span>{text.overdue}</span><small>{text.avgDelay}: {days(t.avg_open_delay_days)}</small></div>
        </div>
        <div className={look.kpi}>
          <span className={look.icon}><Undo2 size={20} aria-hidden /></span>
          <div><b><Count value={t.returned} /></b><span>{text.returned}</span><small>{fill(text.returnEvents, t.return_events)}</small></div>
        </div>
      </div>

      <div className={look.charts}>
        <section className={`${look.card} ${look.half}`}>
          <header className={look.cardHead}><h3>{text.byStatus}</h3><small>{of(statusTotal)}</small></header>
          <div className={look.stack}>
            {data.by_status.map((row) => <span key={row.status} title={`${content.status[row.status]}: ${row.count}`}
              style={{ width: `${(row.count / statusTotal) * 100}%`, background: STATUS_COLORS[row.status] }} />)}
          </div>
          <ul className={look.legend}>
            {data.by_status.map((row) => (
              <li key={row.status}><i style={{ background: STATUS_COLORS[row.status] }} aria-hidden /><span>{content.status[row.status]}</span>
                <b>{row.count}<small>{Math.round((row.count / statusTotal) * 100)}%</small></b></li>
            ))}
          </ul>
        </section>

        <section className={`${look.card} ${look.half}`}>
          <header className={look.cardHead}><h3>{text.stageDelays}</h3><small>{text.stageHint}</small></header>
          {data.stage_delays.length === 0 ? <p className={grid.muted}>{text.noStageDelays}</p> : (
            <ul className={look.ranks}>
              {data.stage_delays.map((row) => (
                <li key={row.title}>
                  <em>•</em>
                  <span className={look.name}>{row.title}</span>
                  <span className={look.value}>{row.late}<small>/ {row.total}</small></span>
                  <span className={look.track}><span style={{ width: `${row.rate ?? 0}%`, background: "var(--danger)" }} /></span>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <h3 className={grid.heading}>{text.byUnit}</h3>
      <div className={grid.tableWrap}>
        <table className={grid.table}>
          <thead>
            <tr>
              <th>{text.unit}</th><th>{text.count}</th><th>{text.open}</th><th>{text.done}</th><th>{text.overdue}</th>
              <th>{text.onTimeRate}</th><th>{text.avgDuration}</th><th>{text.hours}</th><th>{text.urgent}</th><th>{text.staged}</th>
            </tr>
          </thead>
          <tbody>
            {data.by_unit.map((row) => (
              <tr key={row.id}>
                <th>{unitName(row)}</th><td>{row.count}</td><td>{row.open}</td><td>{row.done}</td>
                <td data-bad={row.overdue || undefined}>{row.overdue}</td>
                <td><Rate value={row.on_time_rate} of={row.rated_of} /></td>
                <td>{days(row.avg_duration_days)}</td><td>{row.hours || "—"}</td><td>{row.urgent}</td><td>{row.staged}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <h3 className={grid.heading}>{text.byAssigner}</h3>
      <div className={grid.tableWrap}>
        <table className={grid.table}>
          <thead>
            <tr><th>{text.assigner}</th><th>{text.count}</th><th>{text.units}</th><th>{text.open}</th><th>{text.overdue}</th><th>{text.onTimeRate}</th></tr>
          </thead>
          <tbody>
            {data.by_assigner.map((row) => (
              <tr key={row.id}>
                <th>{row.name}</th><td>{row.count}</td><td>{row.units}</td><td>{row.open}</td>
                <td data-bad={row.overdue || undefined}>{row.overdue}</td><td><Rate value={row.on_time_rate} of={row.rated_of} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <h3 className={grid.heading}>{text.openByOwner}</h3>
      <p className={grid.muted}>{text.openByOwnerHint}</p>
      <div className={grid.owners}>
        {[...data.open_by_owner].sort((a, b) => a.name.localeCompare(b.name, locale)).map((row) => (
          <article key={row.id} className={grid.owner}>
            <header><strong>{row.name}</strong><span>{fill(text.openCount, row.open)}</span></header>
            <div className={grid.chips}>
              {row.overdue ? <span data-tone="danger">{content.overdue} {row.overdue}</span> : null}
              {row.urgent ? <span data-tone="gold">{text.urgent} {row.urgent}</span> : null}
              {row.staged ? <span>{text.staged} {row.staged}</span> : null}
              {row.on_hold ? <span>{content.status.ON_HOLD} {row.on_hold}</span> : null}
              {row.in_review ? <span>{content.status.IN_REVIEW} {row.in_review}</span> : null}
              <span>{text.hours}: {row.hours || "—"}</span>
            </div>
            {row.types.length ? (
              <small>{row.types.map((type) => `${type.assignment_type__name_ar ?? text.noType} (${type.count})`).join("، ")}</small>
            ) : null}
          </article>
        ))}
      </div>

      <div className={grid.heading} style={{ display: "flex", alignItems: "center", gap: 10, flexWrap: "wrap" }}>
        <h3 style={{ margin: 0 }}>{text.periods}</h3>
        <span className={styles.chips} style={{ margin: 0 }}>
          {(["month", "half", "year"] as const).map((value) => (
            <button key={value} type="button" className={styles.chip} aria-pressed={period === value} onClick={() => onPeriod(value)}>
              {value === "month" ? text.monthly : value === "half" ? text.halfYearly : text.yearly}
            </button>
          ))}
        </span>
      </div>
      {data.periods.labels.length === 0 ? <p className={grid.muted}>{text.empty}</p> : (
        <div className={grid.tableWrap}>
          <table className={grid.table}>
            <thead>
              <tr><th>{text.unit}</th>{data.periods.labels.map((label) => <th key={label}>{periodLabel(label, period, content)}</th>)}</tr>
            </thead>
            <tbody>
              {data.periods.units.map((row) => (
                <tr key={row.id}>
                  <th>{unitName(row)}</th>
                  {data.periods.labels.map((label) => {
                    const cell = row.values[label];
                    return (
                      <td key={label} className={grid.heat} style={{ "--rate": cell?.on_time_rate ?? -1 } as CSSProperties}
                        data-rated={cell?.rated_of ? true : undefined}>
                        {cell ? <><b>{cell.count}</b><small><Rate value={cell.on_time_rate} of={cell.rated_of} /></small></> : "—"}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

function Rate({ value, of }: { value: number | null; of: number }) {
  if (value === null || !of) return <span className={grid.muted}>—</span>;
  return <span title={`${value}% / ${of}`}>{value}% <small className={grid.muted}>({of})</small></span>;
}

function periodLabel(label: string, period: "month" | "half" | "year", content: Content) {
  const [year, month] = label.split("-").map(Number);
  if (period === "year") return String(year);
  if (period === "half") return `${month <= 6 ? content.months[0] : content.months[6]}–${month <= 6 ? content.months[5] : content.months[11]} ${year}`;
  return `${content.months[month - 1]} ${year}`;
}
