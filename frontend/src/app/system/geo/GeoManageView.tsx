"use client";

import Denied from "@/components/status/Denied";
import GeoStatsMap from "@/components/GeoStatsMap";
import {
  ArrowRight, ArrowRightLeft, ChevronLeft, Eye, FileSpreadsheet, FolderTree, Info, Languages, MapPinned, Pencil, Plus, Power, Save, Search, Type, Upload, X,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Fragment, useCallback, useEffect, useState } from "react";
import { Field, Group, QualForm } from "@/components/QualForm";
import { kit } from "@/components/admin/Kit";
import { PageBanner } from "../../profile/DocumentsHome";
import items from "../../administration/hr/items.module.css";
import list from "../../archive/letters.module.css";
import ref from "../reference-data/reference.module.css";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { geoManageApi, type DivisionRow, type ImportPlan, type Tree } from "@/lib/geo-manage";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import styles from "./geo.module.css";

type Content = Dictionary["system"]["geo"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "system" | "geoMap"> };

function messageOf(error: ApiError, fallback: string) {
  if (error.kind === "validation") return Object.values(error.fields)[0]?.[0] ?? fallback;
  if (error.kind === "forbidden") return error.detail ?? fallback;
  return fallback;
}

export default function GeoManageView({ locale, dictionary }: Props) {
  const content = dictionary.system.geo;
  const { home } = dictionary;
  const mapOnly = useSearchParams().get("tab") === "institutions";
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.title}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/system">{dictionary.system.title}</Link></li>
              {mapOnly ? (
                <>
                  <li><Link href="/system/geo">{content.title}</Link></li>
                  <li aria-current="page">{content.tabInstitutions}</li>
                </>
              ) : <li aria-current="page">{content.title}</li>}
            </ol>
          </nav>
          {mapOnly ? null : <PageBanner title={content.title} subtitle={content.description} icon={MapPinned} />}
          <div className={kit.themed}>
            <Gate content={content} geoMap={dictionary.geoMap} locale={locale} />
          </div>
        </div>
      )}
    </AppShell>
  );
}

function Gate({ content, geoMap, locale }: { content: Content; geoMap: Dictionary["geoMap"]; locale: Locale }) {
  const [allowed, setAllowed] = useState<boolean | null>(null);
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const tab = params.get("tab") === "import" ? "import" : params.get("tab") === "institutions" ? "institutions" : "tree";
  const setTab = (next: "tree" | "import" | "institutions") => router.push(next === "tree" ? pathname : `${pathname}?tab=${next}`, { scroll: false });
  useEffect(() => {
    void geoManageApi.access().then((result) => setAllowed(result.ok && result.data.can_manage));
  }, []);
  if (allowed === null) return <p className={forms.hint}>{content.loading}</p>;
  if (!allowed) {
    return (
      <Denied text={content.denied} />
    );
  }
  return (
    <>
      <nav className={`${ref.tabs} ${styles.slimTabs}`} role="tablist" hidden={tab === "institutions"}>
        <button type="button" role="tab" className={ref.tab} aria-selected={tab === "tree"} onClick={() => setTab("tree")}><FolderTree size={16} aria-hidden /> {content.tabTree}</button>
        <button type="button" role="tab" className={ref.tab} aria-selected={tab === "import"} onClick={() => setTab("import")}><FileSpreadsheet size={16} aria-hidden /> {content.tabImport}</button>
        <button type="button" role="tab" className={ref.tab} aria-selected={tab === "institutions"} onClick={() => setTab("institutions")}><MapPinned size={16} aria-hidden /> {content.tabInstitutions}</button>
      </nav>
      {tab === "tree" ? <TreePanel content={content} /> : tab === "import" ? <ImportPanel content={content} />
        : <GeoStatsMap source="institutions" content={geoMap} locale={locale} />}
    </>
  );
}

// --- الشجرة: مستوى واحد في كل مرة، مع مسار للرجوع ---

function TreePanel({ content }: { content: Content }) {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const raw = params.get("parent");
  const parent = raw && /^\d+$/.test(raw) ? Number(raw) : undefined;
  const setParent = (id?: number) => router.push(id ? `${pathname}?parent=${id}` : pathname, { scroll: false });
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [tree, setTree] = useState<Tree | "error" | null>(null);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<number | null>(null);
  const [addingUnder, setAddingUnder] = useState<number | null>(null);
  const [moving, setMoving] = useState<DivisionRow | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  const reload = useCallback(async () => {
    const result = await geoManageApi.tree({ parent, search: query || undefined });
    setTree(result.ok ? result.data : "error");
  }, [parent, query]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  useEffect(() => {
    const timer = window.setTimeout(() => setQuery(search.trim()), 300);
    return () => window.clearTimeout(timer);
  }, [search]);

  if (tree === null) return <p className={forms.hint}>{content.loading}</p>;
  if (tree === "error") return <p className={forms.error}>{content.failed}</p>;

  const depth = tree.trail.length;
  const level = tree.levels.find((row) => row.depth === depth);
  const childLevel = tree.levels.find((row) => row.depth === depth + 1);
  const go = (id?: number) => { setSearch(""); setQuery(""); setAdding(false); setAddingUnder(null); setEditing(null); setNotice(null); setParent(id); };

  async function toggle(row: DivisionRow) {
    const warning = row.is_active
      ? content.confirmDeactivate.replace("{name}", row.name_ar).replace("{children}", String(row.active_children)).replace("{usage}", String(row.usage))
      : content.confirmActivate.replace("{name}", row.name_ar);
    if (!window.confirm(warning)) return;
    const result = await geoManageApi.setActive(row.id, !row.is_active);
    setNotice(result.ok ? { tone: "success", text: row.is_active ? content.deactivated.replace("{count}", String(result.data.affected ?? 1)) : content.activated }
      : { tone: "error", text: messageOf(result.error, content.failed) });
    void reload();
  }

  return (
    <section className={styles.panel}>
      <dl className={styles.totals}>
        {tree.levels.map((row) => (
          <div key={row.depth}>
            <dt>{row.division_type__name_ar}</dt>
            <dd>{tree.totals[row.division_type__code]?.active ?? 0}</dd>
            <small>{content.ofTotal.replace("{total}", String(tree.totals[row.division_type__code]?.total ?? 0))}</small>
          </div>
        ))}
      </dl>

      <div className={styles.toolbar}>
        {depth > 0 ? (
          <button type="button" className={styles.back} aria-label={content.back} title={content.back}
            onClick={() => go(tree.trail.length > 1 ? tree.trail[tree.trail.length - 2].id : undefined)}>
            <ArrowRight size={17} strokeWidth={2.2} aria-hidden />
          </button>
        ) : null}
        <nav className={styles.trail} aria-label={content.path}>
          <button type="button" onClick={() => go(undefined)} aria-current={depth === 0 || undefined}>{tree.country.name_ar}</button>
          {tree.trail.map((step) => (
            <span key={step.id}>
              <ChevronLeft size={14} aria-hidden />
              <button type="button" onClick={() => go(step.id)} aria-current={step.id === parent || undefined}>{step.name_ar}</button>
            </span>
          ))}
        </nav>
        <label className={styles.search}>
          <Search size={15} aria-hidden />
          <input type="search" value={search} placeholder={content.search} onChange={(event) => setSearch(event.target.value)} />
        </label>
        {level && !query ? (
          <button type="button" className={forms.primaryButton} onClick={() => { setNotice(null); setAdding(true); }}>
            <Plus size={16} aria-hidden /> {content.add.replace("{type}", level.division_type__name_ar)}
          </button>
        ) : null}
      </div>

      {notice ? <p className={notice.tone === "success" ? forms.success : forms.error} role="status">{notice.text}</p> : null}
      {adding && level ? (
        <DivisionForm content={content} title={content.add.replace("{type}", level.division_type__name_ar)}
          onCancel={() => setAdding(false)}
          onSave={async (input) => {
            const result = await geoManageApi.create({ parent: parent ?? null, ...input });
            if (!result.ok) return messageOf(result.error, content.failed);
            setAdding(false);
            setNotice({ tone: "success", text: content.added.replace("{code}", result.data.code) });
            void reload();
            return null;
          }} />
      ) : null}

      {moving ? (
        <MoveDialog content={content} row={moving} onClose={(text) => { setMoving(null); if (text) { setNotice({ tone: "success", text }); void reload(); } }} />
      ) : null}

      {tree.results.length ? (
        <div className={list.tableWrap}>
          <table className={list.table}>
            <thead>
              <tr>
                <th>#</th>
                <th>{content.nameAr}</th>
                <th>{content.nameEn}</th>
                <th>{content.codeLabel}</th>
                {childLevel && !query ? <th>{childLevel.division_type__name_ar}</th> : null}
                <th>{content.usageLabel}</th>
                <th>{content.actionsLabel}</th>
              </tr>
            </thead>
            <tbody>
              {tree.results.map((row, index) => (
                <Fragment key={row.id}>
                  <tr data-inactive={!row.is_active || undefined} className={!row.is_active ? styles.offRow : undefined}>
                    <td><span className={list.num}>{index + 1}</span></td>
                    <td>
                      <button type="button" className={styles.open} disabled={!childLevel || Boolean(query)} onClick={() => go(row.id)}
                        title={childLevel ? content.openChildren.replace("{type}", childLevel.division_type__name_ar) : undefined}>
                        <strong className={list.subject}>{row.name_ar}</strong>
                        {query ? <small className={list.muted}> · {row.type_name}</small> : null}
                      </button>
                      {!row.is_active ? <em className={styles.off}>{content.inactive}</em> : null}
                    </td>
                    <td className={list.muted} dir="ltr">{row.name_en || "—"}</td>
                    <td><span className={list.code}><bdi dir="ltr">{row.code}</bdi></span></td>
                    {childLevel && !query ? (
                      <td>
                        <span className={styles.meta}>
                          <button type="button" className={styles.childButton} onClick={() => go(row.id)}>
                            {row.active_children} <ChevronLeft size={13} aria-hidden />
                          </button>
                          {row.is_active ? (
                            <button type="button" className={styles.addChild} onClick={() => { setNotice(null); setAdding(false); setAddingUnder(row.id); }}
                              title={content.addUnder.replace("{type}", childLevel.division_type__name_ar).replace("{name}", row.name_ar)}>
                              <Plus size={13} aria-hidden />
                            </button>
                          ) : null}
                        </span>
                      </td>
                    ) : null}
                    <td className={list.muted}>{row.usage}</td>
                    <td>
                      <span className={styles.actions}>
                        <button type="button" onClick={() => { setNotice(null); setEditing(row.id); }} title={content.rename} aria-label={content.rename}><Pencil size={14} /></button>
                        <button type="button" onClick={() => { setNotice(null); setMoving(row); }} title={content.move} aria-label={content.move}><ArrowRightLeft size={14} /></button>
                        <button type="button" data-danger={row.is_active || undefined} onClick={() => void toggle(row)} title={row.is_active ? content.deactivate : content.activate}
                          aria-label={row.is_active ? content.deactivate : content.activate}><Power size={14} /></button>
                      </span>
                    </td>
                  </tr>
                  {editing === row.id || (addingUnder === row.id && childLevel) ? (
                    <tr>
                      <td colSpan={7}>
                        {editing === row.id ? (
                          <DivisionForm content={content} title={content.rename} initial={row} onCancel={() => setEditing(null)}
                            onSave={async (input) => {
                              const result = await geoManageApi.rename(row.id, input);
                              if (!result.ok) return messageOf(result.error, content.failed);
                              setEditing(null);
                              setNotice({ tone: "success", text: content.renamed });
                              void reload();
                              return null;
                            }} />
                        ) : childLevel ? (
                          <DivisionForm content={content} title={content.addUnder.replace("{type}", childLevel.division_type__name_ar).replace("{name}", row.name_ar)}
                            onCancel={() => setAddingUnder(null)}
                            onSave={async (input) => {
                              const result = await geoManageApi.create({ parent: row.id, ...input });
                              if (!result.ok) return messageOf(result.error, content.failed);
                              setAddingUnder(null);
                              setNotice({ tone: "success", text: content.added.replace("{code}", result.data.code) });
                              void reload();
                              return null;
                            }} />
                        ) : null}
                      </td>
                    </tr>
                  ) : null}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className={styles.empty}>{query ? content.noMatches : content.emptyLevel}</p>}
    </section>
  );
}

function DivisionForm({ content, title, initial, onSave, onCancel }: {
  content: Content; title: string; initial?: DivisionRow;
  onSave: (input: { name_ar: string; name_en: string }) => Promise<string | null>; onCancel: () => void;
}) {
  const [nameAr, setNameAr] = useState(initial?.name_ar ?? "");
  const [nameEn, setNameEn] = useState(initial?.name_en ?? "");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  return (
    <QualForm title={title} icon={initial ? Pencil : MapPinned} onCancel={onCancel} cancel={content.cancel}
      onSubmit={async (event) => {
        event.preventDefault();
        setSaving(true);
        const failure = await onSave({ name_ar: nameAr, name_en: nameEn });
        setSaving(false);
        if (failure) setError(failure);
      }}
      submit={<><Save size={16} aria-hidden /> {saving ? content.saving : content.save}</>} disabled={saving || !nameAr.trim()} general={error || null}>
      <Group number={1} icon={MapPinned} title={content.formSection} hint={!initial ? content.codeAuto : undefined}>
        <Field icon={Type} label={`${content.nameAr} *`}>
          <input value={nameAr} autoFocus onChange={(event) => setNameAr(event.target.value)} />
        </Field>
        <Field icon={Languages} label={content.nameEn}>
          <input value={nameEn} dir="ltr" onChange={(event) => setNameEn(event.target.value)} />
        </Field>
      </Group>
    </QualForm>
  );
}

// --- النقل: البحث عن التقسيم الأعلى الجديد ---

function MoveDialog({ content, row, onClose }: { content: Content; row: DivisionRow; onClose: (text?: string) => void }) {
  const [search, setSearch] = useState("");
  const [options, setOptions] = useState<DivisionRow[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    if (search.trim().length < 2) return;
    let live = true;
    const timer = window.setTimeout(() => {
      void geoManageApi.tree({ search: search.trim() }).then((result) => live && result.ok && setOptions(result.data.results.filter((item) => item.id !== row.id && item.is_active)));
    }, 300);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [search, row.id]);

  async function pick(target: DivisionRow | null) {
    const result = await geoManageApi.move(row.id, target?.id ?? null);
    if (!result.ok) return setError(messageOf(result.error, content.failed));
    onClose(content.moved.replace("{name}", row.name_ar).replace("{target}", target?.name_ar ?? content.topLevel));
  }

  return (
    <div className={styles.move}>
      <header>
        <strong>{content.moveTitle.replace("{name}", row.name_ar)}</strong>
        <button type="button" className={forms.linkButton} onClick={() => onClose()}><X size={14} aria-hidden /> {content.cancel}</button>
      </header>
      <p>{content.moveHelp}</p>
      <label className={styles.search}>
        <Search size={15} aria-hidden />
        <input value={search} autoFocus placeholder={content.moveSearch} onChange={(event) => setSearch(event.target.value)} />
      </label>
      <ul>
        <li><button type="button" onClick={() => void pick(null)}>{content.topLevel}</button></li>
        {(search.trim().length >= 2 ? options : []).map((item) => (
          <li key={item.id}><button type="button" onClick={() => void pick(item)}>{item.name_ar} <small>{item.type_name} · <bdi dir="ltr">{item.code}</bdi></small></button></li>
        ))}
      </ul>
      {error ? <p className={forms.error} role="alert">{error}</p> : null}
    </div>
  );
}

// --- الاستيراد: رفع، معاينة الفرق، ثم تطبيق ---

const SAMPLE = ["code,name_ar,name_en,parent_code", ",الرصافة,Rusafa,IQG08", "IQG08Q01,الكرخ,Karkh,IQG08"].join(String.fromCharCode(10));

function ImportPanel({ content }: { content: Content }) {
  const [file, setFile] = useState<File | null>(null);
  const [plan, setPlan] = useState<ImportPlan | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  async function run(stage: "preview" | "apply") {
    if (!file) return;
    setBusy(true);
    setMessage(null);
    const result = stage === "preview" ? await geoManageApi.preview(file) : await geoManageApi.apply(file);
    setBusy(false);
    if (!result.ok) return setMessage({ tone: "error", text: messageOf(result.error, content.failed) });
    if (stage === "apply") {
      setMessage({ tone: "success", text: content.applied.replace("{new}", String(result.data.new.length)).replace("{renamed}", String(result.data.renamed.length)) });
      setPlan(null);
      setFile(null);
    } else setPlan(result.data);
  }

  const changes = plan ? plan.new.length + plan.renamed.length : 0;
  return (
    <section className={styles.panel}>
      <QualForm title={content.importTitle} icon={FileSpreadsheet} onSubmit={(event) => { event.preventDefault(); void run("preview"); }}
        submit={<><Eye size={16} aria-hidden /> {busy && !plan ? content.checking : content.preview}</>} disabled={!file || busy}>
        <Group number={1} icon={Info} title={content.formatTitle} hint={content.importHelp}>
          <div className={`${styles.importHelp} ${items.wide}`}>
            <pre dir="ltr">{SAMPLE}</pre>
            <ul>
              <li>{content.ruleCode}</li>
              <li>{content.ruleParent}</li>
              <li>{content.ruleSafe}</li>
            </ul>
          </div>
        </Group>
        <Group number={2} icon={Upload} title={content.fileTitle}>
          <label className={`${styles.drop} ${items.wide}`} data-picked={file ? true : undefined}>
            <input type="file" accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
              onChange={(event) => { setFile(event.target.files?.[0] ?? null); setPlan(null); setMessage(null); }} />
            <Upload size={18} aria-hidden />
            <span>{file ? file.name : content.chooseFile}</span>
          </label>
        </Group>
      </QualForm>
      {plan ? (
        <div className={styles.importActions}>
          <button type="button" className={styles.applyButton} disabled={busy || plan.errors.length > 0 || changes === 0} onClick={() => void run("apply")}>
            {busy ? content.applying : content.apply.replace("{count}", String(changes))}
          </button>
        </div>
      ) : null}
      {message ? <p className={message.tone === "success" ? forms.success : forms.error} role="status">{message.text}</p> : null}

      {plan ? (
        <div className={styles.plan}>
          <dl className={styles.planCards}>
            <div data-tone="new"><dt>{content.planNew}</dt><dd>{plan.new.length}</dd></div>
            <div data-tone="renamed"><dt>{content.planRenamed}</dt><dd>{plan.renamed.length}</dd></div>
            <div><dt>{content.planUnchanged}</dt><dd>{plan.unchanged.length}</dd></div>
            <div data-tone="missing"><dt>{content.planMissing}</dt><dd>{plan.missing.length}</dd></div>
            <div data-tone="errors"><dt>{content.planErrors}</dt><dd>{plan.errors.length}</dd></div>
          </dl>
          {plan.errors.length ? (
            <section><h4>{content.planErrors}</h4><ul>{plan.errors.map((row) => <li key={`${row.line}-${row.message}`} data-tone="errors">{content.line.replace("{line}", String(row.line))} {row.message}</li>)}</ul></section>
          ) : null}
          {plan.new.length ? (
            <section><h4>{content.planNew}</h4><ul>{plan.new.map((row) => <li key={row.line} data-tone="new">{row.name_ar} <small>{content.under.replace("{parent}", row.parent_code || content.topLevel)}</small></li>)}</ul></section>
          ) : null}
          {plan.renamed.length ? (
            <section><h4>{content.planRenamed}</h4><ul>{plan.renamed.map((row) => <li key={row.line} data-tone="renamed"><del>{row.old_name_ar}</del> ← {row.name_ar}</li>)}</ul></section>
          ) : null}
          {plan.missing.length ? (
            <section><h4>{content.planMissing}</h4><p className={styles.note}>{content.missingNote}</p>
              <ul>{plan.missing.map((row) => <li key={row.code} data-tone="missing">{row.name_ar} <small><bdi dir="ltr">{row.code}</bdi></small></li>)}</ul></section>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
