"use client";

import { Award, BarChart3, BookOpen, Building, Calculator, CalendarDays, Layers, Network, Percent, Users, type LucideIcon, CalendarCheck, FileBadge, GraduationCap, Landmark, Paperclip, Pencil, Plus, Save, Target, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Dictionary } from "@/i18n/dictionaries";
import type { FieldErrors } from "@/lib/api";
import {
  DEGREES, educationApi, GPA_SCALES, GRADES, STUDY_STATUSES, STUDY_TYPES,
  type Qualification, type QualificationInput,
} from "@/lib/hr";
import forms from "../../../contact-methods/contact-methods.module.css";
import items from "../items.module.css";
import UniversityPicker from "./UniversityPicker";

type Content = Dictionary["home"]["hr"]["edu"];
type Props = { userId: number | "me"; content: Content; loading: string };

const RANK = Object.fromEntries(DEGREES.map((degree, index) => [degree, degree === "other" ? -1 : index])) as Record<string, number>;

const BLANK: QualificationInput = {
  degree: "bachelor", status: "graduated", general_specialization: "", specific_specialization: "", institution: null, university: "",
  college: "", department: "", country: "العراق", study_type: "", graduation_year: "", gpa: null, gpa_scale: 100, grade: "",
  academic_rank: "", thesis_title: "", notes: "",
  award_date: null, certificate_number: "", start_date: null, expected_end_date: null, current_stage: "",
};

function inputOf(item: Qualification): QualificationInput {
  const { degree, status, general_specialization, specific_specialization, university, college, department, country, study_type, gpa, gpa_scale, grade, thesis_title, notes } = item;
  return {
    degree, status, general_specialization, specific_specialization, university, college, department, country, study_type, gpa, gpa_scale, grade,
    thesis_title, notes, institution: item.institution?.id ?? null, graduation_year: item.graduation_year ?? "", academic_rank: item.academic_rank ?? "",
    award_date: item.award_date, certificate_number: item.certificate_number, start_date: item.start_date,
    expected_end_date: item.expected_end_date, current_stage: item.current_stage,
  };
}

// --- الشهادات الدراسية: الأعلى أولاً، ولكل شهادة اختصاصها وجامعتها ومعدلها ووثائقها ---

export default function EducationPanel({ userId, content, loading }: Props) {
  const [rows, setRows] = useState<Qualification[] | "error" | null>(null);
  const [canEdit, setCanEdit] = useState(false);
  const [editing, setEditing] = useState<Qualification | "new" | null>(null);
  const [notice, setNotice] = useState("");

  const reload = useCallback(async () => {
    const result = await educationApi.list(userId);
    setRows(result.ok ? result.data.results : "error");
    setCanEdit(result.ok && result.data.can_edit);
  }, [userId]);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  async function remove(item: Qualification) {
    if (!window.confirm(content.confirmDelete)) return;
    const result = await educationApi.remove(userId, item.id);
    setNotice(result.ok ? content.deleted : content.failed);
    void reload();
  }

  if (rows === null) return <p className={forms.hint}>{loading}</p>;
  if (rows === "error") return <p className={forms.error}>{content.failed}</p>;
  const sorted = [...rows].sort((a, b) => RANK[b.degree] - RANK[a.degree] || (b.graduation_year ?? 9999) - (a.graduation_year ?? 9999));
  const highest = sorted.find((row) => row.status === "graduated" && row.degree !== "other")?.id;

  return (
    <div className={items.panel}>
      <div className={items.toolbar}>
        <span className={items.count}>{content.count.replace("{count}", String(rows.length))}</span>
        {!canEdit && userId !== "me" ? <span className={items.viewOnly}>{content.viewOnly}</span> : null}
        {canEdit && editing === null ? (
          <button type="button" className={forms.primaryButton} onClick={() => { setNotice(""); setEditing("new"); }}>
            <Plus size={16} aria-hidden /> {content.add}
          </button>
        ) : null}
      </div>
      {notice ? <p className={forms.success} role="status">{notice}</p> : null}

      {editing !== null ? (
        <QualificationForm key={editing === "new" ? "new" : editing.id} userId={userId} content={content} item={editing === "new" ? null : editing}
          onDone={(message) => { setEditing(null); if (message) setNotice(message); void reload(); }} />
      ) : null}

      {!rows.length && editing === null ? <p className={items.empty}>{content.empty}</p> : null}

      <ol className={items.timeline}>
        {sorted.map((item) => (
          <li key={item.id} className={items.degree} data-highest={item.id === highest || undefined}>
            <span className={items.degreeMark} aria-hidden><Award size={18} /></span>
            <div className={items.degreeBody}>
              <div className={items.cardHead}>
                <strong>{content.degrees[item.degree]}</strong>
                {item.graduation_year ? <span className={items.year}><CalendarCheck size={13} aria-hidden /> {item.graduation_year}</span> : null}
                {item.status !== "graduated" ? <span className={items.flag} data-state="soon">{content.statuses[item.status]}</span> : null}
                {item.id === highest ? <span className={items.flag} data-state="top">{content.highest}</span> : null}
                <span className={items.verify} data-status={item.verification}>{content.verification[item.verification]}</span>
                {canEdit ? (
                  <span className={items.actions}>
                    <button type="button" className={items.iconButton} onClick={() => { setNotice(""); setEditing(item); }} aria-label={content.edit} title={content.edit}><Pencil size={15} /></button>
                    <button type="button" className={items.iconButton} data-danger onClick={() => void remove(item)} aria-label={content.delete} title={content.delete}><Trash2 size={15} /></button>
                  </span>
                ) : null}
              </div>
              <p className={items.subject}>
                {item.general_specialization}{item.specific_specialization ? <span> · {item.specific_specialization}</span> : null}
              </p>
              <dl className={items.facts}>
                <div><dt>{content.fields.university}</dt><dd>{[item.institution_name, item.college, item.department].filter(Boolean).join(" — ")}</dd></div>
                {item.country ? <div><dt>{content.fields.country}</dt><dd>{item.country}</dd></div> : null}
                {item.gpa ? <div><dt>{content.fields.gpa}</dt><dd>{Number(item.gpa)} / {item.gpa_scale}</dd></div> : null}
                {item.academic_rank ? <div><dt>{content.fields.academic_rank}</dt><dd>{content.rankValue.replace("{rank}", String(item.academic_rank))}</dd></div> : null}
                {item.grade ? <div><dt>{content.fields.grade}</dt><dd>{content.grades[item.grade]}</dd></div> : null}
                {item.study_type ? <div><dt>{content.fields.study_type}</dt><dd>{content.studyTypes[item.study_type]}</dd></div> : null}
                {item.thesis_title ? <div className={items.wide}><dt>{content.fields.thesis_title}</dt><dd>{item.thesis_title}</dd></div> : null}
              </dl>
              {item.notes ? <p className={items.notes}>{item.notes}</p> : null}
              <div className={items.linked}>
                <Paperclip size={14} aria-hidden />
                {item.documents.length
                  ? item.documents.map((doc) => <span key={doc.id} className={items.chip} data-file={doc.has_file || undefined} data-status={doc.verification_status}>{doc.kind_label}</span>)
                  : <span className={items.noFile}>{content.noDocuments}</span>}
              </div>
            </div>
          </li>
        ))}
      </ol>
    </div>
  );
}

// أيقونات عناوين الحقول بالاستمارة
const FIELD_ICONS: Record<string, LucideIcon> = {
  degree: Award, status: GraduationCap, graduation_year: CalendarDays, college: Layers, department: Network, general_specialization: Layers,
  specific_specialization: Target, study_type: BookOpen, thesis_title: FileBadge, gpa: Calculator, gpa_scale: Percent, grade: Award, academic_rank: Users,
};
function Caption({ name, children }: { name: string; children: React.ReactNode }) {
  const Icon = FIELD_ICONS[name] ?? Building;
  return <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {children}</span>;
}

function QualificationForm({ userId, content, item, onDone }: {
  userId: number | "me"; content: Content; item: Qualification | null; onDone: (message?: string) => void;
}) {
  const [value, setValue] = useState<QualificationInput>(item ? inputOf(item) : BLANK);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [saving, setSaving] = useState(false);
  const set = <K extends keyof QualificationInput>(key: K, next: QualificationInput[K]) => setValue((current) => ({ ...current, [key]: next }));
  const error = (key: string) => errors[key]?.[0];
  const postgraduate = value.degree === "master" || value.degree === "phd";
  const thisYear = new Date().getFullYear();

  const [another, setAnother] = useState(false);
  const [note, setNote] = useState("");
  async function submit(event: React.FormEvent) {
    event.preventDefault();
    const again = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("data-again") === "1";
    setAnother(again);
    setSaving(true);
    setNote("");
    const input = {
      ...value, gpa: value.gpa === "" ? null : value.gpa, thesis_title: postgraduate ? value.thesis_title : "",
      institution: value.institution, university: value.institution === null ? value.university : "",
      graduation_year: value.graduation_year === "" ? null : value.graduation_year, academic_rank: value.academic_rank === "" ? null : value.academic_rank,
    } as unknown as QualificationInput;
    const result = item ? await educationApi.update(userId, item.id, input) : await educationApi.create(userId, input);
    setSaving(false);
    if (result.ok && again && !item) {
      setValue(BLANK);
      setErrors({});
      setNote(content.saved);
    } else if (result.ok) onDone(content.saved);
    else setErrors(result.error.kind === "validation" ? result.error.fields : { detail: [content.failed] });
  }

  const text = (key: "general_specialization" | "specific_specialization" | "university" | "college" | "department" | "country" | "thesis_title", hint?: string, wide?: boolean) => (
    <label className={`${items.field} ${wide ? items.wide : ""}`}>
      <Caption name={key}>{content.fields[key]}</Caption>
      <input value={value[key]} placeholder={hint} onChange={(event) => set(key, event.target.value)} aria-invalid={Boolean(error(key)) || undefined} />
      {error(key) ? <small className={items.fieldError}>{error(key)}</small> : null}
    </label>
  );
  const choose = <K extends "grade" | "study_type">(key: K, options: readonly string[], labels: Record<string, string>) => (
    <label className={items.field}>
      <Caption name={key}>{content.fields[key]}</Caption>
      <select value={value[key]} onChange={(event) => set(key, event.target.value as QualificationInput[K])}>
        <option value="">{content.choose}</option>
        {options.map((option) => <option key={option} value={option}>{labels[option]}</option>)}
      </select>
    </label>
  );

  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={(event) => void submit(event)} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><GraduationCap size={18} /></span>
        <strong>{item ? content.edit : content.add}</strong>
        <button type="button" className={items.iconButton} onClick={() => onDone()} aria-label={content.cancel}><X size={16} /></button>
      </header>

      <div className={items.body}>
        {/* ١) الشهادة */}
        <section className={items.formGroup}>
          <h4><b>1</b><span><FileBadge size={18} aria-hidden /> {content.save === "حفظ" ? "بيانات الشهادة" : "Degree"}</span></h4>
          <div className={items.grid3}>
            <label className={items.field}>
              <Caption name="degree">{content.fields.degree} *</Caption>
              <select value={value.degree} onChange={(event) => set("degree", event.target.value as QualificationInput["degree"])}>
                {DEGREES.map((degree) => <option key={degree} value={degree}>{content.degrees[degree]}</option>)}
              </select>
            </label>
            <label className={items.field}>
              <Caption name="status">{content.fields.status}</Caption>
              <select value={value.status} onChange={(event) => set("status", event.target.value as QualificationInput["status"])}>
                {STUDY_STATUSES.map((key) => <option key={key} value={key}>{content.statuses[key]}</option>)}
              </select>
            </label>
            <label className={items.field}>
              <Caption name="graduation_year">{value.status === "graduated" ? content.fields.graduation_year : content.expectedYear}{value.status === "graduated" ? " *" : ""}</Caption>
              <select value={value.graduation_year} onChange={(event) => set("graduation_year", event.target.value ? Number(event.target.value) : "")} aria-invalid={Boolean(error("graduation_year")) || undefined}>
                <option value="">{content.choose}</option>
                {Array.from({ length: thisYear - 1950 + 1 }, (_, index) => thisYear - index).map((year) => <option key={year} value={year}>{year}</option>)}
              </select>
              {error("graduation_year") ? <small className={items.fieldError}>{error("graduation_year")}</small> : null}
            </label>
          </div>
        </section>

        {/* ٢) الجامعة: بالجغرافيا */}
        <section className={items.formGroup}>
          <h4><b>2</b><span><Landmark size={18} aria-hidden /> {content.save === "حفظ" ? "بيانات الجامعة" : "University"}</span></h4>
          <UniversityPicker locale={content.save === "حفظ" ? "ar" : "en"} label={content.save === "حفظ" ? "الجامعة التي منحت الشهادة *" : "Awarding university *"}
            value={{ institution: value.institution, name: value.university, country: value.country, college: value.college }} withCollege
            error={error("university") ?? error("institution")}
            onChange={(next) => setValue((current) => ({ ...current, institution: next.institution, university: next.institution ? "" : next.name,
              country: next.country || current.country, college: next.college ?? current.college }))} />
          <div className={items.grid3}>
            {/* الكلية تُختار من كليات الجامعة إن وُجدت؛ وتُكتب يدوياً للجامعة غير المسجّلة */}
            {value.institution === null ? text("college", content.save === "حفظ" ? "مثلاً: كلية العلوم" : "e.g. College of Science") : null}
            {text("department", content.save === "حفظ" ? "مثلاً: قسم علوم الحاسوب" : "e.g. Computer Science")}
          </div>
        </section>

        {/* ٣) التخصص */}
        <section className={items.formGroup}>
          <h4><b>3</b><span><Target size={18} aria-hidden /> {content.save === "حفظ" ? "بيانات التخصص" : "Specialisation"}</span></h4>
          <div className={items.grid3}>
            {text("general_specialization", content.generalHint)}
            {text("specific_specialization", content.specificHint)}
            {choose("study_type", STUDY_TYPES, content.studyTypes)}
          </div>
          {postgraduate ? <div className={items.grid3}>{text("thesis_title", undefined, true)}</div> : null}
        </section>

        {/* ٤) النتيجة */}
        <section className={items.formGroup}>
          <h4><b>4</b><span><BarChart3 size={18} aria-hidden /> {content.save === "حفظ" ? "المعدل والتقدير" : "Grades"}</span></h4>
          <div className={items.grid3}>
            <div className={items.pair}>
              <label className={items.field}>
                <Caption name="gpa">{content.fields.gpa}</Caption>
                <input type="number" inputMode="decimal" min={0} max={value.gpa_scale} step="0.01" dir="ltr" value={value.gpa ?? ""} placeholder={content.save === "حفظ" ? "مثلاً: 89.50" : "e.g. 89.50"}
                  onChange={(event) => set("gpa", event.target.value || null)} aria-invalid={Boolean(error("gpa")) || undefined} />
                {error("gpa") ? <small className={items.fieldError}>{error("gpa")}</small> : null}
              </label>
              <label className={items.field}>
                <Caption name="gpa_scale">{content.fields.gpa_scale}</Caption>
                <select value={value.gpa_scale} onChange={(event) => set("gpa_scale", Number(event.target.value) as QualificationInput["gpa_scale"])}>
                  {GPA_SCALES.map((scale) => <option key={scale} value={scale}>{content.scales[scale]}</option>)}
                </select>
              </label>
            </div>
            {choose("grade", GRADES, content.grades)}
            <label className={items.field}>
              <Caption name="academic_rank">{content.fields.academic_rank}</Caption>
              <input type="number" inputMode="numeric" min={1} dir="ltr" value={value.academic_rank} placeholder={content.rankHint}
                onChange={(event) => set("academic_rank", event.target.value ? Number(event.target.value) : "")} aria-invalid={Boolean(error("academic_rank")) || undefined} />
              {error("academic_rank") ? <small className={items.fieldError}>{error("academic_rank")}</small> : null}
            </label>
          </div>
        </section>

        {/* ٥) الشهادة المكتملة: تاريخها ورقمها — أو الدراسة المستمرة: البدء والإنجاز المتوقع والمرحلة */}
        {value.status === "graduated" || value.status === "in_progress" ? (
          <section className={items.formGroup}>
            <h4><b>5</b><span><CalendarCheck size={18} aria-hidden /> {value.status === "graduated" ? (content.save === "حفظ" ? "تاريخ ورقم الشهادة" : "Certificate") : (content.save === "حفظ" ? "الدراسة المستمرة" : "Ongoing study")}</span></h4>
            <div className={items.grid3}>
              {value.status === "graduated" ? (
                <>
                  <label className={items.field}>
                    <span>{content.save === "حفظ" ? "تاريخ الحصول على الشهادة" : "Award date"}</span>
                    <input type="date" value={value.award_date ?? ""} onChange={(event) => set("award_date", event.target.value || null)}
                      aria-invalid={Boolean(error("award_date")) || undefined} />
                    {error("award_date") ? <small className={items.fieldError}>{error("award_date")}</small> : null}
                  </label>
                  <label className={items.field}>
                    <span>{content.save === "حفظ" ? "رقم الشهادة أو الوثيقة" : "Certificate number"}</span>
                    <input dir="ltr" value={value.certificate_number} onChange={(event) => set("certificate_number", event.target.value)} />
                  </label>
                </>
              ) : (
                <>
                  <label className={items.field}>
                    <span>{content.save === "حفظ" ? "تاريخ بدء الدراسة" : "Start date"}</span>
                    <input type="date" value={value.start_date ?? ""} onChange={(event) => set("start_date", event.target.value || null)} />
                  </label>
                  <label className={items.field}>
                    <span>{content.save === "حفظ" ? "الإنجاز المتوقع" : "Expected completion"}</span>
                    <input type="date" value={value.expected_end_date ?? ""} onChange={(event) => set("expected_end_date", event.target.value || null)}
                      aria-invalid={Boolean(error("expected_end_date")) || undefined} />
                    {error("expected_end_date") ? <small className={items.fieldError}>{error("expected_end_date")}</small> : null}
                  </label>
                  <label className={items.field}>
                    <span>{content.save === "حفظ" ? "المرحلة الحالية" : "Current stage"}</span>
                    <input value={value.current_stage} onChange={(event) => set("current_stage", event.target.value)} />
                  </label>
                </>
              )}
            </div>
          </section>
        ) : null}

        <label className={`${items.field} ${items.wide}`}>
          <span>{content.fields.notes}</span>
          <textarea rows={2} value={value.notes} onChange={(event) => set("notes", event.target.value)} />
        </label>
        <p className={items.blockHint}><Paperclip size={13} aria-hidden /> {content.documentsHint}</p>
      </div>

      {error("detail") || error("non_field_errors") ? <p className={forms.error}>{error("detail") ?? error("non_field_errors")}</p> : null}
      <footer className={items.editorFoot}>
        {note ? <span className={items.savedNote} role="status">{note}</span> : null}
        <button type="button" className={forms.linkButton} onClick={() => onDone(note || undefined)}><X size={16} aria-hidden /> {content.cancel}</button>
        {item ? null : (
          <button type="submit" data-again="1" className={items.againButton} disabled={saving}>
            <Plus size={16} aria-hidden /> {saving && another ? content.saving : content.save === "حفظ" ? "حفظ وإضافة أخرى" : "Save & add another"}</button>
        )}
        <button type="submit" className={forms.primaryButton} disabled={saving}>
          <Save size={16} aria-hidden /> {saving && !another ? content.saving : content.save === "حفظ" ? "حفظ الشهادة" : "Save degree"}</button>
      </footer>
    </form>
  );
}
