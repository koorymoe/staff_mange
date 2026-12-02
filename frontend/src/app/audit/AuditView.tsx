"use client";

import Denied from "@/components/status/Denied";
import {
  ArchiveRestore, Bell, CalendarDays, ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight, Database, Eye, Filter, ListFilter, RotateCcw, LogIn, LogOut, Pencil, Plus, ScrollText, Trash2, type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { Paginated } from "@/lib/api";
import { auditApi, type AuditEntry, type AuditFilters } from "@/lib/admin-records";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import rec from "../records.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import a from "./audit.module.css";
import { relativeTime } from "@/lib/relative-time";
import { describeChanges, targetLabel } from "@/lib/audit-labels";

type Content = Dictionary["auditLog"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "auditLog"> };
type Load = { status: "loading" } | { status: "denied" } | { status: "unavailable"; message: string } | { status: "ready"; page: Paginated<AuditEntry> };

export default function AuditView({ locale, dictionary }: Props) {
  const { auditLog: content, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={ScrollText} />
          {user.is_superuser ? <Log content={content} locale={locale} /> : <Denied text={content.denied} />}
        </div>
      )}
    </AppShell>
  );
}


function Log({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [options, setOptions] = useState<{ actions: { value: string; label: string }[]; target_types: string[] }>({ actions: [], target_types: [] });
  const [draft, setDraft] = useState({ action: "", target_type: "", from: "", until: "" });
  const [filters, setFilters] = useState<AuditFilters>({ page: 1 });
  const [size, setSize] = useState(0);

  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const result = await auditApi.entries(filters);
    if (result.ok) {
      // حجم الصفحة يُعرف من أي صفحة لها تالية (كل الصفحات قبل الأخيرة ممتلئة).
      if (result.data.next) setSize(result.data.results.length);
      return setLoad({ status: "ready", page: result.data });
    }
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [filters, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  useEffect(() => {
    void auditApi.filters().then((result) => {
      if (result.ok) setOptions(result.data);
    });
  }, []);

  function apply(event: FormEvent) {
    event.preventDefault();
    setFilters({ ...draft, page: 1 });
  }

  const time = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "medium" });
  const actionLabel = (value: string) => options.actions.find((row) => row.value === value)?.label ?? value;

  const filtered = Object.values(draft).some(Boolean) || Boolean(filters.action || filters.target_type || filters.from || filters.until);

  const go = (page: number) => setFilters((current) => ({ ...current, page }));
  const current = filters.page ?? 1;

  return (
    <div className={a.page}>
    <section className={`${shell.panel} ${a.card}`}>
      <h2 className={a.heading}><Filter size={20} aria-hidden /> {content.filterTitle}</h2>
      <form className={`${rec.filters} ${a.filters}`} onSubmit={apply}>
        <label className={forms.field}>
          <span>{content.action}</span>
          <select value={draft.action} onChange={(event) => setDraft({ ...draft, action: event.target.value })}>
            <option value="">{content.all}</option>
            {options.actions.map((row) => (
              <option key={row.value} value={row.value}>
                {row.label}
              </option>
            ))}
          </select>
        </label>
        <label className={forms.field}>
          <span>{content.targetType}</span>
          <select value={draft.target_type} onChange={(event) => setDraft({ ...draft, target_type: event.target.value })}>
            <option value="">{content.all}</option>
            {options.target_types.map((value) => (
              // النوع بالعربي، بدل app_label.model
              <option key={value} value={value}>
                {targetLabel(value, locale)}
              </option>
            ))}
          </select>
        </label>
        <label className={forms.field}>
          <span>{content.from}</span>
          <input type="date" value={draft.from} onChange={(event) => setDraft({ ...draft, from: event.target.value })} />
        </label>
        <label className={forms.field}>
          <span>{content.until}</span>
          <input type="date" value={draft.until} onChange={(event) => setDraft({ ...draft, until: event.target.value })} />
        </label>
        <div className={rec.filterActions}>
          <button type="submit" className={forms.primaryButton}>
            <Filter size={16} aria-hidden />
            {content.apply}
          </button>
          <button type="button" className={forms.linkButton} disabled={!filtered}
            onClick={() => { setDraft({ action: "", target_type: "", from: "", until: "" }); setFilters({ page: 1 }); }}>
            <RotateCcw size={15} aria-hidden /> {content.clear}
          </button>
        </div>
      </form>
    </section>

    <section className={`${shell.panel} ${a.card}`}>
      <div className={a.resultsHead}>
        <h2 className={a.heading}><ListFilter size={20} aria-hidden /> {content.resultsTitle}</h2>
        {load.status === "ready" ? (
          <span className={a.total}><Database size={16} aria-hidden /> {content.total}: <b>{load.page.count.toLocaleString("en-US")}</b></span>
        ) : null}
      </div>

      {load.status === "loading" ? (
        <div className={rec.list} role="status" aria-label={content.loading}>
          {[0, 1, 2, 3, 4].map((key) => <div key={key} className={rec.skeleton} />)}
        </div>
      ) : load.status === "denied" ? (
        <Denied text={content.denied} />
      ) : load.status === "unavailable" ? (
        <div role="alert">
          <p className={forms.error}>{load.message}</p>
          <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
            {content.retry}
          </button>
        </div>
      ) : load.page.results.length === 0 ? (
        <div className={rec.state}><ScrollText size={32} strokeWidth={1.4} aria-hidden /><p>{content.empty}</p></div>
      ) : (
        <>
          <ul key={JSON.stringify(filters)} className={rec.list}>
            {load.page.results.map((entry, index) => {
              const [Icon, tone] = actionLook(entry.action);
              const lines = describeChanges(entry.changes, locale);
              return (
                <li key={entry.id} className={`${rec.card} ${a.row}`} style={{ "--i": index } as React.CSSProperties}>
                  <span className={rec.avatar} data-tone={tone} aria-hidden><Icon size={18} strokeWidth={1.8} /></span>
                  <div className={rec.identity}>
                    <span className={rec.name}>{entry.actor} · {actionLabel(entry.action)}</span>
                    <span className={rec.chips}>
                      {entry.target_type ? <span className={rec.chip} data-tone="code">{targetLabel(entry.target_type, locale)} #{entry.target_object_id ?? "—"}</span> : null}
                      {entry.ip_address ? <span className={rec.chip} dir="ltr">{entry.ip_address}</span> : null}
                      {entry.browser ? <span className={rec.chip}>{entry.browser}</span> : null}
                      {entry.device_name ? <span className={rec.chip}>{entry.device_name}</span> : null}
                    </span>
                    {lines.length ? (
                      <details className={rec.details}>
                        <summary>{content.details} ({lines.length})</summary>
                        <ul className={forms.changes}>
                          {lines.map((line, i) => (
                            <li key={i}>{line}</li>
                          ))}
                        </ul>
                      </details>
                    ) : null}
                  </div>
                  <time className={`${rec.time} ${a.time}`} dateTime={entry.created_at} title={time.format(new Date(entry.created_at))}>
                    <CalendarDays size={16} aria-hidden /> {relativeTime(entry.created_at, locale)}
                  </time>
                </li>
              );
            })}
          </ul>
          <Pager content={content} page={current} count={load.page.count} size={size} hasNext={Boolean(load.page.next)} onGo={go} />
        </>
      )}
    </section>
    </div>
  );
}

function Pager({ content, page, count, size, hasNext, onGo }: {
  content: Content; page: number; count: number; size: number; hasNext: boolean; onGo: (page: number) => void;
}) {
  const pages = size ? Math.max(1, Math.ceil(count / size)) : hasNext ? page + 1 : page;
  if (pages <= 1) return null;
  const start = Math.max(1, Math.min(page - 2, pages - 4));
  const numbers = Array.from({ length: Math.min(5, pages) }, (_, index) => start + index);
  return (
    <nav className={a.pager} aria-label={content.pageOf}>
      <span className={a.pageInfo}>
        {content.pageCount.replace("{page}", String(page)).replace("{pages}", String(pages)).replace("{count}", count.toLocaleString("en-US"))}
      </span>
      <span className={a.pageButtons}>
        <button type="button" disabled={page <= 1} onClick={() => onGo(1)} aria-label={content.first}><ChevronsRight className={shell.flip} size={16} aria-hidden /></button>
        <button type="button" disabled={page <= 1} onClick={() => onGo(page - 1)} aria-label={content.previous}><ChevronRight className={shell.flip} size={16} aria-hidden /></button>
        {numbers.map((value) => (
          <button key={value} type="button" aria-current={value === page ? "page" : undefined} onClick={() => onGo(value)}>{value}</button>
        ))}
        <button type="button" disabled={page >= pages} onClick={() => onGo(page + 1)} aria-label={content.next}><ChevronLeft className={shell.flip} size={16} aria-hidden /></button>
        <button type="button" disabled={page >= pages} onClick={() => onGo(pages)} aria-label={content.last}><ChevronsLeft className={shell.flip} size={16} aria-hidden /></button>
      </span>
    </nav>
  );
}

// --- شكل كل نوع إجراء ---

function actionLook(action: string): [LucideIcon, "soft" | "danger" | "gold" | undefined] {
  if (action === "CREATE") return [Plus, undefined];
  if (action === "UPDATE") return [Pencil, "soft"];
  if (action === "SOFT_DELETE" || action === "DELETE") return [Trash2, "danger"];
  if (action === "RESTORE") return [ArchiveRestore, "gold"];
  if (action === "READ") return [Eye, "soft"];
  if (action === "LOGIN") return [LogIn, "gold"];
  if (action === "LOGOUT") return [LogOut, "soft"];
  if (action.startsWith("DELIVERY")) return [Bell, "soft"];
  return [ScrollText, "soft"];
}

