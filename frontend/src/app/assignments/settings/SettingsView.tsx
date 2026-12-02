"use client";

import { BellRing, CheckCheck, Ellipsis, FolderTree, Hash, Languages, ListOrdered, Save, Tags, Type, FolderInput, Layers, LayoutTemplate, Paperclip, Pencil, Plus, Power, PowerOff, Repeat, Trash2, X } from "lucide-react";
import { useEffect, useState } from "react";
import { kit, Notice } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { assignmentsApi, localName, type Options, type Settings } from "@/lib/assignments";
import { userMessage } from "@/lib/users";
import items from "../../administration/hr/items.module.css";
import look from "../../administration/hr/activities/types/types.module.css";
import tabs from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../assignments.module.css";
import { AssignmentsFrame, Failed, Loading, fill, useOptions, type Content, type PageProps } from "../shared";

const FIELD_ICONS = { name_ar: Type, name_en: Languages, code: Hash } as const;

export default function SettingsView(props: PageProps) {
  return (
    <AssignmentsFrame {...props} crumb={props.dictionary.assignments.tabs.settings}>
      <Gate content={props.dictionary.assignments} locale={props.locale} />
    </AssignmentsFrame>
  );
}

function Gate({ content, locale }: { content: Content; locale: Locale }) {
  const { load, reload } = useOptions(content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "error") return <Failed message={load.message} onRetry={reload} retry={content.retry} />;
  return (
    <>
      <Alerts content={content} manage={load.options.can_manage_types} />
      <Types content={content} locale={locale} options={load.options} onChanged={reload} />
      <Templates content={content} locale={locale} options={load.options} onChanged={reload} />
    </>
  );
}

function Alerts({ content, manage }: { content: Content; manage: boolean }) {
  const text = content.alerts;
  const [values, setValues] = useState<Settings | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  useEffect(() => {
    let alive = true;
    void assignmentsApi.settings().then((result) => { if (alive && result.ok) setValues(result.data); });
    return () => { alive = false; };
  }, []);

  if (!values) return <Loading content={content} />;

  async function save(patch: Partial<Settings>) {
    const result = await assignmentsApi.saveSettings(patch);
    if (!result.ok) return setNotice({ tone: "error", text: userMessage(result.error, content) });
    setValues(result.data);
    setNotice({ tone: "success", text: text.saved });
  }

  const toggle = (name: keyof Settings, label: string, hint?: string) => (
    <label className={styles.settingRow}>
      <span>{label}{hint ? <small>{hint}</small> : null}</span>
      <input type="checkbox" checked={Boolean(values[name])} disabled={!manage} onChange={(event) => void save({ [name]: event.target.checked })}
        style={{ width: 20, height: 20, accentColor: "#0e5033" }} />
    </label>
  );

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <div className={styles.titled}>
          <BellRing className={styles.topIcon} size={26} aria-hidden />
          <div><h2>{text.title}</h2>
          <p>{manage ? text.hint : text.readOnly}</p></div>
        </div>
      </div>
      {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}
      <div className={styles.settingsGrid}>
        <label className={styles.settingRow}>
          <span>{text.reminder}<small>{text.reminderHint}</small></span>
          <input type="number" min={0} max={30} className={kit.input} value={values.reminder_days_before} disabled={!manage}
            onChange={(event) => setValues({ ...values, reminder_days_before: Number(event.target.value) })}
            onBlur={() => void save({ reminder_days_before: values.reminder_days_before })} />
        </label>
        {toggle("notify_on_due_day", text.dueDay)}
        {toggle("notify_creator_when_late", text.creatorLate)}
        {toggle("escalation_enabled", text.escalation)}
        {values.escalation_enabled ? (
          <div className={styles.nested}>
            <label className={styles.settingRow}>
              <span>{text.escalateAfter}</span>
              <input type="number" min={1} max={90} className={kit.input} value={values.escalate_after_days} disabled={!manage}
                onChange={(event) => setValues({ ...values, escalate_after_days: Number(event.target.value) })}
                onBlur={() => void save({ escalate_after_days: values.escalate_after_days })} />
            </label>
            <label className={styles.settingRow}>
              <span>{text.minPriority}</span>
              <select className={kit.select} value={values.escalation_min_priority} disabled={!manage}
                onChange={(event) => void save({ escalation_min_priority: event.target.value as Settings["escalation_min_priority"] })}>
                {(["LOW", "NORMAL", "HIGH", "URGENT"] as const).map((value) => <option key={value} value={value}>{content.priority[value]}</option>)}
              </select>
            </label>
          </div>
        ) : null}
        {toggle("exclude_hold_from_delay", text.excludeHold)}
      </div>
    </section>
  );
}

function Types({ content, locale, options, onChanged }: { content: Content; locale: Locale; options: Options; onChanged: () => void }) {
  const text = content.settings;
  const [adding, setAdding] = useState(false);
  const [form, setForm] = useState({ code: "", name_ar: "", name_en: "", requires_review: true });
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const manage = options.can_manage_types;
  // التبويبات: «الكل» ثم كل تصنيف (المعطَّل يظهر لمن يدير الأنواع فقط) ثم «بلا تصنيف» إن وُجد
  const [tab, setTab] = useState<number | "all" | "none">("all");
  const [category, setCategory] = useState<{ id?: number; code: string; name_ar: string; name_en: string; sort_order: number } | null>(null);
  const categories = options.categories.filter((row) => row.is_active || manage);
  const uncategorized = options.types.some((row) => row.category === null);
  const shown = options.types.filter((row) => tab === "all" || (tab === "none" ? row.category === null : row.category === tab));
  const current = typeof tab === "number" ? options.categories.find((row) => row.id === tab) : undefined;

  async function saveCategory(values: Parameters<typeof assignmentsApi.saveCategory>[0], id?: number) {
    setError(null);
    const result = await assignmentsApi.saveCategory(values, id);
    if (!result.ok) return setError(result.error);
    setCategory(null);
    if (!id) setTab(result.data.id);
    onChanged();
  }

  async function save(values: Parameters<typeof assignmentsApi.saveType>[0], id?: number, menu?: HTMLDetailsElement | null) {
    menu?.removeAttribute("open");
    setError(null);
    const result = await assignmentsApi.saveType(!id && typeof tab === "number" ? { ...values, category: tab } : values, id);
    if (!result.ok) return setError(result.error);
    if (!id) {
      setForm({ code: "", name_ar: "", name_en: "", requires_review: true });
      setAdding(false);
    }
    onChanged();
  }

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <div className={styles.titled}>
          <Layers className={styles.topIcon} size={26} aria-hidden />
          <div><h2>{text.title}</h2>
          <p>{text.hint}</p></div>
        </div>
        {manage ? (
          <span className={styles.topActions}>
          <button type="button" className={kit.ghost} onClick={() => setCategory({ code: "", name_ar: "", name_en: "", sort_order: (options.categories.length + 1) * 10 })}>
            <Plus size={15} aria-hidden /> {text.addCategory}
          </button>
          <button type="button" className={adding ? kit.ghost : kit.primary} onClick={() => setAdding(!adding)}>
            {adding ? <X size={16} aria-hidden /> : <Plus size={16} aria-hidden />} {adding ? content.cancel : text.add}
          </button>
          </span>
        ) : null}
      </div>
      {error && error.kind !== "validation" ? <Notice tone="error">{userMessage(error, content)}</Notice> : null}
      <div className={`${tabs.tabs} ${styles.pillTabs}`} role="tablist" aria-label={text.categories}>
        <button type="button" role="tab" className={tabs.tab} aria-selected={tab === "all"} onClick={() => setTab("all")}>
          {text.allTypes} ({options.types.length})
        </button>
        {categories.map((row) => (
          <button key={row.id} type="button" role="tab" className={tabs.tab} aria-selected={tab === row.id} onClick={() => setTab(row.id)}>
            {localName(row, locale)} ({options.types.filter((kind) => kind.category === row.id).length}){row.is_active ? "" : ` · ${text.inactive}`}
          </button>
        ))}
        {uncategorized ? (
          <button type="button" role="tab" className={tabs.tab} aria-selected={tab === "none"} onClick={() => setTab("none")}>{text.uncategorized}</button>
        ) : null}
      </div>
      {manage && current && !category ? (
        <div className={styles.catBar}>
          <p>{text.categoryHint}</p>
          <span className={styles.topActions}>
            <button type="button" className={kit.ghost} onClick={() => setCategory({ id: current.id, code: current.code, name_ar: current.name_ar ?? "",
              name_en: current.name_en, sort_order: current.sort_order })}><Pencil size={15} aria-hidden /> {text.editCategory}</button>
            <button type="button" className={kit.ghost} onClick={() => void saveCategory({ is_active: !current.is_active }, current.id)}>
              {current.is_active ? <PowerOff size={15} aria-hidden /> : <Power size={15} aria-hidden />} {current.is_active ? text.deactivate : text.activate}
            </button>
          </span>
        </div>
      ) : null}
      {category ? (
        <form className={`${items.editor} ${items.qualForm}`} noValidate onSubmit={(event) => {
          event.preventDefault();
          void saveCategory(category.id ? { name_ar: category.name_ar, name_en: category.name_en, sort_order: category.sort_order }
            : { code: category.code, name_ar: category.name_ar, name_en: category.name_en, sort_order: category.sort_order }, category.id);
        }}>
          <header className={items.editorHead}>
            <span className={items.editorIcon} aria-hidden><FolderTree size={18} /></span>
            <strong>{category.id ? text.editCategory : text.addCategory}</strong>
            <button type="button" className={items.iconButton} onClick={() => setCategory(null)} aria-label={content.cancel}><X size={16} /></button>
          </header>
          <div className={items.body}>
            <section className={items.formGroup}>
              <h4><b>1</b><span><FolderTree size={18} aria-hidden /> {text.categories}</span></h4>
              <div className={items.grid3}>
                {(["name_ar", "name_en", "code"] as const).map((name) => {
                  const Icon = FIELD_ICONS[name];
                  return (
                    <label key={name} className={items.field}>
                      <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {name === "name_ar" ? text.nameAr : name === "name_en" ? text.nameEn : text.code}{name === "name_en" ? "" : " *"}</span>
                      <input dir={name === "name_ar" ? undefined : "ltr"} value={category[name]} maxLength={name === "code" ? 50 : 150}
                        disabled={name === "code" && !!category.id} aria-invalid={!!errors[name] || undefined}
                        onChange={(event) => setCategory({ ...category, [name]: event.target.value })} />
                      {errors[name] ? <small className={items.fieldError}>{errors[name].join(" ")}</small> : null}
                    </label>
                  );
                })}
                <label className={items.field}>
                  <span><i className={items.labelIcon} aria-hidden><ListOrdered size={14} /></i> {text.order}</span>
                  <input type="number" min={0} value={category.sort_order}
                    onChange={(event) => setCategory({ ...category, sort_order: Number(event.target.value) || 0 })} />
                </label>
              </div>
            </section>
          </div>
          <footer className={items.editorFoot}>
            <button type="button" className={tabs.linkButton} onClick={() => setCategory(null)}><X size={16} aria-hidden /> {content.cancel}</button>
            <button type="submit" className={tabs.primaryButton} disabled={!category.code.trim() || !category.name_ar.trim()}>
              <Save size={16} aria-hidden /> {content.save}
            </button>
          </footer>
        </form>
      ) : null}
      {adding ? (
        <form className={`${items.editor} ${items.qualForm}`} noValidate onSubmit={(event) => { event.preventDefault(); void save(form); }}>
          <header className={items.editorHead}>
            <span className={items.editorIcon} aria-hidden><Tags size={18} /></span>
            <strong>{text.add}</strong>
            <button type="button" className={items.iconButton} onClick={() => setAdding(false)} aria-label={content.cancel}><X size={16} /></button>
          </header>
          <div className={items.body}>
            <section className={items.formGroup}>
              <h4><b>1</b><span><Tags size={18} aria-hidden /> {locale === "ar" ? "بيانات النوع" : "Type details"}</span></h4>
              <div className={items.grid3}>
                {(["name_ar", "name_en", "code"] as const).map((name) => {
                  const Icon = FIELD_ICONS[name];
                  return (
                    <label key={name} className={items.field}>
                      <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {name === "name_ar" ? text.nameAr : name === "name_en" ? text.nameEn : text.code}{name === "name_en" ? "" : " *"}</span>
                      <input dir={name === "name_ar" ? undefined : "ltr"} value={form[name]} maxLength={name === "code" ? 50 : 150}
                        aria-invalid={!!errors[name] || undefined} onChange={(event) => setForm({ ...form, [name]: event.target.value })} />
                      {errors[name] ? <small className={items.fieldError}>{errors[name].join(" ")}</small> : null}
                    </label>
                  );
                })}
              </div>
            </section>
            <section className={items.formGroup}>
              <h4><b>2</b><span><CheckCheck size={18} aria-hidden /> {text.review}</span></h4>
              <div className={items.grid3}>
                <label className={items.field}>
                  <span><i className={items.labelIcon} aria-hidden><CheckCheck size={14} /></i> {text.review}</span>
                  <select value={form.requires_review ? "1" : "0"} onChange={(event) => setForm({ ...form, requires_review: event.target.value === "1" })}>
                    <option value="1">{text.review}</option>
                    <option value="0">{text.direct}</option>
                  </select>
                </label>
              </div>
            </section>
          </div>
          <footer className={items.editorFoot}>
            <button type="button" className={tabs.linkButton} onClick={() => setAdding(false)}><X size={16} aria-hidden /> {content.cancel}</button>
            <button type="submit" className={tabs.primaryButton} disabled={!form.code.trim() || !form.name_ar.trim()}>
              <Save size={16} aria-hidden /> {content.save}
            </button>
          </footer>
        </form>
      ) : null}
      <div className={look.table}>
        {shown.length === 0 ? <div className={look.empty}>{text.empty}</div> : shown.map((row) => (
          <div key={row.id} className={look.row} data-off={!row.is_active}>
            <span className={look.name}>{localName(row, locale)}<small>{row.code}{tab === "all" && row.category
              ? ` · ${localName(options.categories.find((item) => item.id === row.category) ?? { name_ar: "", name_en: "" }, locale)}` : ""}</small></span>
            <span className={look.status} data-off={!row.is_active}>
              <i aria-hidden />{row.is_active ? text.active : text.inactive} · {row.requires_review ? text.review : text.direct}
              {row.requires_attachment ? ` · ${text.attachment}` : ""}
              {row.approval_levels ? ` · ${fill(content.chain.setLevels, row.approval_levels)}` : ""}
            </span>
            {manage ? (
              <details className={look.menu}>
                <summary aria-label={text.actions}><Ellipsis size={18} aria-hidden /></summary>
                <div className={look.items} role="menu">
                  <button type="button" role="menuitem" onClick={(event) => void save({ requires_review: !row.requires_review }, row.id, event.currentTarget.closest("details"))}>
                    <Repeat size={15} aria-hidden /> {text.toggleReview}
                  </button>
                  {[0, 1, 2, 3].map((levels) => (
                    <button key={levels} type="button" role="menuitemradio" aria-checked={row.approval_levels === levels}
                      onClick={(event) => void save({ approval_levels: levels }, row.id, event.currentTarget.closest("details"))}>
                      <Layers size={15} aria-hidden /> {fill(content.chain.setLevels, levels)}
                    </button>
                  ))}
                  <button type="button" role="menuitem" onClick={(event) => void save({ requires_attachment: !row.requires_attachment }, row.id, event.currentTarget.closest("details"))}>
                    <Paperclip size={15} aria-hidden /> {text.toggleAttachment}
                  </button>
                  {options.categories.filter((item) => item.id !== row.category).map((item) => (
                    <button key={`move-${item.id}`} type="button" role="menuitem"
                      onClick={(event) => void save({ category: item.id }, row.id, event.currentTarget.closest("details"))}>
                      <FolderInput size={15} aria-hidden /> {fill(text.moveTo, localName(item, locale))}
                    </button>
                  ))}
                  <button type="button" role="menuitem" onClick={(event) => void save({ is_active: !row.is_active }, row.id, event.currentTarget.closest("details"))}>
                    {row.is_active ? <PowerOff size={15} aria-hidden /> : <Power size={15} aria-hidden />}
                    {row.is_active ? text.deactivate : text.activate}
                  </button>
                </div>
              </details>
            ) : <span />}
          </div>
        ))}
      </div>
    </section>
  );
}

function Templates({ content, locale, options, onChanged }: { content: Content; locale: Locale; options: Options; onChanged: () => void }) {
  const text = content.templates;
  const manage = options.can_manage_types;
  const empty = { code: "", name_ar: "", title: "", duration_days: "", estimated_hours: "", priority: "NORMAL", steps: [] as { title: string; days: string }[] };
  const [form, setForm] = useState(empty);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};

  async function add() {
    setError(null);
    const result = await assignmentsApi.saveTemplate({
      code: form.code, name_ar: form.name_ar, title: form.title, priority: form.priority as "NORMAL",
      duration_days: form.duration_days ? Number(form.duration_days) : null, estimated_hours: form.estimated_hours ? Number(form.estimated_hours) : null,
      steps: form.steps.filter((step) => step.title.trim()).map((step) => ({ title: step.title, days: Number(step.days || 0) })),
    });
    if (!result.ok) return setError(result.error);
    setForm(empty);
    setAdding(false);
    onChanged();
  }

  return (
    <section className={shell.panel}>
      <div className={styles.top}>
        <div><h2><LayoutTemplate className={styles.topIcon} size={22} aria-hidden /> {text.title}</h2><p>{text.hint}</p></div>
        {manage ? (
          <button type="button" className={adding ? kit.ghost : kit.primary} onClick={() => setAdding(!adding)}>
            {adding ? <X size={16} aria-hidden /> : <Plus size={16} aria-hidden />} {adding ? content.cancel : text.add}
          </button>
        ) : null}
      </div>
      {error && error.kind !== "validation" ? <Notice tone="error">{userMessage(error, content)}</Notice> : null}
      {adding ? (
        <div className={styles.panel} style={{ marginBlockEnd: 12 }}>
          <div className={look.add} style={{ margin: 0 }}>
            {([["name_ar", text.name], ["code", text.code], ["title", text.taskTitle], ["duration_days", text.duration], ["estimated_hours", text.hours]] as const).map(([name, label]) => (
              <label key={name}>
                {label}
                <input className={kit.input} dir={name === "code" ? "ltr" : undefined} type={name === "duration_days" || name === "estimated_hours" ? "number" : "text"}
                  value={form[name]} onChange={(event) => setForm({ ...form, [name]: event.target.value })} />
                {errors[name] ? <span className={look.error}>{errors[name].join(" ")}</span> : null}
              </label>
            ))}
          </div>
          <strong>{text.steps}</strong>
          <ol className={styles.stages}>
            {form.steps.map((step, index) => (
              <li key={index} style={{ gridTemplateColumns: "auto 1fr 100px auto" }}>
                <span className={styles.stepNo}>{index + 1}</span>
                <input className={kit.input} placeholder={text.stepTitle} value={step.title}
                  onChange={(event) => setForm({ ...form, steps: form.steps.map((other, at) => (at === index ? { ...other, title: event.target.value } : other)) })} />
                <input className={kit.input} type="number" min={0} placeholder={text.stepDays} value={step.days}
                  onChange={(event) => setForm({ ...form, steps: form.steps.map((other, at) => (at === index ? { ...other, days: event.target.value } : other)) })} />
                <button type="button" className={kit.ghost} aria-label={content.remove}
                  onClick={() => setForm({ ...form, steps: form.steps.filter((_, at) => at !== index) })}><Trash2 size={15} aria-hidden /></button>
              </li>
            ))}
          </ol>
          <div className={styles.actions}>
            <button type="button" className={kit.ghost} onClick={() => setForm({ ...form, steps: [...form.steps, { title: "", days: "" }] })}>
              <Plus size={15} aria-hidden /> {text.addStep}
            </button>
            <button type="button" className={kit.primary} disabled={!form.code.trim() || !form.name_ar.trim() || !form.title.trim()} onClick={() => void add()}>
              {content.save}
            </button>
          </div>
        </div>
      ) : null}
      <div className={look.table}>
        {options.templates.length === 0 ? <div className={look.empty}>{text.empty}</div> : options.templates.map((row) => (
          <div key={row.id} className={look.row} data-off={!row.is_active}>
            <span className={look.name}>{localName(row, locale)}<small>{row.code}</small></span>
            <span className={look.status} data-off={!row.is_active}>
              <i aria-hidden />{row.steps.length ? `${row.steps.length} ${text.steps}` : row.title}
              {row.duration_days ? ` · ${row.duration_days} ${text.stepDays}` : ""}
            </span>
            {manage ? (
              <button type="button" className={kit.ghost} onClick={async () => {
                const result = await assignmentsApi.saveTemplate({ is_active: !row.is_active }, row.id);
                if (!result.ok) return setError(result.error);
                onChanged();
              }}>{row.is_active ? text.deactivate : text.activate}</button>
            ) : <span />}
          </div>
        ))}
      </div>
    </section>
  );
}
