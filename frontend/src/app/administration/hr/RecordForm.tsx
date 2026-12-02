"use client";

import { BriefcaseBusiness, CalendarDays, ChevronDown, Crown, HeartPulse, IdCard, LoaderCircle, MapPin, Pencil, Save, Send, ShieldAlert, Syringe, UserRound, UsersRound, X } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { EMPLOYMENT_TYPES, HEALTH_FLAGS, geoApi, inputOf, joinDate, listOf, serviceLength, splitDate, type EmploymentType, type Division, type PersonalRecord, type RecordInput } from "@/lib/hr";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "./record.module.css";

type Content = Dictionary["home"]["hr"]["record"];
type Props = {
  content: Content;
  locale: Locale;
  record: PersonalRecord | null;
  editable: boolean;
  onSave?: (input: RecordInput) => Promise<ApiError | null>;
  // ما يُسمح في كل قسم (سياسة الملف للموظف، أو صلاحيات القسم للموارد البشرية). غيابه = كل الأقسام بحسب editable.
  modes?: Partial<Record<RecordPartKey, SectionMode>>;
  // استثناءات الحقول (للموظف على ملفه): الحقل → خياره بعد تطبيق خيار قسمه.
  fieldModes?: Record<string, SectionMode>;
  /** كارتات مفتوحة بشبكة (الملف الشخصي) بدل أقسام مطوية */
  cards?: boolean;
  /** الأقسام المعروضة فقط (الملف الشخصي) */
  only?: string[];
};

const PART_FIELDS: Record<RecordPartKey, string[]> = {
  name: ["first_name_ar", "second_name_ar", "third_name_ar", "fourth_name_ar", "surname_ar", "first_name_en", "second_name_en", "third_name_en", "fourth_name_en", "surname_en"],
  mother: ["mother_first_name_ar", "mother_second_name_ar", "mother_third_name_ar", "mother_first_name_en", "mother_second_name_en", "mother_third_name_en"],
  birth: ["birth_date", "birth_governorate", "birth_district", "nearest_landmark"],
  health: ["has_chronic_disease", "chronic_disease_name", "needs_treatment", "is_contagious", "health_notes"],
  employment: ["job_title", "employment_type", "appointment_date", "job_grade", "grade_step"],
};
const EDITS = (mode: SectionMode | undefined) => mode === "request" || mode === "direct";

export type SectionMode = "hidden" | "view" | "request" | "direct";
export type RecordPartKey = "name" | "mother" | "birth" | "health" | "employment";

const EN_HINTS: Record<string, string> = { first_name: "First Name", second_name: "Second Name", third_name: "Third Name", fourth_name: "Fourth Name", surname: "Last Name" };
const NAME_ROWS = ["first_name", "second_name", "third_name", "fourth_name", "surname"] as const;
const MOTHER_ROWS = ["mother_first_name", "mother_second_name", "mother_third_name"] as const;
const HEALTH_ICONS = { has_chronic_disease: HeartPulse, needs_treatment: Syringe, is_contagious: ShieldAlert };
const YEAR_NOW = new Date().getFullYear();
const SECTION_INDEX: Record<string, number> = { name: 0, mother: 1, birth: 2, health: 3, employment: 4 };

// --- الملف الشخصي في صفحة واحدة: الأسماء، اسم الأم، الولادة، الحالة الصحية ---

export default function RecordForm({ content, locale, record, editable, onSave, modes, fieldModes, cards = false, only }: Props) {
  const [values, setValues] = useState<RecordInput>(() => inputOf(record));
  const [date, setDate] = useState(() => splitDate(record?.birth_date));
  const [governorates, setGovernorates] = useState<Division[]>([]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const [open, setOpen] = useState<Set<string>>(() => new Set(cards ? ["name", "mother", "birth", "health", "employment"] : []));
  // --- ملف محفوظ: الأقسام مقفلة، وزر «تعديل» يفتح قسماً واحداً ويرسل تغييره للموافقة ---
  const [editing, setEditing] = useState<string | null>(null);
  const saved = record !== null;
  const modeOf = (key: string) => modes?.[key as RecordPartKey];
  const fieldOk = (field: string) => !fieldModes || EDITS(fieldModes[field]);
  const allowed = (key: string) => editable && (!modes || EDITS(modeOf(key))
    || (fieldModes !== undefined && (PART_FIELDS[key as RecordPartKey] ?? []).some((field) => EDITS(fieldModes[field]))));
  const can = (key: string) => allowed(key) && (!saved || editing === key);
  const canField = (key: string, field: string) => can(key) && fieldOk(field);
  const direct = editing !== null && modeOf(editing) === "direct";
  const startEdit = (key: string) => {
    setMessage(null);
    if (editing !== null && editing !== key) {
      setValues(inputOf(record));
      setDate(splitDate(record?.birth_date));
      setErrors({});
    }
    setEditing(key);
    setOpen((current) => new Set([...current, key]));
    window.setTimeout(() => {
      const field = document.querySelector<HTMLElement>(`#record-part-${SECTION_INDEX[key]} input:not([readonly]), #record-part-${SECTION_INDEX[key]} select`);
      field?.focus();
    }, 50);
  };
  const cancelEdit = () => {
    setValues(inputOf(record));
    setDate(splitDate(record?.birth_date));
    setErrors({});
    setEditing(null);
  };
  const toggle = (key: string) => setOpen((current) => {
    const next = new Set(current);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    return next;
  });
  const placeName = (place: { name_ar: string; name_en: string }) => (locale === "ar" ? place.name_ar : place.name_en || place.name_ar);

  useEffect(() => {
    if (!editable) return;
    let live = true;
    void geoApi.countries().then(async (result) => {
      if (!result.ok || !live) return;
      const iraq = listOf(result.data).find((row) => row.code === "IQ");
      if (!iraq) return;
      const top = await geoApi.divisions({ country: iraq.id });
      if (live && top.ok) setGovernorates(listOf(top.data));
    });
    return () => {
      live = false;
    };
  }, [editable]);

  const set = <K extends keyof RecordInput>(key: K, value: RecordInput[K]) => setValues((current) => ({ ...current, [key]: value }));

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!onSave) return;
    setSaving(true);
    setMessage(null);
    const error = await onSave({ ...values, birth_date: joinDate(date) });
    setSaving(false);
    if (!error) {
      setErrors({});
      setEditing(null);
      if (saved) {
        setValues(inputOf(record));
        setDate(splitDate(record?.birth_date));
      }
      return setMessage({ tone: "success", text: saved && !direct ? content.sentForApproval : content.saved });
    }
    if (error.kind === "validation") {
      const found = Object.fromEntries(Object.entries(error.fields).map(([key, list]) => [key, list.join(" ")]));
      setErrors(found);
      setOpen((current) => new Set([...current, ...Object.keys(found).map(sectionOf)]));
      return setMessage({ tone: "error", text: content.fixErrors });
    }
    setMessage({ tone: "error", text: error.kind === "forbidden" ? content.denied : content.failed });
  }

  // --- ملخص كل قسم وهو مطوي ---
  const joined = (rows: readonly string[]) => rows.map((row) => values[`${row}_ar` as keyof RecordInput]).filter(Boolean).join(" ");
  const governorateName = governorates.find((row) => row.id === values.birth_governorate) ?? record?.birth_governorate ?? null;
  const parts = joinDate(date);
  const summaries = {
    name: joined(NAME_ROWS),
    mother: joined(MOTHER_ROWS),
    birth: [parts ? `${date.day} ${content.months[Number(date.month) - 1]} ${date.year}` : "", governorateName ? placeName(governorateName) : "",
      ].filter(Boolean).join(" · "),
    health: HEALTH_FLAGS.filter((flag) => values[flag]).map((flag) => (flag === "has_chronic_disease" && values.chronic_disease_name
      ? `${content.fields[flag]}: ${values.chronic_disease_name}` : content.fields[flag])).join(" · ") || content.healthy,
    employment: [values.job_title, values.employment_type ? content.employment.types[values.employment_type as EmploymentType] : "",
      values.job_grade ? `${content.employment.job_grade} ${values.job_grade}` : ""].filter(Boolean).join(" · "),
  };
  const service = serviceLength(values.appointment_date);
  const block = (key: keyof typeof summaries, icon: ReactNode, index: number, children: ReactNode) => modeOf(key) === "hidden" || (only && !only.includes(key)) ? null : (
    <Block key={key} icon={icon} title={content.sections[key]} summary={summaries[key] || content.notFilled} index={index}
      open={open.has(key)} onToggle={() => toggle(key)} broken={Object.keys(errors).some((field) => sectionOf(field) === key)}
      editing={editing === key}>
      {children}
      {allowed(key) && saved ? (
        <div className={styles.editBar}>
          {editing === key ? (
            <>
              <button type="submit" className={forms.primaryButton} disabled={saving}>
                {saving ? <LoaderCircle className={shell.spinner} size={15} aria-hidden /> : <Send size={15} aria-hidden />}
                {saving ? content.saving : modeOf(key) === "direct" ? (locale === "ar" ? "حفظ" : "Save") : content.sendForApproval}
              </button>
              <button type="button" className={forms.linkButton} onClick={cancelEdit} disabled={saving}><X size={14} aria-hidden /> {content.cancelEdit}</button>
              {modeOf(key) === "direct" ? null : <span className={styles.editHint}>{content.approvalHint}</span>}
            </>
          ) : (
            <button type="button" className={styles.editButton} onClick={() => startEdit(key)}>
              <Pencil size={14} aria-hidden /> {content.edit}
            </button>
          )}
        </div>
      ) : null}
    </Block>
  );

  // --- جدول الأسماء: كل صف جزء من الاسم، بالعربي والإنجليزي ---
  // --- القراءة: قائمة نظيفة بالأجزاء المعبّأة فقط، أو رسالة واحدة إن كان القسم فارغاً ---
  const nameView = (rows: readonly string[]) => {
    const filled = rows.filter((row) => values[`${row}_ar` as keyof RecordInput] || values[`${row}_en` as keyof RecordInput]);
    // كارتات الملف الشخصي: الاسم بسطر عربي وسطر إنكليزي بدل جدول الأجزاء
    if (cards) {
      const ar = rows.map((row) => values[`${row}_ar` as keyof RecordInput]).filter(Boolean).join(" ");
      const en = rows.map((row) => values[`${row}_en` as keyof RecordInput]).filter(Boolean).join(" ");
      const mother = rows === MOTHER_ROWS;
      return (
        <dl className={styles.nameView}>
          <div><dt>{mother ? content.sections.mother : `${content.sections.name} (${content.arabic})`}</dt><dd><span>{ar || "—"}</span></dd></div>
          {en || !mother ? <div><dt>{mother ? content.english : `${content.sections.name} (${content.english})`}</dt><dd><bdi dir="ltr">{en || "—"}</bdi></dd></div> : null}
        </dl>
      );
    }
    // كل الأجزاء تظهر حتى الفارغة، حتى يعرف الموظف ما المطلوب ومن يملؤه
    return (
      <>
      {!filled.length ? <p className={styles.emptyPart}>{locale === "ar"
        ? "ما معبّأ بعد. هذا القسم تملؤه الموارد البشرية (أو تطلب تعديله إذا السياسة تسمح)."
        : "Not filled yet. HR fills this section (or you request a change if the policy allows)."}</p> : null}
      <dl className={styles.nameView}>
        {rows.map((row) => (
          <div key={row}>
            <dt>{content.parts[row as keyof Content["parts"]]}</dt>
            <dd>
              <span>{String(values[`${row}_ar` as keyof RecordInput] ?? "") || "—"}</span>
              {values[`${row}_en` as keyof RecordInput] ? <bdi dir="ltr">{String(values[`${row}_en` as keyof RecordInput])}</bdi> : null}
            </dd>
          </div>
        ))}
      </dl>
      </>
    );
  };

  const nameTable = (rows: readonly string[], key: string) => !can(key) ? nameView(rows) : (
    <div className={styles.nameTable}>
      <span className={styles.nameHead} aria-hidden />
      <span className={styles.nameHead}><b className={styles.langBadge}>AR</b> {locale === "ar" ? (rows === MOTHER_ROWS ? "بالعربي" : "الاسم بالعربي") : content.arabic}</span>
      <span className={styles.nameHead}><b className={styles.langBadge}>EN</b> {locale === "ar" ? (rows === MOTHER_ROWS ? "بالإنكليزي" : "الاسم بالإنكليزي") : content.english}</span>
      {rows.map((row) => {
        const ar = `${row}_ar` as keyof RecordInput;
        const en = `${row}_en` as keyof RecordInput;
        return (
          <div key={row} className={styles.nameRow}>
            <span className={styles.nameLabel}>{row === "surname" ? <Crown size={16} aria-hidden /> : <UserRound size={16} aria-hidden />} {content.parts[row as keyof Content["parts"]]}</span>
            {[ar, en].map((field, index) => (
              <span key={field} className={styles.cell}>
                {!canField(key, String(field)) ? (
                  <span className={styles.readValue} dir={index ? "ltr" : "rtl"} data-empty={!values[field] || undefined}>
                    {String(values[field] ?? "") || "—"}
                  </span>
                ) : <input value={String(values[field] ?? "")} dir={index ? "ltr" : "rtl"} maxLength={100}
                  placeholder={index ? (EN_HINTS[row] ?? "") : locale === "ar" ? `أدخل ${content.parts[row as keyof Content["parts"]]} بالعربي` : ""}
                  aria-label={`${content.parts[row as keyof Content["parts"]]} — ${index ? content.english : content.arabic}`}
                  aria-invalid={!!errors[field] || undefined} onChange={(event) => set(field, event.target.value as never)} />}
                {errors[field] ? <small className={styles.error}>{errors[field]}</small> : null}
              </span>
            ))}
          </div>
        );
      })}
    </div>
  );

  return (
    <form className={cards ? `${styles.form} ${styles.cards}` : styles.form} onSubmit={submit} noValidate>
      {block("name", <IdCard size={17} />, 0, nameTable(NAME_ROWS, "name"))}

      {block("mother", <UsersRound size={17} />, 1, nameTable(MOTHER_ROWS, "mother"))}

      {block("birth", <CalendarDays size={17} />, 2, <>
        <div className={styles.birthGrid}>
          <div className={styles.field}>
            <span>{content.fields.birth_date}</span>
            {canField("birth", "birth_date") ? (
              <div className={styles.dateParts}>
                <select aria-label={content.day} value={date.day} onChange={(event) => setDate({ ...date, day: event.target.value })}>
                  <option value="">{content.day}</option>
                  {Array.from({ length: 31 }, (_, index) => <option key={index} value={index + 1}>{index + 1}</option>)}
                </select>
                <select aria-label={content.month} value={date.month} onChange={(event) => setDate({ ...date, month: event.target.value })}>
                  <option value="">{content.month}</option>
                  {content.months.map((label, index) => <option key={label} value={index + 1}>{label}</option>)}
                </select>
                <select aria-label={content.year} value={date.year} onChange={(event) => setDate({ ...date, year: event.target.value })}>
                  <option value="">{content.year}</option>
                  {Array.from({ length: YEAR_NOW - 1899 }, (_, index) => YEAR_NOW - index).map((year) => <option key={year} value={year}>{year}</option>)}
                </select>
              </div>
            ) : (
              <input readOnly value={record?.birth_date ? new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "long" }).format(new Date(`${record.birth_date}T00:00:00`)) : ""} />
            )}
            {errors.birth_date ? <small className={styles.error}>{errors.birth_date}</small> : null}
          </div>

          <label className={styles.field}>
            <span>{content.fields.birth_governorate}</span>
            {canField("birth", "birth_governorate") ? (
              <select value={values.birth_governorate ?? ""} aria-invalid={!!errors.birth_governorate || undefined}
                onChange={(event) => set("birth_governorate", event.target.value ? Number(event.target.value) : null)}>
                <option value="">{content.choose}</option>
                {governorates.map((row) => <option key={row.id} value={row.id}>{placeName(row)}</option>)}
              </select>
            ) : <input readOnly value={record?.birth_governorate ? placeName(record.birth_governorate) : ""} />}
            {errors.birth_governorate ? <small className={styles.error}>{errors.birth_governorate}</small> : null}
          </label>


          <label className={`${styles.field} ${styles.wide}`}>
            <span><MapPin size={13} aria-hidden /> {content.fields.nearest_landmark}</span>
            <input value={values.nearest_landmark ?? ""} readOnly={!canField("birth", "nearest_landmark")} maxLength={255} placeholder={canField("birth", "nearest_landmark") ? content.landmarkHint : ""}
              onChange={(event) => set("nearest_landmark", event.target.value)} />
          </label>
        </div>
      </>)}

      {block("health", <HeartPulse size={17} />, 3, <>
        <ul className={styles.healthList}>
          {HEALTH_FLAGS.map((flag) => {
            const Icon = HEALTH_ICONS[flag];
            const on = Boolean(values[flag]);
            const withName = flag === "has_chronic_disease" && on;
            return (
              <li key={flag} className={styles.healthRow} data-on={on || undefined}>
                <span className={styles.healthIcon} aria-hidden><Icon size={16} /></span>
                <span className={styles.healthLabel}>{content.fields[flag]}</span>
                {withName ? (
                  <span className={styles.healthName}>
                    <input value={values.chronic_disease_name ?? ""} readOnly={!canField("health", "chronic_disease_name")} maxLength={255}
                      placeholder={canField("health", "chronic_disease_name") ? content.diseaseHint : ""} aria-label={content.fields.chronic_disease_name}
                      aria-invalid={!!errors.chronic_disease_name || undefined} onChange={(event) => set("chronic_disease_name", event.target.value)} />
                    {errors.chronic_disease_name ? <small className={styles.error}>{errors.chronic_disease_name}</small> : null}
                  </span>
                ) : <span className={styles.healthSpacer} />}
                <button type="button" role="switch" aria-checked={on} aria-label={content.fields[flag]} className={styles.switch}
                  disabled={!canField("health", flag)} onClick={() => set(flag, !on)}>
                  <span className={styles.switchText}>{on ? content.yes : content.no}</span>
                  <span className={styles.switchKnob} aria-hidden />
                </button>
              </li>
            );
          })}
        </ul>
      </>)}

      {block("employment", <BriefcaseBusiness size={17} />, 4, <>
        <div className={styles.employmentGrid}>
          <label className={styles.field}>
            <span>{content.employment.job_title}</span>
            <input value={values.job_title ?? ""} readOnly={!canField("employment", "job_title")} maxLength={150}
              aria-invalid={!!errors.job_title || undefined} onChange={(event) => set("job_title", event.target.value)} />
            {errors.job_title ? <small className={styles.error}>{errors.job_title}</small> : null}
          </label>
          <label className={styles.field}>
            <span>{content.employment.employment_type}</span>
            <select value={values.employment_type ?? ""} disabled={!canField("employment", "employment_type")}
              onChange={(event) => set("employment_type", event.target.value as EmploymentType | "")}>
              <option value="">{content.employment.choose}</option>
              {EMPLOYMENT_TYPES.map((key) => <option key={key} value={key}>{content.employment.types[key]}</option>)}
            </select>
          </label>
          <label className={styles.field}>
            <span>{content.employment.appointment_date}</span>
            <input type="date" value={values.appointment_date ?? ""} readOnly={!canField("employment", "appointment_date")}
              aria-invalid={!!errors.appointment_date || undefined} onChange={(event) => set("appointment_date", event.target.value || null)} />
            {errors.appointment_date ? <small className={styles.error}>{errors.appointment_date}</small> : null}
          </label>
          <label className={styles.field}>
            <span>{content.employment.job_grade}</span>
            <input type="number" min={1} max={10} value={values.job_grade ?? ""} readOnly={!canField("employment", "job_grade")}
              aria-invalid={!!errors.job_grade || undefined} onChange={(event) => set("job_grade", event.target.value ? Number(event.target.value) : null)} />
            {errors.job_grade ? <small className={styles.error}>{errors.job_grade}</small> : null}
          </label>
          <label className={styles.field}>
            <span>{content.employment.grade_step}</span>
            <input type="number" min={1} max={11} value={values.grade_step ?? ""} readOnly={!canField("employment", "grade_step")}
              aria-invalid={!!errors.grade_step || undefined} onChange={(event) => set("grade_step", event.target.value ? Number(event.target.value) : null)} />
            {errors.grade_step ? <small className={styles.error}>{errors.grade_step}</small> : null}
          </label>
          <div className={styles.field}>
            <span>{content.employment.service}</span>
            <strong>{service ? content.employment.serviceValue.replace("{y}", String(service.years)).replace("{m}", String(service.months)) : "—"}</strong>
          </div>
        </div>
      </>)}

      {message ? <p className={message.tone === "success" ? forms.success : forms.error} role={message.tone === "success" ? "status" : "alert"}>{message.text}</p> : null}

      {editable && !saved ? (
        <div className={styles.actions}>
          <button type="submit" className={forms.primaryButton} disabled={saving}>
            {saving ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Save size={16} aria-hidden />}
            {saving ? content.saving : content.save}
          </button>
        </div>
      ) : null}
    </form>
  );
}

function sectionOf(field: string): string {
  if (field.startsWith("mother_")) return "mother";
  if (["job_title", "employment_type", "appointment_date", "job_grade", "grade_step"].includes(field)) return "employment";
  if (field.startsWith("birth_") || field === "nearest_landmark") return "birth";
  if (field.startsWith("has_") || field.startsWith("needs_") || field.startsWith("is_") || field.startsWith("chronic_") || field === "health_notes") return "health";
  return "name";
}

// --- قسم قابل للطي: عنوان وملخص، ويُفتح للتعبئة ---

function Block({ icon, title, summary, index, open, onToggle, broken, editing, children }: {
  icon: ReactNode; title: string; summary: string; index: number; open: boolean; onToggle: () => void; broken: boolean; editing: boolean;
  children: ReactNode;
}) {
  const id = `record-part-${index}`;
  return (
    <section id={`${id}-card`} className={styles.section} data-open={open || undefined} data-broken={broken || undefined} data-editing={editing || undefined}
      style={{ "--i": index } as React.CSSProperties}>
      <button type="button" className={styles.sectionHead} aria-expanded={open} aria-controls={id} onClick={onToggle}>
        <span className={styles.sectionIcon} aria-hidden>{icon}</span>
        <span className={styles.sectionText}>
          <span className={styles.sectionTitle}>{title}</span>
          <span className={styles.sectionSummary}>{summary}</span>
        </span>
        <ChevronDown className={styles.sectionCaret} size={18} aria-hidden />
      </button>
      {open ? <div id={id} className={styles.sectionBody}>{children}</div> : null}
    </section>
  );
}
