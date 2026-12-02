"use client";

import { Building2, FileText, LoaderCircle, ScanSearch, Upload, Users } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Field, kit, MultiPicker, Notice, Options as Choice, Pill, Section, Sheet, Switch } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  commendationsApi,
  localName,
  toFormData,
  type CommendationDetail,
  type Duplicates,
  type FormInput,
  type Options,
} from "@/lib/commendations";
import { userMessage } from "@/lib/users";
import shell from "../../../home.module.css";
import type { Content } from "./shared";

function initial(row: CommendationDetail | null): FormInput {
  return {
    kind: row ? String(row.kind.id) : "",
    title: row?.title ?? "",
    reason: row?.reason ?? "",
    issuer_type: row?.issuer_type ?? "party",
    issuer_unit: row?.issuer_unit ? String(row.issuer_unit) : "",
    issuer_party: row?.issuer_party ? String(row.issuer_party) : "",
    reference_number: row?.reference_number ?? "",
    archive_reference: row?.archive_reference ?? "",
    letter_date: row?.letter_date ?? "",
    received_on: row?.received_on ?? "",
    registering_unit: row ? String(row.registering_unit.id) : "",
    recipients: row?.recipients.map((person) => person.id) ?? [],
    recipient_scope: "specific",
    recipient_unit: "",
    include_subunits: false,
    file: null,
    acknowledge: false,
    duplicate_note: "",
  };
}

export default function CommendationForm({ content, locale, options, row = null, onCancel, onSaved }: {
  content: Content;
  locale: Locale;
  options: Options;
  row?: CommendationDetail | null;
  onCancel: () => void;
  onSaved: (id: number) => void;
}) {
  const [input, setInput] = useState<FormInput>(() => initial(row));
  const [error, setError] = useState<ApiError | null>(null);
  const [found, setFound] = useState<Duplicates | null>(null);
  const [busy, setBusy] = useState<"check" | "save" | null>(null);
  const [staffUnit, setStaffUnit] = useState("");
  const [preview, setPreview] = useState<{ count: number; people: { id: number; name: string; employee_number: string | null }[] } | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? userMessage(error, content) : error?.kind === "validation" ? error.detail : undefined;
  // أي تغيير في بيانات الكتاب يُسقط نتيجة الفحص السابقة والإقرار بها: يُفحص من جديد قبل الحفظ.
  const set = (patch: Partial<FormInput>) => {
    setFound(null);
    setPreview(null);
    setInput((current) => ({ ...current, ...patch, acknowledge: false }));
  };

  async function check() {
    setBusy("check");
    const result = await commendationsApi.check(toFormData(input), row?.id);
    setBusy(null);
    if (result.ok) {
      setFound(result.data);
      return result.data;
    }
    setError(result.error);
    return null;
  }

  async function save(event?: FormEvent) {
    event?.preventDefault();
    setError(null);
    // الفحص أولاً للعرض؛ الخادم يعيد الفحص عند الحفظ تحت قفل، والقيد في القاعدة حَكَم أخير.
    const result = await check();
    if (!result || result.confirmed.length || (result.possible.length && !input.acknowledge)) return;
    setBusy("save");
    const form = toFormData(input);
    const saved = row ? await commendationsApi.update(row.id, form) : await commendationsApi.create(form);
    setBusy(null);
    if (saved.ok) return onSaved(saved.data.id);
    if (saved.error.kind === "validation" && (saved.error.code === "duplicate" || saved.error.code === "possible_duplicate")) {
      await check();
      return;
    }
    setError(saved.error);
  }

  const units = options.units.map((unit) => ({ value: String(unit.id), label: localName(unit, locale) }));
  const select = (name: "kind" | "registering_unit" | "issuer_unit" | "issuer_party" | "recipient_unit", rows: { value: string; label: string }[]) => (
    <select className={kit.select} value={input[name]} onChange={(event) => set({ [name]: event.target.value })}
      aria-invalid={!!errors[name] || undefined}>
      <option value="">{content.choose}</option>
      {rows.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
    </select>
  );
  const blocked = !!found?.confirmed.length;
  const needsAck = !!found?.possible.length;

  return (
    <Sheet
      title={row ? content.editTitle : content.newTitle}
      subtitle={content.formHint}
      onClose={onCancel}
      closeLabel={content.cancel}
      footer={
        <>
          <button type="button" className={kit.primary} disabled={!!busy || blocked || (needsAck && (!input.acknowledge || !input.duplicate_note.trim()))}
            onClick={() => void save()}>
            {busy === "save" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null}
            {content.saveDraft}
          </button>
          <button type="button" className={kit.ghost} disabled={!!busy} onClick={() => void check()}>
            {busy === "check" ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : <ScanSearch size={16} aria-hidden />}
            {busy === "check" ? content.checking : content.checkNow}
          </button>
          <button type="button" className={kit.ghost} onClick={onCancel}>{content.cancel}</button>
        </>
      }
    >
      <form onSubmit={save} noValidate style={{ display: "contents" }}>
        {general ? <Notice tone="error">{general}</Notice> : null}

        {found ? (
          found.confirmed.length ? (
            <Notice tone="error">
              <strong>{content.confirmedTitle}</strong>
              <div>{content.confirmedHint}</div>
              <Matches rows={found.confirmed} content={content} locale={locale} />
            </Notice>
          ) : found.possible.length ? (
            <Notice tone="warning">
              <strong>{content.possibleTitle}</strong>
              <div>{content.possibleHint}</div>
              <Matches rows={found.possible} content={content} locale={locale} />
            </Notice>
          ) : (
            <Notice tone="success">{content.noDuplicates}</Notice>
          )
        ) : null}
        {needsAck && !blocked ? (
          <Section icon={ScanSearch} title={content.possibleTitle}>
            <Switch checked={input.acknowledge} onChange={(value) => setInput({ ...input, acknowledge: value })} title={content.acknowledge} />
            <Field label={content.fields.duplicate_note} error={errors.duplicate_note} required>
              <input className={kit.input} value={input.duplicate_note} maxLength={500}
                onChange={(event) => setInput({ ...input, duplicate_note: event.target.value })} />
            </Field>
          </Section>
        ) : null}

        <Section icon={FileText} title={content.sections.letter}>
          <div className={kit.row2}>
            <Field label={content.fields.kind} error={errors.kind} required>
              {select("kind", options.kinds.map((kind) => ({ value: String(kind.id), label: localName(kind, locale) })))}
            </Field>
            <Field label={content.fields.registering_unit} error={errors.registering_unit} required>
              {select("registering_unit", units)}
            </Field>
          </div>
          <Field label={content.fields.title} error={errors.title} required>
            <input className={kit.input} value={input.title} maxLength={300} onChange={(event) => set({ title: event.target.value })} />
          </Field>
          <Field label={content.fields.reason} error={errors.reason} required>
            <textarea className={kit.textarea} value={input.reason} onChange={(event) => set({ reason: event.target.value })} />
          </Field>
          <div className={kit.row2}>
            <Field label={content.fields.reference_number} hint={content.numberHint} error={errors.reference_number}>
              <input className={kit.input} value={input.reference_number} maxLength={100} onChange={(event) => set({ reference_number: event.target.value })} />
            </Field>
            <Field label={content.fields.letter_date} error={errors.letter_date} required>
              <input className={kit.input} type="date" value={input.letter_date} onChange={(event) => set({ letter_date: event.target.value })} />
            </Field>
            <Field label={content.fields.received_on} error={errors.received_on}>
              <input className={kit.input} type="date" value={input.received_on} onChange={(event) => set({ received_on: event.target.value })} />
            </Field>
            <Field label={content.fields.archive_reference} hint={content.archiveHint} error={errors.archive_reference}>
              <input className={kit.input} value={input.archive_reference} maxLength={100}
                onChange={(event) => setInput({ ...input, archive_reference: event.target.value })} />
            </Field>
          </div>
        </Section>

        <Section icon={Building2} title={content.sections.issuer}>
          <Choice label={content.sections.issuer} value={input.issuer_type} onChange={(value) => set({ issuer_type: value })}
            options={[{ value: "party", title: content.issuerTypes.party }, { value: "unit", title: content.issuerTypes.unit }]} />
          {input.issuer_type === "unit" ? (
            <Field label={content.fields.issuer_unit} error={errors.issuer_unit} required>{select("issuer_unit", units)}</Field>
          ) : (
            <Field label={content.fields.issuer_party} error={errors.issuer_party} required>
              {select("issuer_party", options.parties.map((party) => ({ value: String(party.id), label: localName(party, locale) })))}
            </Field>
          )}
        </Section>

        <Section icon={Users} title={content.audience.title} hint={input.recipient_scope === "specific" ? undefined : content.audience.snapshot}>
          <Choice label={content.audience.title} value={input.recipient_scope} onChange={(value) => set({ recipient_scope: value })}
            options={[
              { value: "specific", title: content.audience.specific, hint: content.audience.specificHint },
              { value: "unit", title: content.audience.unit, hint: content.audience.unitHint },
              { value: "all", title: content.audience.all, hint: content.audience.allHint },
            ]} />
          {input.recipient_scope === "specific" ? (
            <Field label={content.audience.filterUnit}>
              <select className={kit.input} value={staffUnit} onChange={(event) => setStaffUnit(event.target.value)}>
                <option value="">{content.audience.allUnits}</option>
                {units.map((unit) => <option key={unit.value} value={unit.value}>{unit.label}</option>)}
              </select>
            </Field>
          ) : null}
          {input.recipient_scope === "specific" ? (
            <Field label={content.fields.recipients} error={errors.recipients} required group>
              <MultiPicker
                items={options.staff
                  .filter((person) => !staffUnit || input.recipients.includes(person.id) || person.units?.includes(Number(staffUnit)))
                  .map((person) => ({ id: person.id, label: person.employee_number ? `${person.name} · ${person.employee_number}` : person.name }))}
                selected={input.recipients}
                onChange={(ids) => set({ recipients: ids })}
                searchLabel={content.searchStaff}
                emptyLabel={content.noMatch}
                removeLabel={content.remove}
              />
            </Field>
          ) : null}
          {input.recipient_scope === "unit" ? (
            <>
              <Field label={content.audience.chooseUnit} error={errors.recipient_unit} required>
                {select("recipient_unit", units)}
              </Field>
              <Switch checked={input.include_subunits} onChange={(value) => set({ include_subunits: value })} title={content.audience.subunits} />
            </>
          ) : null}
          {input.recipient_scope !== "specific" ? (
            <div>
              <button type="button" className={kit.ghost} disabled={input.recipient_scope === "unit" && !input.recipient_unit} onClick={async () => {
                const result = await commendationsApi.audience({ scope: input.recipient_scope, unit: input.recipient_unit, subunits: input.include_subunits });
                if (result.ok) setPreview(result.data);
                else setError(result.error);
              }}>
                <Users size={16} aria-hidden /> {content.audience.preview}
              </button>
              {preview ? (
                <>
                  <p className={kit.hint}>{content.audience.previewCount.replace("{n}", String(preview.count))}</p>
                  <ul className={kit.chips}>
                    {preview.people.map((person) => <li key={person.id}><Pill>{person.employee_number ? `${person.name} · ${person.employee_number}` : person.name}</Pill></li>)}
                  </ul>
                  {preview.count > preview.people.length ? <p className={kit.hint}>{content.audience.previewMore}</p> : null}
                </>
              ) : null}
            </div>
          ) : null}
          {input.recipient_scope !== "specific" && errors.recipients ? <small className={kit.error}>{errors.recipients.join(" ")}</small> : null}
        </Section>

        <Section icon={Upload} title={content.sections.file} hint={row?.has_file ? content.keepFile : undefined}>
          <Field label={content.fields.file} error={errors.file}>
            <input className={kit.input} type="file" accept=".pdf,.jpg,.jpeg,.png"
              onChange={(event) => set({ file: event.target.files?.[0] ?? null })} />
          </Field>
        </Section>
      </form>
    </Sheet>
  );
}

function Matches({ rows, content, locale }: { rows: Duplicates["confirmed"]; content: Content; locale: Locale }) {
  return (
    <ul style={{ margin: "8px 0 0", paddingInlineStart: 18 }}>
      {rows.map((match) => (
        <li key={`${match.code}-${match.id ?? "hidden"}-${match.letter_date}`}>
          {match.id ? (
            <a href={`/administration/hr/thanks/${match.id}`} target="_blank" rel="noreferrer">#{match.id} {match.title}</a>
          ) : (
            <span>{content.outOfScope}</span>
          )}{" "}
          <Pill>{(content.matchCodes as Record<string, string>)[match.code] ?? match.code}</Pill>{" "}
          {typeof match.score === "number" ? <Pill tone={match.score >= 70 ? "danger" : "warning"}>{content.similarity.replace("{n}", String(match.score))}</Pill> : null}{" "}
          {match.reasons?.filter((reason) => reason !== match.code).map((reason) => (
            <Pill key={reason}>
              {reason === "shared_recipients" && match.shared_recipients
                ? content.reasons.shared_recipients.replace("{n}", String(match.shared_recipients))
                : (content.reasons as Record<string, string>)[reason] ?? reason}
            </Pill>
          ))}{" "}
          <span>{match.reference_number || content.noNumber} · {new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB").format(new Date(match.letter_date))}</span>
        </li>
      ))}
    </ul>
  );
}
