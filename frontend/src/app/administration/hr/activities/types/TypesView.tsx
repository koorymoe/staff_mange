"use client";

import { Ellipsis, Hash, Languages, Plus, Power, PowerOff, Save, Search, Tags, Type, X } from "lucide-react";
import { useState } from "react";
import { kit, Notice } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { activitiesApi, localName, type Options } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import { ActivitiesFrame, Failed, Loading, fill, useOptions, type Content, type PageProps } from "../shared";
import forms from "../../../../contact-methods/contact-methods.module.css";
import items from "../../items.module.css";
import styles from "./types.module.css";

export default function TypesView(props: PageProps) {
  return (
    <ActivitiesFrame {...props} crumb={props.dictionary.activities.types.title}>
      <Gate content={props.dictionary.activities} locale={props.locale} />
    </ActivitiesFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "denied") return <Failed message={content.denied} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return <Types content={content} locale={locale} options={load.options} onChanged={reload} />;
}

function Types({ content, locale, options, onChanged }: { content: Content; locale: Locale; options: Options; onChanged: () => void }) {
  const text = content.types;
  const [adding, setAdding] = useState(false);
  const [query, setQuery] = useState("");
  const [form, setForm] = useState({ code: "", name_ar: "", name_en: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const manage = options.can_manage_types;
  const wanted = query.trim().toLowerCase();
  const rows = options.types.filter((row) => !wanted || [row.code, row.name_ar ?? "", row.name_en].some((value) => value.toLowerCase().includes(wanted)));
  const active = options.types.filter((row) => row.is_active).length;

  async function add() {
    setError(null);
    const result = await activitiesApi.saveType(form);
    if (!result.ok) return setError(result.error);
    setForm({ code: "", name_ar: "", name_en: "" });
    setAdding(false);
    onChanged();
  }

  async function toggle(id: number, isActive: boolean, menu: HTMLDetailsElement | null) {
    menu?.removeAttribute("open");
    const result = await activitiesApi.saveType({ is_active: !isActive }, id);
    if (!result.ok) return setError(result.error);
    onChanged();
  }

  const FIELD_ICONS = { name_ar: Languages, name_en: Type, code: Hash };
  const input = (name: "code" | "name_ar" | "name_en", label: string, max: number, ltr = false) => {
    const Icon = FIELD_ICONS[name];
    return (
    <label className={items.field}>
      <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {label}{name === "name_en" ? "" : " *"}</span>
      <input dir={ltr ? "ltr" : undefined} value={form[name]} maxLength={max}
        aria-invalid={!!errors[name] || undefined} onChange={(event) => setForm({ ...form, [name]: event.target.value })} />
      {errors[name] ? <small className={items.fieldError}>{errors[name].join(" ")}</small> : null}
    </label>
    );
  };

  return (
    <section className={shell.panel}>
      {error && error.kind !== "validation" ? <Notice tone="error">{userMessage(error, content)}</Notice> : null}
      <div className={styles.bar}>
        <span className={styles.count}>{fill(text.summary, options.types.length).replace("{active}", String(active))}</span>
        <label className={kit.search} style={{ maxWidth: 260 }}>
          <Search size={16} aria-hidden />
          <input value={query} placeholder={text.search} onChange={(event) => setQuery(event.target.value)} />
        </label>
        {manage && !adding ? (
          <button type="button" className={adding ? kit.ghost : kit.primary} onClick={() => { setAdding(!adding); setError(null); }}>
            {adding ? <X size={16} aria-hidden /> : <Plus size={16} aria-hidden />} {adding ? content.cancel : text.add}
          </button>
        ) : null}
      </div>

      {adding ? (
        <form className={`${items.editor} ${items.qualForm}`} noValidate onSubmit={(event) => { event.preventDefault(); void add(); }}>
          <header className={items.editorHead}>
            <span className={items.editorIcon} aria-hidden><Tags size={18} /></span>
            <strong>{text.add}</strong>
            <button type="button" className={items.iconButton} onClick={() => setAdding(false)} aria-label={content.cancel}><X size={16} /></button>
          </header>
          <div className={items.body}>
            <section className={items.formGroup}>
              <h4><b>1</b><span><Tags size={18} aria-hidden /> {locale === "ar" ? "بيانات النوع" : "Type details"}</span></h4>
              <div className={items.grid3}>
                {input("name_ar", text.nameAr, 150)}
                {input("name_en", text.nameEn, 150, true)}
                {input("code", text.code, 50, true)}
              </div>
            </section>
          </div>
          <footer className={items.editorFoot}>
            <button type="button" className={forms.linkButton} onClick={() => setAdding(false)}><X size={16} aria-hidden /> {content.cancel}</button>
            <button type="submit" className={forms.primaryButton} disabled={!form.code.trim() || !form.name_ar.trim()}>
              <Save size={16} aria-hidden /> {content.save}
            </button>
          </footer>
        </form>
      ) : null}

      <div className={styles.table}>
        {rows.length === 0 ? <div className={styles.empty}>{options.types.length ? content.noResults : text.empty}</div> : rows.map((row) => (
          <div key={row.id} className={styles.row} data-off={!row.is_active}>
            <span className={styles.name}>
              {localName(row, locale)}
              <small>{row.code}</small>
            </span>
            <span className={styles.status} data-off={!row.is_active}><i aria-hidden />{row.is_active ? text.active : text.inactive}</span>
            {manage ? (
              <details className={styles.menu}>
                <summary aria-label={text.actions}><Ellipsis size={18} aria-hidden /></summary>
                <div className={styles.items} role="menu">
                  <button type="button" role="menuitem"
                    onClick={(event) => void toggle(row.id, row.is_active, event.currentTarget.closest("details"))}>
                    {row.is_active ? <PowerOff size={15} aria-hidden /> : <Power size={15} aria-hidden />}
                    {row.is_active ? text.deactivate : text.activate}
                  </button>
                </div>
              </details>
            ) : <span />}
          </div>
        ))}
      </div>
      <p className={kit.hint} style={{ marginBlockStart: 10 }}>{text.hint}</p>
    </section>
  );
}
