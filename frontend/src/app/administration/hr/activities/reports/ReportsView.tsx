"use client";

import { BarChart3, Building2, CalendarDays, Clock3, Landmark, Tags, Trophy, type LucideIcon, FileSpreadsheet, LoaderCircle, Megaphone, SlidersHorizontal, UserCheck, Users } from "lucide-react";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Empty, kit, Notice } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { activitiesApi, cleanFilters, localName, type Filters, type Options, type Report } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import styles from "../activities.module.css";
import { useCountUp } from "./motion";
import { ActivitiesFrame, Failed, FiltersPanel, Loading, fill, useOptions, type Content, type PageProps } from "../shared";
import look from "./reports.module.css";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: Report };

export default function ReportsView(props: PageProps) {
  return (
    <ActivitiesFrame {...props} crumb={props.dictionary.activities.reports.title}>
      <Gate content={props.dictionary.activities} locale={props.locale} />
    </ActivitiesFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "denied") return <Failed message={content.denied} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  if (!load.options.can_report) return <Failed message={content.denied} />;
  return <Reports content={content} locale={locale} options={load.options} />;
}

function Reports({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const text = content.reports;
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [filters, setFilters] = useState<Filters>({});
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState<"detail" | "summary" | null>(null);
  const [showFilters, setShowFilters] = useState(false);
  const key = JSON.stringify(cleanFilters(filters));

  const reload = useCallback(async () => {
    const result = await activitiesApi.report(JSON.parse(key));
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [key, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 250);
    return () => clearTimeout(timer);
  }, [reload]);

  async function exportCsv(kind: "detail" | "summary") {
    setBusy(kind);
    const file = await activitiesApi.exportCsv(JSON.parse(key), kind);
    setBusy(null);
    if (!file.ok) return setNotice(userMessage(file.error, content));
    const link = document.createElement("a");
    link.href = URL.createObjectURL(file.data.blob);
    link.download = file.data.filename ?? `activities-${kind}.csv`;
    link.click();
  }

  const unitName = (row: { id: number | null; name_ar: string | null; name_en: string | null }) =>
    row.id ? localName({ name_en: row.name_en ?? "", name_ar: row.name_ar }, locale) : text.noUnit;

  const active = Object.keys(cleanFilters(filters)).length;

  return (
    <section className={shell.panel}>
      {load.status === "ready" ? <Summary content={content} data={load.data} /> : null}
      <div className={styles.tools}>
        <span className={kit.hint}>{text.hint}</span>
        <button type="button" className={`${kit.ghost} ${styles.toggle}`} aria-expanded={showFilters} onClick={() => setShowFilters(!showFilters)}>
          <SlidersHorizontal size={16} aria-hidden /> {content.filters.title}{active ? ` (${active})` : ""}
        </button>
        {(["detail", "summary"] as const).map((kind) => (
          <button key={kind} type="button" className={kit.ghost} disabled={!!busy} title={text.exportHint} onClick={() => void exportCsv(kind)}>
            {busy === kind ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <FileSpreadsheet size={16} aria-hidden />}
            {kind === "detail" ? text.exportDetail : text.exportSummary}
          </button>
        ))}
      </div>
      {showFilters ? (
        <div className={styles.filters}>
          <FiltersPanel content={content} locale={locale} options={options} value={filters} onChange={setFilters} hide={["state"]} />
        </div>
      ) : null}
      {notice ? <Notice tone="error">{notice}</Notice> : null}
      {load.status === "loading" ? <Loading content={content} /> : load.status === "error" ? (
        <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />
      ) : <Numbers content={content} data={load.data} locale={locale} unitName={unitName} />}
    </section>
  );
}

function Summary({ content, data }: { content: Content; data: Report }) {
  const text = content.reports;
  const { totals } = data;
  const perActivity = totals.activities ? (totals.participations / totals.activities).toFixed(1) : "0";
  const covered = totals.activities ? Math.round(((totals.activities - totals.without_evidence) / totals.activities) * 100) : 0;
  return (
    <div className={look.kpis}>
      <div className={`${look.kpi} ${look.hero}`}>
        <span className={look.icon}><Megaphone size={22} aria-hidden /></span>
        <div><b><CountUp value={totals.activities} /></b><span>{text.activities}</span><small>{fill(text.perActivity, perActivity)}</small></div>
      </div>
      <div className={look.kpi} data-tone="success">
        <span className={look.icon}><Users size={20} aria-hidden /></span>
        <div><b><CountUp value={totals.employees} /></b><span>{text.employees}</span></div>
      </div>
      <div className={look.kpi}>
        <span className={look.icon}><UserCheck size={20} aria-hidden /></span>
        <div><b><CountUp value={totals.participations} /></b><span>{text.participations}</span></div>
      </div>
      <div className={look.kpi} data-tone="gold">
        <span className={look.icon}><Clock3 size={20} aria-hidden /></span>
        <div><b><CountUp value={totals.hours} /></b><span>{text.hoursTotal}</span></div>
      </div>
      <div className={look.kpi} data-tone={totals.without_evidence ? "danger" : "success"}>
        <Ring value={covered} />
        <div><b><CountUp value={covered} />%</b><span>{text.evidenceCovered}</span><small>{fill(text.missing, totals.without_evidence)}</small></div>
      </div>
    </div>
  );
}

// ألوان السلاسل من هوية النظام: زيتوني، ذهبي، أخضر، ثم درجاتها.
const PALETTE = ["var(--primary)", "var(--gold, #c9a24a)", "var(--success)", "#6f8f7a", "#b9975b", "#3f6b5a", "#d8c18f", "#94a89a"];
type Point = { key: string; label: string; value: number };

function initials(name: string) {
  return name.trim().split(/\s+/).slice(0, 2).map((part) => part[0]).join("");
}

function Card({ title, note, className = "", icon: Icon = BarChart3, children }: { title: string; note?: string; className?: string; icon?: LucideIcon; children: ReactNode }) {
  return (
    <section className={`${look.card} ${className}`}>
      <header className={look.cardHead}><h3><span className={look.cardIcon} aria-hidden><Icon size={17} /></span>{title}</h3>{note ? <small>{note}</small> : null}</header>
      {children}
    </section>
  );
}

function Legend({ rows, total, extra }: { rows: Point[]; total: number; extra?: (key: string) => string | undefined }) {
  return (
    <ul className={look.legend}>
      {rows.map((row, index) => (
        <li key={row.key}>
          <i style={{ background: PALETTE[index % PALETTE.length] }} aria-hidden />
          <span title={row.label}>{row.label}</span>
          <b>{row.value}<small>{total ? `${Math.round((row.value / total) * 100)}%` : ""}{extra?.(row.key) ? ` · ${extra(row.key)}` : ""}</small></b>
        </li>
      ))}
    </ul>
  );
}

function Donut({ rows, total, label, extra }: { rows: Point[]; total: number; label: string; extra?: (key: string) => string | undefined }) {
  const radius = 54;
  const length = 2 * Math.PI * radius;
  const parts = rows.map((row) => (total ? (row.value / total) * length : 0));
  const starts = parts.map((_, index) => parts.slice(0, index).reduce((sum, part) => sum + part, 0));
  return (
    <div className={look.donutWrap}>
      <div className={look.donut}>
        <svg viewBox="0 0 140 140" role="img" aria-label={label}>
          <circle cx="70" cy="70" r={radius} fill="none" stroke="var(--border)" strokeWidth="16" />
          {rows.map((row, index) => (
            <circle key={row.key} cx="70" cy="70" r={radius} fill="none" stroke={PALETTE[index % PALETTE.length]} strokeWidth="16"
              strokeDasharray={`${Math.max(parts[index] - (rows.length > 1 ? 3 : 0), 0)} ${length}`} strokeDashoffset={-starts[index]} />
          ))}
        </svg>
        <div className={look.donutCenter}><b>{total}</b><span>{label}</span></div>
      </div>
      <Legend rows={rows} total={total} extra={extra} />
    </div>
  );
}

function Columns({ rows }: { rows: Point[] }) {
  const top = Math.max(1, ...rows.map((row) => row.value));
  return (
    <div>
      <div className={look.columns}>
        {rows.map((row) => (
          <div key={row.key} className={look.column} title={`${row.label}: ${row.value}`}>
            <b>{row.value || ""}</b>
            <span style={{ height: `${(row.value / top) * 100}%` }} />
          </div>
        ))}
      </div>
      <div className={look.axis}>{rows.map((row) => <span key={row.key}>{row.label}</span>)}</div>
    </div>
  );
}

function Ranks({ rows }: { rows: (Point & { extra?: string })[] }) {
  const top = Math.max(1, ...rows.map((row) => row.value));
  return (
    <ul className={look.ranks}>
      {rows.slice(0, 8).map((row, index) => (
        <li key={row.key}>
          <em>{index + 1}</em>
          <span className={look.name} title={row.label}>{row.label}</span>
          <span className={look.value}>{row.value}{row.extra ? <small>{row.extra}</small> : null}</span>
          <span className={look.track}><span style={{ width: `${(row.value / top) * 100}%` }} /></span>
        </li>
      ))}
    </ul>
  );
}

function Numbers({ content, data, locale, unitName }: {
  content: Content;
  data: Report;
  locale: Locale;
  unitName: (row: { id: number | null; name_ar: string | null; name_en: string | null }) => string;
}) {
  const text = content.reports;
  const { totals } = data;
  if (totals.activities === 0) return <Empty icon={BarChart3} title={text.empty} />;
  const staff = (n: number) => `${n} ${text.employeesShort}`;
  const months = lastMonths(data.by_month).map((row) => ({
    key: `${row.year}-${row.month}`, label: content.months[row.month - 1].slice(0, 3), value: row.activities,
  }));
  const types = data.by_type.map((row) => ({ key: String(row.id), label: localName(row, locale), value: row.activities }));
  const typeStaff = new Map(data.by_type.map((row) => [String(row.id), staff(row.employees)]));
  const roles = data.by_role.map((row) => ({ key: row.role, label: content.roles[row.role], value: row.participations }));
  const roleTotal = roles.reduce((sum, row) => sum + row.value, 0);

  return (
    <div className={look.charts}>
      <Card title={text.byType} icon={Tags} className={look.half}>
        <Donut rows={types} total={totals.activities} label={text.activities} extra={(key) => typeStaff.get(key)} />
      </Card>
      <Card title={text.byMonth} icon={CalendarDays} note={text.byStart} className={look.half}>
        <Area rows={months} />
      </Card>
      <Card title={text.top} icon={Trophy} className={look.half}>
        <ul className={look.people}>
          {data.top_employees.slice(0, 6).map((row, index) => (
            <li key={row.id}>
              <span className={look.medal}>{index + 1}</span>
              <span className={look.avatar} aria-hidden>{initials(row.name)}</span>
              <span className={look.person}>{row.name}{row.employee_number ? <small>{row.employee_number}</small> : null}</span>
              <span className={look.count}>{row.activities}</span>
            </li>
          ))}
        </ul>
      </Card>
      <Card title={text.byRole} icon={UserCheck} note={fill(text.participationsCount, roleTotal)} className={look.half}>
        <div className={look.stack} role="img" aria-label={text.byRole}>
          {roles.map((row, index) => (
            <span key={row.key} title={`${row.label}: ${row.value}`}
              style={{ width: `${roleTotal ? (row.value / roleTotal) * 100 : 0}%`, background: PALETTE[index % PALETTE.length] }} />
          ))}
        </div>
        <Legend rows={roles} total={roleTotal} />
      </Card>
      <Card title={text.byUnit} icon={Building2}>
        <Ranks rows={data.by_unit.map((row) => ({ key: String(row.id), label: unitName(row), value: row.activities, extra: staff(row.employees) }))} />
      </Card>
      <Card title={text.byOrganizing} icon={Landmark}>
        <Ranks rows={data.by_organizing_unit.map((row) => ({ key: String(row.id), label: unitName(row), value: row.activities }))} />
      </Card>
      <Card title={text.compare} icon={BarChart3}>
        <Columns rows={data.by_year.map((row) => ({ key: String(row.year), label: String(row.year), value: row.activities }))} />
      </Card>
    </div>
  );
}

function CountUp({ value }: { value: number }) {
  return <>{useCountUp(value)}</>;
}

// 12 شهراً متصلة تنتهي بآخر شهر فيه نشاط؛ الأشهر الخالية صفر (لا فجوات تخدع العين).
function lastMonths(rows: Report["by_month"]) {
  if (!rows.length) return [];
  const last = rows[rows.length - 1];
  const counts = new Map(rows.map((row) => [`${row.year}-${row.month}`, row.activities]));
  return Array.from({ length: 12 }, (_, step) => {
    const index = last.year * 12 + (last.month - 1) - (11 - step);
    const year = Math.floor(index / 12);
    const month = (index % 12) + 1;
    return { year, month, activities: counts.get(`${year}-${month}`) ?? 0 };
  });
}

function Area({ rows }: { rows: Point[] }) {
  const width = 600;
  const height = 180;
  const pad = 18;
  const top = Math.max(1, ...rows.map((row) => row.value));
  const x = (index: number) => pad + (index * (width - pad * 2)) / Math.max(rows.length - 1, 1);
  const y = (value: number) => height - pad - (value / top) * (height - pad * 2.4);
  const points = rows.map((row, index) => [x(index), y(row.value)] as const);
  // منحنى ناعم (Catmull-Rom → Bezier).
  const line = points.map(([px, py], index) => {
    if (index === 0) return `M ${px} ${py}`;
    const [ax, ay] = points[index - 2] ?? points[index - 1];
    const [bx, by] = points[index - 1];
    const [dx, dy] = points[index + 1] ?? [px, py];
    return `C ${bx + (px - ax) / 6} ${by + (py - ay) / 6}, ${px - (dx - bx) / 6} ${py - (dy - by) / 6}, ${px} ${py}`;
  }).join(" ");
  const area = `${line} L ${x(rows.length - 1)} ${height - pad} L ${x(0)} ${height - pad} Z`;
  return (
    <div className={look.area}>
      <svg viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none" role="img" aria-label={rows.map((row) => `${row.label} ${row.value}`).join("، ")}>
        <defs>
          <linearGradient id="activities-area" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--gold, #c9a24a)" stopOpacity="0.45" />
            <stop offset="100%" stopColor="var(--primary)" stopOpacity="0.02" />
          </linearGradient>
        </defs>
        {[0.25, 0.5, 0.75].map((step) => (
          <line key={step} x1={pad} x2={width - pad} y1={pad + step * (height - pad * 2)} y2={pad + step * (height - pad * 2)}
            stroke="var(--border)" strokeDasharray="4 6" />
        ))}
        <path d={area} fill="url(#activities-area)" className={look.areaFill} />
        <path d={line} fill="none" stroke="var(--primary)" strokeWidth="3" strokeLinecap="round" className={look.areaLine} pathLength={1} />
      </svg>
      <div className={look.areaDots}>
        {rows.map((row, index) => (
          <span key={row.key} style={{ insetInlineStart: `${(x(index) / width) * 100}%`, top: `${(y(row.value) / height) * 100}%` }}
            data-empty={!row.value || undefined} title={`${row.label}: ${row.value}`}>
            {row.value ? <b>{row.value}</b> : null}
          </span>
        ))}
      </div>
      <div className={look.axis}>{rows.map((row) => <span key={row.key}>{row.label}</span>)}</div>
    </div>
  );
}

function Ring({ value }: { value: number }) {
  const radius = 17;
  const length = 2 * Math.PI * radius;
  return (
    <svg className={look.ring} viewBox="0 0 42 42" aria-hidden>
      <circle cx="21" cy="21" r={radius} fill="none" stroke="var(--border)" strokeWidth="5" />
      <circle cx="21" cy="21" r={radius} fill="none" stroke="currentColor" strokeWidth="5" strokeLinecap="round"
        strokeDasharray={`${(value / 100) * length} ${length}`} transform="rotate(-90 21 21)" className={look.ringValue} />
    </svg>
  );
}
