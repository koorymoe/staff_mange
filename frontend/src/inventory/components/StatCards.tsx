"use client";

import { useState } from "react";
import { useApi } from "@/inventory/lib/useApi";
import styles from "./stat-cards.module.css";

// --- إحصائيات المخزن دوائر بشكل الأسباط (مثل إحصائيات المستخدمين): دائرة، وبجانبها شرائحها بألوانها ---

type Tone = "primary" | "gold" | "danger" | "muted" | "success" | null;
export type Slice = { key: string; label: string; value: number; tone?: Tone };
export type Chart = { key: string; title: string; slices: Slice[]; total: number };
type Stats = { total: number; charts: Chart[] };

const TONE_COLORS: Record<Exclude<Tone, null>, string> = {
  primary: "var(--primary)",
  success: "#3d8b67",
  gold: "var(--gold)",
  danger: "var(--danger)",
  muted: "var(--border-strong)",
};
// شرائح بلا معنى لوني (أنواع المستندات مثلًا) تأخذ ألوان الأسباط بالترتيب.
const PALETTE = ["var(--primary)", "var(--gold)", "#6e9c7e", "#b9a37c", "#3d8b67", "#8a6d3b", "#9fb3a6", "var(--border-strong)"];

const colorOf = (slice: Slice, index: number) => (slice.tone ? TONE_COLORS[slice.tone] : PALETTE[index % PALETTE.length]);
const format = (value: number) => value.toLocaleString("en-US");

/** دوائر /stats/ لقائمة؛ params فلاتر الصفحة، وversion يعيد الجلب بعد أي تغيير فيها. */
export function StatCards({
  path,
  params,
  version,
}: {
  path: string;
  params?: Record<string, string | number | undefined | null>;
  totalLabel?: string;
  version?: number;
}) {
  const stats = useApi<Stats>(`${path}/stats`, { ...params, v: version || undefined });
  if (stats.error) return null;
  return <StatGrid charts={stats.data ? stats.data.charts : null} />;
}

/** الدوائر نفسها لأرقام محسوبة في الصفحة (التقارير). null أثناء التحميل. */
export function StatGrid({ charts }: { charts: Chart[] | null }) {
  const shown = charts;
  return (
    <div className={styles.charts}>
      {shown
        ? shown.map((chart, index) => <Donut key={chart.key} chart={chart} index={index} />)
        : [0, 1, 2].map((key) => <div key={key} className={`${styles.chartCard} ${styles.skeleton}`} />)}
    </div>
  );
}

function Donut({ chart, index }: { chart: Chart; index: number }) {
  const [picked, setPicked] = useState<string | null>(null);
  const { title, slices, total } = chart;
  const radius = 42;
  const circumference = 2 * Math.PI * radius;
  const sum = slices.reduce((value, slice) => value + slice.value, 0);
  const segments = slices.reduce<{ slice: Slice; color: string; length: number; offset: number }[]>((rows, slice, at) => {
    const used = rows.reduce((value, row) => value + row.length, 0);
    return [...rows, { slice, color: colorOf(slice, at), length: sum ? (slice.value / sum) * circumference : 0, offset: used }];
  }, []);
  const lead = slices.find((slice) => slice.key === picked) ?? slices[0];
  const toggle = (key: string) => setPicked((current) => (current === key ? null : key));

  return (
    <section className={styles.chartCard} style={{ "--i": index } as React.CSSProperties} aria-label={title}>
      <h2 className={styles.chartTitle}>{title}</h2>
      <div className={styles.chartBody}>
        <svg className={styles.donut} viewBox="0 0 100 100" role="img" aria-label={slices.map((slice) => `${slice.label}: ${slice.value}`).join("، ")}>
          <circle cx="50" cy="50" r={radius} className={styles.donutTrack} />
          {segments.filter(({ slice }) => slice.value > 0).map(({ slice, color, length, offset }) => (
            <circle key={slice.key} cx="50" cy="50" r={radius} fill="none" stroke={color} strokeWidth="11"
              strokeDasharray={`${length} ${circumference - length}`} strokeDashoffset={-offset} className={styles.donutSegment}
              data-dim={picked && picked !== slice.key ? true : undefined} data-picked={picked === slice.key ? true : undefined}
              onClick={() => toggle(slice.key)}>
              <title>{`${slice.label}: ${format(slice.value)}`}</title>
            </circle>
          ))}
          <text key={lead?.key ?? "none"} x="50" y="49" className={styles.donutValue} data-picked={picked ? true : undefined}>{format(lead?.value ?? 0)}</text>
          <text x="50" y="62" className={styles.donutLabel}>{`/ ${format(total)}`}</text>
        </svg>
        <ul className={styles.legend}>
          {slices.length === 0 ? <li className={styles.empty}>لا توجد بيانات بعد</li> : null}
          {segments.map(({ slice, color }) => (
            <li key={slice.key}>
              <button type="button" className={styles.legendButton} aria-pressed={picked === slice.key} onClick={() => toggle(slice.key)}>
                <span className={styles.swatch} style={{ background: color }} aria-hidden />
                <span>{slice.label}</span>
                <strong>{format(slice.value)}</strong>
              </button>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
