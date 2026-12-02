"use client";

import PaperEditor from "@/components/editor/PaperEditor";
import type { Locale } from "@/i18n/dictionaries";
import type { Direction, Letter, LetterFields } from "@/lib/archive";
import { Building2, CalendarDays, FileText, Hash, Lock, PenLine, Shapes, Tags, Type, UserRound, type LucideIcon } from "lucide-react";
import items from "../administration/hr/items.module.css";
import styles from "./archive.module.css";
import { RecipientPicker } from "./[id]/Tracking";
import { rowName, type Content, type Lookups } from "./shared";

export type FormValues = {
  subject: string;
  summary: string;
  letter_date: string;
  received_or_issued_on: string;
  external_reference: string;
  party: string;
  letter_type: string;
  category: string;
  confidentiality: string;
  body: string;
  signatory: string;
  signatory_name: string;
  signatory_title: string;
};

export const BLANK: FormValues = {
  subject: "", summary: "", letter_date: "", received_or_issued_on: "", external_reference: "", party: "", letter_type: "", category: "", confidentiality: "",
  body: "", signatory: "", signatory_name: "", signatory_title: "",
};

export function valuesOf(letter: Letter): FormValues {
  return {
    subject: letter.subject,
    summary: letter.summary,
    letter_date: letter.letter_date ?? "",
    received_or_issued_on: letter.received_or_issued_on ?? "",
    external_reference: letter.external_reference,
    party: letter.party ? String(letter.party.id) : "",
    letter_type: letter.letter_type ? String(letter.letter_type.id) : "",
    category: letter.category ? String(letter.category.id) : "",
    confidentiality: letter.confidentiality.code,
    body: letter.body ?? "",
    signatory: letter.signatory ? String(letter.signatory.id) : "",
    signatory_name: letter.signatory?.name ?? "",
    signatory_title: letter.signatory_title ?? "",
  };
}

export function fieldsOf(values: FormValues): Required<Omit<LetterFields, "owning_unit">> {
  const id = (value: string) => (value ? Number(value) : null);
  return {
    subject: values.subject.trim(),
    summary: values.summary.trim(),
    letter_date: values.letter_date || null,
    received_or_issued_on: values.received_or_issued_on || null,
    external_reference: values.external_reference.trim(),
    party: id(values.party),
    letter_type: id(values.letter_type),
    category: id(values.category),
    confidentiality: values.confidentiality,
    body: values.body,
    signatory: id(values.signatory),
    signatory_title: values.signatory_title.trim(),
  };
}

export function changedFields(before: FormValues, after: FormValues): LetterFields {
  const all = fieldsOf(after);
  const old = fieldsOf(before);
  return Object.fromEntries(Object.entries(all).filter(([key, value]) => old[key as keyof typeof old] !== value)) as LetterFields;
}

// --- حقول الكتاب ---

const ICONS: Partial<Record<keyof FormValues, LucideIcon>> = {
  subject: Type, summary: FileText, letter_date: CalendarDays, received_or_issued_on: CalendarDays, external_reference: Hash,
  party: Building2, letter_type: Shapes, category: Tags, confidentiality: Lock, signatory_title: UserRound,
};

/** رأس قسم مرقّم بنمط «إضافة شهادة». */
export function Group({ number, icon: Icon, title, children }: { number: number; icon: LucideIcon; title: string; children: React.ReactNode }) {
  return (
    <section className={items.formGroup}>
      <h4><b>{number}</b><span><Icon size={18} aria-hidden /> {title}</span></h4>
      <div className={items.grid3}>{children}</div>
    </section>
  );
}

export default function LetterForm({ values, onChange, errors, lookups, content, locale, direction, start = 1 }: {
  start?: number;
  values: FormValues;
  onChange: (values: FormValues) => void;
  errors: Record<string, string>;
  lookups: Lookups;
  content: Content;
  locale: Locale;
  direction: Direction;
}) {
  const set = (key: keyof FormValues) => (event: { target: { value: string } }) => onChange({ ...values, [key]: event.target.value });
  const types = lookups.types.filter((row) => row.applies_to === "BOTH" || row.applies_to === direction || String(row.id) === values.letter_type);
  const label = (key: keyof FormValues) => (key in content.fields ? content.fields[key as keyof Content["fields"]] : content.tracking.templates.fields[key as "body"]);
  const field = (key: keyof FormValues, control: React.ReactNode, wide = false) => (
    <label className={`${items.field} ${wide ? styles.wide : ""}`}>
      <span><i className={items.labelIcon} aria-hidden>{(() => { const Icon = ICONS[key] ?? Type; return <Icon size={14} />; })()}</i> {label(key)}</span>
      {control}
      {errors[key] ? <small className={items.fieldError} role="alert">{errors[key]}</small> : null}
    </label>
  );
  const sections = content.form.sections;

  return (
    <>
      <Group number={start} icon={FileText} title={sections.letter}>
      {field("subject", <input value={values.subject} maxLength={500} required onChange={set("subject")} aria-invalid={!!errors.subject} />, true)}
      {field("summary", <textarea value={values.summary} onChange={set("summary")} />, true)}
      {field("letter_date", <input type="date" value={values.letter_date} onChange={set("letter_date")} />)}
      {field("received_or_issued_on", <input type="date" value={values.received_or_issued_on} onChange={set("received_or_issued_on")} />)}
      {field("external_reference", <input value={values.external_reference} maxLength={100} onChange={set("external_reference")} />)}
      </Group>
      <Group number={start + 1} icon={Shapes} title={sections.classify}>
      {field("party", (
        <select value={values.party} onChange={set("party")}>
          <option value="">{content.none}</option>
          {lookups.parties.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
        </select>
      ))}
      {field("letter_type", (
        <select value={values.letter_type} onChange={set("letter_type")}>
          <option value="">{content.none}</option>
          {types.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
        </select>
      ))}
      {field("category", (
        <select value={values.category} onChange={set("category")}>
          <option value="">{content.none}</option>
          {lookups.categories.map((row) => <option key={row.id} value={row.id}>{rowName(row, locale)}</option>)}
        </select>
      ))}
      {field("confidentiality", (
        <select value={values.confidentiality} required onChange={set("confidentiality")}>
          {lookups.levels.map((row) => <option key={row.code} value={row.code}>{rowName(row, locale)}</option>)}
        </select>
      ))}
      </Group>
      {direction === "OUT" ? (
        <Group number={start + 2} icon={PenLine} title={sections.text}>
          <div className={`${items.field} ${styles.wide}`}>
            <span><i className={items.labelIcon} aria-hidden><PenLine size={14} /></i> {label("body")}</span>
            <PaperEditor value={values.body} label={label("body")} placeholder={content.tracking.templates.bodyHint} subject={values.subject ?? ""}
              onChange={(body) => onChange({ ...values, body })} />
            <small className={styles.muted}>{content.tracking.templates.bodyHint}</small>
            {errors.body ? <small className={items.fieldError} role="alert">{errors.body}</small> : null}
          </div>
          <label className={items.field}>
            <span><i className={items.labelIcon} aria-hidden><UserRound size={14} /></i> {content.tracking.templates.fields.signatory}</span>
            <RecipientPicker content={content}
              value={values.signatory ? { kind: "user", id: Number(values.signatory), name: values.signatory_name || `#${values.signatory}` } : null}
              onChange={(person) => onChange({ ...values, signatory: person && person.kind === "user" ? String(person.id) : "", signatory_name: person?.name ?? "" })} />
            {errors.signatory ? <small className={items.fieldError} role="alert">{errors.signatory}</small> : null}
          </label>
          {field("signatory_title", <input value={values.signatory_title} maxLength={150} onChange={set("signatory_title")} />)}
        </Group>
      ) : null}
    </>
  );
}
