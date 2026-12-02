"use client";

import { useUrlChoice } from "@/lib/use-url-state";
import { BarChart3, UserRound, FileText, ListChecks, NotebookPen, Save, ToggleRight, Check, ChevronDown, CircleCheck, Info, Layers, ListOrdered, Search, UserX, UsersRound, FileCheck2, Hash, KeyRound, Pencil, Phone, Plus, Smartphone, Star, Tags, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary } from "@/i18n/dictionaries";
import type { ApiError, FieldErrors } from "@/lib/api";
import { phonesApi, statsApi, tablesApi, type Acceptance, type PhoneCountry, type Row, type TableKey, type TableStats, type UserPhone } from "@/lib/account-tables";
import { usersApi, type ManagedUser } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import items from "../administration/hr/items.module.css";
import styles from "./tables.module.css";

type Content = Dictionary["users"]["tables"];
type FieldType = "text" | "number" | "bool" | "select" | "textarea";
type Field = { key: string; type: FieldType; ltr?: boolean; source?: TableKey; label?: string; required?: boolean };
type Column = { key: string; show?: (row: Row) => string };

type Tab = TableKey | "user-phones" | "login-codes" | "policy-acceptances";

const TABLES: { key: Tab; icon: typeof Tags }[] = [
  { key: "user-types", icon: Tags },
  { key: "phone-countries", icon: Phone },
  { key: "phone-operators", icon: Smartphone },
  { key: "phone-prefixes", icon: Hash },
  { key: "extensions", icon: Phone },
  { key: "user-phones", icon: Smartphone },
  { key: "login-codes", icon: KeyRound },
  { key: "policy-acceptances", icon: FileCheck2 },
];

const FIELDS: Record<TableKey, Field[]> = {
  "user-types": [
    { key: "code", type: "text", ltr: true, required: true }, { key: "name", type: "text", required: true },
    { key: "description", type: "textarea" }, { key: "is_active", type: "bool" },
  ],
  "phone-countries": [
    { key: "code", type: "text", ltr: true, required: true }, { key: "name", type: "text", required: true },
    { key: "calling_code", type: "text", ltr: true, required: true }, { key: "trunk_prefix", type: "text", ltr: true },
    { key: "min_length", type: "number", required: true }, { key: "max_length", type: "number", required: true },
    { key: "require_known_prefix", type: "bool" }, { key: "is_default", type: "bool" }, { key: "is_active", type: "bool" },
  ],
  "phone-operators": [
    { key: "country", type: "select", source: "phone-countries", required: true }, { key: "code", type: "text", ltr: true, required: true },
    { key: "name", type: "text", required: true }, { key: "is_active", type: "bool" },
  ],
  "phone-prefixes": [
    { key: "country", type: "select", source: "phone-countries", required: true },
    { key: "operator", type: "select", source: "phone-operators", required: true },
    { key: "prefix", type: "text", ltr: true, required: true }, { key: "is_active", type: "bool" }, { key: "notes", type: "textarea" },
  ],
  extensions: [
    { key: "extension_number", type: "text", ltr: true, required: true }, { key: "name", type: "text" },
    { key: "sort_order", type: "number" }, { key: "notes", type: "text" }, { key: "is_active", type: "bool" },
  ],
};

const COLUMNS: Record<TableKey, Column[]> = {
  "user-types": [{ key: "name" }, { key: "code" }, { key: "users_count" }, { key: "is_active" }],
  "phone-countries": [
    { key: "name" }, { key: "code" }, { key: "calling_code", show: (row) => `+${row.calling_code}` },
    { key: "min_length", show: (row) => (row.min_length === row.max_length ? String(row.min_length) : `${row.min_length}–${row.max_length}`) },
    { key: "is_default" }, { key: "is_active" },
  ],
  "phone-operators": [{ key: "name" }, { key: "code" }, { key: "country", show: (row) => String(row.country_name ?? "") }, { key: "is_active" }],
  "phone-prefixes": [
    { key: "prefix" }, { key: "operator", show: (row) => String(row.operator_name ?? "") }, { key: "country", show: (row) => String(row.country_name ?? "") },
    { key: "is_active" },
  ],
  extensions: [{ key: "extension_number" }, { key: "name" }, { key: "sort_order" }, { key: "is_active" }],
};

function errorsOf(error: ApiError, fallback: string): FieldErrors {
  if (error.kind === "validation") return error.fields;
  if (error.kind === "forbidden") return { detail: [error.detail ?? fallback] };
  return { detail: [fallback] };
}

// --- جداول الحسابات: تبويب لكل جدول ---

export default function TablesView({ content, canManage }: { content: Content; canManage: boolean }) {
  const [table, setTable] = useUrlChoice<Tab>("table", TABLES.map((row) => row.key), "user-types");
  const [stats, setStats] = useState<TableStats | "error" | null>(null);
  const refreshStats = useCallback(() => {
    void statsApi.all().then((result) => setStats(result.ok ? result.data : "error"));
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(refreshStats, 0);
    return () => window.clearTimeout(timer);
  }, [refreshStats]);

  return (
    <section className={styles.wrap}>
      <div className={styles.tabs} role="tablist" aria-label={content.title}>
        {TABLES.map(({ key, icon: Icon }) => (
          <button key={key} type="button" role="tab" aria-selected={table === key} onClick={() => setTable(key)}>
            <Icon size={15} aria-hidden /> {content.names[key]}
          </button>
        ))}
      </div>
      <p className={styles.note}><Info size={17} aria-hidden /> {content.notes[table]}</p>
      <Stats tab={table} stats={stats} content={content} />
      {!canManage ? <p className={styles.viewOnly}>{content.viewOnly}</p> : null}
      {table === "user-phones" ? <UserPhones content={content} onChange={refreshStats} canManage={canManage} />
        : table === "login-codes" ? null
          : table === "policy-acceptances" ? <Acceptances content={content} />
            : <Table key={table} table={table} content={content} onChange={refreshStats} canManage={canManage} />}
    </section>
  );
}

// --- بطاقات وأعمدة إحصائية فوق كل تبويب ---

const STAT_ICONS = [UsersRound, CircleCheck, Layers, UserX];
const SLICE_COLORS = ["var(--brand-from)", "#8cc79b", "#e2c98f", "#d9d9d9", "#2f8f5b", "#c9a44e"];

function Stats({ tab, stats, content }: { tab: Tab; stats: TableStats | "error" | null; content: Content }) {
  if (stats === null) return <p className={forms.hint}>{content.loading}</p>;
  if (stats === "error") return null;
  const block = stats[tab];
  const cards = Object.entries(block.cards).filter(([key]) => key !== "window_days");
  const codes = tab === "login-codes" ? stats["login-codes"] : null;
  const peak = Math.max(1, ...block.chart.map((row) => row.value));
  return (
    <section className={styles.stats} data-solo={!block.chart.length || undefined} aria-label={content.statsTitle}>
      {cards.length ? (
        <dl className={styles.statCards} style={{ "--n": cards.length } as React.CSSProperties}>
          {cards.map(([key, value], index) => (
            <div key={key} data-tone={index}>
              <span className={styles.statIcon} aria-hidden>{(() => { const Icon = STAT_ICONS[index % STAT_ICONS.length]; return <Icon size={22} />; })()}</span>
              <dt>{content.stats[key as keyof Content["stats"]] ?? key}</dt><dd>{value}</dd>
            </div>
          ))}
        </dl>
      ) : null}
      {codes ? (
        <div className={styles.codeGrid}>
          {(["email", "phone"] as const).map((channel) => (
            <div key={channel} className={styles.codeCard}>
              <h4>{content.channels[channel]}</h4>
              <dl>
                {(Object.keys(codes[channel]) as (keyof typeof codes.email)[]).map((key) => (
                  <div key={key}><dt>{content.codeStats[key]}</dt><dd>{codes[channel][key]}</dd></div>
                ))}
              </dl>
            </div>
          ))}
          <p className={styles.codeNote}>{content.codesWindow.replace("{days}", String(codes.cards.window_days))}</p>
        </div>
      ) : null}
      {block.chart.length ? (
        <div className={styles.chart}>
          <h4><BarChart3 size={15} aria-hidden /> {content.charts[tab as keyof Content["charts"]]}</h4>
          <ul className={styles.chartGrid}>
            {block.chart.map((row) => {
              const total = block.chart.reduce((sum, item) => sum + item.value, 0) || 1;
              return (
                <li key={row.label} title={`${row.label}: ${row.value}`}>
                  <span className={styles.chartTop}>
                    <span className={styles.chartLabel}>{row.label === "—" ? content.unknown : row.label}</span>
                    <strong>{row.value}</strong>
                  </span>
                  <span className={styles.chartBar}><i style={{ width: `${(row.value / peak) * 100}%` }} /></span>
                  <small>{Math.round((row.value / total) * 100)}%</small>
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}
      {block.chart.length ? <Distribution rows={block.chart} content={content} /> : null}
    </section>
  );
}

// توزيع نفس الأرقام كدائرة: أكبر خمسة، والباقي «أخرى»
function Distribution({ rows, content }: { rows: { label: string; value: number }[]; content: Content }) {
  const total = rows.reduce((sum, row) => sum + row.value, 0);
  const sorted = [...rows].sort((a, b) => b.value - a.value);
  const slices = sorted.length > 6 ? [...sorted.slice(0, 5), { label: "…", value: sorted.slice(5).reduce((sum, row) => sum + row.value, 0) }] : sorted;
  let start = 0;
  const ring = total ? slices.map((slice, index) => {
    const end = start + (slice.value / total) * 360;
    const part = `${SLICE_COLORS[index % SLICE_COLORS.length]} ${start}deg ${end}deg`;
    start = end;
    return part;
  }).join(", ") : "#efe8d6 0deg 360deg";
  return (
    <div className={styles.distribution}>
      <h4><Layers size={15} aria-hidden /> {content.statsTitle}</h4>
      <div className={styles.distBody}>
        <ul>
          {slices.map((slice, index) => (
            <li key={slice.label}>
              <i style={{ background: SLICE_COLORS[index % SLICE_COLORS.length] }} aria-hidden />
              <span>{slice.label === "—" ? content.unknown : slice.label}</span>
              <small>{slice.value} ({total ? Math.round((slice.value / total) * 100) : 0}%)</small>
            </li>
          ))}
        </ul>
        <span className={styles.ring} style={{ background: `conic-gradient(${ring})` }} role="img" aria-label={slices.map((slice) => `${slice.label}: ${slice.value}`).join("، ")}>
          <b>{total}</b>
        </span>
      </div>
    </div>
  );
}

// --- سجل الموافقات على السياسات: قراءة فقط ---

function Acceptances({ content }: { content: Content }) {
  const [rows, setRows] = useState<{ results: Acceptance[]; count: number } | "error" | null>(null);
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState("");
  const [open, setOpen] = useState<number | null>(null);
  const format = new Intl.DateTimeFormat("ar-IQ-u-nu-latn", { dateStyle: "medium", timeStyle: "short" });

  useEffect(() => {
    let live = true;
    const timer = window.setTimeout(() => {
      void statsApi.acceptances({ page, search: search || undefined }).then((result) => live && setRows(result.ok ? result.data : "error"));
    }, 250);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [page, search]);

  const pages = rows && rows !== "error" ? Math.max(1, Math.ceil(rows.count / 20)) : 1;
  return (
    <div className={styles.panel}>
      <input className={styles.searchBox} type="search" value={search} placeholder={content.searchAcceptances}
        onChange={(event) => { setPage(1); setSearch(event.target.value); }} />
      {rows === null ? <p className={forms.hint}>{content.loading}</p> : rows === "error" ? <p className={forms.error}>{content.failed}</p> : rows.results.length ? (
        <ul className={styles.accounts}>
          {rows.results.map((row) => {
            const expanded = open === row.id;
            const complete = row.required > 0 && row.accepted >= row.required;
            return (
              <li key={row.id} data-open={expanded || undefined}>
                <button type="button" className={styles.accountHead} aria-expanded={expanded} onClick={() => setOpen(expanded ? null : row.id)}>
                  <span className={styles.avatar} aria-hidden>{row.display_name.trim().slice(0, 1)}</span>
                  <span className={styles.accountName}>
                    <strong>{row.display_name}</strong>
                    <bdi dir="ltr">@{row.username}</bdi>
                  </span>
                  <span className={styles.badge} data-complete={complete || undefined}>
                    {content.acceptedCount.replace("{count}", String(row.accepted))}
                  </span>
                  <span className={styles.lastDate}>{content.lastAccepted} {format.format(new Date(row.last_accepted_at))}</span>
                  <ChevronDown size={18} className={styles.caret} aria-hidden />
                </button>
                {expanded ? (
                  <ol className={styles.policyList}>
                    {row.policies.map((item) => (
                      <li key={item.id}>
                        <FileCheck2 size={15} aria-hidden />
                        <span className={styles.policyTitle}>{item.policy_title}</span>
                        <span className={styles.version}>{content.versionShort.replace("{version}", String(item.policy_version))}</span>
                        <span className={styles.dim}>{format.format(new Date(item.accepted_at))}</span>
                      </li>
                    ))}
                  </ol>
                ) : null}
              </li>
            );
          })}
        </ul>
      ) : <p className={items.empty}>{content.empty}</p>}
      {pages > 1 ? (
        <div className={styles.pager}>
          <button type="button" className={forms.linkButton} disabled={page <= 1} onClick={() => setPage(page - 1)}>{content.previous}</button>
          <span>{page} / {pages}</span>
          <button type="button" className={forms.linkButton} disabled={page >= pages} onClick={() => setPage(page + 1)}>{content.next}</button>
        </div>
      ) : null}
    </div>
  );
}

function Table({ table, content, onChange, canManage }: { table: TableKey; content: Content; onChange: () => void; canManage: boolean }) {
  const [rows, setRows] = useState<Row[] | "error" | null>(null);
  const [options, setOptions] = useState<Partial<Record<TableKey, Row[]>>>({});
  const [editing, setEditing] = useState<Row | "new" | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const [query, setQuery] = useState("");
  const fields = FIELDS[table];

  const reload = useCallback(async () => {
    const result = await tablesApi.list(table);
    setRows(result.ok ? result.data : "error");
    onChange();
  }, [table, onChange]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    for (const source of new Set(fields.map((field) => field.source).filter(Boolean) as TableKey[])) {
      void tablesApi.list(source).then((result) => result.ok && setOptions((current) => ({ ...current, [source]: result.data })));
    }
    return () => window.clearTimeout(timer);
  }, [reload, fields]);

  async function remove(row: Row) {
    if (!window.confirm(content.confirmDelete)) return;
    const result = await tablesApi.remove(table, row.id);
    setNotice(result.ok ? { tone: "success", text: content.deleted } : { tone: "error", text: Object.values(errorsOf(result.error, content.failed))[0][0] });
    void reload();
  }

  async function toggle(row: Row) {
    const result = await tablesApi.update(table, row.id, { is_active: !row.is_active });
    if (!result.ok) setNotice({ tone: "error", text: Object.values(errorsOf(result.error, content.failed))[0][0] });
    void reload();
  }

  if (rows === null) return <p className={forms.hint}>{content.loading}</p>;
  if (rows === "error") return <p className={forms.error} role="alert">{content.failed}</p>;
  const label = (key: string) => content.fields[key as keyof Content["fields"]] ?? key;
  // بحث فوري في كل أعمدة الجدول (يقبل الأرقام العربية)
  const wanted = query.trim().replace(/[٠-٩]/g, (d) => String("٠١٢٣٤٥٦٧٨٩".indexOf(d))).toLowerCase();
  const shown = wanted ? rows.filter((row) => Object.values(row).some((value) => String(value ?? "").toLowerCase().includes(wanted))) : rows;
  const cell = (row: Row, column: Column) => {
    if (column.show) return column.show(row);
    const value = row[column.key];
    if (typeof value === "boolean") return value ? "✓" : "—";
    return value === null || value === "" ? "—" : String(value);
  };

  return (
    <div className={styles.panel}>
      <div className={styles.toolbar}>
        <span className={styles.countChip}><ListOrdered size={15} aria-hidden /> {content.count.replace("{count}", String(shown.length))}</span>
        <label className={styles.searchField}><Search size={16} aria-hidden />
          <input type="search" value={query} placeholder={content.searchTable} aria-label={content.searchTable} onChange={(event) => setQuery(event.target.value)} /></label>
        {canManage && editing === null ? (
          <button type="button" className={forms.primaryButton} onClick={() => { setNotice(null); setEditing("new"); }}>
            <Plus size={16} aria-hidden /> {content.add}
          </button>
        ) : null}
      </div>
      {notice ? <p className={notice.tone === "success" ? forms.success : forms.error} role="status">{notice.text}</p> : null}

      {editing !== null ? (
        <RowForm key={editing === "new" ? "new" : editing.id} table={table} row={editing === "new" ? null : editing} fields={fields}
          options={options} content={content} label={label}
          onDone={(saved) => { setEditing(null); if (saved) { setNotice({ tone: "success", text: content.saved }); void reload(); } }} />
      ) : null}

      {rows.length ? (
        <div className={styles.scroll}>
          <table className={styles.table}>
            <thead>
              <tr>
                {COLUMNS[table].map((column) => (
                  <th key={column.key} scope="col" data-kind={column.key === "is_active" || column.key === "is_default" || column.key === "users_count" ? "center" : undefined}>
                    {label(column.key)}
                  </th>
                ))}
                {canManage ? <th scope="col" data-kind="actions">{content.actions}</th> : null}
              </tr>
            </thead>
            <tbody>
              {shown.map((row) => (
                <tr key={row.id} data-inactive={row.is_active === false || undefined}>
                  {COLUMNS[table].map((column) => (
                    <td key={column.key} data-kind={column.key === "is_active" || column.key === "is_default" || column.key === "users_count" ? "center" : undefined}>
                      {column.key === "is_active" ? (
                        <button type="button" className={styles.state} data-on={row.is_active || undefined} disabled={!canManage} onClick={() => void toggle(row)}
                          title={row.is_active ? content.deactivate : content.activate}>
                          {row.is_active ? content.active : content.inactive}
                        </button>
                      ) : column.key === "is_default" ? (row.is_default ? <Star size={16} className={styles.star} aria-label={label("is_default")} /> : <span className={styles.dim}>—</span>)
                        : FIELDS[table].find((field) => field.key === column.key)?.ltr || column.key === "calling_code"
                          ? <bdi dir="ltr" className={styles.mono}>{cell(row, column)}</bdi> : cell(row, column)}
                    </td>
                  ))}
                  {canManage ? <td data-kind="actions">
                    <span className={styles.rowActions}>
                      <button type="button" className={items.iconButton} onClick={() => { setNotice(null); setEditing(row); }} aria-label={content.edit} title={content.edit}><Pencil size={15} /></button>
                      <button type="button" className={items.iconButton} data-danger onClick={() => void remove(row)} aria-label={content.delete} title={content.delete}><Trash2 size={15} /></button>
                    </span>
                  </td> : null}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : editing === null ? <p className={items.empty}>{content.empty}</p> : null}
    </div>
  );
}

function RowForm({ table, row, fields, options, content, label, onDone }: {
  table: TableKey; row: Row | null; fields: Field[]; options: Partial<Record<TableKey, Row[]>>; content: Content;
  label: (key: string) => string; onDone: (saved: boolean) => void;
}) {
  const [value, setValue] = useState<Record<string, string | number | boolean | null>>(() =>
    Object.fromEntries(fields.map((field) => [field.key, row ? row[field.key] ?? (field.type === "bool" ? false : "") : field.type === "bool" ? field.key === "is_active" : ""])));
  const [errors, setErrors] = useState<FieldErrors>({});
  const [saving, setSaving] = useState(false);
  const set = (key: string, next: string | number | boolean | null) => setValue((current) => ({ ...current, [key]: next }));

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    const input = Object.fromEntries(Object.entries(value).map(([key, next]) => [key, next === "" && fields.find((f) => f.key === key)?.type !== "text" && fields.find((f) => f.key === key)?.type !== "textarea" ? null : next]));
    const result = row ? await tablesApi.update(table, row.id, input) : await tablesApi.create(table, input);
    setSaving(false);
    if (result.ok) onDone(true);
    else setErrors(errorsOf(result.error, content.failed));
  }

  const ar = content.cancel === "إلغاء";
  const TableIcon = TABLES.find((item) => item.key === table)?.icon ?? Tags;
  const choices = (field: Field) => {
    const list = options[field.source!] ?? [];
    return field.key === "operator" && value.country ? list.filter((item) => item.country === Number(value.country)) : list;
  };

  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={(event) => void submit(event)} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><TableIcon size={18} /></span>
        <strong>{row ? content.edit : content.add} — {content.names[table]}</strong>
        <button type="button" className={items.iconButton} onClick={() => onDone(false)} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
        <section className={items.formGroup}>
          <h4><b>1</b><span><FileText size={18} aria-hidden /> {ar ? "البيانات" : "Details"}</span></h4>
          <div className={items.grid3}>
            {fields.filter((field) => field.type !== "bool").map((field) => {
              const Icon = field.type === "select" ? ListChecks : field.type === "textarea" ? NotebookPen : field.type === "number" || field.ltr ? Hash : FileText;
              return (
                <label key={field.key} className={`${items.field} ${field.type === "textarea" ? items.wide : ""}`}>
                  <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {label(field.key)}{field.required ? " *" : ""}</span>
                  {field.type === "select" ? (
                    <select value={value[field.key] === null ? "" : String(value[field.key])} onChange={(event) => set(field.key, event.target.value ? Number(event.target.value) : null)}
                      aria-invalid={Boolean(errors[field.key]) || undefined}>
                      <option value="">{content.choose}</option>
                      {choices(field).map((item) => <option key={item.id} value={item.id}>{String(item.name ?? item.id)}</option>)}
                    </select>
                  ) : field.type === "textarea" ? (
                    <textarea rows={2} value={String(value[field.key] ?? "")} onChange={(event) => set(field.key, event.target.value)} />
                  ) : (
                    <input type={field.type === "number" ? "number" : "text"} dir={field.ltr ? "ltr" : undefined} value={String(value[field.key] ?? "")}
                      onChange={(event) => set(field.key, field.type === "number" ? (event.target.value ? Number(event.target.value) : "") : event.target.value)}
                      aria-invalid={Boolean(errors[field.key]) || undefined} />
                  )}
                  {errors[field.key] ? <small className={items.fieldError}>{errors[field.key][0]}</small> : null}
                </label>
              );
            })}
          </div>
        </section>
        {fields.some((field) => field.type === "bool") ? (
          <section className={items.formGroup}>
            <h4><b>2</b><span><ToggleRight size={18} aria-hidden /> {ar ? "الخيارات" : "Options"}</span></h4>
            <div className={styles.flagPills}>
              {fields.filter((field) => field.type === "bool").map((field) => (
                <label key={field.key} className={styles.flagPill}>
                  <input type="checkbox" checked={Boolean(value[field.key])} onChange={(event) => set(field.key, event.target.checked)} />
                  <span>{label(field.key)}</span>
                </label>
              ))}
            </div>
          </section>
        ) : null}
      </div>
      {errors.detail || errors.non_field_errors ? <p className={forms.error}>{(errors.detail ?? errors.non_field_errors)[0]}</p> : null}
      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={() => onDone(false)}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton} disabled={saving}><Save size={16} aria-hidden /> {saving ? content.saving : content.save}</button>
      </footer>
    </form>
  );
}

// --- أرقام هواتف مستخدم: اختيار الحساب ثم أرقامه ---

function UserPhones({ content, onChange, canManage }: { content: Content; onChange: () => void; canManage: boolean }) {
  const [users, setUsers] = useState<ManagedUser[]>([]);
  const [selected, setSelected] = useState<number | null>(null);
  const [phones, setPhones] = useState<UserPhone[] | "error" | null>(null);
  const [countries, setCountries] = useState<PhoneCountry[]>([]);
  const [number, setNumber] = useState("");
  const [country, setCountry] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editNumber, setEditNumber] = useState("");
  const [editCountry, setEditCountry] = useState<number | null>(null);

  useEffect(() => {
    void usersApi.page({ page: 1, page_size: 100 }).then((result) => {
      if (!result.ok) return;
      setUsers(result.data.results);
      if (result.data.results.length) setSelected(result.data.results[0].id);
    });
    void phonesApi.countries().then((result) => {
      if (!result.ok) return;
      setCountries(result.data);
      setCountry(result.data.find((row) => row.is_default)?.id ?? result.data[0]?.id ?? null);
    });
  }, []);

  const reload = useCallback(async () => {
    if (selected === null) return;
    const result = await phonesApi.list(selected);
    setPhones(result.ok ? result.data : "error");
    onChange();
  }, [selected, onChange]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  async function add(event: FormEvent) {
    event.preventDefault();
    if (selected === null) return;
    const result = await phonesApi.add(selected, { number, country, make_primary: false });
    if (!result.ok) {
      setError(Object.values(errorsOf(result.error, content.failed))[0][0]);
      return;
    }
    setError("");
    setNumber("");
    void reload();
  }

  async function act(phone: UserPhone, kind: "primary" | "deactivate") {
    if (selected === null) return;
    const result = kind === "primary" ? await phonesApi.primary(selected, phone.id) : await phonesApi.deactivate(selected, phone.id);
    if (!result.ok) setError(Object.values(errorsOf(result.error, content.failed))[0][0]);
    void reload();
  }

  function startEdit(phone: UserPhone) {
    setError("");
    setEditingId(phone.id);
    setEditNumber(phone.number);
    setEditCountry(phone.country);
  }

  async function saveEdit(phone: UserPhone) {
    if (selected === null) return;
    const result = await phonesApi.edit(selected, phone.id, { number: editNumber, country: editCountry });
    if (!result.ok) {
      setError(Object.values(errorsOf(result.error, content.failed))[0][0]);
      return;
    }
    setError("");
    setEditingId(null);
    void reload();
  }

  return (
    <div className={`${styles.panel} ${styles.phonesPanel}`}>
      <label className={styles.pickUser}>
        <span><UserRound size={15} aria-hidden /> {content.pickUser}</span>
        <select value={selected ?? ""} onChange={(event) => { setPhones(null); setSelected(Number(event.target.value)); }}>
          {users.map((user) => <option key={user.id} value={user.id}>{user.display_name || user.username} — @{user.username}</option>)}
        </select>
      </label>

      {phones === null ? <p className={forms.hint}>{content.loading}</p> : phones === "error" ? <p className={forms.error}>{content.failed}</p> : phones.length ? (
        <ul className={styles.phoneList}>
          {phones.map((phone) => (
            <li key={phone.id} data-inactive={!phone.is_active || undefined}>
              <span className={styles.phoneIcon} aria-hidden><Smartphone size={15} /></span>
              {editingId === phone.id ? (
                <>
                  <select value={editCountry ?? ""} onChange={(event) => setEditCountry(Number(event.target.value))} aria-label={content.fields.country}>
                    {countries.map((row) => <option key={row.id} value={row.id}>{row.name} (+{row.calling_code})</option>)}
                  </select>
                  <input dir="ltr" inputMode="tel" placeholder="07XX XXX XXXX" value={editNumber} onChange={(event) => setEditNumber(event.target.value)} aria-label={content.fields.number} />
                  <span className={styles.phoneActions}>
                    <button type="button" className={forms.primaryButton} disabled={!editNumber.trim()} onClick={() => void saveEdit(phone)}><Save size={14} aria-hidden /> {content.save}</button>
                    <button type="button" className={forms.linkButton} onClick={() => setEditingId(null)}><X size={14} aria-hidden /> {content.cancel}</button>
                  </span>
                </>
              ) : (
                <>
                  <span dir="ltr" className={styles.phoneNumber}>{phone.normalized_number}</span>
                  <span className={styles.phoneMeta}>{[phone.country_name, phone.operator_name].filter(Boolean).join(" · ")}</span>
                  {phone.is_primary ? <span className={items.flag} data-state="top"><Star size={12} aria-hidden /> {content.primary}</span> : null}
                  {!phone.is_active ? <span className={items.flag} data-state="expired">{content.inactive}</span> : null}
                  {canManage ? <span className={styles.phoneActions}>
                    {phone.is_active ? <button type="button" className={forms.linkButton} onClick={() => startEdit(phone)}><Pencil size={14} aria-hidden /> {content.edit}</button> : null}
                    {phone.is_active && !phone.is_primary ? <button type="button" className={forms.linkButton} onClick={() => void act(phone, "primary")}><Check size={14} aria-hidden /> {content.makePrimary}</button> : null}
                    {phone.is_active ? <button type="button" className={forms.linkButton} onClick={() => void act(phone, "deactivate")}>{content.deactivate}</button> : null}
                  </span> : null}
                </>
              )}
            </li>
          ))}
        </ul>
      ) : <p className={items.empty}>{content.noPhones}</p>}

      {canManage ? <form className={styles.phoneForm} onSubmit={(event) => void add(event)} noValidate>
        <span className={styles.phoneFormLabel}><Plus size={15} aria-hidden /> {content.addPhone}</span>
        <select value={country ?? ""} onChange={(event) => setCountry(Number(event.target.value))} aria-label={content.fields.country}>
          {countries.map((row) => <option key={row.id} value={row.id}>{row.name} (+{row.calling_code})</option>)}
        </select>
        <input dir="ltr" inputMode="tel" placeholder="07XX XXX XXXX" value={number} onChange={(event) => setNumber(event.target.value)} aria-label={content.fields.number} />
        <button type="submit" className={forms.primaryButton} disabled={!number.trim()}><Plus size={15} aria-hidden /> {content.addPhone}</button>
      </form> : null}
      {error ? <p className={forms.error} role="alert">{error}</p> : null}
    </div>
  );
}
