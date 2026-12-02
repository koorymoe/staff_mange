"use client";

import {
  BadgeCheck, CalendarDays, Clock3, FileBadge, FileText, Hash, Layers, Link2, ListChecks, LoaderCircle, Lock, NotebookPen, Paperclip, Pencil, Plus, Save,
  ShieldX, Trash2, Unlock, UploadCloud, Users, X, type LucideIcon,
} from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { academicApi, EVIDENCE_KIND, type AcademicItem, type AcademicSection as Section } from "@/lib/academic";
import { documentsApi, hrApi, type DocumentInput } from "@/lib/hr";
import UniversityPicker from "./UniversityPicker";
import styles from "./academic.module.css";
import items from "../items.module.css";
import forms from "../../../contact-methods/contact-methods.module.css";

// --- قسم أكاديمي عام (تدريس، بحوث، دورات، إشراف): قائمة وإضافة وتعديل، مع رفع وثيقة إثبات تُوثَّق في الوثائق ---

export type FieldSpec = {
  name: string; label: [string, string]; type: "text" | "textarea" | "date" | "number" | "url" | "select" | "institution";
  options?: [string, string, string][]; required?: boolean; wide?: boolean; dir?: "ltr";
  group?: [string, string];
};
export type SectionSpec = {
  section: Section; icon: LucideIcon; title: [string, string]; empty: [string, string]; add: [string, string];
  fields: FieldSpec[]; headline: (item: AcademicItem) => string; sub: (item: AcademicItem, ar: boolean) => string;
  groupBy?: (item: AcademicItem) => [string, string];
};

const VERIFY: Record<string, { icon: LucideIcon; label: [string, string] }> = {
  VERIFIED: { icon: BadgeCheck, label: ["موثّق", "Verified"] },
  PENDING: { icon: Clock3, label: ["إثباته بانتظار التوثيق", "Proof pending"] },
  REJECTED: { icon: ShieldX, label: ["إثباته مرفوض", "Proof rejected"] },
  UNVERIFIED: { icon: Paperclip, label: ["بلا إثبات موثّق", "No verified proof"] },
};

export default function AcademicSection({ userId, locale, spec, onChanged }: {
  userId: number | "me"; locale: Locale; spec: SectionSpec; onChanged: () => void;
}) {
  const ar = locale === "ar";
  const [rows, setRows] = useState<AcademicItem[] | null>(null);
  const [canEdit, setCanEdit] = useState(false);
  const [editing, setEditing] = useState<AcademicItem | "new" | null>(null);
  const [notice, setNotice] = useState("");
  const [canManage, setCanManage] = useState(false);
  const [enabling, setEnabling] = useState(false);
  const mine = userId === "me";

  useEffect(() => {
    if (!mine || canEdit) return;
    let live = true;
    void hrApi.policy().then((result) => { if (live && result.ok) setCanManage(result.data.can_manage); });
    return () => { live = false; };
  }, [mine, canEdit]);

  async function enable() {
    setEnabling(true);
    const result = await hrApi.savePolicy({ [spec.section]: "direct" });
    setEnabling(false);
    if (result.ok) { setNotice(ar ? "فُعّل: يستطيع الموظفون الآن الإضافة في هذا القسم، وتبقى غير موثّقة حتى تراجعها الموارد البشرية." : "Enabled for staff."); void load(); }
  }

  const load = useCallback(async () => {
    const result = await academicApi.list(userId, spec.section);
    setRows(result.ok ? result.data.results : []);
    setCanEdit(result.ok && result.data.can_edit);
  }, [userId, spec.section]);

  useEffect(() => {
    void load();
  }, [load]);

  async function remove(item: AcademicItem) {
    if (!window.confirm(ar ? "حذف هذا السجل؟ وثيقة إثباته تبقى في الوثائق." : "Delete this record? Its proof stays in documents.")) return;
    const result = await academicApi.remove(userId, spec.section, item.id);
    if (result.ok) { setNotice(ar ? "حُذف السجل." : "Deleted."); void load(); onChanged(); }
    else setNotice(result.error.kind === "forbidden" ? (result.error.detail ?? "") : ar ? "تعذّر الحذف." : "Failed.");
  }

  if (rows === null) return <LoaderCircle size={18} className={styles.spin} aria-hidden />;
  const groups = spec.groupBy
    ? Object.entries(rows.reduce<Record<string, { label: [string, string]; rows: AcademicItem[] }>>((acc, row) => {
      const [key, label] = spec.groupBy!(row);
      (acc[key] ??= { label: [label, label], rows: [] }).rows.push(row);
      return acc;
    }, {}))
    : [["all", { label: ["", ""] as [string, string], rows }] as const];

  return (
    <section className={styles.section}>
      <header className={styles.sectionHead}>
        <h3><spec.icon size={18} aria-hidden /> {spec.title[ar ? 0 : 1]} <span className={styles.count}>{rows.length}</span></h3>
        {canEdit && editing === null ? (
          <button type="button" className={styles.primary} onClick={() => { setNotice(""); setEditing("new"); }}>
            <Plus size={16} aria-hidden /> {spec.add[ar ? 0 : 1]}
          </button>
        ) : null}
      </header>
      {mine && !canEdit ? (
        <div className={styles.locked}>
          <Lock size={16} aria-hidden />
          <span>{ar ? "هذا القسم مقفول على الموظفين حسب سياسة الملف؛ الموارد البشرية تضيف فيه." : "This section is closed to staff by the profile policy."}</span>
          {canManage ? (
            <button type="button" className={styles.primary} onClick={() => void enable()} disabled={enabling}>
              {enabling ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Unlock size={15} aria-hidden />}
              {ar ? "فعّل الإضافة للموظفين" : "Let staff add here"}
            </button>
          ) : null}
        </div>
      ) : null}
      {notice ? <p className={styles.notice}>{notice}</p> : null}
      {editing !== null ? (
        <ItemForm key={editing === "new" ? "new" : editing.id} userId={userId} locale={locale} spec={spec} item={editing === "new" ? null : editing}
          onDone={(message) => { setEditing(null); if (message) setNotice(message); void load(); onChanged(); }} />
      ) : null}
      {rows.length === 0 && editing === null ? <p className={styles.empty}>{spec.empty[ar ? 0 : 1]}</p> : null}
      {groups.map(([key, group]) => (
        <div key={key} className={styles.group}>
          {spec.groupBy ? <h4 className={styles.groupTitle}>{group.label[0]} <span className={styles.count}>{group.rows.length}</span></h4> : null}
          <ul className={styles.list}>
            {group.rows.map((item) => {
              const state = VERIFY[item.verification] ?? VERIFY.UNVERIFIED;
              return (
                <li key={item.id} className={styles.item} data-verification={item.verification}>
                  <div className={styles.itemText}>
                    <strong>{spec.headline(item)}</strong>
                    <span>{spec.sub(item, ar)}</span>
                    <span className={styles.badge} data-verification={item.verification}>
                      <state.icon size={12} aria-hidden /> {state.label[ar ? 0 : 1]}
                    </span>
                  </div>
                  {canEdit ? (
                    <span className={styles.actions}>
                      <button type="button" onClick={() => { setNotice(""); setEditing(item); }} aria-label={ar ? "تعديل" : "Edit"} title={ar ? "تعديل" : "Edit"}><Pencil size={15} /></button>
                      <button type="button" data-danger onClick={() => void remove(item)} aria-label={ar ? "حذف" : "Delete"} title={ar ? "حذف" : "Delete"}><Trash2 size={15} /></button>
                    </span>
                  ) : null}
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </section>
  );
}

// أيقونات المجموعات والحقول: نفس شكل استمارة الشهادة
const GROUP_ICONS: Record<string, LucideIcon> = {
  "الأساس": FileBadge, Basics: FileBadge, "الفترة": CalendarDays, Period: CalendarDays, "تفاصيل أخرى": Layers, "More details": Layers,
  "النشر": FileText, Publication: FileText, "الباحثون": Users, Authors: Users, "الطالب والرسالة": Users, "Student and thesis": Users,
};
const TYPE_ICONS: Record<FieldSpec["type"], LucideIcon> = {
  text: FileText, textarea: NotebookPen, date: CalendarDays, number: Hash, url: Link2, select: ListChecks, institution: Layers,
};

function ItemForm({ userId, locale, spec, item, onDone }: {
  userId: number | "me"; locale: Locale; spec: SectionSpec; item: AcademicItem | null; onDone: (message?: string) => void;
}) {
  const ar = locale === "ar";
  const [value, setValue] = useState<Record<string, string>>(() => Object.fromEntries(spec.fields.map((field) => {
    const current = item?.[field.name];
    return [field.name, current === null || current === undefined ? (field.type === "select" ? field.options?.[0]?.[0] ?? "" : "") : String(current)];
  })));
  const [file, setFile] = useState<File | null>(null);
  const [picked, setPicked] = useState<Record<string, { institution: number | null; college: string }>>({});
  const [errors, setErrors] = useState<Record<string, string[]>>({});
  const [saving, setSaving] = useState(false);
  const [another, setAnother] = useState(false);
  const [note, setNote] = useState("");
  const [round, setRound] = useState(0);
  const blankValue = () => Object.fromEntries(spec.fields.map((field) => [field.name, field.type === "select" ? field.options?.[0]?.[0] ?? "" : ""]));

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    const again = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("data-again") === "1";
    setAnother(again);
    setNote("");
    setSaving(true);
    setErrors({});
    const input: Record<string, unknown> = {};
    for (const field of spec.fields) {
      const raw = value[field.name] ?? "";
      input[field.name] = field.type === "date" ? raw || null : field.type === "number" ? (raw === "" ? null : Number(raw)) : raw;
    }
    if (file) {
      // الإثبات وثيقة في نظام الوثائق: تُرفع أولاً ثم تُربط، فتمر بقواعده (لا يوثّقها رافعها، نسخ، تدقيق)
      const blank: DocumentInput = { kind: EVIDENCE_KIND[spec.section] as DocumentInput["kind"], title: "", number: "", issuer: "",
        issuing_institution: null, issue_date: null, expiry_date: null, qualification: null, notes: "" };
      const uploaded = await documentsApi.create(userId, blank, file);
      if (!uploaded.ok) {
        setSaving(false);
        setErrors(uploaded.error.kind === "validation" ? { file: Object.values(uploaded.error.fields).flat() }
          : { detail: [uploaded.error.kind === "forbidden" ? (ar ? "رفع الإثبات غير متاح لك حسب سياسة الوثائق." : "Uploading proof is not allowed for you.") : ar ? "تعذّر رفع الإثبات." : "Upload failed."] });
        return;
      }
      input.evidence = uploaded.data.id;
    }
    const result = item ? await academicApi.update(userId, spec.section, item.id, input) : await academicApi.create(userId, spec.section, input);
    setSaving(false);
    if (result.ok && again && !item) {
      setValue(blankValue());
      setFile(null);
      setPicked({});
      setRound((current) => current + 1);
      return setNote(ar ? "حُفظ. أضف التالي." : "Saved. Add the next one.");
    }
    if (result.ok) return onDone(ar ? "حُفظ." : "Saved.");
    setErrors(result.error.kind === "validation" ? result.error.fields : { detail: [result.error.kind === "forbidden" ? (result.error.detail ?? "") : ar ? "تعذّر الحفظ." : "Failed."] });
  }

  return (
    <form key={round} className={`${items.editor} ${items.qualForm}`} onSubmit={(event) => void submit(event)} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><spec.icon size={18} /></span>
        <strong>{item ? (ar ? "تعديل" : "Edit") : spec.add[ar ? 0 : 1]}</strong>
        <button type="button" className={items.iconButton} onClick={() => onDone(note || undefined)} aria-label={ar ? "إغلاق" : "Close"}><X size={16} /></button>
      </header>
      <div className={items.body}>
      {Object.entries(spec.fields.reduce<Record<string, FieldSpec[]>>((groups, field) => {
        const key = field.group ? field.group[ar ? 0 : 1] : "";
        (groups[key] ??= []).push(field);
        return groups;
      }, {})).map(([group, fields], index) => {
        const GroupIcon = GROUP_ICONS[group] ?? FileBadge;
        return (
      <section key={group} className={items.formGroup}>
        <h4><b>{index + 1}</b><span><GroupIcon size={18} aria-hidden /> {group || (ar ? "البيانات" : "Details")}</span></h4>
      <div className={items.grid3}>
        {fields.map((field) => {
          const Icon = TYPE_ICONS[field.type];
          return field.type === "institution" ? (
          <div key={field.name} className={items.wide}>
            <UniversityPicker locale={ar ? "ar" : "en"} label={`${field.label[ar ? 0 : 1]}${field.required ? " *" : ""}`}
              value={{ institution: picked[field.name]?.institution ?? null, name: value[field.name] ?? "", country: "", college: picked[field.name]?.college ?? "" }}
              error={errors[field.name]?.[0]} withCollege
              onChange={(next) => {
                setPicked((current) => ({ ...current, [field.name]: { institution: next.institution, college: next.college ?? "" } }));
                // يُحفظ نصاً: «الجامعة - الكلية»
                setValue((current) => ({ ...current, [field.name]: next.college ? `${next.name} - ${next.college}` : next.name }));
              }} />
          </div>
        ) : (
          <label key={field.name} className={`${items.field} ${field.wide || field.type === "textarea" ? items.wide : ""}`}>
            <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {field.label[ar ? 0 : 1]}{field.required ? " *" : ""}</span>
            {field.type === "textarea" ? (
              <textarea rows={3} value={value[field.name]} onChange={(event) => setValue({ ...value, [field.name]: event.target.value })} />
            ) : field.type === "select" ? (
              <select value={value[field.name]} onChange={(event) => setValue({ ...value, [field.name]: event.target.value })}>
                {field.options!.map(([key, labelAr, labelEn]) => <option key={key} value={key}>{ar ? labelAr : labelEn}</option>)}
              </select>
            ) : (
              <input type={field.type} dir={field.dir} value={value[field.name]} min={field.type === "number" ? 0 : undefined}
                onChange={(event) => setValue({ ...value, [field.name]: event.target.value })} aria-invalid={Boolean(errors[field.name]) || undefined} />
            )}
            {errors[field.name] ? <small className={items.fieldError}>{errors[field.name][0]}</small> : null}
          </label>
        );
        })}
      </div>
      </section>
        );
      })}
      <section className={items.formGroup}>
        <h4><b>{new Set(spec.fields.map((field) => field.group?.[0] ?? "")).size + 1}</b><span><UploadCloud size={18} aria-hidden /> {ar ? "الإثبات" : "Proof"}</span></h4>
      <div className={items.grid3}>
        <label className={`${items.field} ${items.wide}`}>
          <span><i className={items.labelIcon} aria-hidden><Paperclip size={14} /></i> {ar ? "وثيقة الإثبات (PDF أو صورة)" : "Proof (PDF or image)"}{item?.evidence ? ` — ${ar ? "مرفوعة" : "uploaded"}: ${item.evidence.original_name}` : ""}</span>
          <input type="file" accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png" onChange={(event) => setFile(event.target.files?.[0] ?? null)} />
          <small className={styles.hint}>{ar ? "تُضاف إلى الوثائق وتُحسب موثّقة بعد مراجعتها من الموارد البشرية." : "Added to documents; counts once HR verifies it."}</small>
          {errors.file ? <small className={items.fieldError}>{errors.file[0]}</small> : null}
        </label>
      </div>
      </section>
      </div>
      {errors.detail || errors.non_field_errors ? <p className={forms.error}>{(errors.detail ?? errors.non_field_errors)[0]}</p> : null}
      <footer className={items.editorFoot}>
        {note ? <span className={items.savedNote} role="status">{note}</span> : null}
        <button type="button" className={forms.linkButton} onClick={() => onDone(note || undefined)}><X size={16} aria-hidden /> {ar ? "إلغاء" : "Cancel"}</button>
        {item ? null : (
          <button type="submit" data-again="1" className={items.againButton} disabled={saving}>
            {saving && another ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Plus size={16} aria-hidden />} {ar ? "حفظ وإضافة أخرى" : "Save & add another"}</button>
        )}
        <button type="submit" className={forms.primaryButton} disabled={saving}>
          {saving && !another ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Save size={16} aria-hidden />} {ar ? "حفظ" : "Save"}
        </button>
      </footer>
    </form>
  );
}
