"use client";

import { AlarmClock, ArrowDownToLine, ArrowUpFromLine, ChartColumn, FolderOpen, Hourglass, Inbox, Library, Plus, Search, Siren } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type CSSProperties } from "react";
import { ARCHIVE, archiveApi, holds, registerCode, type Insights, type LetterRow, type Options, type Referral } from "@/lib/archive";
import { DueBadge, TrackingChip } from "./[id]/Tracking";
import view from "./overview.module.css";
import { ArchiveFrame, Loading, useDates, type Content, type PageProps } from "./shared";

const STAGE_COLORS = { IN_PROGRESS: "#0e5b3a", ANSWERED: "#3f9a55", REFERRED: "#e8b84a", NEW: "#cfcfc9" } as const;

export default function OverviewView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} open title={content.overview.title} description={content.overview.description}>
      {(options) => <Overview {...props} content={content} options={options} />}
    </ArchiveFrame>
  );
}

/** أعمدة صغيرة لقيم الأشهر. */
function SparkBars({ values }: { values: number[] }) {
  const peak = Math.max(1, ...values);
  return (
    <span className={view.sparkBars} aria-hidden>
      {values.map((value, index) => <i key={index} style={{ height: `${Math.max(8, (value / peak) * 100)}%` }} />)}
    </span>
  );
}

/** خط صغير يوضح اتجاه القيم الشهرية. */
function Spark({ values }: { values: number[] }) {
  const peak = Math.max(1, ...values);
  const step = values.length > 1 ? 100 / (values.length - 1) : 100;
  const points = values.map((value, index) => `${(index * step).toFixed(1)},${(30 - (value / peak) * 26).toFixed(1)}`).join(" ");
  return (
    <svg className={view.spark} viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden>
      <polyline points={`0,32 ${points} 100,32`} fill="currentColor" opacity="0.12" stroke="none" />
      <polyline points={points} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
    </svg>
  );
}

function Overview({ locale, content, options }: PageProps & { content: Content; options: Options }) {
  const texts = content.overview;
  const stats = content.tracking.insights;
  const router = useRouter();
  const dates = useDates(locale);
  const canSee = holds(options.codes, ARCHIVE.view);
  const canReports = holds(options.codes, ARCHIVE.reports);
  const canRegister = holds(options.codes, registerCode("IN"), registerCode("OUT"));
  const [insights, setInsights] = useState<Insights | null>(null);
  const [recent, setRecent] = useState<LetterRow[] | null>(null);
  const [waiting, setWaiting] = useState<Referral[] | null>(null);
  const [query, setQuery] = useState("");

  useEffect(() => {
    let live = true;
    void archiveApi.inbox("mine").then((result) => live && setWaiting(result.ok ? result.data : []));
    if (canSee) void archiveApi.letters({ page: 1 }).then((result) => live && setRecent(result.ok ? result.data.results.slice(0, 6) : []));
    if (canReports) void archiveApi.insights({}).then((result) => live && result.ok && setInsights(result.data));
    return () => { live = false; };
  }, [canSee, canReports]);

  const late = (waiting ?? []).filter((row) => row.overdue).length;
  const totals = insights?.totals;
  const months = insights?.months ?? [];
  const stageTotal = insights ? Object.values(insights.stages).reduce((sum, value) => sum + value, 0) : 0;
  let start = 0;
  const ring = insights && stageTotal
    ? `conic-gradient(${(Object.keys(insights.stages) as (keyof typeof STAGE_COLORS)[]).map((key) => {
      const end = start + (insights.stages[key] / stageTotal) * 360;
      const slice = `${STAGE_COLORS[key]} ${start}deg ${end}deg`;
      start = end;
      return slice;
    }).join(", ")})`
    : "conic-gradient(var(--field) 0deg 360deg)";
  const kpis = totals ? [
    { label: stats.incoming, value: totals.incoming, icon: ArrowDownToLine, spark: months.map((row) => row.IN), href: "/archive/letters" },
    { label: stats.outgoing, value: totals.outgoing, icon: ArrowUpFromLine, bars: months.map((row) => row.OUT), note: stats.thisMonth, href: "/archive/letters?tab=OUT", tone: "gold" },
    { label: stats.urgent, value: totals.urgent_open, icon: Siren, tone: totals.urgent_open ? "danger" : undefined, href: "/archive/letters" },
    { label: stats.avgDays, value: totals.avg_days ?? "—", unit: totals.avg_days !== null ? stats.days : "", icon: Hourglass, href: "/archive/reports" },
    { label: stats.onTime, value: totals.on_time_rate !== null ? `${totals.on_time_rate}` : "—", icon: ChartColumn, href: "/archive/reports",
      rate: totals.on_time_rate },
  ] : [];
  const peak = Math.max(1, ...months.slice(-6).map((row) => Math.max(row.IN, row.OUT)));
  const raw = peak / 4;
  const pow = 10 ** Math.floor(Math.log10(Math.max(raw, 1)));
  const unit = Math.max(1, Math.ceil(raw / pow) * pow);
  const top = unit * Math.max(1, Math.ceil(peak / unit));
  const ticks = Array.from({ length: Math.round(top / unit) + 1 }, (_, index) => index * unit);
  const monthName = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { month: "long" });

  return (
    <div className={view.page}>
      <section className={view.hero}>
        <div className={view.greeting}>
          <small>{texts.title}</small>
          <h2>{waiting?.length ? `${texts.waiting}: ${waiting.length}` : texts.noReferrals}</h2>
          <p>{texts.description}</p>
          <form className={view.searchBox} role="search" onSubmit={(event) => { event.preventDefault(); router.push(`/archive/search?q=${encodeURIComponent(query.trim())}`); }}>
            <Search size={18} aria-hidden />
            <input value={query} maxLength={100} placeholder={content.tracking.finder.placeholder} onChange={(event) => setQuery(event.target.value)} aria-label={texts.search} />
          </form>
          <div className={view.quick}>
            {canRegister ? <Link href="/archive/new" data-primary><Plus size={15} aria-hidden /> {texts.newLetter}</Link> : null}
            {canSee ? <Link href="/archive/letters"><Library size={15} aria-hidden /> {texts.allLetters}</Link> : null}
            <Link href="/archive/referrals"><Inbox size={15} aria-hidden /> {texts.allReferrals}</Link>
          </div>
        </div>
        <div className={view.heroStats}>
          <Link className={view.heroStat} href="/archive/referrals"><strong>{waiting?.length ?? "…"}</strong><span>{texts.waiting}</span></Link>
          <Link className={view.heroStat} href="/archive/letters" data-alert={late || totals?.overdue ? true : undefined}>
            <strong>{totals ? totals.overdue : late}</strong><span>{stats.overdue}</span>
          </Link>
          <Link className={view.heroStat} href="/archive/letters"><strong>{totals ? totals.open : "—"}</strong><span>{stats.openCases}</span></Link>
        </div>
      </section>

      {kpis.length ? (
        <div className={view.kpis}>
          {kpis.map((kpi, index) => {
            const Icon = kpi.icon;
            return (
              <Link key={kpi.label} href={kpi.href} className={view.kpi} data-tone={kpi.tone} style={{ "--i": index } as CSSProperties}>
                <span className={view.kpiHead}><span className={view.kpiIcon} aria-hidden><Icon size={18} /></span>{kpi.label}</span>
                <strong className={view.kpiValue}>{kpi.value}{kpi.unit ? <small>{kpi.unit}</small> : null}</strong>
                {"spark" in kpi && kpi.spark ? <Spark values={kpi.spark} /> : null}
                {"bars" in kpi && kpi.bars ? <span className={view.kpiFoot}><small>{kpi.note}</small><SparkBars values={kpi.bars.slice(-12)} /></span> : null}
                {"rate" in kpi && kpi.rate != null ? (
                  <span className={view.rate}><small>{kpi.rate}%</small><span><i style={{ width: `${kpi.rate}%` }} /></span></span>
                ) : null}
              </Link>
            );
          })}
        </div>
      ) : null}

      {insights ? (
        <div className={view.row}>
          <section className={view.card}>
            <div className={view.cardHead}><h3><ChartColumn size={16} aria-hidden /> {stats.months}</h3>{canReports ? <Link href="/archive/reports">{stats.open}</Link> : null}</div>
            <div className={view.legend}><span data-kind="IN">{stats.incoming}</span><span data-kind="OUT">{stats.outgoing}</span></div>
            <div className={view.plot} role="img" aria-label={stats.months}>
              <div className={view.axis} aria-hidden>{ticks.map((tick) => <span key={tick}>{tick}</span>)}</div>
              <div className={view.chart}>
                {ticks.map((tick) => <hr key={tick} className={view.grid} style={{ bottom: `${28 + (tick / top) * 140}px` }} />)}
                {months.slice(-6).map((row, index) => (
                  <div key={row.month} className={view.month} title={`${row.month}: ${stats.incoming} ${row.IN} · ${stats.outgoing} ${row.OUT}`}>
                    <div className={view.bars}>
                      <i data-kind="IN" style={{ height: `${(row.IN / top) * 100}%`, animationDelay: `${index * 40}ms` }}>{row.IN ? <b>{row.IN}</b> : null}</i>
                      <i data-kind="OUT" style={{ height: `${(row.OUT / top) * 100}%`, animationDelay: `${index * 40}ms` }}>{row.OUT ? <b>{row.OUT}</b> : null}</i>
                    </div>
                    <span>{monthName.format(new Date(`${row.month.slice(0, 7)}-01T00:00`))}</span>
                  </div>
                ))}
              </div>
            </div>
          </section>
          <section className={view.card}>
            <div className={view.cardHead}><h3><FolderOpen size={16} aria-hidden /> {stats.stages}</h3></div>
            <div className={view.ringWrap}>
              <div className={view.ring} style={{ background: ring }}>
                <div className={view.ringCenter}><strong>{stageTotal}</strong><span>{stats.grandTotal}</span></div>
              </div>
              <ul className={view.keys}>
                {(Object.keys(STAGE_COLORS) as (keyof typeof STAGE_COLORS)[]).map((key) => (
                  <li key={key}><i style={{ background: STAGE_COLORS[key] }} /><span>{content.tracking.state[key]}</span>
                    <strong>{insights.stages[key]} <small>({stageTotal ? Math.round((insights.stages[key] / stageTotal) * 100) : 0}%)</small></strong></li>
                ))}
              </ul>
            </div>
          </section>
        </div>
      ) : null}

      <div className={view.row}>
        <section className={view.card}>
          <div className={view.cardHead}><h3><Inbox size={16} aria-hidden /> {texts.myReferrals}</h3><Link href="/archive/referrals">{texts.allReferrals}</Link></div>
          {waiting === null ? <Loading content={content} /> : !waiting.length ? (
            <div className={view.empty}><Inbox size={30} aria-hidden />{texts.noReferrals}</div>
          ) : (
            <ul className={view.list}>
              {waiting.slice(0, 6).map((row) => (
                <li key={row.id}>
                  <Link className={view.item} href={`/archive/${row.letter.id}`}>
                    <span className={view.badge}>{row.overdue ? <AlarmClock size={16} aria-hidden /> : <Inbox size={16} aria-hidden />}</span>
                    <span className={view.itemText}><strong>{row.letter.subject}</strong><span>{row.letter.registry_number} · {row.from_user?.name}</span></span>
                    {row.due_date ? <DueBadge due={row.due_date} content={content} /> : null}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>

        {canSee ? (
          <section className={view.card}>
            <div className={view.cardHead}><h3><Library size={16} aria-hidden /> {texts.recent}</h3><Link href="/archive/letters">{texts.allLetters}</Link></div>
            {recent === null ? <Loading content={content} /> : !recent.length ? (
              <div className={view.empty}><Library size={30} aria-hidden />{texts.noLetters}</div>
            ) : (
              <ul className={view.list}>
                {recent.map((row) => (
                  <li key={row.id}>
                    <Link className={view.item} href={`/archive/${row.id}`}>
                      <span className={view.badge} data-dir={row.direction}>{content.direction[row.direction]}</span>
                      <span className={view.itemText}><strong>{row.subject}</strong><span>{row.registry_number ?? content.unnumbered} · {dates.day(row.letter_date)}</span></span>
                      <TrackingChip state={row.tracking} content={content} />
                    </Link>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ) : null}
      </div>

      {insights && (insights.parties.length || insights.units.length) ? (
        <div className={view.row}>
          {[{ title: stats.parties, rows: insights.parties }, { title: stats.units, rows: insights.units }].map((block) => (
            <section key={block.title} className={view.card}>
              <div className={view.cardHead}><h3>{block.title}</h3></div>
              {!block.rows.length ? <div className={view.empty}>{stats.none}</div> : (
                <ul className={view.hot}>
                  {block.rows.slice(0, 5).map((row) => {
                    const top = Math.max(1, block.rows[0].open);
                    return (
                      <li key={row.id}>
                        <span className={view.hotName} title={row.name}>{row.name}</span>
                        <span className={view.meter}><i style={{ width: `${(row.open / top) * 100}%` }} /><b style={{ width: `${(row.late / top) * 100}%` }} /></span>
                        <strong>{row.open}{row.late ? <small style={{ color: "var(--danger)" }}> · {row.late}</small> : null}</strong>
                      </li>
                    );
                  })}
                </ul>
              )}
            </section>
          ))}
        </div>
      ) : null}
    </div>
  );
}
