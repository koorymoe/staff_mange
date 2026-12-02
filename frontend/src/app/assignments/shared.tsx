"use client";

import { CalendarDays, Clock3, FileText, Layers, ListChecks, LoaderCircle, UserRound } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { kit, Notice, formatDate } from "@/components/admin/Kit";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { assignmentsApi, daysLeft, localName, OPEN, type Options, type Person, type Summary } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import { PageBanner } from "../profile/DocumentsHome";
import frame from "../administration/hr/activities/frame.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import styles from "./assignments.module.css";
import { taskSectionFromPath, visibleTaskSections } from "./sections";
import type { Permissions } from "@/lib/permissions";

export type Content = Dictionary["assignments"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "assignments"> };
export const BASE = "/assignments";

export function fill(template: string, n: number | string) {
  return template.replace("{n}", String(n));
}

export function AssignmentsFrame({ locale, dictionary, crumb, children }: PageProps & { crumb?: string; children: ReactNode }) {
  const { assignments: content, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              {crumb ? (
                <>
                  <li><Link href={BASE}>{content.title}</Link></li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : <li aria-current="page">{content.title}</li>}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={ListChecks} />
          <div className={kit.themed}>
            <Tabs content={content} locale={locale} permissions={permissions} superuser={user.is_superuser === true} />
            <Stage>{children}</Stage>
          </div>
        </div>
      )}
    </AppShell>
  );
}

function Tabs({ content, locale, permissions, superuser }: { content: Content; locale: Locale; permissions: Permissions; superuser: boolean }) {
  const pathname = usePathname();
  const [pending, setPending] = useState<{ index: number; from: string } | null>(null);
  const current_key = taskSectionFromPath(pathname);
  const tabs = visibleTaskSections(permissions, superuser).map((row) => ({ href: row.href, label: content.tabs[row.key], icon: row.icon, active: row.key === current_key }));
  const current = Math.max(0, tabs.findIndex((tab) => tab.active));
  const index = pending && pending.from === pathname ? pending.index : current;
  const style = { "--count": tabs.length, "--index": index, "--dir": locale === "ar" ? -1 : 1, width: "100%" } as CSSProperties;
  return (
    <nav className={frame.tabs} style={style} aria-label={content.title}>
      <span className={frame.indicator} aria-hidden />
      {tabs.map((tab, position) => {
        const Icon = tab.icon;
        return (
          <Link key={tab.href} href={tab.href} prefetch className={frame.tab} aria-current={position === index ? "page" : undefined}
            onClick={() => setPending({ index: position, from: pathname })} title={tab.label}>
            <Icon size={17} aria-hidden />
            <span>{tab.label}</span>
          </Link>
        );
      })}
    </nav>
  );
}

function Stage({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  return <div key={pathname} className={frame.stage}>{children}</div>;
}

export type OptionsLoad = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; options: Options };

export function useOptions(content: Content) {
  const router = useRouter();
  const [load, setLoad] = useState<OptionsLoad>({ status: "loading" });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let alive = true;
    void assignmentsApi.options().then((result) => {
      if (!alive) return;
      if (result.ok) return setLoad({ status: "ready", options: result.data });
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      setLoad({ status: "error", message: userMessage(result.error, content) });
    });
    return () => { alive = false; };
  }, [content, router, tick]);
  return { load, reload: () => setTick((value) => value + 1) };
}

export function Loading({ content }: { content: Content }) {
  return (
    <section className={shell.panel}>
      <p className={kit.hint} role="status"><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>
    </section>
  );
}

export function Failed({ message, onRetry, retry }: { message: string; onRetry?: () => void; retry?: string }) {
  return (
    <section className={shell.panel}>
      <Notice tone="error">{message}</Notice>
      {onRetry ? <button type="button" className={kit.ghost} onClick={onRetry}>{retry}</button> : null}
    </section>
  );
}

export function StatusPill({ status, content }: { status: Summary["status"]; content: Content }) {
  return <span className={styles.status} data-status={status}><i aria-hidden />{content.status[status]}</span>;
}

export function TimingChip({ row, content }: { row: Pick<Summary, "timing">; content: Content }) {
  if (row.timing === "none") return null;
  return <span className={styles.timing} data-timing={row.timing}><Clock3 size={12} aria-hidden /> {content.timing[row.timing]}</span>;
}

export function DueChip({ row, content, locale }: { row: Pick<Summary, "due_date" | "status">; content: Content; locale: Locale }) {
  const left = daysLeft(row.due_date);
  if (left === null) return <span className={styles.due}>{content.noDue}</span>;
  const open = OPEN.includes(row.status);
  const state = !open ? "closed" : left < 0 ? "late" : left === 0 ? "today" : left <= 3 ? "soon" : "later";
  const text = !open ? formatDate(row.due_date, locale) : left < 0 ? fill(content.daysLate, -left) : left === 0 ? content.dueToday : fill(content.daysLeft, left);
  return (
    <span className={styles.due} data-state={state} title={formatDate(row.due_date, locale)}>
      <CalendarDays size={13} aria-hidden /> {text}
    </span>
  );
}

export function initials(name: string) {
  return name.trim().split(/\s+/).slice(0, 2).map((part) => part[0]).join("");
}

export function Avatars({ people, max = 3 }: { people: Person[]; max?: number }) {
  return (
    <span className={styles.avatars}>
      {people.slice(0, max).map((person) => <span key={person.id} className={styles.avatar} title={person.name}>{initials(person.name)}</span>)}
      {people.length > max ? <span className={styles.avatar} data-more title={people.slice(max).map((person) => person.name).join("، ")}>+{people.length - max}</span> : null}
    </span>
  );
}

export function Progress({ value }: { value: number }) {
  return <span className={styles.bar}><span><i style={{ width: `${value}%` }} /></span>{value}%</span>;
}

export function Row({ row, content, locale, index = 0 }: { row: Summary; content: Content; locale: Locale; index?: number }) {
  const closed = row.status === "DONE" || row.status === "CANCELLED" ? row.status : undefined;
  return (
    <li className={styles.row} data-priority={row.priority} data-closed={closed} style={{ animationDelay: `${Math.min(index, 10) * 30}ms` }}>
      <div className={styles.main}>
        <div className={styles.title}>
          <FileText className={styles.rowIcon} size={18} aria-hidden />
          <Link href={`${BASE}/${row.id}`} title={row.title}>{row.title}</Link>
          {row.type ? <span className={styles.type}>{localName(row.type, locale)}</span> : null}
          {row.kind === "PERSONAL" ? <span className={styles.personal}>{content.modes.personalTag}</span> : null}
          {row.target_unit ? <span className={styles.type}>{content.modes.toUnit}</span> : null}
        </div>
        <div className={styles.meta}>
          <DueChip row={row} content={content} locale={locale} />
          <TimingChip row={row} content={content} />
          <span className={styles.prio} data-priority={row.priority} title={content.fields.priority}>{content.priority[row.priority]}</span>
          <span><UserRound size={13} aria-hidden /> {row.created_by.name}</span>
          <span><Layers size={13} aria-hidden /> {localName(row.unit, locale)}</span>
          {row.subtasks_count ? <span><ListChecks size={13} aria-hidden /> {row.subtasks_count}</span> : null}
        </div>
      </div>
      <div className={styles.side}>
        <StatusPill status={row.status} content={content} />
        <Avatars people={row.assignees} />
        {OPEN.includes(row.status) && row.status !== "IN_REVIEW" ? <Progress value={row.progress} /> : null}
      </div>
    </li>
  );
}
