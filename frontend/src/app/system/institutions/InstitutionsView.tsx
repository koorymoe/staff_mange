"use client";

import Denied from "@/components/status/Denied";
import { AlertTriangle, ArrowRight, ChevronLeft, Landmark, Languages, MapPin, Pencil, Plus, Power, Save, Search, Tags, Type, X } from "lucide-react";
import { Field, Group, QualForm } from "@/components/QualForm";
import { kit } from "@/components/admin/Kit";
import { PageBanner } from "../../profile/DocumentsHome";
import list from "../../archive/letters.module.css";
import Link from "next/link";
import { Fragment, useCallback, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { geoApi, listOf, type Division } from "@/lib/hr";
import { institutionManageApi, type InstitutionInput, type InstitutionLevel, type InstitutionRow } from "@/lib/institutions";
import { useUrlId } from "@/lib/use-url-state";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import styles from "../geo/geo.module.css";

type Content = Dictionary["system"]["institutions"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "system"> };

type SaveResult = { error?: string; similar?: string[] } | null;

function failureOf(error: ApiError, fallback: string): SaveResult {
  if (error.kind === "validation") {
    const message = error.fields.name_ar?.[0] ?? error.fields.alias?.[0] ?? Object.values(error.fields)[0]?.[0] ?? fallback;
    return error.code === "similar" ? { error: message, similar: error.fields.similar_names ?? [] } : { error: message };
  }
  return { error: messageOf(error, fallback) };
}

function useGovernorates() {
  const [rows, setRows] = useState<Division[]>([]);
  useEffect(() => {
    let live = true;
    void geoApi.countries().then(async (result) => {
      if (!result.ok || !live) return;
      const iraq = listOf(result.data).find((row) => row.code === "IQ");
      if (!iraq) return;
      const top = await geoApi.divisions({ country: iraq.id });
      if (live && top.ok) setRows(listOf(top.data));
    });
    return () => {
      live = false;
    };
  }, []);
  return rows;
}

function messageOf(error: ApiError, fallback: string) {
  if (error.kind === "validation") return Object.values(error.fields)[0]?.[0] ?? fallback;
  if (error.kind === "forbidden") return error.detail ?? fallback;
  return fallback;
}

export default function InstitutionsView({ locale, dictionary }: Props) {
  const content = dictionary.system.institutions;
  const { home } = dictionary;
  const [allowed, setAllowed] = useState<boolean | null>(null);
  useEffect(() => {
    void institutionManageApi.access().then((result) => setAllowed(result.ok && result.data.can_manage));
  }, []);
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.title}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/system">{dictionary.system.title}</Link></li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Landmark} />
          <div className={kit.themed}>
            {allowed === null ? <p className={forms.hint}>{content.loading}</p> : allowed ? <Panel content={content} /> : (
              <Denied text={content.denied} />
            )}
          </div>
        </div>
      )}
    </AppShell>
  );
}

function Panel({ content }: { content: Content }) {
  const [parent, setParent] = useUrlId("parent");
  const [typeFilter, setTypeFilter] = useUrlId("type");
  const [govFilter, setGovFilter] = useUrlId("gov");
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [level, setLevel] = useState<InstitutionLevel | "error" | null>(null);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<number | null>(null);
  const [aliasesFor, setAliasesFor] = useState<number | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const governorates = useGovernorates();
  const filtered = Boolean(query || typeFilter || govFilter);

  const reload = useCallback(async () => {
    const result = await institutionManageApi.level({ parent: parent ?? undefined, search: query || undefined,
      type: typeFilter ?? undefined, governorate: govFilter ?? undefined });
    setLevel(result.ok ? result.data : "error");
  }, [parent, query, typeFilter, govFilter]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  useEffect(() => {
    const timer = window.setTimeout(() => setQuery(search.trim()), 300);
    return () => window.clearTimeout(timer);
  }, [search]);

  if (level === null) return <p className={forms.hint}>{content.loading}</p>;
  if (level === "error") return <p className={forms.error}>{content.failed}</p>;
  const go = (id: number | null) => { setSearch(""); setQuery(""); setAdding(false); setEditing(null); setAliasesFor(null); setNotice(null); setParent(id); };
  const current = level.trail[level.trail.length - 1];

  async function toggle(row: InstitutionRow) {
    const warning = row.is_active ? content.confirmDeactivate.replace("{name}", row.name_ar).replace("{count}", String(row.active_children))
      : content.confirmActivate.replace("{name}", row.name_ar);
    if (!window.confirm(warning)) return;
    const result = await institutionManageApi.update(row.id, { is_active: !row.is_active });
    setNotice(result.ok ? { tone: "success", text: row.is_active ? content.deactivated : content.activated } : { tone: "error", text: messageOf(result.error, content.failed) });
    void reload();
  }

  return (
    <section className={styles.panel}>
      {!level.types.length ? <p className={forms.error}>{content.noTypes} <Link href="/system/reference-data?kind=institution-types">{content.manageTypes}</Link></p> : null}
      <div className={styles.toolbar}>
        {level.trail.length ? (
          <button type="button" className={styles.back} aria-label={content.up} title={content.up}
            onClick={() => go(level.trail.length > 1 ? level.trail[level.trail.length - 2].id : null)}>
            <ArrowRight size={17} strokeWidth={2.2} aria-hidden />
          </button>
        ) : null}
        <nav className={styles.trail} aria-label={content.path}>
          <button type="button" onClick={() => go(null)} aria-current={!level.trail.length || undefined}>{content.root}</button>
          {level.trail.map((step) => (
            <span key={step.id}><ChevronLeft size={14} aria-hidden /><button type="button" onClick={() => go(step.id)} aria-current={step.id === parent || undefined}>{step.name_ar}</button></span>
          ))}
        </nav>
        <label className={styles.search}>
          <Search size={15} aria-hidden />
          <input type="search" value={search} placeholder={content.search} onChange={(event) => setSearch(event.target.value)} />
        </label>
        {!filtered && level.types.length ? (
          <button type="button" className={forms.primaryButton} onClick={() => { setNotice(null); setAdding(true); }}>
            <Plus size={16} aria-hidden /> {current ? content.addUnder.replace("{name}", current.name_ar) : content.add}
          </button>
        ) : null}
      </div>

      <div className={styles.filterRow}>
        <select value={typeFilter ?? ""} onChange={(event) => setTypeFilter(event.target.value ? Number(event.target.value) : null)} aria-label={content.filterType}>
          <option value="">{content.allTypes}</option>
          {level.types.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
        </select>
        <select value={govFilter ?? ""} onChange={(event) => setGovFilter(event.target.value ? Number(event.target.value) : null)} aria-label={content.filterGovernorate}>
          <option value="">{content.allGovernorates}</option>
          {governorates.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
        </select>
        {filtered ? <span className={styles.filterNote}>{current ? content.filteredUnder.replace("{name}", current.name_ar) : content.filteredAll}</span> : null}
      </div>

      {notice ? <p className={notice.tone === "success" ? forms.success : forms.error} role="status">{notice.text}</p> : null}
      {adding ? (
        <InstitutionForm content={content} types={level.types} governorates={governorates} onCancel={() => setAdding(false)}
          onSave={async (input) => {
            const result = await institutionManageApi.create({ ...input, parent });
            if (!result.ok) return failureOf(result.error, content.failed);
            setAdding(false);
            setNotice({ tone: "success", text: content.added });
            void reload();
            return null;
          }} />
      ) : null}

      {level.results.length ? (
        <div className={list.tableWrap}>
          <table className={list.table}>
            <thead>
              <tr>
                <th>#</th>
                <th>{content.nameAr}</th>
                <th>{content.type}</th>
                <th>{content.governorate}</th>
                {!filtered ? <th>{content.branchesLabel}</th> : null}
                <th>{content.actionsLabel}</th>
              </tr>
            </thead>
            <tbody>
              {level.results.map((row, index) => (
                <Fragment key={row.id}>
                  <tr className={!row.is_active ? styles.offRow : undefined}>
                    <td><span className={list.num}>{index + 1}</span></td>
                    <td>
                      <button type="button" className={styles.open} disabled={filtered} onClick={() => go(row.id)}>
                        <strong className={list.subject}>{row.name_ar}</strong>
                      </button>
                      {row.aliases.length ? <small className={list.muted}> · {content.alsoKnown} {row.aliases.map((alias) => alias.alias).join("، ")}</small> : null}
                      {!row.is_active ? <em className={styles.off}>{content.inactive}</em> : null}
                    </td>
                    <td className={list.muted}>{row.type.name}</td>
                    <td className={list.muted}>{row.governorate ? <><MapPin size={11} aria-hidden /> {row.governorate}</> : "—"}</td>
                    {!filtered ? (
                      <td>
                        <button type="button" className={styles.childButton} onClick={() => go(row.id)}>
                          {row.active_children} <ChevronLeft size={13} aria-hidden />
                        </button>
                      </td>
                    ) : null}
                    <td>
                      <span className={styles.actions}>
                        <button type="button" onClick={() => { setNotice(null); setEditing(row.id); }} title={content.edit} aria-label={content.edit}><Pencil size={14} /></button>
                        <button type="button" onClick={() => setAliasesFor(aliasesFor === row.id ? null : row.id)} title={content.aliases} aria-label={content.aliases}><Tags size={14} /></button>
                        <button type="button" data-danger={row.is_active || undefined} onClick={() => void toggle(row)} title={row.is_active ? content.deactivate : content.activate}
                          aria-label={row.is_active ? content.deactivate : content.activate}><Power size={14} /></button>
                      </span>
                    </td>
                  </tr>
                  {editing === row.id || aliasesFor === row.id ? (
                    <tr>
                      <td colSpan={6}>
                        {editing === row.id ? (
                          <InstitutionForm content={content} types={level.types} governorates={governorates} initial={row} onCancel={() => setEditing(null)}
                            onSave={async (input) => {
                              const result = await institutionManageApi.update(row.id, input);
                              if (!result.ok) return failureOf(result.error, content.failed);
                              setEditing(null);
                              setNotice({ tone: "success", text: content.saved });
                              void reload();
                              return null;
                            }} />
                        ) : null}
                        {aliasesFor === row.id ? <Aliases content={content} row={row} onChange={() => void reload()} /> : null}
                      </td>
                    </tr>
                  ) : null}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className={styles.empty}>{filtered ? content.noMatches : current ? content.emptyBranches : content.empty}</p>}
    </section>
  );
}

// --- الأسماء البديلة: تُستخدم في البحث وفي منع التكرار ---

function Aliases({ content, row, onChange }: { content: Content; row: InstitutionRow; onChange: () => void }) {
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  return (
    <div className={styles.aliasBox}>
      <strong><Tags size={14} aria-hidden /> {content.aliasesFor.replace("{name}", row.name_ar)}</strong>
      <p>{content.aliasesHelp}</p>
      <ul>
        {row.aliases.map((alias) => (
          <li key={alias.id}>
            <bdi>{alias.alias}</bdi>
            <button type="button" aria-label={content.removeAlias} title={content.removeAlias}
              onClick={async () => { const result = await institutionManageApi.removeAlias(row.id, alias.id); if (result.ok) onChange(); }}><X size={13} /></button>
          </li>
        ))}
        {!row.aliases.length ? <li className={styles.dimItem}>{content.noAliases}</li> : null}
      </ul>
      <form className={styles.form} onSubmit={async (event) => {
        event.preventDefault();
        const result = await institutionManageApi.addAlias(row.id, text);
        if (!result.ok) return setError(failureOf(result.error, content.failed)?.error ?? content.failed);
        setText("");
        setError("");
        onChange();
      }}>
        <input value={text} placeholder={content.aliasPlaceholder} onChange={(event) => setText(event.target.value)} aria-label={content.aliases} />
        <button type="submit" className={forms.primaryButton} disabled={!text.trim()}>{content.addAlias}</button>
        {error ? <p className={forms.error} role="alert">{error}</p> : null}
      </form>
    </div>
  );
}

function InstitutionForm({ content, types, governorates, initial, onSave, onCancel }: {
  content: Content; types: { id: number; name_ar: string }[]; governorates: Division[]; initial?: InstitutionRow;
  onSave: (input: InstitutionInput) => Promise<SaveResult>; onCancel: () => void;
}) {
  const [nameAr, setNameAr] = useState(initial?.name_ar ?? "");
  const [nameEn, setNameEn] = useState(initial?.name_en ?? "");
  const [type, setType] = useState<number | "">(initial?.type.id ?? types[0]?.id ?? "");
  const [place, setPlace] = useState<number | null>(initial?.administrative_division?.id ?? null);
  const [failure, setFailure] = useState<SaveResult>(null);
  const [saving, setSaving] = useState(false);
  const known = place === null || governorates.some((row) => row.id === place);

  async function save(confirmSimilar: boolean) {
    if (type === "") return;
    setSaving(true);
    const input: InstitutionInput = { name_ar: nameAr, name_en: nameEn, type, administrative_division: place, ...(confirmSimilar ? { confirm_similar: true } : {}) };
    if (initial && initial.name_ar === nameAr) delete (input as Partial<InstitutionInput>).confirm_similar;
    const result = await onSave(input);
    setSaving(false);
    setFailure(result);
  }

  return (
    <QualForm title={initial ? content.edit : content.add} icon={initial ? Pencil : Landmark} onCancel={onCancel} cancel={content.cancel}
      onSubmit={(event) => { event.preventDefault(); void save(false); }}
      submit={<><Save size={16} aria-hidden /> {saving ? content.saving : content.save}</>} disabled={saving || !nameAr.trim() || type === ""}
      general={failure?.similar?.length ? (
        <div className={styles.similar} role="alert">
          <strong><AlertTriangle size={15} aria-hidden /> {content.similarTitle}</strong>
          <ul>{failure.similar.map((name) => <li key={name}>{name}</li>)}</ul>
          <p>{content.similarHelp}</p>
          <button type="button" className={forms.linkButton} disabled={saving} onClick={() => void save(true)}>{content.saveAnyway}</button>
        </div>
      ) : failure?.error ?? null}>
      <Group number={1} icon={Landmark} title={content.formBasic}>
        <Field icon={Tags} label={`${content.type} *`}>
          <select value={type} onChange={(event) => setType(Number(event.target.value))}>
            {types.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
          </select>
        </Field>
        <Field icon={Type} label={`${content.nameAr} *`}>
          <input value={nameAr} autoFocus onChange={(event) => { setNameAr(event.target.value); setFailure(null); }} />
        </Field>
        <Field icon={Languages} label={content.nameEn}>
          <input value={nameEn} dir="ltr" onChange={(event) => setNameEn(event.target.value)} />
        </Field>
      </Group>
      <Group number={2} icon={MapPin} title={content.governorate} hint={content.governorateHint}>
        <Field icon={MapPin} label={content.governorate}>
          <select value={place ?? ""} onChange={(event) => setPlace(event.target.value ? Number(event.target.value) : null)}>
            <option value="">{content.noGovernorate}</option>
            {governorates.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
            {!known && initial?.administrative_division ? <option value={place ?? ""}>{initial.administrative_division.name_ar}</option> : null}
          </select>
        </Field>
      </Group>
    </QualForm>
  );
}
