"use client";

import { AlarmClock, ArrowDownToLine, ArrowUpFromLine, Building2, CalendarRange, ChartColumn, CircleCheck, FolderOpen, Hourglass, Landmark, Network, Siren } from "lucide-react";
import { useEffect, useState, type CSSProperties } from "react";
import { ARCHIVE, archiveApi, archiveMessage, holds, type Insights, type Options, type Ranked } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import view from "../overview.module.css";
import { ArchiveFrame, Loading, useDates, type Content, type PageProps } from "../shared";

const STAGE_COLORS = { NEW: "#9fb3a6", REFERRED: "var(--gold, #c9a24a)", IN_PROGRESS: "var(--primary)", ANSWERED: "var(--success)" } as const;

export default function ReportsView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} title={content.tracking.insights.title} description={content.tracking.insights.description}
      trail={[{ href: "/archive", label: content.title }]}>
      {(options) => <Board {...props} content={content} options={options} />}
    </ArchiveFrame>
  );
}

function Spark({ values }: { values: number[] }) {
  const peak = Math.max(1, ...values);
  const step = values.length > 1 ? 100 / (values.length - 1) : 100;
  const points = values.map((value, index) => `${(index * step).toFixed(1)},${(30 - (value / peak) * 26).toFixed(1)}`).join(" ");
  return (
    <svg className={view.spark} viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden>
      <polyline points={`0,32 ${points} 100,32`} fill="currentColor" opacity="0.12" stroke="none" />
      <polyline points={points} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
    </svg>
  );
}

function Board({ locale, content, options }: PageProps & { content: Content; options: Options }) {
  const texts = content.tracking.insights;
  const dates = useDates(locale);
  const [range, setRange] = useState({ from: "", to: "" });
  const [data, setData] = useState<Insights | null>(null);
  const [message, setMessage] = useState("");
  const allowed = holds(options.codes, ARCHIVE.reports);

  useEffect(() => {
    if (!allowed) return;
    let live = true;
    const timer = window.setTimeout(() => {
      void archiveApi.insights({ from: range.from || undefined, to: range.to || undefined }).then((result) => {
        if (!live) return;
        if (result.ok) {
          setData(result.data);
          setMessage("");
        } else setMessage(archiveMessage(result.error, content.errors));
      });
    }, 150);
    return () => { live = false; window.clearTimeout(timer); };
  }, [range, allowed, content]);

  if (!allowed) return <p className={forms.empty}>{texts.noAccess}</p>;
  if (message) return <p className={forms.error} role="alert">{message}</p>;
  if (!data) return <Loading content={content} />;
  const { totals, months } = data;
  const stageTotal = Object.values(data.stages).reduce((sum, value) => sum + value, 0);
  let start = 0;
  const ring = stageTotal
    ? `conic-gradient(${(Object.keys(STAGE_COLORS) as (keyof typeof STAGE_COLORS)[]).map((key) => {
      const end = start + (data.stages[key] / stageTotal) * 360;
      const slice = `${STAGE_COLORS[key]} ${start}deg ${end}deg`;
      start = end;
      return slice;
    }).join(", ")})`
    : "conic-gradient(var(--field) 0deg 360deg)";
  const peak = Math.max(1, ...months.map((row) => Math.max(row.IN, row.OUT)));
  const kpis = [
    { label: texts.incoming, value: totals.incoming, icon: ArrowDownToLine, spark: months.map((row) => row.IN) },
    { label: texts.outgoing, value: totals.outgoing, icon: ArrowUpFromLine, spark: months.map((row) => row.OUT), tone: "gold" },
    { label: texts.openCases, value: totals.open, icon: FolderOpen },
    { label: texts.overdue, value: totals.overdue, icon: AlarmClock, tone: totals.overdue ? "danger" : undefined },
    { label: texts.urgent, value: totals.urgent_open, icon: Siren, tone: totals.urgent_open ? "gold" : undefined },
    { label: texts.avgDays, value: totals.avg_days ?? "—", unit: totals.avg_days !== null ? texts.days : "", icon: Hourglass },
    { label: texts.onTime, value: totals.on_time_rate !== null ? `${totals.on_time_rate}%` : "—", icon: CircleCheck, unit: `${texts.closed}: ${totals.closed}` },
  ];

  return (
    <div className={view.page}>
      <div className={view.toolbar}>
        <span className={view.period}><CalendarRange size={15} aria-hidden /> {dates.day(String(data.period.from))} — {dates.day(String(data.period.to))}</span>
        <div className={view.range}>
          <label><span>{texts.from}</span><input type="date" value={range.from} onChange={(event) => setRange({ ...range, from: event.target.value })} /></label>
          <label><span>{texts.to}</span><input type="date" value={range.to} onChange={(event) => setRange({ ...range, to: event.target.value })} /></label>
        </div>
      </div>

      <div className={`${view.kpis} ${view.kpis7}`}>
        {kpis.map((kpi, index) => {
          const Icon = kpi.icon;
          return (
            <div key={kpi.label} className={view.kpi} data-tone={kpi.tone} style={{ "--i": index } as CSSProperties}>
              <span className={view.kpiHead}><span className={view.kpiIcon} aria-hidden><Icon size={18} /></span>{kpi.label}</span>
              <strong className={view.kpiValue}>{kpi.value}{kpi.unit ? <small>{kpi.unit}</small> : null}</strong>
              {kpi.spark ? <Spark values={kpi.spark} /> : null}
            </div>
          );
        })}
      </div>

      <div className={view.row}>
        <section className={view.card}>
          <div className={view.cardHead}><h3><ChartColumn size={16} aria-hidden /> {texts.months}</h3></div>
          <div className={view.chart} role="img" aria-label={texts.months}>
            {months.map((row, index) => (
              <div key={row.month} className={view.month} title={`${row.month}: ${texts.incoming} ${row.IN} · ${texts.outgoing} ${row.OUT}`}>
                <div className={view.bars}>
                  <i data-kind="IN" style={{ height: `${(row.IN / peak) * 100}%`, animationDelay: `${index * 30}ms` }} />
                  <i data-kind="OUT" style={{ height: `${(row.OUT / peak) * 100}%`, animationDelay: `${index * 30}ms` }} />
                </div>
                <span>{row.month.slice(5)}</span>
              </div>
            ))}
          </div>
          <div className={view.legend}><span data-kind="IN">{texts.incoming}</span><span data-kind="OUT">{texts.outgoing}</span></div>
        </section>
        <section className={view.card}>
          <div className={view.cardHead}><h3><FolderOpen size={16} aria-hidden /> {texts.stages}</h3></div>
          <div className={view.ringWrap}>
            <div className={view.ring} style={{ background: ring }}>
              <div className={view.ringCenter}><strong>{stageTotal}</strong><span>{texts.openCases}</span></div>
            </div>
            <ul className={view.keys}>
              {(Object.keys(STAGE_COLORS) as (keyof typeof STAGE_COLORS)[]).map((key) => (
                <li key={key}><i style={{ background: STAGE_COLORS[key] }} /><span>{content.tracking.state[key]}</span><strong>{data.stages[key]}</strong></li>
              ))}
            </ul>
          </div>
        </section>
      </div>

      <div className={view.kpis} style={{ gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))" }}>
        <Hot title={texts.parties} icon={Landmark} rows={data.parties} content={content} />
        <Hot title={texts.units} icon={Network} rows={data.units} content={content} />
        <Hot title={texts.owners} icon={Building2} rows={data.owners} content={content} />
      </div>
    </div>
  );
}

function Hot({ title, icon: Icon, rows, content }: { title: string; icon: typeof Landmark; rows: Ranked[]; content: Content }) {
  const texts = content.tracking.insights;
  const top = Math.max(1, ...rows.map((row) => row.open));
  return (
    <section className={view.card}>
      <div className={view.cardHead}><h3><Icon size={16} aria-hidden /> {title}</h3></div>
      {!rows.length ? <div className={view.empty}><Icon size={28} aria-hidden />{texts.none}</div> : (
        <ul className={view.hot}>
          {rows.map((row) => (
            <li key={row.id}>
              <span className={view.hotName} title={row.name}>{row.name}</span>
              <span className={view.meter}><i style={{ width: `${(row.open / top) * 100}%` }} /><b style={{ width: `${(row.late / top) * 100}%` }} /></span>
              <strong title={`${texts.openCol} / ${texts.lateCol}`}>{row.open}{row.late ? <small style={{ color: "var(--danger)" }}> · {row.late}</small> : null}</strong>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
