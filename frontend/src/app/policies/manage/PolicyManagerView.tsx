"use client";

import Denied from "@/components/status/Denied";
import { CalendarDays, Clock3, CopyPlus, Ellipsis, Eye, EyeOff, FilePen, FilePlus2, FileText, Hash, Heading, Pencil, Power, Save, Search, Send, ShieldCheck, X } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { groupPolicies, policiesApi, policyState, type ManagedPolicy } from "@/lib/admin-records";
import { userMessage } from "@/lib/users";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import items from "../../administration/hr/items.module.css";
import { PageBanner } from "../../profile/DocumentsHome";
import rec from "../../records.module.css";
import styles from "./manage.module.css";

type Content = Dictionary["policyManager"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "policyManager"> };
type Load = { status: "loading" } | { status: "denied" } | { status: "unavailable"; message: string } | { status: "ready"; rows: ManagedPolicy[] };
type Notice = { tone: "success" | "error"; text: string } | null;

export default function PolicyManagerView({ locale, dictionary }: Props) {
  const { policyManager: content, home } = dictionary;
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
          <PageBanner title={content.title} subtitle={content.description} icon={FileText} />
          {user.is_superuser ? <Manager content={content} locale={locale} /> : <Denied text={content.denied} />}
        </div>
      )}
    </AppShell>
  );
}


function Manager({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [notice, setNotice] = useState<Notice>(null);
  const [form, setForm] = useState<{ kind: "new" } | { kind: "edit"; row: ManagedPolicy } | null>(null);
  const [open, setOpen] = useState<number | null>(null);
  const [expanded, setExpanded] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [stateFilter, setStateFilter] = useState("");
  const [requiredFilter, setRequiredFilter] = useState("");

  const reload = useCallback(async () => {
    const result = await policiesApi.list();
    if (result.ok) return setLoad({ status: "ready", rows: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  const act = async (call: () => Promise<{ ok: true } | { ok: false; error: ApiError }>, text: string, confirmText?: string) => {
    if (confirmText && !window.confirm(confirmText)) return;
    const result = await call();
    if (result.ok) {
      setNotice({ tone: "success", text });
      void reload();
    } else if (result.error.kind === "unauthenticated") router.replace("/login");
    else setNotice({ tone: "error", text: userMessage(result.error, content) });
  };

  if (load.status === "loading") {
    return (
      <div className={`${shell.panel} ${rec.list}`} role="status" aria-label={content.loading}>
        {[0, 1, 2].map((key) => <div key={key} className={rec.skeleton} />)}
      </div>
    );
  }
  if (load.status === "denied") return <Denied text={content.denied} />;
  if (load.status === "unavailable") {
    return (
      <div className={shell.panel} role="alert">
        <p className={forms.error}>{load.message}</p>
        <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
          {content.retry}
        </button>
      </div>
    );
  }

  const dateFormat = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });

  const saved = (text: string) => {
    setForm(null);
    setNotice({ tone: "success", text });
    void reload();
  };
  const all = groupPolicies(load.rows);
  const stateOf = (versions: ManagedPolicy[]) => (versions[0].is_active ? policyState(versions[0]) : "suspended");
  const counts = { draft: 0, published: 0, suspended: 0 } as Record<string, number>;
  all.forEach(({ versions }) => { counts[stateOf(versions)] = (counts[stateOf(versions)] ?? 0) + 1; });
  const needle = query.trim().toLowerCase();
  const groups = all.filter(({ code, versions }) =>
    (!needle || code.toLowerCase().includes(needle) || versions[0].title.toLowerCase().includes(needle))
    && (!stateFilter || stateOf(versions) === stateFilter)
    && (!requiredFilter || String(versions[0].is_required) === requiredFilter));
  const stats = [
    { key: "", label: content.total, value: all.length, icon: FileText, tone: "neutral" },
    { key: "published", label: content.states.published, value: counts.published, icon: ShieldCheck, tone: "green" },
    { key: "draft", label: content.states.draft, value: counts.draft, icon: FilePen, tone: "gold" },
    { key: "suspended", label: content.states.suspended, value: counts.suspended, icon: Clock3, tone: "red" },
  ];

  return (
    <div className={styles.page}>
    <section className={`${shell.panel} ${styles.card}`}>
      <div className={styles.tools}>
        <label className={styles.search}>
          <Search size={17} aria-hidden />
          <input type="search" value={query} placeholder={content.search} aria-label={content.search} onChange={(event) => setQuery(event.target.value)} />
        </label>
        <select className={styles.select} aria-label={content.stateFilter} value={stateFilter} onChange={(event) => setStateFilter(event.target.value)}>
          <option value="">{content.stateFilter}: {content.all}</option>
          {(["published", "draft", "suspended"] as const).map((key) => <option key={key} value={key}>{content.states[key]}</option>)}
        </select>
        <select className={styles.select} aria-label={content.requiredFilter} value={requiredFilter} onChange={(event) => setRequiredFilter(event.target.value)}>
          <option value="">{content.requiredFilter}: {content.all}</option>
          <option value="true">{content.required}</option>
          <option value="false">{content.optional}</option>
        </select>
        {form?.kind !== "new" ? (
          <button type="button" className={`${forms.primaryButton} ${styles.add}`} onClick={() => setForm({ kind: "new" })}>
            <FilePlus2 size={17} aria-hidden />
            {content.add}
          </button>
        ) : null}
      </div>
      <div className={styles.stats}>
        {stats.map((stat) => {
          const Icon = stat.icon;
          return (
            <button key={stat.key || "all"} type="button" className={styles.stat} data-tone={stat.tone} aria-pressed={stateFilter === stat.key}
              onClick={() => setStateFilter(stat.key)}>
              <span className={styles.statIcon} aria-hidden><Icon size={20} /></span>
              <span className={styles.statText}><b>{stat.value}</b><small>{stat.label}</small></span>
            </button>
          );
        })}
      </div>
    </section>
    <section className={`${shell.panel} ${styles.card}`}>
      {notice ? (
        <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>
          {notice.text}
        </p>
      ) : null}
      {form?.kind === "new" ? <PolicyForm content={content} onCancel={() => setForm(null)} onSaved={saved} /> : null}
      {groups.length === 0 ? <div className={rec.state}><FileText size={32} strokeWidth={1.4} aria-hidden /><p>{all.length ? content.noMatch : content.empty}</p></div> : null}
      <ul className={rec.list}>
        {groups.map(({ code, versions }, index) => {
          const latest = versions[0];
          return (
            <li key={code} className={`${rec.card} ${styles.policy}`} data-inactive={!latest.is_active || undefined} style={{ "--i": index } as React.CSSProperties}>
              <div className={styles.head}>
                <span className={styles.docIcon} aria-hidden><FileText size={19} strokeWidth={1.8} /></span>
                <div className={rec.identity}>
                  <span className={rec.name}>{latest.title}</span>
                  <span className={rec.chips}>
                    <span className={rec.chip} data-tone="code" dir="ltr">{code}</span>
                    {latest.is_required ? <span className={rec.chip} data-tone="gold">{content.required}</span> : null}
                  </span>
                </div>
                <span className={styles.facts}>
                  <span className={styles.versionNumber}>{content.versionLabel.replace("{version}", String(latest.version))}</span>
                  <span className={styles.state} data-state={stateOf(versions)}>{content.states[stateOf(versions)]}</span>
                  {latest.published_at ? (
                    <span className={styles.meta}><CalendarDays size={14} aria-hidden /> {dateFormat.format(new Date(latest.published_at))}</span>
                  ) : null}
                </span>
                <div className={rec.actions}>
                  {latest.is_active && latest.published_at ? (
                    <button type="button" className={forms.linkButton} onClick={() => void act(() => policiesApi.nextVersion(latest.id), content.nextCreated)}>
                      <CopyPlus size={15} aria-hidden />
                      {content.nextVersion}
                    </button>
                  ) : null}
                  <button
                    type="button"
                    className={`${forms.linkButton} ${latest.is_active ? rec.danger : ""}`}
                    onClick={() =>
                      void (latest.is_active
                        ? act(() => policiesApi.suspend(latest.id), content.suspended, content.confirmSuspend)
                        : act(() => policiesApi.reactivate(latest.id), content.reactivated))
                    }
                  >
                    <Power size={15} aria-hidden />
                    {latest.is_active ? content.suspend : content.reactivate}
                  </button>
                  <button type="button" className={styles.more} aria-expanded={expanded === code} aria-label={content.versions} title={content.versions}
                    onClick={() => setExpanded(expanded === code ? null : code)}>
                    <Ellipsis size={18} aria-hidden />
                  </button>
                </div>
              </div>

              {expanded === code || (form?.kind === "edit" && versions.some((row) => row.id === form.row.id)) ? <ol className={styles.versions}>
                {versions.map((row) => {
                  const state = policyState(row);
                  return (
                    <li key={row.id} className={styles.version} data-state={state}>
                      <div className={styles.versionHead}>
                        <span className={styles.versionNumber}>{content.versionLabel.replace("{version}", String(row.version))}</span>
                        <span className={styles.state} data-state={state}>{content.states[state]}</span>
                        <span className={styles.meta}>
                          {row.published_at ? dateFormat.format(new Date(row.published_at)) : ""}
                          {row.published_at ? " · " : ""}
                          {content.accepted.replace("{count}", String(row.acceptance_count))}
                        </span>
                        <span className={styles.versionActions}>
                          <button type="button" className={forms.linkButton} aria-expanded={open === row.id} onClick={() => setOpen(open === row.id ? null : row.id)}>
                            {open === row.id ? <EyeOff size={14} aria-hidden /> : <Eye size={14} aria-hidden />}
                            {open === row.id ? content.hide : content.show}
                          </button>
                          {state === "draft" ? (
                            <>
                              <button type="button" className={forms.linkButton} onClick={() => setForm({ kind: "edit", row })}>
                                <Pencil size={14} aria-hidden />
                                {content.edit}
                              </button>
                              <button type="button" className={forms.primaryButton} onClick={() => void act(() => policiesApi.publish(row.id), content.published, content.confirmPublish)}>
                                <Send size={14} aria-hidden />
                                {content.publish}
                              </button>
                            </>
                          ) : null}
                        </span>
                      </div>
                      {open === row.id ? <div className={styles.preview}>{row.content}</div> : null}
                      {form?.kind === "edit" && form.row.id === row.id ? (
                        <PolicyForm content={content} row={row} onCancel={() => setForm(null)} onSaved={saved} />
                      ) : null}
                    </li>
                  );
                })}
              </ol> : null}
            </li>
          );
        })}
      </ul>
    </section>
    </div>
  );
}

function PolicyForm({ content, row, onCancel, onSaved }: { content: Content; row?: ManagedPolicy; onCancel: () => void; onSaved: (text: string) => void }) {
  const [input, setInput] = useState({ code: row?.code ?? "", title: row?.title ?? "", content: row?.content ?? "", is_required: row?.is_required ?? true });
  const [error, setError] = useState<ApiError | null>(null);
  const fields = error?.kind === "validation" ? error.fields : {};
  const general = error ? (error.kind === "validation" ? [...(fields.non_field_errors ?? []), ...(error.detail ? [error.detail] : [])] : [userMessage(error, content)]) : [];

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = row
      ? await policiesApi.edit(row.id, { title: input.title, content: input.content, is_required: input.is_required })
      : await policiesApi.create(input);
    if (result.ok) onSaved(row ? content.saved : content.created);
    else setError(result.error);
  }

  const label = (Icon: typeof Hash, text: string, required = true) => (
    <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {text}{required ? " *" : ""}</span>
  );
  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={submit} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden>{row ? <Pencil size={18} /> : <FilePlus2 size={18} />}</span>
        <strong>{row ? `${content.edit} · ${content.versionLabel.replace("{version}", String(row.version))}` : content.add}</strong>
        <button type="button" className={items.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
        <section className={items.formGroup}>
          <h4><b>1</b><span><FileText size={18} aria-hidden /> {content.sections.info}</span></h4>
          <div className={items.grid3}>
            {row ? null : (
              <label className={items.field}>
                {label(Hash, content.fields.code)}
                <input value={input.code} onChange={(event) => setInput({ ...input, code: event.target.value })} dir="ltr" aria-invalid={!!fields.code || undefined} />
                {fields.code ? <small className={items.fieldError}>{fields.code.join(" ")}</small> : null}
              </label>
            )}
            <label className={`${items.field} ${items.wide}`}>
              {label(Heading, content.fields.title)}
              <input value={input.title} onChange={(event) => setInput({ ...input, title: event.target.value })} aria-invalid={!!fields.title || undefined} />
              {fields.title ? <small className={items.fieldError}>{fields.title.join(" ")}</small> : null}
            </label>
          </div>
          <label className={styles.flag}>
            <input type="checkbox" checked={input.is_required} onChange={(event) => setInput({ ...input, is_required: event.target.checked })} />
            <ShieldCheck size={15} aria-hidden /> {content.fields.is_required}
          </label>
        </section>
        <section className={items.formGroup}>
          <h4><b>2</b><span><FilePen size={18} aria-hidden /> {content.sections.text}</span></h4>
          <label className={items.field}>
            {label(FileText, content.fields.content)}
            <textarea rows={8} value={input.content} onChange={(event) => setInput({ ...input, content: event.target.value })} aria-invalid={!!fields.content || undefined} />
            {fields.content ? <small className={items.fieldError}>{fields.content.join(" ")}</small> : null}
          </label>
        </section>
        {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      </div>
      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={onCancel}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton} disabled={!input.title || !input.content || (!row && !input.code)}>
          <Save size={16} aria-hidden /> {content.save}
        </button>
      </footer>
    </form>
  );
}
