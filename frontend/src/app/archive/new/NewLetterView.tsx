"use client";

import { Building2, FilePlus2, Hash, LoaderCircle, MoveHorizontal, Save, Stamp, X } from "lucide-react";
import items from "../../administration/hr/items.module.css";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { ARCHIVE, archiveApi, archiveMessage, fieldErrors, holds, isDuplicate, newRequestId, registerCode, type Direction, type Options } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import LetterForm, { BLANK, Group, fieldsOf, type FormValues } from "../LetterForm";
import { ArchiveFrame, useLookups, type Content, type PageProps } from "../shared";
import { Suggestions, TemplatePicker } from "./Assist";
import SimilarLetters from "./Similar";

export default function NewLetterView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} title={content.form.title} description={content.form.description} trail={[{ href: "/archive", label: content.title }]}>
      {(options) => <NewLetter {...props} content={content} options={options} />}
    </ArchiveFrame>
  );
}

function NewLetter({ locale, content, options }: PageProps & { content: Content; options: Options }) {
  const router = useRouter();
  const params = useSearchParams();
  const allowed = (["IN", "OUT"] as Direction[]).filter((key) => holds(options.codes, registerCode(key)));
  const [direction, setDirection] = useState<Direction>(params.get("direction") === "OUT" && allowed.includes("OUT") ? "OUT" : allowed[0] ?? "IN");
  const units = options.units[direction];
  const [unit, setUnit] = useState("");
  const [values, setValues] = useState<FormValues>(BLANK);
  const [manual, setManual] = useState("");
  const [requestId] = useState(newRequestId);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState("");
  const [draftId, setDraftId] = useState<number | null>(null);
  const [twin, setTwin] = useState(false);
  const lookups = useLookups();
  const canManual = holds(options.codes, ARCHIVE.manualNumber);
  const form = { ...values, confidentiality: values.confidentiality || lookups.levels[0]?.code || "" };
  const chosen = units.find((row) => String(row.id) === unit) ?? (units.length === 1 ? units[0] : undefined);

  const previewQuery = useMemo(() => ({ owning_unit: chosen?.id, letter_date: values.letter_date || undefined }), [chosen, values.letter_date]);

  useEffect(() => {
    if (!chosen) return;
    let live = true;
    void archiveApi.preview(direction, previewQuery).then((result) => live && setPreview(result.ok ? result.data.next : ""));
    return () => {
      live = false;
    };
  }, [direction, chosen, previewQuery]);

  async function save(register: boolean) {
    const problems: Record<string, string> = {};
    if (!chosen) problems.owning_unit = content.form.required;
    if (!values.subject.trim()) problems.subject = content.form.required;
    setErrors(problems);
    if (Object.keys(problems).length || !chosen) return;
    setBusy(true);
    setMessage("");
    let id = draftId;
    if (id === null) {
      const created = await archiveApi.createDraft({
        ...fieldsOf(form), direction, client_request_id: requestId, organisation: chosen.organisation, owning_unit: chosen.id,
      });
      if (!created.ok) {
        setBusy(false);
        setErrors(fieldErrors(created.error));
        return setMessage(archiveMessage(created.error, content.errors));
      }
      id = created.data.id;
      setDraftId(id);
    }
    if (register) {
      const registered = await archiveApi.register(id, manual.trim() || undefined, twin);
      if (!registered.ok) {
        setBusy(false);
        if (isDuplicate(registered.error)) {
          setTwin(true);
          return setMessage(content.tracking.duplicate.body);
        }
        setErrors(fieldErrors(registered.error));
        return setMessage(archiveMessage(registered.error, content.errors, "duplicateNumber"));
      }
    }
    router.push(`/archive/${id}`);
  }

  if (!allowed.length) return <p className={forms.empty}>{content.errors.denied}</p>;

  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={(event) => { event.preventDefault(); void save(true); }} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><FilePlus2 size={18} /></span>
        <strong>{content.overview.newLetter}</strong>
        <Link href="/archive/letters" className={items.iconButton} aria-label={content.detail.cancel}><X size={16} /></Link>
      </header>
      <div className={items.body}>
        <Group number={1} icon={Stamp} title={content.form.sections.register}>
          <label className={items.field}>
            <span><i className={items.labelIcon} aria-hidden><MoveHorizontal size={14} /></i> {content.fields.direction}</span>
            <select value={direction} disabled={draftId !== null} onChange={(event) => { setDirection(event.target.value as Direction); setUnit(""); }}>
              {allowed.map((key) => <option key={key} value={key}>{content.direction[key]}</option>)}
            </select>
          </label>
          <label className={items.field}>
            <span><i className={items.labelIcon} aria-hidden><Building2 size={14} /></i> {content.fields.owning_unit} *</span>
            <select value={chosen ? String(chosen.id) : ""} disabled={draftId !== null} onChange={(event) => setUnit(event.target.value)} aria-invalid={!!errors.owning_unit}>
              <option value="">{content.choose}</option>
              {units.map((row) => <option key={row.id} value={row.id}>{row.name}</option>)}
            </select>
            {!units.length ? <small className={items.fieldError}>{content.form.noUnits}</small> : null}
            {errors.owning_unit ? <small className={items.fieldError} role="alert">{errors.owning_unit}</small> : null}
          </label>
          {canManual ? (
            <label className={items.field}>
              <span><i className={items.labelIcon} aria-hidden><Hash size={14} /></i> {content.fields.manual_number}</span>
              <input value={manual} maxLength={200} dir="ltr" onChange={(event) => setManual(event.target.value)} aria-invalid={!!errors.manual_number} />
              <small className={items.blockHint}>{content.form.manualHint}</small>
              {errors.manual_number ? <small className={items.fieldError} role="alert">{errors.manual_number}</small> : null}
            </label>
          ) : null}
          {preview && chosen ? (
            <div className={`${styles.preview} ${styles.wide}`} aria-live="polite">
              <span>{content.form.nextNumber}:</span>
              <strong className={`${styles.number} ${styles.previewNumber}`}>{preview}</strong>
              <small className={styles.muted}>{content.form.previewNote}</small>
            </div>
          ) : null}
          <TemplatePicker direction={direction} content={content} onPick={(row) => setValues({
            ...values, subject: values.subject || row.subject, body: row.body,
            letter_type: row.letter_type ? String(row.letter_type) : values.letter_type, category: row.category ? String(row.category) : values.category,
            signatory: row.signatory ? String(row.signatory) : values.signatory, signatory_name: row.signatory_name ?? values.signatory_name,
            signatory_title: row.signatory_title || values.signatory_title,
          })} />
        </Group>

        <LetterForm values={form} onChange={setValues} errors={errors} lookups={lookups} content={content} locale={locale} direction={direction} start={2} />

        {draftId === null ? (
          <Suggestions values={values} units={units} lookups={lookups} content={content} locale={locale}
            onApply={(patch) => setValues({ ...values, ...patch })} onUnit={setUnit} />
        ) : null}

        <SimilarLetters subject={values.subject} reference={values.external_reference} party={values.party} date={values.letter_date}
          exclude={draftId} content={content} locale={locale} />

        {message ? <p className={forms.error} role="alert">{message}</p> : null}
      </div>
      <footer className={items.editorFoot}>
        <Link href="/archive/letters" className={forms.linkButton}><X size={16} aria-hidden /> {content.detail.cancel}</Link>
        {draftId === null ? (
          <button type="button" className={shell.secondaryButton} disabled={busy} onClick={() => void save(false)}>
            <Save size={16} aria-hidden /> {content.form.saveDraft}
          </button>
        ) : null}
        <button type="submit" className={forms.primaryButton} disabled={busy || !units.length}>
          {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <Stamp size={16} aria-hidden />}
          {busy ? content.form.saving : content.form.saveAndRegister}
        </button>
      </footer>
    </form>
  );
}
