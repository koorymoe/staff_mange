"use client";

import { CalendarCheck, Clock3, FileText, CircleAlert, FolderOpen, Hourglass, LoaderCircle, Network, PauseCircle } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { localName } from "@/lib/requests";
import { Empty, StatRing, Stats } from "@/components/admin/Kit";
import { isOverdue, tasksApi, type InboxStats, type Page, type TaskRow } from "@/lib/tasks";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import t from "./tasks.module.css";
import { formatDate } from "../requests/shared";
import { TasksFrame, type Content, type PageProps } from "./shared";

type Load = { status: "loading" } | { status: "unavailable"; message: string } | { status: "ready"; page: Page<TaskRow> & { stats: InboxStats } };

export default function TasksView(props: PageProps) {
  return (
    <TasksFrame {...props}>
      <InboxList content={props.dictionary.inbox} locale={props.locale} />
    </TasksFrame>
  );
}

export function InboxList({ content, locale, title }: { content: Content; locale: Locale; title?: string }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [page, setPage] = useState(1);

  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const result = await tasksApi.inbox(page);
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [page, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  if (load.status === "loading") {
    return (
      <section className={shell.panel}>
        <p className={forms.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      </section>
    );
  }
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel} role="alert">
        <p className={forms.error}>{load.message}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
          {content.retry}
        </button>
      </section>
    );
  }

  return (
    <section className={shell.panel}>
      <div className={forms.inboxTop}>
        <Network className={forms.inboxIcon} size={30} aria-hidden />
        <div><h2>{title ?? content.title}</h2><p>{content.waitingHint}</p></div>
      </div>
      <Stats>
        <StatRing value={load.page.stats.total} total={load.page.stats.total} label={content.statWaiting} icon={Hourglass} />
        <StatRing value={load.page.stats.total - load.page.stats.overdue - load.page.stats.blocked} total={load.page.stats.total}
          label={content.statOnTime} tone="success" icon={CalendarCheck} />
        <StatRing value={load.page.stats.overdue} total={load.page.stats.total} label={content.overdue} tone="danger" icon={CircleAlert} />
        <StatRing value={load.page.stats.blocked} total={load.page.stats.total} label={content.statBlocked} tone="warning" icon={PauseCircle} />
      </Stats>
      {load.page.count === 0 ? <Empty icon={FolderOpen} title={content.empty} /> : null}
      <ul className={`${forms.list} ${t.list}`}>
        {load.page.results.map((task) => {
          const kind = task.subject.request_type ? localName(task.subject.request_type, locale) : localName(task.run.definition, locale);
          return (
            <li key={task.id} className={`${forms.row} ${t.row}`} data-late={task.status === "BLOCKED" || isOverdue(task) || undefined}>
              <span className={t.icon} aria-hidden><FileText size={18} /></span>
              <div className={forms.rowText}>
                <Link href={`/tasks/${task.id}`} className={forms.rowValue}>
                  {task.subject.title ?? `${kind} #${task.run.subject_id}`}
                </Link>
                <span className={forms.rowMeta}>
                  {kind}
                  {task.subject.requester ? ` · ${content.from}: ${task.subject.requester}` : ""}
                </span>
                <span className={`${forms.rowMeta} ${t.meta}`}>
                  <Clock3 size={13} aria-hidden /> {localName(task.step, locale)} · {content.arrived}: {formatDate(task.opened_at, locale)}
                  {task.due_at ? ` · ${content.due}: ${formatDate(task.due_at, locale)}` : ""}
                </span>
              </div>
              {task.status === "BLOCKED" ? (
                <span className={t.badge}>{content.blocked}</span>
              ) : isOverdue(task) ? (
                <span className={t.badge}>{content.overdue}</span>
              ) : null}
            </li>
          );
        })}
      </ul>
      {load.page.previous || load.page.next ? (
        <div className={forms.formActions}>
          <button type="button" className={shell.secondaryButton} disabled={!load.page.previous} onClick={() => setPage(page - 1)}>
            {content.previous}
          </button>
          <button type="button" className={shell.secondaryButton} disabled={!load.page.next} onClick={() => setPage(page + 1)}>
            {content.next}
          </button>
        </div>
      ) : null}
    </section>
  );
}
