"use client";

import { AlarmClock, CalendarClock, ChartNoAxesColumn, ClipboardCheck, Inbox, Network, Plus, Send } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { assignmentsApi, type Dashboard, type Options } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import { useCountUp } from "../administration/hr/activities/reports/motion";
import shell from "../home.module.css";
import AssignmentForm from "./AssignmentForm";
import styles from "./assignments.module.css";
import { AssignmentsFrame, BASE, Failed, Loading, Row, useOptions, type Content, type PageProps } from "./shared";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: Dashboard };

export default function DashboardView(props: PageProps) {
  return (
    <AssignmentsFrame {...props}>
      <Gate content={props.dictionary.assignments} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return <Board content={content} locale={locale} options={load.options} />;
}

function Count({ value }: { value: number }) {
  return <>{useCountUp(value)}</>;
}

function Board({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const router = useRouter();
  const params = useSearchParams();
  // «تحويل إلى مهمة» من إحالة في الأرشيف: النموذج يُفتح مملوءاً، وبعد الحفظ تُربط المهمة بالكتاب.
  const fromArchive = /^[0-9]{1,18}$/.test(params.get("archive") ?? "") ? Number(params.get("archive")) : null;
  const seed = fromArchive ? { title: params.get("title") ?? "", description: params.get("note") ?? "", due_date: params.get("due") ?? "" } : undefined;
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [creating, setCreating] = useState(() => /^[0-9]{1,18}$/.test(params.get("archive") ?? ""));
  const text = content.dashboard;

  const reload = useCallback(async () => {
    const result = await assignmentsApi.dashboard();
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: userMessage(result.error, content) });
  }, [content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 0);
    return () => clearTimeout(timer);
  }, [reload]);

  if (creating) {
    return (
      <section className={shell.panel}>
        <AssignmentForm content={content} locale={locale} options={options} seed={seed}
          onCancel={() => { setCreating(false); if (fromArchive) router.replace(BASE); }}
          onSaved={(id) => {
            const open = () => router.push(`${BASE}/${id}`);
            if (!fromArchive) return open();
            void assignmentsApi.act(id, "link", { kind: "ARCHIVE", object_id: fromArchive }).finally(open);
          }} />
      </section>
    );
  }
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={() => void reload()} retry={content.retry} />;
  const { mine, outgoing, unit, review, upcoming } = load.data;

  // حلقة مهامي: منجزة، قيد التنفيذ، جديدة، بانتظار المراجعة.
  const parts = [
    { key: "DONE", value: mine.DONE, color: "#0e5033", label: content.status.DONE },
    { key: "IN_REVIEW", value: mine.IN_REVIEW, color: "#c9a24a", label: content.status.IN_REVIEW },
    { key: "IN_PROGRESS", value: mine.IN_PROGRESS, color: "#7fa58d", label: content.status.IN_PROGRESS },
    { key: "NEW", value: mine.NEW, color: "#9fb3a6", label: content.status.NEW },
  ];
  const total = parts.reduce((sum, part) => sum + part.value, 0);
  const radius = 60;
  const length = 2 * Math.PI * radius;
  const starts = parts.map((_, index) => parts.slice(0, index).reduce((sum, part) => sum + (total ? (part.value / total) * length : 0), 0));
  const rate = total ? Math.round((mine.DONE / total) * 100) : 0;

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <div>
          <h2><ChartNoAxesColumn className={styles.topIcon} size={22} aria-hidden /> {text.hello}</h2>
        </div>
        <button type="button" className={kit.primary} onClick={() => setCreating(true)}>
          <Plus size={18} aria-hidden /> {content.add}
        </button>
      </div>
      <div className={styles.kpis}>
        <Link href={`${BASE}/mine`} className={styles.kpi} data-hero>
          <header>{text.mine}<Inbox aria-hidden /></header>
          <b><Count value={mine.open} /></b>
          <small>{content.dueSoon}: {mine.due_soon}</small>
        </Link>
        <Link href={`${BASE}/mine`} className={styles.kpi} data-tone={mine.overdue ? "danger" : undefined}>
          <header>{content.overdue}<AlarmClock aria-hidden /></header>
          <b><Count value={mine.overdue} /></b>
          <small>{content.tabs.mine}</small>
        </Link>
        <Link href={`${BASE}/review`} className={styles.kpi} data-tone="gold">
          <header>{text.review}<ClipboardCheck aria-hidden /></header>
          <b><Count value={review} /></b>
          <small>{content.tabs.review}</small>
        </Link>
        <Link href={`${BASE}/outgoing`} className={styles.kpi}>
          <header>{text.outgoing}<Send aria-hidden /></header>
          <b><Count value={outgoing.open} /></b>
          <small>{content.overdue}: {outgoing.overdue}</small>
        </Link>
        {unit ? (
          <Link href={`${BASE}/unit`} className={styles.kpi} data-tone={unit.overdue ? "danger" : undefined}>
            <header>{text.unit}<Network aria-hidden /></header>
            <b><Count value={unit.open} /></b>
            <small>{content.overdue}: {unit.overdue}</small>
          </Link>
        ) : null}
      </div>

      <div className={styles.split}>
        <div className={styles.panel}>
          <h3><CalendarClock size={17} aria-hidden style={{ verticalAlign: "-3px" }} /> {text.upcoming}</h3>
          {upcoming.length === 0 ? <Empty icon={CalendarClock} title={text.none} /> : (
            <ul className={styles.list}>
              {upcoming.map((row, index) => <Row key={row.id} row={row} content={content} locale={locale} index={index} />)}
            </ul>
          )}
        </div>
        <div className={styles.panel}>
          <h3>{text.progress}</h3>
          <div className={styles.ringWrap}>
            <svg className={styles.ring} viewBox="0 0 150 150" role="img" aria-label={`${rate}%`}>
              <circle cx="75" cy="75" r={radius} fill="none" stroke="#ece3cd" strokeWidth="14" />
              {parts.map((part, index) => (
                <circle key={part.key} cx="75" cy="75" r={radius} fill="none" stroke={part.color} strokeWidth="14"
                  strokeDasharray={`${total ? Math.max((part.value / total) * length - (parts.filter((p) => p.value).length > 1 ? 3 : 0), 0) : 0} ${length}`}
                  strokeDashoffset={-starts[index]} transform="rotate(-90 75 75)" />
              ))}
              <text x="75" y="72" textAnchor="middle" fontSize="28" fontWeight="800" fill="var(--text)">{rate}%</text>
              <text x="75" y="94" textAnchor="middle" fontSize="11" fill="var(--text-muted)">{content.done}</text>
            </svg>
            <div className={styles.legend}>
              {parts.map((part) => <span key={part.key}><i style={{ background: part.color }} aria-hidden />{part.label} {part.value}</span>)}
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
