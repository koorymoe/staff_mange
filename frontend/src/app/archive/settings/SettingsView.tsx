"use client";

import { Archive as ArchiveBox, CalendarDays, Minus, Settings2, UserRound, BellRing, Building2, FileText, Hash, LayoutTemplate, Lock, ArrowLeftRight, KeyRound, Languages, ListOrdered, LoaderCircle, Network, Paperclip, Pencil, Plus, Save, Shapes, Tags, Type, X, type LucideIcon } from "lucide-react";
import items from "../../administration/hr/items.module.css";
import ref from "../../system/reference-data/reference.module.css";
import set from "./settings.module.css";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import PaperEditor from "@/components/editor/PaperEditor";
import type { Locale } from "@/i18n/dictionaries";
import {
  ARCHIVE, archiveApi, archiveMessage, fieldErrors, holds, renderNumber,
  type CatalogKind, type Catalogs, type Direction, type NumberPart, type NumberingInput, type NumberingPolicy, type Options, type Separator,
  type DueLetter, type LetterTemplate, type Recipient, type RetentionAction, type RetentionRule, type TrackingSettings,
} from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import { RecipientPicker } from "../[id]/Tracking";
import PrintLayoutTab from "./PrintLayoutTab";
import { ArchiveFrame, Loading, rowName, useDates, type Content, type PageProps } from "../shared";

type Tab = "templates" | "print" | "tracking" | "retention" | "attachments" | "numbering" | CatalogKind;

const TABS: { key: Tab; code: string }[] = [
  { key: "templates", code: ARCHIVE.settings },
  { key: "print", code: ARCHIVE.settings },
  { key: "retention", code: ARCHIVE.settings },
  { key: "tracking", code: ARCHIVE.settings },
  { key: "attachments", code: ARCHIVE.settings },
  { key: "numbering", code: ARCHIVE.settings },
  { key: "parties", code: ARCHIVE.parties },
  { key: "letter-types", code: ARCHIVE.settings },
  { key: "categories", code: ARCHIVE.settings },
  { key: "confidentiality", code: ARCHIVE.settings },
];
const CATALOG_ICONS: Partial<Record<string, LucideIcon>> = {
  code: Hash, name_ar: Type, name_en: Languages, kind: Shapes, parent: Network, applies_to: ArrowLeftRight, rank: ListOrdered, required_code: KeyRound,
};
const TAB_ICONS: Record<Tab, LucideIcon> = {
  templates: FileText, print: LayoutTemplate, retention: ArchiveBox, tracking: BellRing, attachments: Paperclip, numbering: Hash,
  parties: Building2, "letter-types": Shapes, categories: Tags, confidentiality: Lock,
};
const MB = 1024 * 1024;

/** رأس بطاقة الإضافة بنمط «إضافة شهادة». */
function FormHead({ icon: Icon, title }: { icon: LucideIcon; title: string }) {
  return (
    <header className={items.editorHead}>
      <span className={items.editorIcon} aria-hidden><Icon size={18} /></span>
      <strong>{title}</strong>
    </header>
  );
}

export default function SettingsView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} title={content.setup.title} description={content.setup.description} trail={[{ href: "/archive", label: content.title }]}>
      {(options) => <Settings {...props} content={content} options={options} />}
    </ArchiveFrame>
  );
}

function Settings({ locale, content, options }: PageProps & { content: Content; options: Options }) {
  const params = useSearchParams();
  const router = useRouter();
  const tabs = TABS.filter((tab) => holds(options.codes, tab.code));
  const wanted = params.get("tab");
  const tab = tabs.find((row) => row.key === wanted)?.key ?? tabs[0]?.key;

  if (!tab) return <p className={forms.empty}>{content.errors.denied}</p>;

  return (
    <>
      <nav className={ref.tabs} role="tablist" aria-label={content.setup.tabs[tab]}>
        {tabs.map(({ key }) => {
          const Icon = TAB_ICONS[key];
          return (
            <button key={key} type="button" role="tab" className={ref.tab} aria-selected={tab === key} onClick={() => router.replace(`/archive/settings?tab=${key}`)}>
              <Icon size={19} strokeWidth={1.7} aria-hidden />
              <span>{content.setup.tabs[key]}</span>
            </button>
          );
        })}
      </nav>
      <section key={tab} className={`${set.page} ${styles.enter}`}>
        {tab === "templates" ? <TemplatesTab content={content} locale={locale} /> : null}
        {tab === "print" ? <PrintLayoutTab content={content} locale={locale} /> : null}
        {tab === "tracking" ? <TrackingTab content={content} /> : null}
        {tab === "retention" ? <RetentionTab content={content} locale={locale} canDispose={holds(options.codes, ARCHIVE.dispose)} /> : null}
        {tab === "attachments" ? <AttachmentsTab content={content} /> : null}
        {tab === "numbering" ? <NumberingTab content={content} locale={locale} /> : null}
        {tab !== "attachments" && tab !== "numbering" && tab !== "tracking" && tab !== "retention" && tab !== "templates" && tab !== "print" ? <CatalogTab key={tab} kind={tab} content={content} locale={locale} /> : null}
      </section>
    </>
  );
}

// --- قوالب الكتب ---

const NEW_TEMPLATE = { code: "", name: "", subject: "", body: "", letter_type: "", category: "", signatory_title: "" };

function TemplatesTab({ content, locale }: { content: Content; locale: Locale }) {
  const texts = content.tracking.templates;
  const [rows, setRows] = useState<LetterTemplate[] | null>(null);
  const [form, setForm] = useState(NEW_TEMPLATE);
  const [signer, setSigner] = useState<Recipient | null>(null);
  const [editing, setEditing] = useState<number | null>(null);
  const [message, setMessage] = useState<{ tone: "error" | "success"; text: string } | null>(null);
  const [lists, setLists] = useState<{ categories: Catalogs["categories"][]; types: Catalogs["letter-types"][] }>({ categories: [], types: [] });

  const load = useCallback(async () => {
    const [found, categories, types] = await Promise.all([archiveApi.templates(true), archiveApi.catalog("categories"), archiveApi.catalog("letter-types")]);
    if (found.ok) setRows(found.data);
    else setMessage({ tone: "error", text: archiveMessage(found.error, content.errors) });
    setLists({ categories: categories.ok ? categories.data : [], types: types.ok ? types.data : [] });
  }, [content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load]);

  function edit(row: LetterTemplate) {
    setEditing(row.id);
    setForm({ code: row.code, name: row.name, subject: row.subject, body: row.body, letter_type: row.letter_type ? String(row.letter_type) : "",
      category: row.category ? String(row.category) : "", signatory_title: row.signatory_title });
    setSigner(row.signatory ? { kind: "user", id: row.signatory, name: row.signatory_name ?? "" } : null);
  }

  async function save() {
    const payload = {
      code: form.code.trim(), name: form.name.trim(), subject: form.subject.trim(), body: form.body,
      letter_type: form.letter_type ? Number(form.letter_type) : null, category: form.category ? Number(form.category) : null,
      signatory: signer?.id ?? null, signatory_title: form.signatory_title.trim(), is_active: true,
    };
    const result = editing ? await archiveApi.updateTemplate(editing, payload) : await archiveApi.createTemplate(payload);
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    setForm(NEW_TEMPLATE);
    setSigner(null);
    setEditing(null);
    setMessage({ tone: "success", text: content.setup.saved });
    void load();
  }

  async function toggle(row: LetterTemplate) {
    const result = await archiveApi.updateTemplate(row.id, { is_active: !row.is_active });
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    void load();
  }

  if (!rows) return message ? <p className={forms.error} role="alert">{message.text}</p> : <Loading content={content} />;
  return (
    <div className={styles.stack}>
      {!rows.length ? <p className={forms.empty}>{texts.none}</p> : (
        <ul className={styles.files}>
          {rows.map((row) => (
            <li key={row.id} className={styles.file} data-old={!row.is_active || undefined}>
              <span className={styles.fileName}>{row.name}</span>
              <span className={styles.fileMeta}>{row.code}{row.signatory_name ? ` · ${row.signatory_name}` : ""}{row.signatory_title ? ` (${row.signatory_title})` : ""}</span>
              <span className={styles.actions}>
                <button type="button" className={forms.linkButton} onClick={() => edit(row)}><Pencil size={14} aria-hidden /> {content.setup.edit}</button>
                <button type="button" className={forms.linkButton} onClick={() => void toggle(row)}>{row.is_active ? content.setup.deactivate : content.setup.activate}</button>
              </span>
            </li>
          ))}
        </ul>
      )}
      <form className={`${items.editor} ${items.qualForm} ${set.real}`} onSubmit={(event) => { event.preventDefault(); void save(); }} noValidate>
        <FormHead icon={FileText} title={editing ? content.setup.edit : texts.add} />
        <div className={items.body}><div className={`${items.grid3} ${set.grid}`}>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Type size={14} /></i> {texts.name}</span><input value={form.name} maxLength={150} onChange={(event) => setForm({ ...form, name: event.target.value })} /></label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Hash size={14} /></i> {texts.code}</span><input value={form.code} dir="ltr" maxLength={50} onChange={(event) => setForm({ ...form, code: event.target.value })} /></label>
        <label className={`${items.field} ${styles.wide}`}><span><i className={items.labelIcon} aria-hidden><FileText size={14} /></i> {content.fields.subject}</span><input value={form.subject} maxLength={500} onChange={(event) => setForm({ ...form, subject: event.target.value })} /></label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Shapes size={14} /></i> {content.fields.letter_type}</span>
          <select value={form.letter_type} onChange={(event) => setForm({ ...form, letter_type: event.target.value })}>
            <option value="">{content.none}</option>
            {lists.types.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
          </select>
        </label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Tags size={14} /></i> {content.fields.category}</span>
          <select value={form.category} onChange={(event) => setForm({ ...form, category: event.target.value })}>
            <option value="">{content.none}</option>
            {lists.categories.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
          </select>
        </label>
        <div className={`${items.field} ${styles.wide}`}>
          <span>{texts.fields.body}</span>
          <PaperEditor value={form.body} label={texts.fields.body} placeholder={texts.bodyHint} subject={form.subject}
            onChange={(body) => setForm((current) => ({ ...current, body }))} />
          <small className={styles.muted}>{texts.bodyHint}</small>
        </div>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><UserRound size={14} /></i> {texts.fields.signatory}</span>
          <RecipientPicker content={content} value={signer} onChange={(value) => setSigner(value && value.kind === "user" ? value : null)} />
          <small className={styles.muted}>{texts.signatoryHint}</small>
        </label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><UserRound size={14} /></i> {texts.fields.signatory_title}</span><input value={form.signatory_title} maxLength={150} onChange={(event) => setForm({ ...form, signatory_title: event.target.value })} /></label>
        {message ? <p className={`${message.tone === "error" ? forms.error : forms.success} ${styles.wide}`} role={message.tone === "error" ? "alert" : "status"}>{message.text}</p> : null}
        </div></div>
        <footer className={items.editorFoot}>
          {editing ? <button type="button" className={forms.linkButton} onClick={() => { setEditing(null); setForm(NEW_TEMPLATE); setSigner(null); }}>{content.setup.cancel}</button> : null}
          <button type="submit" className={forms.primaryButton} disabled={!form.name.trim() || !form.code.trim() || !form.body.trim()}><Plus size={16} aria-hidden /> {content.setup.save}</button>
        </footer>
      </form>
    </div>
  );
}

// --- الاحتفاظ والإتلاف ---

const ACTIONS: RetentionAction[] = ["REVIEW", "DESTROY", "PERMANENT"];
const NEW_RULE = { name: "", category: "", letter_type: "", years: "", action: "REVIEW" as RetentionAction };

function RetentionTab({ content, locale, canDispose }: { content: Content; locale: Locale; canDispose: boolean }) {
  const texts = content.tracking.policy;
  const dates = useDates(locale);
  const [rules, setRules] = useState<RetentionRule[] | null>(null);
  const [due, setDue] = useState<DueLetter[] | null>(null);
  const [form, setForm] = useState(NEW_RULE);
  const [message, setMessage] = useState<{ tone: "error" | "success"; text: string } | null>(null);
  const [lists, setLists] = useState<{ categories: Catalogs["categories"][]; types: Catalogs["letter-types"][] }>({ categories: [], types: [] });

  const load = useCallback(async () => {
    const [rows, categories, types] = await Promise.all([archiveApi.retentionRules(), archiveApi.catalog("categories"), archiveApi.catalog("letter-types")]);
    if (rows.ok) setRules(rows.data);
    else setMessage({ tone: "error", text: archiveMessage(rows.error, content.errors) });
    setLists({ categories: categories.ok ? categories.data : [], types: types.ok ? types.data : [] });
    if (canDispose) {
      const found = await archiveApi.dueForDisposal();
      setDue(found.ok ? found.data : []);
    }
  }, [content, canDispose]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load]);

  async function add() {
    const result = await archiveApi.createRule({
      name: form.name.trim(), category: form.category ? Number(form.category) : null, letter_type: form.letter_type ? Number(form.letter_type) : null,
      years: form.action === "PERMANENT" || !form.years ? null : Number(form.years), action: form.action, is_active: true,
    });
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    setForm(NEW_RULE);
    setMessage({ tone: "success", text: content.setup.saved });
    void load();
  }

  async function toggle(rule: RetentionRule) {
    const result = await archiveApi.updateRule(rule.id, { is_active: !rule.is_active });
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    void load();
  }

  if (!rules) return message ? <p className={forms.error} role="alert">{message.text}</p> : <Loading content={content} />;
  return (
    <div className={styles.stack}>
      <h3 className={styles.sectionTitle}>{texts.rules}</h3>
      <p className={forms.hint}>{texts.rulesHint}</p>
      {!rules.length ? <p className={forms.empty}>{content.setup.empty}</p> : (
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <thead><tr><th>{texts.ruleName}</th><th>{content.fields.category}</th><th>{content.fields.letter_type}</th><th>{texts.years}</th><th>{texts.action}</th><th /></tr></thead>
            <tbody>
              {rules.map((rule) => (
                <tr key={rule.id} data-inactive={!rule.is_active || undefined}>
                  <td>{rule.name}</td>
                  <td>{rule.category_name ?? texts.anyCategory}</td>
                  <td>{rule.letter_type_name ?? texts.anyType}</td>
                  <td>{rule.years ?? "—"}</td>
                  <td>{texts.actions[rule.action]}</td>
                  <td><button type="button" className={forms.linkButton} onClick={() => void toggle(rule)}>{rule.is_active ? content.setup.deactivate : content.setup.activate}</button></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <form className={`${items.editor} ${items.qualForm} ${set.real}`} onSubmit={(event) => { event.preventDefault(); void add(); }} noValidate>
        <FormHead icon={ArchiveBox} title={texts.addRule} />
        <div className={items.body}><div className={`${items.grid3} ${set.grid}`}>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Type size={14} /></i> {texts.ruleName}</span><input value={form.name} maxLength={150} onChange={(event) => setForm({ ...form, name: event.target.value })} /></label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Tags size={14} /></i> {content.fields.category}</span>
          <select value={form.category} onChange={(event) => setForm({ ...form, category: event.target.value })}>
            <option value="">{texts.anyCategory}</option>
            {lists.categories.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
          </select>
        </label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><Shapes size={14} /></i> {content.fields.letter_type}</span>
          <select value={form.letter_type} onChange={(event) => setForm({ ...form, letter_type: event.target.value })}>
            <option value="">{texts.anyType}</option>
            {lists.types.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
          </select>
        </label>
        <label className={items.field}><span><i className={items.labelIcon} aria-hidden><ArchiveBox size={14} /></i> {texts.action}</span>
          <select value={form.action} onChange={(event) => setForm({ ...form, action: event.target.value as RetentionAction })}>
            {ACTIONS.map((key) => <option key={key} value={key}>{texts.actions[key]}</option>)}
          </select>
        </label>
        {form.action !== "PERMANENT" ? (
          <label className={items.field}><span><i className={items.labelIcon} aria-hidden><CalendarDays size={14} /></i> {texts.years}</span><input type="number" min={1} max={100} value={form.years} onChange={(event) => setForm({ ...form, years: event.target.value })} /></label>
        ) : null}
        {message ? <p className={`${message.tone === "error" ? forms.error : forms.success} ${styles.wide}`} role={message.tone === "error" ? "alert" : "status"}>{message.text}</p> : null}
        </div></div>
        <footer className={items.editorFoot}>
          <button type="submit" className={forms.primaryButton} disabled={!form.name.trim() || (form.action !== "PERMANENT" && !form.years)}><Plus size={16} aria-hidden /> {texts.addRule}</button>
        </footer>
      </form>
      {canDispose ? (
        <>
          <h3 className={styles.sectionTitle}>{texts.dueTitle}</h3>
          {due === null ? <Loading content={content} /> : !due.length ? <p className={forms.empty}>{texts.dueNone}</p> : (
            <ul className={styles.files}>
              {due.map((row) => (
                <li key={row.id} className={styles.file}>
                  <a className={styles.rowLink} href={`/archive/${row.id}`}>{row.registry_number} — {row.subject}</a>
                  <span className={styles.fileMeta}>{dates.day(row.letter_date)} · {texts.until}: {dates.day(row.until)} · {row.rule.name} ({texts.actions[row.rule.action]})</span>
                </li>
              ))}
            </ul>
          )}
        </>
      ) : null}
    </div>
  );
}

// --- المواعيد والتنبيه والتصعيد ---

function TrackingTab({ content }: { content: Content }) {
  const texts = content.tracking.settings;
  const [form, setForm] = useState<TrackingSettings | null>(null);
  const [message, setMessage] = useState<{ tone: "error" | "success"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void archiveApi.trackingSettings().then((result) => {
      if (result.ok) return setForm(result.data);
      setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    });
  }, [content]);

  async function save() {
    if (!form) return;
    setBusy(true);
    const result = await archiveApi.saveTrackingSettings(form);
    setBusy(false);
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    setForm(result.data);
    setMessage({ tone: "success", text: content.setup.saved });
  }

  if (!form) return message ? <p className={forms.error} role="alert">{message.text}</p> : <Loading content={content} />;
  const days = (key: "default_days" | "ministry_days" | "urgent_days" | "remind_days_before" | "escalate_after_days", optional: boolean) => (
    <label className={items.field}>
      <span><i className={items.labelIcon} aria-hidden><CalendarDays size={14} /></i> {texts[key]}</span>
      <input type="number" min={optional ? 1 : 0} max={365} value={form[key] ?? ""}
        onChange={(event) => setForm({ ...form, [key]: event.target.value === "" ? (optional ? null : 0) : Number(event.target.value) })} />
    </label>
  );
  const flag = (key: "notify_on_due_day" | "notify_referrer_when_late" | "escalation_enabled") => (
    <label className={`${styles.check} ${styles.wide}`}>
      <input type="checkbox" checked={form[key]} onChange={(event) => setForm({ ...form, [key]: event.target.checked })} /> {texts[key]}
    </label>
  );
  return (
    <form className={`${items.editor} ${items.qualForm} ${set.real}`} onSubmit={(event) => { event.preventDefault(); void save(); }} noValidate>
      <FormHead icon={BellRing} title={content.setup.tabs.tracking} />
        <div className={items.body}><div className={`${items.grid3} ${set.grid}`}>
      <h3 className={`${styles.sectionTitle} ${styles.wide}`}>{texts.durations}</h3>
      {days("default_days", true)}
      {days("ministry_days", true)}
      {days("urgent_days", true)}
      <p className={`${forms.hint} ${styles.wide}`}>{texts.durationsHint}</p>
      <h3 className={`${styles.sectionTitle} ${styles.wide}`}>{texts.alerts}</h3>
      {days("remind_days_before", false)}
      {flag("notify_on_due_day")}
      {flag("notify_referrer_when_late")}
      <h3 className={`${styles.sectionTitle} ${styles.wide}`}>{texts.escalation}</h3>
      {flag("escalation_enabled")}
      {form.escalation_enabled ? days("escalate_after_days", false) : null}
      <p className={`${forms.hint} ${styles.wide}`}>{texts.escalationHint}</p>
      <h3 className={`${styles.sectionTitle} ${styles.wide}`}>{texts.ocr}</h3>
      <p className={`${styles.notice} ${styles.wide}`} data-tone={form.ocr_available ? undefined : "warn"}>{form.ocr_available ? texts.ocrOn : texts.ocrOff}</p>
      {message ? <p className={`${message.tone === "error" ? forms.error : forms.success} ${styles.wide}`} role={message.tone === "error" ? "alert" : "status"}>{message.text}</p> : null}
      </div></div>
        <footer className={items.editorFoot}>
        <button type="submit" className={forms.primaryButton} disabled={busy}>{busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {content.setup.save}</button>
      </footer>
    </form>
  );
}

// --- حدود المرفقات ---

function AttachmentsTab({ content }: { content: Content }) {
  const [form, setForm] = useState<{ mb: string; pages: string; images: boolean } | null>(null);
  const [missing, setMissing] = useState(false);
  const [message, setMessage] = useState<{ tone: "error" | "success"; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void archiveApi.attachmentPolicy().then((result) => {
      if (result.ok) return setForm({ mb: String(+(result.data.max_file_bytes / MB).toFixed(2)), pages: String(result.data.max_pages), images: result.data.accept_images });
      if (result.error.kind === "http" && result.error.status === 409) setMissing(true);
      else setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
      setForm({ mb: "", pages: "", images: true });
    });
  }, [content]);

  async function save() {
    if (!form) return;
    const bytes = Math.round(Number(form.mb) * MB);
    const pages = Number(form.pages);
    if (!(bytes >= 1) || !Number.isInteger(pages) || pages < 1) return setMessage({ tone: "error", text: content.form.required });
    setBusy(true);
    const result = await archiveApi.saveAttachmentPolicy({ max_file_bytes: bytes, max_pages: pages, accept_images: form.images });
    setBusy(false);
    if (!result.ok) return setMessage({ tone: "error", text: archiveMessage(result.error, content.errors) });
    setMissing(false);
    setMessage({ tone: "success", text: content.setup.saved });
  }

  if (!form) return <Loading content={content} />;
  return (
    <form className={`${items.editor} ${items.qualForm} ${set.real}`} onSubmit={(event) => { event.preventDefault(); void save(); }} noValidate>
      <FormHead icon={Paperclip} title={content.setup.tabs.attachments} />
        <div className={items.body}><div className={`${items.grid3} ${set.grid}`}>
      {missing ? <p className={`${styles.notice} ${styles.wide}`} data-tone="warn">{content.setup.notConfigured}</p> : null}
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><Paperclip size={14} /></i> {content.setup.maxFileMb}</span>
        <input type="number" min={0.1} step={0.1} value={form.mb} onChange={(event) => setForm({ ...form, mb: event.target.value })} />
      </label>
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><FileText size={14} /></i> {content.setup.maxPages}</span>
        <input type="number" min={1} step={1} value={form.pages} onChange={(event) => setForm({ ...form, pages: event.target.value })} />
      </label>
      <label className={`${styles.check} ${styles.wide}`}>
        <input type="checkbox" checked={form.images} onChange={(event) => setForm({ ...form, images: event.target.checked })} />
        {content.setup.acceptImages}
      </label>
      {message ? <p className={`${message.tone === "error" ? forms.error : forms.success} ${styles.wide}`} role={message.tone === "error" ? "alert" : "status"}>{message.text}</p> : null}
      </div></div>
        <footer className={items.editorFoot}>
        <button type="submit" className={forms.primaryButton} disabled={busy}>{busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null} {content.setup.save}</button>
      </footer>
    </form>
  );
}

// --- الترقيم ---

const PARTS: NumberPart[] = ["PREFIX", "YEAR", "SEQUENCE"];
const SEPARATORS: Separator[] = ["-", "/", ".", "_", ""];

function inputOf(policy: NumberingPolicy | undefined): NumberingInput {
  return policy
    ? { parts: policy.parts, prefix: policy.prefix, separator: policy.separator, padding: policy.padding, start_at: policy.start_at, reset: policy.reset, year_source: policy.year_source, entry_mode: policy.entry_mode }
    : { parts: ["PREFIX", "YEAR", "SEQUENCE"], prefix: "", separator: "-", padding: 4, start_at: 1, reset: "YEARLY", year_source: "REGISTRATION", entry_mode: "AUTO" };
}

function NumberingTab({ content, locale }: { content: Content; locale: Locale }) {
  const [policies, setPolicies] = useState<NumberingPolicy[] | null>(null);
  const [error, setError] = useState("");

  const reload = useCallback(async () => {
    const result = await archiveApi.numbering();
    if (result.ok) setPolicies(result.data);
    else setError(archiveMessage(result.error, content.errors));
  }, [content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  if (error) return <p className={forms.error} role="alert">{error}</p>;
  if (!policies) return <Loading content={content} />;
  return (
    <div className={styles.stack}>
      {(["IN", "OUT"] as Direction[]).map((direction) => (
        <NumberingDirection key={direction} direction={direction} rows={policies.filter((row) => row.direction === direction)} content={content} locale={locale} onSaved={() => void reload()} />
      ))}
    </div>
  );
}

function NumberingDirection({ direction, rows, content, locale, onSaved }: { direction: Direction; rows: NumberingPolicy[]; content: Content; locale: Locale; onSaved: () => void }) {
  const setup = content.setup;
  const dates = useDates(locale);
  const current = rows.find((row) => row.is_current);
  const [form, setForm] = useState<NumberingInput>(() => inputOf(current));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const year = new Date().getFullYear();

  function togglePart(part: NumberPart) {
    const parts = form.parts.includes(part) ? form.parts.filter((row) => row !== part) : PARTS.filter((row) => row === part || form.parts.includes(row));
    setForm({ ...form, parts });
  }

  async function publish() {
    if (!window.confirm(setup.publishConfirm)) return;
    setBusy(true);
    setMessage("");
    const result = await archiveApi.publishNumbering(direction, form);
    setBusy(false);
    if (!result.ok) {
      setErrors(fieldErrors(result.error));
      return setMessage(archiveMessage(result.error, content.errors));
    }
    setErrors({});
    onSaved();
  }

  const select = <K extends keyof NumberingInput>(key: K, choices: Record<string, string>) => (
    <label className={items.field}>
      <span><i className={items.labelIcon} aria-hidden><Settings2 size={14} /></i> {setup[key === "reset" ? "reset" : key === "year_source" ? "yearSource" : "entryMode"]}</span>
      <select value={String(form[key])} onChange={(event) => setForm({ ...form, [key]: event.target.value })}>
        {Object.entries(choices).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
      {errors[key] ? <span className={items.fieldError}>{errors[key]}</span> : null}
    </label>
  );

  return (
    <div>
      <form className={`${items.editor} ${items.qualForm} ${set.real}`} onSubmit={(event) => { event.preventDefault(); void publish(); }} noValidate>
        <FormHead icon={Hash} title={`${content.direction[direction]} · ${setup.current}: ${current ? `${setup.version} ${current.version}` : content.none}`} />
        <div className={items.body}><div className={`${items.grid3} ${set.grid}`}>
        <fieldset className={`${items.field} ${styles.wide}`} style={{ border: 0, padding: 0, margin: 0 }}>
          <legend>{setup.parts}</legend>
          <div className={styles.parts}>
            {PARTS.map((part) => (
              <label key={part} className={styles.check}>
                <input type="checkbox" checked={form.parts.includes(part)} onChange={() => togglePart(part)} /> {setup.part[part]}
              </label>
            ))}
          </div>
          {errors.parts ? <span className={items.fieldError}>{errors.parts}</span> : null}
        </fieldset>
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><Type size={14} /></i> {setup.prefix}</span>
          <input value={form.prefix} maxLength={20} dir="ltr" onChange={(event) => setForm({ ...form, prefix: event.target.value })} />
          {errors.prefix ? <span className={items.fieldError}>{errors.prefix}</span> : null}
        </label>
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><Minus size={14} /></i> {setup.separator}</span>
          <select value={form.separator} onChange={(event) => setForm({ ...form, separator: event.target.value as Separator })}>
            {SEPARATORS.map((value) => <option key={value || "none"} value={value}>{value || setup.noSeparator}</option>)}
          </select>
        </label>
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><ListOrdered size={14} /></i> {setup.padding}</span>
          <input type="number" min={0} max={12} value={form.padding} onChange={(event) => setForm({ ...form, padding: Number(event.target.value) })} />
          {errors.padding ? <span className={items.fieldError}>{errors.padding}</span> : null}
        </label>
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><ListOrdered size={14} /></i> {setup.startAt}</span>
          <input type="number" min={1} value={form.start_at} onChange={(event) => setForm({ ...form, start_at: Number(event.target.value) })} />
          {errors.start_at ? <span className={items.fieldError}>{errors.start_at}</span> : null}
        </label>
        {select("reset", setup.resetOptions)}
        {select("year_source", setup.yearOptions)}
        {select("entry_mode", setup.entryOptions)}
        <div className={`${styles.preview} ${styles.wide}`}>
          <span>{setup.example}:</span>
          <strong className={`${styles.number} ${styles.previewNumber}`}>{renderNumber(form, year, Math.max(1, form.start_at || 1)) || content.none}</strong>
        </div>
        {message ? <p className={`${forms.error} ${styles.wide}`} role="alert">{message}</p> : null}
        </div></div>
        <footer className={items.editorFoot}>
          <button type="submit" className={forms.primaryButton} disabled={busy || !form.parts.length}>{setup.publish}</button>
        </footer>
      </form>
      {rows.length > 1 ? (
        <details>
          <summary>{setup.historyTitle}</summary>
          <div className={shell.tableWrap}>
            <table className={shell.appTable}>
              <thead><tr><th scope="col">{setup.version}</th><th scope="col">{setup.example}</th><th scope="col">{content.fields.created_by}</th><th scope="col">{content.columns.date}</th></tr></thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id}>
                    <td>{row.version}{row.is_current ? ` · ${setup.current}` : ""}</td>
                    <td><span className={styles.number}>{renderNumber(row, year, row.start_at)}</span></td>
                    <td>{row.created_by?.name ?? content.none}</td>
                    <td>{dates.moment(row.created_at)}{row.retired_at ? ` → ${dates.moment(row.retired_at)}` : ""}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      ) : null}
    </div>
  );
}

// --- القوائم ---

type AnyRow = Catalogs[CatalogKind] & Record<string, unknown>;
type Draft = Record<string, string | number | boolean | null>;

const FIELDS: Record<CatalogKind, string[]> = {
  parties: ["name_ar", "name_en", "kind", "parent"],
  "letter-types": ["code", "name_ar", "name_en", "applies_to"],
  categories: ["code", "name_ar", "name_en", "parent"],
  confidentiality: ["code", "name_ar", "name_en", "rank", "required_code"],
};

function blank(kind: CatalogKind): Draft {
  if (kind === "parties") return { name_ar: "", name_en: "", kind: "OTHER", parent: null };
  if (kind === "letter-types") return { code: "", name_ar: "", name_en: "", applies_to: "BOTH" };
  if (kind === "categories") return { code: "", name_ar: "", name_en: "", parent: null };
  return { code: "", name_ar: "", name_en: "", rank: 1, required_code: "" };
}

function CatalogTab({ kind, content, locale }: { kind: CatalogKind; content: Content; locale: Locale }) {
  const setup = content.setup;
  const [rows, setRows] = useState<AnyRow[] | null>(null);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<{ id: number | null; draft: Draft } | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [showInactive, setShowInactive] = useState(false);

  const reload = useCallback(async () => {
    const result = await archiveApi.catalog(kind, true);
    if (result.ok) setRows(result.data as AnyRow[]);
    else setError(archiveMessage(result.error, content.errors));
  }, [kind, content]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  async function save() {
    if (!editing) return;
    setBusy(true);
    setError("");
    const draft = { ...editing.draft };
    if (editing.id !== null) delete draft.code;
    const result = editing.id === null
      ? await archiveApi.createRow(kind, draft as never)
      : await archiveApi.updateRow(kind, editing.id, draft as never);
    setBusy(false);
    if (!result.ok) {
      setErrors(fieldErrors(result.error));
      return setError(archiveMessage(result.error, content.errors));
    }
    setEditing(null);
    setErrors({});
    void reload();
  }

  async function toggle(row: AnyRow) {
    setError("");
    const result = await archiveApi.updateRow(kind, row.id, { is_active: !row.is_active } as never);
    if (!result.ok) return setError(archiveMessage(result.error, content.errors));
    void reload();
  }

  if (!rows) return error ? <p className={forms.error} role="alert">{error}</p> : <Loading content={content} />;
  const visible = rows.filter((row) => showInactive || row.is_active);
  const names = new Map(rows.map((row) => [row.id, rowName(row, locale)]));
  const parentOf = (row: AnyRow) => (typeof row.parent === "number" ? names.get(row.parent) ?? content.none : content.none);

  function cell(row: AnyRow, field: string) {
    if (field === "parent") return parentOf(row);
    if (field === "kind") return setup.kinds[row.kind as keyof typeof setup.kinds];
    if (field === "applies_to") return setup.applies[row.applies_to as keyof typeof setup.applies];
    if (field === "required_code") return row.required_code ? <code>{String(row.required_code)}</code> : content.none;
    if (field === "code") return <code>{String(row.code)}</code>;
    return String(row[field] ?? "") || content.none;
  }

  const label = (field: string) => ({
    name_ar: setup.nameAr, name_en: setup.nameEn, kind: setup.kind, parent: setup.parent, code: setup.code,
    applies_to: setup.appliesTo, rank: setup.rank, required_code: setup.requiredCode,
  })[field] ?? field;

  return (
    <div className={styles.stack}>
      <div className={styles.headerRow}>
        <label className={styles.check}>
          <input type="checkbox" checked={showInactive} onChange={(event) => setShowInactive(event.target.checked)} /> {setup.showInactive}
        </label>
        {!editing ? (
          <button type="button" className={forms.primaryButton} onClick={() => { setEditing({ id: null, draft: blank(kind) }); setErrors({}); }}>
            <Plus size={16} aria-hidden /> {setup.add}
          </button>
        ) : null}
      </div>
      {error ? <p className={forms.error} role="alert">{error}</p> : null}

      {editing ? (
        <form className={`${items.editor} ${items.qualForm}`} onSubmit={(event) => { event.preventDefault(); void save(); }} noValidate>
          <header className={items.editorHead}>
            <span className={items.editorIcon} aria-hidden>{(() => { const Icon = TAB_ICONS[kind]; return <Icon size={18} />; })()}</span>
            <strong>{`${editing.id ? setup.edit : setup.add} · ${setup.tabs[kind]}`}</strong>
            <button type="button" className={items.iconButton} aria-label={setup.cancel} onClick={() => { setEditing(null); setErrors({}); setError(""); }}><X size={16} /></button>
          </header>
          <div className={items.body}>
            <section className={items.formGroup}>
              <h4><b>1</b><span>{(() => { const Icon = TAB_ICONS[kind]; return <Icon size={18} aria-hidden />; })()} {setup.tabs[kind]}</span></h4>
              <div className={items.grid3}>
                {FIELDS[kind].map((field) => {
                  const Icon = CATALOG_ICONS[field] ?? Type;
                  return (
                    <label key={field} className={items.field}>
                      <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {label(field)}{field === "code" && editing.id !== null ? ` (${setup.codeFixed})` : ""}</span>
                      <CatalogInput kind={kind} field={field} value={editing.draft[field]} rows={rows} editingId={editing.id} content={content} locale={locale}
                        disabled={field === "code" && editing.id !== null}
                        onChange={(value) => setEditing({ ...editing, draft: { ...editing.draft, [field]: value } })} />
                      {errors[field] ? <small className={items.fieldError} role="alert">{errors[field]}</small> : null}
                    </label>
                  );
                })}
              </div>
            </section>
          </div>
          <footer className={items.editorFoot}>
            <button type="button" className={forms.linkButton} onClick={() => { setEditing(null); setErrors({}); setError(""); }}><X size={16} aria-hidden /> {setup.cancel}</button>
            <button type="submit" className={forms.primaryButton} disabled={busy}>{busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Save size={16} aria-hidden />} {setup.save}</button>
          </footer>
        </form>
      ) : null}

      {!visible.length ? <p className={forms.empty}>{setup.empty}</p> : (
        <div className={shell.tableWrap}>
          <table className={shell.appTable}>
            <thead>
              <tr>
                {FIELDS[kind].map((field) => <th key={field} scope="col">{label(field)}</th>)}
                <th scope="col">{content.columns.state}</th>
                <th scope="col"><span className={shell.srOnly}>{setup.edit}</span></th>
              </tr>
            </thead>
            <tbody>
              {visible.map((row) => (
                <tr key={row.id}>
                  {FIELDS[kind].map((field) => <td key={field}>{cell(row, field)}</td>)}
                  <td><span className={styles.chip} data-tone={row.is_active ? "active" : "inactive"}>{row.is_active ? setup.active : setup.inactive}</span></td>
                  <td>
                    <span className={styles.actions}>
                      <button type="button" className={forms.linkButton} onClick={() => {
                        setEditing({ id: row.id, draft: Object.fromEntries(FIELDS[kind].map((field) => [field, (row[field] ?? null) as Draft[string]])) });
                        setErrors({});
                      }}>
                        <Pencil size={14} aria-hidden /> {setup.edit}
                      </button>
                      <button type="button" className={forms.linkButton} onClick={() => void toggle(row)}>{row.is_active ? setup.deactivate : setup.activate}</button>
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function CatalogInput({ kind, field, value, rows, editingId, content, locale, disabled, onChange }: {
  kind: CatalogKind; field: string; value: Draft[string]; rows: AnyRow[]; editingId: number | null; content: Content; locale: Locale; disabled: boolean;
  onChange: (value: Draft[string]) => void;
}) {
  const setup = content.setup;
  if (field === "parent") {
    return (
      <select value={value === null ? "" : String(value)} onChange={(event) => onChange(event.target.value ? Number(event.target.value) : null)}>
        <option value="">{setup.noParent}</option>
        {rows.filter((row) => row.id !== editingId).map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
      </select>
    );
  }
  if (field === "kind" || field === "applies_to") {
    const choices = field === "kind" ? setup.kinds : setup.applies;
    return (
      <select value={String(value ?? "")} onChange={(event) => onChange(event.target.value)}>
        {Object.entries(choices).map(([key, text]) => <option key={key} value={key}>{text}</option>)}
      </select>
    );
  }
  if (field === "required_code") {
    return (
      <select value={String(value ?? "")} onChange={(event) => onChange(event.target.value)}>
        <option value="">{setup.noCode}</option>
        {["archive.view_confidential", "archive.view_secret"].map((code) => <option key={code} value={code}>{code}</option>)}
      </select>
    );
  }
  if (field === "rank") return <input type="number" min={1} value={Number(value ?? 1)} onChange={(event) => onChange(Number(event.target.value))} />;
  return <input value={String(value ?? "")} disabled={disabled} dir={field === "code" || field === "name_en" ? "ltr" : undefined}
    maxLength={field === "code" ? 50 : 255} required={field !== "name_en" || kind === "parties"} onChange={(event) => onChange(event.target.value)} />;
}
