"use client";

// البطاقات الأربع المشتركة (الرئيسية والتبليغات): كل التبليغات، غير المقروءة، المهام والواجبات، وإحصائيات النظام.
// كل بطاقة تعرض بيانات صاحب الحساب فقط؛ والإحصائيات لا تظهر إلا لمن يسمح له الخادم.
import {
  Bell,
  BriefcaseBusiness,
  ChartColumn,
  ChevronDown,
  ChevronLeft,
  ClipboardList,
  GraduationCap,
  MailOpen,
  Presentation,
  UsersRound,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { assignmentsApi } from "@/lib/assignments";
import { notificationsApi } from "@/lib/notifications";
import { tasksApi } from "@/lib/tasks";
import { usersApi, type UserStatistics } from "@/lib/users";
import { NOTIFICATIONS_CHANGED } from "./NotificationsMenu";
import styles from "../home.module.css";

type HomeContent = Dictionary["home"];
type StatKey = keyof Omit<HomeContent["stats"], "pending" | "denied" | "loading">;
type Stats = { status: "loading" | "denied" | "unavailable" } | { status: "ready"; counts: UserStatistics };

const statIcons: Record<StatKey, LucideIcon> = {
  employees: BriefcaseBusiness,
  teachingStaff: Presentation,
  students: GraduationCap,
  users: UsersRound,
};

const STAT_FIELDS: Record<StatKey, keyof UserStatistics> = {
  users: "users",
  students: "students",
  teachingStaff: "teaching_staff",
  employees: "employees",
};

const NOTICE_CARDS = [
  { key: "all", icon: Bell, href: "/notifications" },
  { key: "unread", icon: MailOpen, href: "/notifications?view=unread" },
] as const;

type NoticeKey = (typeof NOTICE_CARDS)[number]["key"];

export default function SummaryCards({ content, locale, showTasks = true }: { content: HomeContent; locale: Locale; showTasks?: boolean }) {
  const numberFormat = new Intl.NumberFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB");
  const [stats, setStats] = useState<Stats>({ status: "loading" });

  useEffect(() => {
    let current = true;
    void usersApi.statistics().then((result) => {
      if (!current) return;
      if (result.ok) setStats({ status: "ready", counts: result.data });
      else setStats({ status: result.error.kind === "forbidden" ? "denied" : "unavailable" });
    });
    return () => {
      current = false;
    };
  }, []);

  return (
    <div className={`${styles.noticeCards} ${styles.cardRow}`}>
      <NoticeCards content={content} numberFormat={numberFormat} />
      {showTasks ? <TasksCount content={content} numberFormat={numberFormat} /> : null}
      {stats.status === "ready" ? <StatsMenu content={content} stats={stats} numberFormat={numberFormat} /> : null}
    </div>
  );
}

function NoticeCards({ content, numberFormat }: { content: HomeContent; numberFormat: Intl.NumberFormat }) {
  const [counts, setCounts] = useState<Record<NoticeKey, number> | "error" | null>(null);

  useEffect(() => {
    let current = true;
    const load = () =>
      void Promise.all(NOTICE_CARDS.map(({ key }) => notificationsApi.inbox({ page: 1, view: key }))).then((results) => {
        if (!current) return;
        if (results.every((result) => result.ok)) {
          setCounts(Object.fromEntries(NOTICE_CARDS.map(({ key }, index) => {
            const result = results[index];
            return [key, result.ok ? result.data.count : 0];
          })) as Record<NoticeKey, number>);
        } else setCounts("error");
      });
    load();
    window.addEventListener(NOTIFICATIONS_CHANGED, load);
    return () => {
      current = false;
      window.removeEventListener(NOTIFICATIONS_CHANGED, load);
    };
  }, []);

  return (
    <>
      {NOTICE_CARDS.map(({ key, icon: Icon, href }) => (
        <Link key={key} href={href} className={`${styles.statCard} ${styles.statLink}`} data-tone={key}>
          <span className={styles.statIcon} aria-hidden>
            <Icon size={20} strokeWidth={1.7} />
          </span>
          <p className={styles.statValue}>
            {counts === null ? "…" : counts === "error" ? "—" : numberFormat.format(counts[key])}
          </p>
          <h2 className={styles.statLabel}>{content.noticeCards[key]}</h2>
          <p className={styles.statNote}>
            {content.noticeCards.details}
            <ChevronLeft className={styles.flip} size={14} aria-hidden />
          </p>
        </Link>
      ))}
    </>
  );
}

function TasksCount({ content, numberFormat }: { content: HomeContent; numberFormat: Intl.NumberFormat }) {
  const [count, setCount] = useState<number | "error" | null>(null);
  useEffect(() => {
    let current = true;
    void Promise.all([tasksApi.inbox(), assignmentsApi.list("mine", { status: "open", page_size: 1 })]).then(([inbox, mine]) => {
      if (!current) return;
      // ما لا يُسمح له برؤيته يُحسب صفراً بدل أن يُفشل البطاقة.
      if (!inbox.ok && !mine.ok) return setCount("error");
      setCount((inbox.ok ? inbox.data.count : 0) + (mine.ok ? mine.data.count : 0));
    });
    return () => {
      current = false;
    };
  }, []);
  return (
    <Link href="/tasks" className={`${styles.statCard} ${styles.statLink}`} data-tone="tasks">
      <span className={styles.statIcon} aria-hidden><ClipboardList size={20} strokeWidth={1.7} /></span>
      <p className={styles.statValue}>{count === null ? "…" : count === "error" ? "—" : numberFormat.format(count)}</p>
      <h2 className={styles.statLabel}>{content.noticeCards.tasks}</h2>
      <p className={styles.statNote}>
        {content.noticeCards.details}
        <ChevronLeft className={styles.flip} size={14} aria-hidden />
      </p>
    </Link>
  );
}

function StatsMenu({ content, stats, numberFormat }: { content: HomeContent; stats: Stats; numberFormat: Intl.NumberFormat }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => !ref.current?.contains(event.target as Node) && setOpen(false);
    const escape = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("mousedown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  return (
    <div ref={ref} className={styles.statsWrap}>
      <button type="button" className={`${styles.statCard} ${styles.statLink} ${styles.statsToggle}`} aria-expanded={open}
        aria-controls="system-stats" onClick={() => setOpen((value) => !value)}>
        <span className={styles.statIcon} aria-hidden><ChartColumn size={20} strokeWidth={1.7} /></span>
        <p className={styles.statValue}>{stats.status === "ready" ? numberFormat.format(stats.counts.users) : "…"}</p>
        <h2 className={styles.statLabel}>{content.statsTitle}</h2>
        <p className={styles.statNote}>
          {open ? content.statsHide : content.statsShow}
          <ChevronDown className={styles.statsCaret} size={14} aria-hidden />
        </p>
      </button>
      {open ? (
        <ul id="system-stats" className={styles.statsMenu}>
          {(Object.keys(statIcons) as StatKey[]).map((key) => {
            const Icon = statIcons[key];
            return (
              <li key={key}>
                <Icon size={16} strokeWidth={1.8} aria-hidden />
                <span>{content.stats[key]}</span>
                <strong>{stats.status === "ready" ? numberFormat.format(stats.counts[STAT_FIELDS[key]]) : "…"}</strong>
              </li>
            );
          })}
        </ul>
      ) : null}
    </div>
  );
}
