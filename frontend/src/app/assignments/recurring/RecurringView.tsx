"use client";

import { Plus, Repeat, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Empty, Field, kit, Notice, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { assignmentsApi, localName, type Options, type Recurrence } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import PersonPicker from "../../administration/hr/activities/PersonPicker";
import UnitSelect from "../../administration/hr/activities/UnitSelect";
import shell from "../../home.module.css";
import styles from "../assignments.module.css";
import { AssignmentsFrame, Avatars, BASE, Failed, Loading, fill, useOptions, type Content, type PageProps } from "../shared";

export default function RecurringView(props: PageProps) {
  return (
    <AssignmentsFrame {...props} crumb={props.dictionary.assignments.recurring.title}>
      <Gate content={props.dictionary.assignments} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return <Rules content={content} locale={locale} options={load.options} />;
}

const FREQUENCIES = ["WEEKLY", "MONTHLY", "YEARLY"] as const;

function Rules({ content, locale, options }: { content: Content; locale: Locale; options: Options }) {
  const text = content.recurring;
  const [rows, setRows] = useState<Recurrence[] | null>(null);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);
  const today = new Date().toLocaleDateString("en-CA");
  const [form, setForm] = useState({ template: "", unit: options.my_units[0] ? String(options.my_units[0]) : "", assignees: [] as number[],
    frequency: "MONTHLY", start: today, ends_on: "" });
  const templates = options.templates.filter((template) => template.is_active);

  const reload = useCallback(async () => {
    const result = await assignmentsApi.recurrences();
    if (result.ok) setRows(result.data);
    else setError(result.error);
  }, []);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 0);
    return () => clearTimeout(timer);
  }, [reload]);

  async function create() {
    setError(null);
    const result = await assignmentsApi.createRecurrence({ ...form, template: Number(form.template), ends_on: form.ends_on || undefined });
    if (!result.ok) return setError(result.error);
    setAdding(false);
    void reload();
  }

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <div><h2>{text.title}</h2><p>{text.hint}</p></div>
        <button type="button" className={adding ? kit.ghost : kit.primary} disabled={!templates.length} onClick={() => setAdding(!adding)}>
          {adding ? <X size={16} aria-hidden /> : <Plus size={16} aria-hidden />} {adding ? content.cancel : text.add}
        </button>
      </div>
      {!templates.length ? <Notice tone="info">{text.noTemplates}</Notice> : null}
      {error ? <Notice tone="error">{error.kind === "validation" ? error.detail ?? Object.values(error.fields).flat().join(" ") : userMessage(error, content)}</Notice> : null}
      {adding ? (
        <div className={styles.panel} style={{ marginBlockEnd: 14 }}>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 12 }}>
            <Field label={content.templates.title}>
              <select className={kit.select} value={form.template} onChange={(event) => setForm({ ...form, template: event.target.value })}>
                <option value="">{content.choose}</option>
                {templates.map((template) => <option key={template.id} value={template.id}>{localName(template, locale)}</option>)}
              </select>
            </Field>
            <Field label={text.frequency}>
              <select className={kit.select} value={form.frequency} onChange={(event) => setForm({ ...form, frequency: event.target.value })}>
                {FREQUENCIES.map((value) => <option key={value} value={value}>{text.frequencies[value]}</option>)}
              </select>
            </Field>
            <Field label={text.start}><input type="date" className={kit.input} value={form.start} onChange={(event) => setForm({ ...form, start: event.target.value })} /></Field>
            <Field label={text.ends}><input type="date" className={kit.input} value={form.ends_on} min={form.start} onChange={(event) => setForm({ ...form, ends_on: event.target.value })} /></Field>
          </div>
          <Field label={content.fields.unit} group>
            <UnitSelect units={options.units} locale={locale} value={form.unit} allowClear={false} onChange={(unit) => setForm({ ...form, unit })}
              placeholder={content.unitSearch} emptyLabel={content.noMatch} />
          </Field>
          <Field label={content.fields.assignees} group>
            <PersonPicker people={options.staff} selected={options.staff.filter((person) => form.assignees.includes(person.id))}
              placeholder={content.searchPeople} emptyLabel={content.noMatch} removeLabel={content.remove}
              onAdd={(person) => setForm({ ...form, assignees: [...form.assignees, person.id] })}
              onRemove={(id) => setForm({ ...form, assignees: form.assignees.filter((value) => value !== id) })} />
          </Field>
          <div>
            <button type="button" className={kit.primary} disabled={!form.template || !form.unit || !form.assignees.length || !form.start}
              onClick={() => void create()}>{content.save}</button>
          </div>
        </div>
      ) : null}
      {rows === null ? <Loading content={content} /> : rows.length === 0 ? <Empty icon={Repeat} title={text.empty} /> : (
        <ul className={styles.list}>
          {rows.map((row) => (
            <li key={row.id} className={styles.row} data-priority="NORMAL" data-closed={row.is_active ? undefined : "CANCELLED"}>
              <div className={styles.main}>
                <div className={styles.title}>
                  <Link href={`${BASE}/outgoing`}>{localName(row.template, locale)}</Link>
                  <span className={styles.type}>{text.frequencies[row.frequency]}</span>
                </div>
                <div className={styles.meta}>
                  <span>{text.next}: {formatDate(row.next_run, locale)}</span>
                  <span>{localName(row.unit, locale)}</span>
                  <span>{fill(text.instances, row.instances)}</span>
                  {row.paused_reason ? <span>{row.paused_reason}</span> : null}
                </div>
              </div>
              <div className={styles.side}>
                <span className={styles.status} data-status={row.is_active ? "IN_PROGRESS" : "ON_HOLD"}><i aria-hidden />{row.is_active ? text.active : text.paused}</span>
                <Avatars people={row.assignees} />
                <button type="button" className={kit.ghost} onClick={async () => {
                  const result = await assignmentsApi.toggleRecurrence(row.id, !row.is_active);
                  if (!result.ok) return setError(result.error);
                  void reload();
                }}>{row.is_active ? text.pause : text.resume}</button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
