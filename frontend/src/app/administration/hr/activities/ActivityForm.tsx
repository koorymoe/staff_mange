"use client";

import { CalendarDays, LoaderCircle, Megaphone, Paperclip, Users } from "lucide-react";
import { useState, type FormEvent } from "react";
import { Field, kit, MultiPicker, Notice, Pill, Section, Sheet } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { activitiesApi, localName, toFormData, type ActivityDetail, type FormInput, type Options, type ParticipantRole, type Similar } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../home.module.css";
import { fill, type Content } from "./shared";
import PersonPicker from "./PersonPicker";
import UnitSelect from "./UnitSelect";

function initial(row: ActivityDetail | null): FormInput {
  return {
    activity_type: row ? String(row.type.id) : "",
    title: row?.title ?? "",
    description: row?.description ?? "",
    start_date: row?.start_date ?? "",
    end_date: row?.end_date ?? "",
    hours: row?.hours != null ? String(row.hours) : "",
    location: row?.location ?? "",
    organizer: row?.organizer ?? "",
    organizing_unit: row ? String(row.organizing_unit.id) : "",
    notes: row?.notes ?? "",
    participants: row?.participants.map((person) => ({ user: person.id, role: person.role })) ?? [],
    files: [],
    acknowledge: false,
    duplicate_note: "",
  };
}

export default function ActivityForm({ content, locale, options, row = null, onCancel, onSaved }: {
  content: Content;
  locale: Locale;
  options: Options;
  row?: ActivityDetail | null;
  onCancel: () => void;
  onSaved: (id: number) => void;
}) {
  const [input, setInput] = useState<FormInput>(() => initial(row));
  const [error, setError] = useState<ApiError | null>(null);
  const [similar, setSimilar] = useState<Similar[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [staffUnit, setStaffUnit] = useState("");
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error ? (error.kind === "validation" ? error.detail : userMessage(error, content)) : undefined;
  // أي تغيير يُسقط نتيجة الفحص والإقرار: يُفحص من جديد قبل الحفظ.
  const set = (patch: Partial<FormInput>) => {
    setSimilar(null);
    setInput((current) => ({ ...current, ...patch, acknowledge: false }));
  };

  // اليوم بتوقيت الجهاز المحلي (لا UTC)؛ الخادم يفحص بتوقيت بغداد في كل حال.
  const today = new Date().toLocaleDateString("en-CA");
  const people = new Map(options.staff.map((person) => [person.id, person]));
  // من في النشاط أصلاً ولم يعد ضمن قائمتك يبقى ظاهراً باسمه من النشاط.
  const known = new Map(row?.participants.map((person) => [person.id, person.name]) ?? []);
  const nameOf = (id: number) => {
    const person = people.get(id);
    return person ? (person.employee_number ? `${person.name} · ${person.employee_number}` : person.name) : known.get(id) ?? `#${id}`;
  };
  const selected = input.participants.map((entry) => entry.user);
  // المدرّب للدورات والورش، والمحاضر لغيرها (محاضرة، مؤتمر، ندوة…): يُضاف مشاركاً بهذا الدور.
  const typeCode = options.types.find((type) => String(type.id) === input.activity_type)?.code ?? "";
  const presenterRole: ParticipantRole = /course|training|workshop/i.test(typeCode) ? "TRAINER" : "SPEAKER";
  const presenters = input.participants.filter((entry) => entry.role === "TRAINER" || entry.role === "SPEAKER");
  const addPresenter = (id: number) => set({
    participants: input.participants.some((entry) => entry.user === id)
      ? input.participants.map((entry) => (entry.user === id ? { ...entry, role: presenterRole } : entry))
      : [...input.participants, { user: id, role: presenterRole }],
  });
  const setRole = (user: number, role: ParticipantRole) =>
    set({ participants: input.participants.map((entry) => (entry.user === user ? { ...entry, role } : entry)) });

  async function save(event?: FormEvent) {
    event?.preventDefault();
    setError(null);
    setBusy(true);
    // الفحص للعرض؛ الخادم يعيده عند الحفظ تحت قفل.
    if (!similar) {
      const checked = await activitiesApi.check(toFormData(input, { editing: !!row }), row?.id);
      if (!checked.ok) {
        setBusy(false);
        return setError(checked.error);
      }
      if (checked.data.possible.length) {
        setBusy(false);
        return setSimilar(checked.data.possible);
      }
    }
    const form = toFormData(input, { editing: !!row });
    const saved = row ? await activitiesApi.update(row.id, form) : await activitiesApi.create(form);
    setBusy(false);
    if (saved.ok) return onSaved(saved.data.id);
    setError(saved.error);
  }

  const types = options.types.filter((type) => type.is_active || String(type.id) === input.activity_type);
  const needsAck = !!similar?.length;
  const text = (name: "title" | "location" | "organizer", max: number) => (
    <input className={kit.input} value={input[name]} maxLength={max} aria-invalid={!!errors[name] || undefined}
      onChange={(event) => set({ [name]: event.target.value })} />
  );

  return (
    <Sheet title={row ? content.editTitle : content.newTitle} subtitle={content.formHint} onClose={onCancel} closeLabel={content.cancel}
      footer={
        <>
          <button type="button" className={kit.primary} onClick={() => void save()}
            disabled={busy || (needsAck && (!input.acknowledge || !input.duplicate_note.trim()))}>
            {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null}
            {content.save}
          </button>
          <button type="button" className={kit.ghost} onClick={onCancel}>{content.cancel}</button>
        </>
      }>
      <form onSubmit={(event) => void save(event)} style={{ display: "grid", gap: 16 }}>
        {general ? <Notice tone="error">{general}</Notice> : null}

        <Section icon={Megaphone} title={content.sections.basic}>
          <Field label={content.fields.activity_type} error={errors.activity_type} required>
            <select className={kit.select} value={input.activity_type} onChange={(event) => set({ activity_type: event.target.value })}
              aria-invalid={!!errors.activity_type || undefined}>
              <option value="">{content.choose}</option>
              {types.map((type) => <option key={type.id} value={type.id}>{localName(type, locale)}</option>)}
            </select>
          </Field>
          <Field label={content.fields.title} error={errors.title} required>{text("title", 300)}</Field>
          <Field label={content.fields.description} error={errors.description}>
            <textarea className={kit.textarea} rows={3} value={input.description} onChange={(event) => set({ description: event.target.value })} />
          </Field>
          <Field label={content.fields.organizing_unit} hint={content.hints.organizing_unit} error={errors.organizing_unit} required group>
            <UnitSelect units={options.units} locale={locale} value={input.organizing_unit} allowClear={false}
              onChange={(organizing_unit) => set({ organizing_unit })} invalid={!!errors.organizing_unit}
              placeholder={content.unitSearch} emptyLabel={content.noMatch} />
          </Field>
        </Section>

        <Section icon={CalendarDays} title={content.sections.when}>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(180px, 1fr))", gap: 12 }}>
            <Field label={content.fields.start_date} hint={content.hints.start_date} error={errors.start_date} required>
              <input type="date" className={kit.input} value={input.start_date} max={today} onChange={(event) => set({ start_date: event.target.value })}
                aria-invalid={!!errors.start_date || undefined} />
            </Field>
            <Field label={content.fields.end_date} hint={content.hints.end_date} error={errors.end_date}>
              <input type="date" className={kit.input} value={input.end_date} min={input.start_date || undefined} max={today}
                onChange={(event) => set({ end_date: event.target.value })} aria-invalid={!!errors.end_date || undefined} />
            </Field>
            <Field label={content.fields.hours} error={errors.hours}>
              <input type="number" min="0.5" step="0.5" className={kit.input} value={input.hours} onChange={(event) => set({ hours: event.target.value })}
                aria-invalid={!!errors.hours || undefined} />
            </Field>
          </div>
          <Field label={content.fields.location} error={errors.location}>{text("location", 255)}</Field>
          <Field label={content.fields.organizer} hint={content.hints.organizer} error={errors.organizer}>{text("organizer", 255)}</Field>
        </Section>

        <Section icon={Users} title={`${content.sections.people} — ${fill(content.selected, selected.length)}`}>
          <Field label={presenterRole === "TRAINER" ? content.presenter.trainer : content.presenter.speaker}
            hint={content.presenter.hint} group>
            <PersonPicker people={options.staff} placeholder={content.presenter.search} emptyLabel={content.noMatch} removeLabel={content.remove}
              selected={presenters.map((entry) => ({ id: entry.user, name: nameOf(entry.user), employee_number: null }))}
              onAdd={(person) => addPresenter(person.id)}
              onRemove={(id) => set({ participants: input.participants.filter((entry) => entry.user !== id) })} />
          </Field>
          <Field label={content.filterUnit} group>
            <UnitSelect units={options.units} locale={locale} value={staffUnit} onChange={setStaffUnit}
              placeholder={content.allUnits} emptyLabel={content.noMatch} clearLabel={content.remove} />
          </Field>
          <Field label={content.fields.participants} error={errors.participants} required group>
            <MultiPicker
              items={options.staff
                .filter((person) => !staffUnit || selected.includes(person.id) || person.units.includes(Number(staffUnit)))
                .map((person) => ({ id: person.id, label: nameOf(person.id) }))}
              selected={selected}
              onChange={(ids) => set({ participants: ids.map((id) => input.participants.find((entry) => entry.user === id) ?? { user: id, role: "ATTENDEE" }) })}
              searchLabel={content.searchStaff}
              emptyLabel={content.noMatch}
              removeLabel={content.remove}
            />
          </Field>
          {input.participants.length ? (
            <ul className={kit.rows}>
              {input.participants.map((entry) => (
                <li key={entry.user} className={kit.rowItem}>
                  <div className={kit.rowMain}><span className={kit.rowTitle}>{nameOf(entry.user)}</span></div>
                  <select className={kit.select} style={{ maxWidth: 220 }} aria-label={content.fields.role} value={entry.role}
                    onChange={(event) => setRole(entry.user, event.target.value as ParticipantRole)}>
                    {options.roles.map((role) => <option key={role.value} value={role.value}>{content.roles[role.value]}</option>)}
                  </select>
                </li>
              ))}
            </ul>
          ) : null}
        </Section>

        <Section icon={Paperclip} title={content.sections.evidence}>
          {!row ? (
            <Field label={content.fields.files} hint={content.hints.files} error={errors.files}>
              <input type="file" multiple accept=".pdf,.jpg,.jpeg,.png" className={kit.input}
                onChange={(event) => set({ files: Array.from(event.target.files ?? []) })} />
            </Field>
          ) : null}
          <Field label={content.fields.notes} error={errors.notes}>
            <textarea className={kit.textarea} rows={2} value={input.notes} onChange={(event) => set({ notes: event.target.value })} />
          </Field>
        </Section>

        {needsAck ? (
          <Section icon={Megaphone} title={content.similarTitle} hint={content.similarHint}>
            <ul className={kit.rows}>
              {similar!.map((match, index) => (
                <li key={`${match.id ?? "x"}-${index}`} className={kit.rowItem}>
                  <div className={kit.rowMain}>
                    <span className={kit.rowTitle}>{match.id ? `#${match.id} · ${match.title}` : content.similarHidden}</span>
                    <span className={kit.rowMeta}>
                      <Pill>{match.start_date}</Pill>
                      {match.reasons.map((reason) => (
                        <Pill key={reason} tone="warning">
                          {reason === "shared_participants" ? fill(content.reasons.shared_participants, match.shared_participants) : content.reasons.same_title}
                        </Pill>
                      ))}
                    </span>
                  </div>
                </li>
              ))}
            </ul>
            <label className={kit.hint} style={{ display: "inline-flex", gap: 6, alignItems: "center" }}>
              <input type="checkbox" checked={input.acknowledge} onChange={(event) => setInput({ ...input, acknowledge: event.target.checked })} />
              {content.acknowledge}
            </label>
            <Field label={content.fields.duplicate_note} error={errors.duplicate_note} required>
              <input className={kit.input} maxLength={500} value={input.duplicate_note}
                onChange={(event) => setInput({ ...input, duplicate_note: event.target.value })} />
            </Field>
          </Section>
        ) : null}
      </form>
    </Sheet>
  );
}
