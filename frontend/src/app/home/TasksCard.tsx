"use client";

import { AlarmClock, ArrowLeft, CheckCheck, ClipboardCheck, ClipboardList, FileText, GitPullRequestArrow, Inbox, ListChecks } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { archiveApi } from "@/lib/archive";
import { assignmentsApi } from "@/lib/assignments";
import { tasksApi } from "@/lib/tasks";
import styles from "../home.module.css";

type HomeContent = Dictionary["home"];
type Tab = "all" | "now" | "progress" | "done";
type Bucket = Exclude<Tab, "all">;
type Kind = "assignment" | "review" | "workflow" | "referral";
type Item = { key: string; kind: Kind; title: string; meta: string; due: string | null; overdue: boolean; href: string; bucket: Bucket };

const TABS: Tab[] = ["all", "now", "progress", "done"];
const ICONS: Record<Kind, typeof ListChecks> = { assignment: ListChecks, review: ClipboardCheck, workflow: GitPullRequestArrow, referral: Inbox };
const NOW = new Set(["NEW", "ACKNOWLEDGED", "RETURNED"]);

function today() {
  return new Date().toLocaleDateString("en-CA");
}

/** المهام والإجراءات المطلوبة من المستخدم، مجمّعة من المهام والمراجعات ومعاملات سير العمل وإحالات الأرشيف.
 *  كل مصدر يعيد ما يحق للمستخدم رؤيته فقط؛ فشل مصدر لا يُخفي البقية. */
export default function TasksCard({ content, locale }: { content: HomeContent; locale: Locale }) {
  const texts = content.tasks;
  const [tab, setTab] = useState<Tab>("all");
  const [items, setItems] = useState<Item[] | null>(null);

  useEffect(() => {
    let live = true;
    const day = today();
    void Promise.all([
      assignmentsApi.list("mine", { status: "open", page_size: 50 }),
      assignmentsApi.list("review", { page_size: 30 }),
      assignmentsApi.list("mine", { status: "DONE", page_size: 8, order: "recent" }),
      tasksApi.inbox(),
      archiveApi.inbox("mine"),
    ]).then(([mine, review, done, workflow, referrals]) => {
      if (!live) return;
      const rows: Item[] = [];
      const reviewIds = new Set(review.ok ? review.data.results.map((row) => row.id) : []);
      if (mine.ok) for (const row of mine.data.results) {
        if (reviewIds.has(row.id)) continue;
        rows.push({
          key: `a-${row.id}`, kind: "assignment", title: row.title, meta: row.created_by.name, due: row.effective_due ?? row.due_date,
          overdue: row.overdue, href: `/assignments/${row.id}`, bucket: NOW.has(row.status) ? "now" : "progress",
        });
      }
      if (review.ok) for (const row of review.data.results) {
        rows.push({ key: `r-${row.id}`, kind: "review", title: row.title, meta: row.assignees.map((person) => person.name).join("، "),
          due: row.due_date, overdue: row.overdue, href: `/assignments/${row.id}`, bucket: "now" });
      }
      if (done.ok) for (const row of done.data.results) {
        rows.push({ key: `d-${row.id}`, kind: "assignment", title: row.title, meta: row.created_by.name, due: row.completed_at?.slice(0, 10) ?? null,
          overdue: false, href: `/assignments/${row.id}`, bucket: "done" });
      }
      if (workflow.ok) for (const row of workflow.data.results) {
        const name = (locale === "ar" ? row.run.definition.name_ar : null) || row.run.definition.name_en;
        const due = row.due_at?.slice(0, 10) ?? null;
        rows.push({ key: `w-${row.id}`, kind: "workflow", title: row.subject?.title || name, meta: row.subject?.requester ?? name, due,
          overdue: !!due && due < day, href: `/tasks/${row.id}`, bucket: row.status === "BLOCKED" ? "progress" : "now" });
      }
      if (referrals.ok) for (const row of referrals.data) {
        rows.push({ key: `l-${row.id}`, kind: "referral", title: row.letter.subject, meta: `${row.letter.registry_number ?? ""} · ${row.from_user?.name ?? ""}`,
          due: row.due_date, overdue: row.overdue, href: `/archive/${row.letter.id}`, bucket: row.status === "PENDING" ? "now" : "progress" });
      }
      setItems(rows);
    });
    return () => { live = false; };
  }, [locale]);

  const counts = useMemo(() => {
    const result: Record<Tab, number> = { all: 0, now: 0, progress: 0, done: 0 };
    for (const item of items ?? []) {
      result[item.bucket] += 1;
      if (item.bucket !== "done") result.all += 1;
    }
    return result;
  }, [items]);

  // الكل = المفتوح (مطلوب الآن + قيد المعالجة)؛ المتأخر أولاً ثم الأقرب موعداً.
  const shown = (items ?? [])
    .filter((item) => (tab === "all" ? item.bucket !== "done" : item.bucket === tab))
    .sort((a, b) => (tab === "done" ? (b.due ?? "").localeCompare(a.due ?? "")
      : Number(b.overdue) - Number(a.overdue) || (a.due ?? "9999").localeCompare(b.due ?? "9999")))
    .slice(0, 6);
  const day = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { day: "numeric", month: "short" });

  return (
    <section className={`${styles.panel} ${styles.tasksPanel}`} aria-labelledby="tasks-title">
      <header className={styles.panelHeader}>
        <h2 id="tasks-title" className={styles.panelTitle}>
          <ClipboardList size={20} strokeWidth={1.8} aria-hidden />
          {texts.title}
        </h2>
        <Link href="/assignments" className={styles.panelLink}>{texts.viewAll} <ArrowLeft size={14} aria-hidden /></Link>
      </header>
      <div className={styles.taskTabs} role="tablist">
        {TABS.map((key) => (
          <button key={key} type="button" role="tab" aria-selected={tab === key} className={styles.taskTab} onClick={() => setTab(key)}>
            {texts.tabs[key]}{items && counts[key] ? <span className={styles.taskCount}>{counts[key]}</span> : null}
          </button>
        ))}
      </div>
      {items === null ? (
        <div className={styles.tasksEmpty}><ClipboardList size={30} strokeWidth={1.3} aria-hidden /><p>{texts.loading}</p></div>
      ) : !shown.length ? (
        <div className={styles.tasksEmpty}>
          {tab === "done" ? <CheckCheck size={38} strokeWidth={1.3} aria-hidden /> : <ClipboardList size={38} strokeWidth={1.3} aria-hidden />}
          <p>{texts.emptyTab[tab]}</p>
        </div>
      ) : (
        <ul className={styles.taskList}>
          {shown.map((item) => {
            const Icon = ICONS[item.kind] ?? FileText;
            return (
              <li key={item.key}>
                <Link href={item.href} className={styles.taskItem} data-overdue={item.overdue || undefined}>
                  <span className={styles.taskIcon} data-kind={item.kind} aria-hidden><Icon size={17} /></span>
                  <span className={styles.taskText}>
                    <strong>{item.title}</strong>
                    <span>{texts.kinds[item.kind]}{item.meta ? ` · ${item.meta}` : ""}</span>
                  </span>
                  {item.due ? (
                    <span className={styles.taskDue} data-overdue={item.overdue || undefined}>
                      {item.overdue ? <AlarmClock size={12} aria-hidden /> : null}
                      {item.bucket === "done" ? texts.doneOn : item.overdue ? texts.late : texts.due} {day.format(new Date(`${item.due}T00:00:00`))}
                    </span>
                  ) : null}
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
