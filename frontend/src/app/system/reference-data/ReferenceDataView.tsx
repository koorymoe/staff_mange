"use client";

import Denied from "@/components/status/Denied";
import {
  Award, BookUser, Briefcase, Building2, Ellipsis, Filter, FileText, GraduationCap, Hash, Landmark, Languages, Layers, Link2, LoaderCircle,
  Mail, Pencil, Phone, Plus, Power, PowerOff, Save, Search, SlidersHorizontal, Type, UsersRound, X, type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Fragment, useCallback, useEffect, useState, type FormEvent } from "react";
import { kit } from "@/components/admin/Kit";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  FLAG_FIELDS,
  LOOKUP_KINDS,
  TEXT_FIELDS,
  formValues,
  referenceApi,
  rowName,
  type LookupField,
  type LookupKind,
  type LookupRow,
} from "@/lib/reference-data";
import { userMessage } from "@/lib/users";
import items from "../../administration/hr/items.module.css";
import forms from "../../contact-methods/contact-methods.module.css";
import { PageBanner } from "../../profile/DocumentsHome";
import ref from "./reference.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";

type Content = Dictionary["referenceData"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "referenceData" | "system"> };
type Load = { status: "loading" } | { status: "denied" } | { status: "unavailable"; message: string } | { status: "ready"; rows: LookupRow[]; fields: LookupField[] };
const KIND_ICONS: Record<LookupKind, LucideIcon> = {
  "user-types": UsersRound,
  organisations: Building2,
  "unit-types": Layers,
  "position-kinds": Briefcase,
  "membership-types": Link2,
  "document-types": FileText,
  "contact-method-types": Phone,
  "correspondence-types": Mail,
  "institution-types": GraduationCap,
  "institution-leadership-positions": BookUser,
  "commendation-kinds": Award,
  "commendation-issuers": Landmark,
};
const FIELD_ICONS: Partial<Record<string, LucideIcon>> = { code: Hash, name: Type, name_ar: Type, name_en: Languages, description: FileText, seniority_months: Hash };

type Notice = { tone: "success" | "error"; text: string } | null;

export default function ReferenceDataView({ locale, dictionary }: Props) {
  const { referenceData: content, home, system } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li>
                <Link href="/system">{system.title}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={SlidersHorizontal} />
          {user.is_superuser ? (
            <Manager content={content} locale={locale} />
          ) : (
            <Denied text={content.denied} />
          )}
        </div>
      )}
    </AppShell>
  );
}

function Manager({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const requested = useSearchParams().get("kind");
  const [kind, setKind] = useState<LookupKind>(() =>
    (LOOKUP_KINDS as readonly string[]).includes(requested ?? "") ? (requested as LookupKind) : LOOKUP_KINDS[0],
  );
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [fieldsByKind, setFieldsByKind] = useState<Partial<Record<LookupKind, LookupField[]>>>({});
  const [form, setForm] = useState<{ row: LookupRow | null } | null>(null);
  const [notice, setNotice] = useState<Notice>(null);
  const [query, setQuery] = useState("");
  const [state, setState] = useState<"" | "active" | "inactive">("");
  const [open, setOpen] = useState<number | null>(null);

  const failed = useCallback(
    (error: ApiError) => {
      if (error.kind === "unauthenticated") return router.replace("/login");
      setNotice({ tone: "error", text: userMessage(error, content) });
    },
    [router, content],
  );

  useEffect(() => {
    void referenceApi.kinds().then((result) => {
      if (result.ok) setFieldsByKind(Object.fromEntries(result.data.map((row) => [row.key, row.fields])));
    });
  }, []);

  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const result = await referenceApi.rows(kind);
    if (result.ok) return setLoad({ status: "ready", rows: result.data, fields: fieldsByKind[kind] ?? [] });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [kind, fieldsByKind, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  const saved = (text: string) => {
    setForm(null);
    setNotice({ tone: "success", text });
    void reload();
  };

  async function toggle(row: LookupRow) {
    const active = row.is_active !== false;
    if (active && !window.confirm(content.confirmDeactivate.replace("{name}", rowName(row, locale)))) return;
    const result = await referenceApi.update(kind, row.id, { is_active: !active });
    if (result.ok) saved(active ? content.deactivated : content.reactivated);
    else failed(result.error);
  }

  const KindIcon = KIND_ICONS[kind];
  const needle = query.trim().toLowerCase();
  const rows = load.status === "ready" ? load.rows.filter((row) => {
    if (state === "active" && row.is_active === false) return false;
    if (state === "inactive" && row.is_active !== false) return false;
    if (!needle) return true;
    return [rowName(row, locale), row.code, row.description].some((value) => String(value ?? "").toLowerCase().includes(needle));
  }) : [];
  const flags = (row: LookupRow) => (["is_leadership", "is_primary", "allows_multiple"] as const).filter((flag) => row[flag] === true);

  return (
    <div className={`${kit.themed} ${ref.page}`}>
      <nav className={ref.tabs} role="tablist" aria-label={content.title}>
        {LOOKUP_KINDS.map((key) => {
          const Icon = KIND_ICONS[key];
          return (
            <button key={key} type="button" role="tab" aria-selected={kind === key} className={ref.tab}
              onClick={() => { setKind(key); setForm(null); setNotice(null); setQuery(""); setOpen(null); }}>
              <Icon size={19} strokeWidth={1.7} aria-hidden />
              <span>{content.kinds[key]}</span>
            </button>
          );
        })}
      </nav>

      <section className={ref.panel}>
        <div className={ref.toolbar}>
          <button type="button" className={forms.primaryButton} onClick={() => setForm({ row: null })}>
            <Plus size={18} aria-hidden /> {content.add}
          </button>
          <p className={ref.help}>{content.kindHelp[kind]}</p>
          <label className={ref.search}>
            <Search size={17} aria-hidden />
            <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={content.search.replace("{kind}", content.kinds[kind])}
              aria-label={content.search.replace("{kind}", content.kinds[kind])} />
          </label>
          <label className={ref.filter}>
            <Filter size={16} aria-hidden />
            <select value={state} onChange={(event) => setState(event.target.value as typeof state)} aria-label={content.filter}>
              <option value="">{content.filter}</option>
              <option value="active">{content.active}</option>
              <option value="inactive">{content.inactive}</option>
            </select>
          </label>
        </div>

        {notice ? (
          <p className={notice.tone === "success" ? forms.success : forms.error} role={notice.tone === "success" ? "status" : "alert"}>{notice.text}</p>
        ) : null}

        {form && load.status === "ready" ? (
          <RowForm content={content} kind={kind} kindIcon={KindIcon} locale={locale} fields={load.fields} row={form.row}
            onCancel={() => setForm(null)} onSaved={saved} onFailed={failed} />
        ) : null}

        {load.status === "loading" ? (
          <p className={forms.hint} role="status"><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>
        ) : load.status === "denied" ? (
          <p className={forms.error}>{content.denied}</p>
        ) : load.status === "unavailable" ? (
          <div role="alert">
            <p className={forms.error}>{load.message}</p>
            <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>{content.retry}</button>
          </div>
        ) : load.rows.length === 0 ? (
          <p className={ref.empty}>{content.empty}</p>
        ) : rows.length === 0 ? (
          <p className={ref.empty}>{content.noMatch}</p>
        ) : (
          <div className={ref.tableWrap}>
            <table className={ref.table}>
              <thead>
                <tr>
                  <th>#</th>
                  <th><KindIcon size={16} aria-hidden /> {content.colName}</th>
                  <th><FileText size={16} aria-hidden /> {content.colDescription}</th>
                  <th><Hash size={16} aria-hidden /> {content.colCode}</th>
                  <th><Power size={16} aria-hidden /> {content.colStatus}</th>
                  <th><SlidersHorizontal size={16} aria-hidden /> {content.colActions}</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row, index) => {
                  const inactive = row.is_active === false;
                  const extra = flags(row);
                  return (
                    <Fragment key={row.id}>
                      <tr data-inactive={inactive || undefined}>
                        <td><span className={ref.num}>{index + 1}</span></td>
                        <td>
                          <span className={ref.name}>
                            <i aria-hidden><KindIcon size={17} /></i>
                            <b>{rowName(row, locale)}</b>
                          </span>
                        </td>
                        <td className={ref.desc}>{row.description ? String(row.description) : "—"}</td>
                        <td><span className={ref.code} dir="ltr">{row.code}</span></td>
                        <td><span className={ref.state} data-on={!inactive || undefined}>{inactive ? content.inactive : content.active}</span></td>
                        <td>
                          <span className={ref.actions}>
                            <button type="button" onClick={() => setForm({ row })}><Pencil size={14} aria-hidden /> {content.edit}</button>
                            <button type="button" onClick={() => void toggle(row)}>
                              {inactive ? <Power size={14} aria-hidden /> : <PowerOff size={14} aria-hidden />}
                              {inactive ? content.reactivate : content.deactivate}
                            </button>
                            <button type="button" className={ref.more} aria-expanded={open === row.id} aria-label={content.more}
                              onClick={() => setOpen(open === row.id ? null : row.id)}><Ellipsis size={16} aria-hidden /></button>
                          </span>
                        </td>
                      </tr>
                      {open === row.id ? (
                        <tr className={ref.details}>
                          <td colSpan={6}>
                            <dl>
                              {typeof row.name_en === "string" && row.name_en ? <div><dt>{content.fields.name_en}</dt><dd dir="ltr">{row.name_en}</dd></div> : null}
                              {row.seniority_months != null ? <div><dt>{content.fields.seniority_months}</dt><dd>{String(row.seniority_months)}</dd></div> : null}
                              {extra.map((flag) => <div key={flag}><dt>{content.fields[flag]}</dt><dd>✓</dd></div>)}
                              <div><dt>{content.colCode}</dt><dd dir="ltr">{row.code}</dd></div>
                            </dl>
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}

function RowForm({
  content, kind, kindIcon: KindIcon, locale, fields, row, onCancel, onSaved, onFailed,
}: {
  content: Content;
  kind: LookupKind;
  kindIcon: LucideIcon;
  locale: Locale;
  fields: LookupField[];
  row: LookupRow | null;
  onCancel: () => void;
  onSaved: (text: string) => void;
  onFailed: (error: ApiError) => void;
}) {
  const [input, setInput] = useState<Record<string, string | boolean>>(() => {
    const start: Record<string, string | boolean> = { code: row?.code ?? "" };
    for (const field of fields) start[field] = FLAG_FIELDS.includes(field) ? row?.[field] === true : String(row?.[field] ?? "");
    return start;
  });
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? [userMessage(error, content)] : error?.kind === "validation" && error.detail ? [error.detail] : [];
  const editable = fields.filter((field) => field !== "is_active");
  const texts = editable.filter((field) => TEXT_FIELDS.includes(field) && field !== "description");
  const options = editable.filter((field) => FLAG_FIELDS.includes(field));

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const values = formValues(editable, input, row === null);
    const result = row ? await referenceApi.update(kind, row.id, values) : await referenceApi.create(kind, values);
    if (result.ok) onSaved(row ? content.saved : content.created);
    else if (result.error.kind === "validation") setError(result.error);
    else onFailed(result.error);
  }

  const text = (name: string) => {
    const Icon = FIELD_ICONS[name] ?? Type;
    return (
      <label key={name} className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {content.fields[name as keyof Content["fields"]]}</span>
        <input value={String(input[name] ?? "")} onChange={(event) => setInput({ ...input, [name]: event.target.value })}
          dir={name === "code" || name === "name_en" ? "ltr" : undefined} type={name === "seniority_months" ? "number" : undefined}
          aria-invalid={!!errors[name] || undefined} />
        {name === "code" ? <small className={items.blockHint}>{content.codeHint}</small> : null}
        {errors[name] ? <small className={items.fieldError}>{errors[name].join(" ")}</small> : null}
      </label>
    );
  };

  return (
    <form className={`${items.editor} ${items.qualForm} ${ref.form}`} onSubmit={submit} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><KindIcon size={18} /></span>
        <strong>{row ? content.editTitle.replace("{name}", rowName(row, locale)) : content.addTitle.replace("{kind}", content.kinds[kind])}</strong>
        <button type="button" className={items.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
        <section className={items.formGroup}>
          <h4><b>1</b><span><KindIcon size={18} aria-hidden /> {content.formSections.basic}</span></h4>
          <div className={items.grid3}>
            {row === null ? text("code") : (
              <label className={items.field}>
                <span><i className={items.labelIcon} aria-hidden><Hash size={14} /></i> {content.fields.code}</span>
                <input value={row.code} dir="ltr" disabled />
              </label>
            )}
            {texts.map(text)}
            {editable.includes("description") ? (
              <label className={`${items.field} ${items.wide}`}>
                <span><i className={items.labelIcon} aria-hidden><FileText size={14} /></i> {content.fields.description}</span>
                <textarea rows={3} value={String(input.description ?? "")} onChange={(event) => setInput({ ...input, description: event.target.value })} />
                {errors.description ? <small className={items.fieldError}>{errors.description.join(" ")}</small> : null}
              </label>
            ) : null}
          </div>
        </section>
        {options.length ? (
          <section className={items.formGroup}>
            <h4><b>2</b><span><SlidersHorizontal size={18} aria-hidden /> {content.formSections.options}</span></h4>
            <div className={items.choices}>
              {options.map((field) => (
                <button key={field} type="button" role="checkbox" aria-checked={input[field] === true} className={items.choice}
                  onClick={() => setInput({ ...input, [field]: input[field] !== true })}>
                  {content.fields[field as keyof Content["fields"]]}
                </button>
              ))}
            </div>
          </section>
        ) : null}
        {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      </div>
      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={onCancel}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton}><Save size={16} aria-hidden /> {content.save}</button>
      </footer>
    </form>
  );
}
