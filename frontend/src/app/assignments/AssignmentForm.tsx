"use client";

import { Building2, CalendarDays, ClipboardList, Crown, LayoutTemplate, ListOrdered, Sparkles, LoaderCircle, Paperclip, Plus, UserRound, Users, UsersRound, X } from "lucide-react";
import { useEffect, useState, type CSSProperties, type FormEvent } from "react";
import { Field, kit, Notice, Section, Sheet } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { assignmentsApi, daysFromToday, localName, toFormData, type Detail, type FormInput, type Mode, type Options, type Person, type Priority, type StageRow, type Suggestion, type TeamRow, type Template } from "@/lib/assignments";
import { clearDraft, draftKey, readDraft, writeDraft } from "@/lib/drafts";
import { userMessage } from "@/lib/users";
import PersonPicker from "../administration/hr/activities/PersonPicker";
import UnitSelect from "../administration/hr/activities/UnitSelect";
import shell from "../home.module.css";
import styles from "./assignments.module.css";
import { fill, type Content } from "./shared";

const PRIORITIES: Priority[] = ["LOW", "NORMAL", "HIGH", "URGENT"];
const MODES: { key: Mode; icon: typeof Users }[] = [
  { key: "person", icon: UserRound }, { key: "unit", icon: Building2 }, { key: "team", icon: UsersRound }, { key: "stages", icon: ListOrdered },
];
const COLORS: Record<Priority, string> = { LOW: "#9fb3a6", NORMAL: "var(--primary)", HIGH: "var(--gold, #c9a24a)", URGENT: "var(--danger)" };

export type Seed = { title?: string; description?: string; due_date?: string };

function initial(options: Options, row: Detail | null, parent: Detail | null, seed?: Seed): FormInput {
  const team = row?.team.map((member) => ({ user: member.person.id, lead: member.lead, part: member.part, due_date: member.due_date ?? "" })) ?? [];
  return {
    template: "",
    mode: row && team.length > 1 ? "team" : "person",
    target_unit: row?.target_unit ? String(row.target_unit.id) : "",
    team,
    stages: [],
    title: row?.title ?? seed?.title ?? "",
    description: row?.description ?? seed?.description ?? "",
    assignment_type: row?.type ? String(row.type.id) : "",
    priority: row?.priority ?? parent?.priority ?? "NORMAL",
    unit: row ? String(row.unit.id) : parent ? String(parent.unit.id) : options.my_units[0] ? String(options.my_units[0]) : "",
    reviewer: row?.reviewer?.id ?? null,
    start_date: row?.start_date ?? "",
    due_date: row?.due_date ?? parent?.due_date ?? seed?.due_date ?? "",
    estimated_hours: row?.times.estimated_hours ? String(row.times.estimated_hours) : "",
    assignees: row?.assignees.map((person) => person.id) ?? (options.can_assign ? [] : [options.me]),
    watchers: row?.watchers.map((person) => person.id) ?? [],
    files: [],
    parent: parent?.id ?? null,
  };
}

export default function AssignmentForm({ content, locale, options, row = null, parent = null, seed, onCancel, onSaved }: {
  seed?: Seed;
  content: Content;
  locale: Locale;
  options: Options;
  row?: Detail | null;
  parent?: Detail | null;
  onCancel: () => void;
  onSaved: (id: number) => void;
}) {
  // مهمة جديدة (لا تعديل ولا فرعية ولا من بذرة): نصّها يُحفظ في المتصفح أثناء الكتابة، ويُستعاد إن أُغلقت النافذة قبل الحفظ.
  const local = !row && !parent && !seed ? draftKey("task", options.me) : null;
  const [restored, setRestored] = useState(() => !!(local && readDraft<Partial<FormInput>>(local)));
  const [input, setInput] = useState<FormInput>(() => ({ ...initial(options, row, parent, seed), ...(local ? readDraft<Partial<FormInput>>(local) ?? {} : {}) }));
  const { title: draftTitle, description: draftText, priority: draftPriority, start_date: draftStart, due_date: draftDue, estimated_hours: draftHours } = input;
  useEffect(() => {
    if (!local) return;
    const timer = window.setTimeout(() => {
      if (draftTitle.trim() || draftText.trim()) {
        writeDraft(local, { title: draftTitle, description: draftText, priority: draftPriority, start_date: draftStart, due_date: draftDue, estimated_hours: draftHours });
      } else clearDraft(local);
    }, 600);
    return () => window.clearTimeout(timer);
  }, [local, draftTitle, draftText, draftPriority, draftStart, draftDue, draftHours]);
  const [error, setError] = useState<ApiError | null>(null);
  const [busy, setBusy] = useState(false);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error ? (error.kind === "validation" ? error.detail : userMessage(error, content)) : undefined;
  const set = (patch: Partial<FormInput>) => setInput((current) => ({ ...current, ...patch }));
  // القالب يملأ الحقول والخطوات (مراحل) ومدتها الافتراضية؛ يبقى كل شيء قابلاً للتعديل قبل الحفظ.
  const applyTemplate = (template: Template) => {
    const due = template.duration_days ? daysFromToday(template.duration_days) : input.due_date;
    set({
      template: String(template.id), title: template.title, description: template.description, priority: template.priority,
      assignment_type: template.type ? String(template.type.id) : input.assignment_type, due_date: due,
      estimated_hours: template.estimated_hours ? String(template.estimated_hours) : input.estimated_hours,
      ...(template.steps.length ? { mode: "stages" as const, stages: template.steps.map((step) => ({ title: step.title, days: String(step.days || ""),
        assignee: null, due_date: "", reviewer: null })) } : {}),
    });
  };
  const setMember = (user: number, patch: Partial<TeamRow>) =>
    set({ team: input.team.map((member) => (member.user === user ? { ...member, ...patch } : member)) });
  const setStage = (index: number, patch: Partial<StageRow>) =>
    set({ stages: input.stages.map((stage, other) => (other === index ? { ...stage, ...patch } : stage)) });
  const [heads, setHeads] = useState<Person[] | null>(null);
  const [suggestion, setSuggestion] = useState<Suggestion | null>(null);
  const [asking, setAsking] = useState(false);
  // المساعد يقترح فقط: لا يغيّر شيئاً حتى تضغط «تطبيق».
  async function askAssistant() {
    setAsking(true);
    const result = await assignmentsApi.suggest({ type: input.assignment_type || undefined, title: input.title || undefined, unit: input.unit || undefined });
    setAsking(false);
    if (result.ok) setSuggestion(result.data);
  }
  async function previewHeads(unit: string) {
    setHeads(null);
    if (!unit) return;
    const result = await assignmentsApi.unitHeads(unit);
    setHeads(result.ok ? result.data.heads : []);
  }
  // مهمة شخصية: أنا وحدي المنفّذ، بلا متابعين ولا معتمد ولا وحدة ولا مراحل — لا تحتاج اعتماداً إدارياً.
  const own = !options.can_assign;
  const personal = input.mode === "person" && input.assignees.length > 0 && input.assignees.every((id) => id === options.me)
    && !input.watchers.length && !input.reviewer && !parent;

  // الأسماء: من قائمة من يمكن تكليفهم، ثم من التكليف نفسه (لمن لم يعد ضمن القائمة).
  const known = new Map(options.staff.map((person) => [person.id, person]));
  for (const person of [...(row?.assignees ?? []), ...(row?.watchers ?? []), ...(row?.reviewer ? [row.reviewer] : [])]) {
    if (!known.has(person.id)) known.set(person.id, person);
  }
  const people = (ids: number[]) => ids.map((id) => known.get(id) ?? { id, name: `#${id}`, employee_number: null });
  // المراجع من خارج نطاق التكليف يُرفض في الخادم؛ القائمة نفسها لمن يُكلَّف.
  const staff = options.staff;

  async function save(event?: FormEvent, draft = false) {
    event?.preventDefault();
    setError(null);
    setBusy(true);
    const form = toFormData(input, { editing: !!row, draft });
    const saved = row ? await assignmentsApi.update(row.id, form) : await assignmentsApi.create(form);
    setBusy(false);
    if (saved.ok) {
      if (local) clearDraft(local);
      return onSaved(saved.data.id);
    }
    setError(saved.error);
  }

  const today = new Date().toLocaleDateString("en-CA");
  const title = row ? content.editTitle : parent ? `${content.subtaskTitle}: ${parent.title}` : content.newTitle;

  return (
    <Sheet title={title} subtitle={content.formHint} onClose={onCancel} closeLabel={content.cancel}
      footer={
        <>
          <button type="button" className={kit.primary} disabled={busy || !input.title.trim() || !input.unit
            || (input.mode === "unit" ? !input.target_unit || !heads?.length : input.mode === "team" ? !input.team.length : !input.assignees.length)}
            onClick={() => void save()}>
            {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null}
            {content.save}
          </button>
          {!row ? (
            <button type="button" className={kit.ghost} disabled={busy || !input.title.trim() || !input.unit}
              onClick={() => void save(undefined, true)}>
              {content.draft.save}
            </button>
          ) : null}
          <button type="button" className={kit.ghost} onClick={onCancel}>{content.cancel}</button>
        </>
      }>
      <form onSubmit={(event) => void save(event)} style={{ display: "grid", gap: 16 }}>
        {general ? <Notice tone="error">{general}</Notice> : null}
        {restored ? (
          <Notice tone="info">
            {content.draft.restored}{" "}
            <button type="button" className={kit.ghost} onClick={() => {
              if (local) clearDraft(local);
              setInput(initial(options, row, parent, seed));
              setRestored(false);
            }}>{content.draft.discard}</button>
          </Notice>
        ) : null}

        {!own && !row && !parent && options.templates.some((template) => template.is_active) ? (
          <Section icon={LayoutTemplate} title={content.templates.pick}>
            <div className={styles.chips} style={{ margin: 0 }}>
              <button type="button" className={styles.chip} aria-pressed={!input.template} onClick={() => set({ template: "" })}>
                {content.templates.none}
              </button>
              {options.templates.filter((template) => template.is_active).map((template) => (
                <button key={template.id} type="button" className={styles.chip} aria-pressed={input.template === String(template.id)}
                  onClick={() => applyTemplate(template)}>
                  {localName(template, locale)}
                  {template.steps.length ? <b>{template.steps.length}</b> : null}
                </button>
              ))}
            </div>
            {input.template ? <small className={kit.hint}>{content.templates.applied}</small> : null}
          </Section>
        ) : null}

        <Section icon={ClipboardList} title={content.sections.what}>
          <Field label={content.fields.title} error={errors.title} required>
            <input className={kit.input} value={input.title} maxLength={300} autoFocus onChange={(event) => set({ title: event.target.value })}
              aria-invalid={!!errors.title || undefined} />
          </Field>
          <Field label={content.fields.description} error={errors.description}>
            <textarea className={kit.textarea} rows={3} value={input.description} onChange={(event) => set({ description: event.target.value })} />
          </Field>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))", gap: 12 }}>
            <Field label={content.fields.assignment_type} hint={content.hints.type} error={errors.assignment_type}>
              <select className={kit.select} value={input.assignment_type} onChange={(event) => set({ assignment_type: event.target.value })}>
                <option value="">{content.noType}</option>
                {[...options.categories.map((group) => ({ key: String(group.id), label: localName(group, locale), id: group.id as number | null })),
                  { key: "none", label: "—", id: null }].map((group) => {
                  const rows = options.types.filter((type) => type.category === group.id && (type.is_active || String(type.id) === input.assignment_type));
                  if (!rows.length) return null;
                  const items = rows.map((type) => <option key={type.id} value={type.id}>{localName(type, locale)}</option>);
                  return group.id === null && !options.categories.length ? items : <optgroup key={group.key} label={group.label}>{items}</optgroup>;
                })}
              </select>
            </Field>
            <Field label={content.fields.unit} error={errors.unit} required group>
              <UnitSelect units={options.units} locale={locale} value={input.unit} allowClear={false} onChange={(unit) => set({ unit })}
                placeholder={content.unitSearch} emptyLabel={content.noMatch} invalid={!!errors.unit} />
            </Field>
          </div>
          <Field label={content.fields.priority} group>
            <div className={styles.priorities}>
              {PRIORITIES.map((value) => (
                <button key={value} type="button" aria-pressed={input.priority === value} style={{ "--priority": COLORS[value] } as CSSProperties}
                  onClick={() => set({ priority: value })}>
                  {content.priority[value]}
                </button>
              ))}
            </div>
          </Field>
        </Section>

        <Section icon={Users} title={content.sections.who}>
          {/* بلا صلاحية التكليف: مهمة شخصية لنفسه فقط؛ لا اختيار لمنفّذ أو معتمد أو متابع. */}
          {own ? <div className={styles.personal}><UserRound size={16} aria-hidden /> {content.modes.personal}</div> : (<>
          {!row && !parent ? (
            <div className={styles.modes} role="radiogroup" aria-label={content.modes.title}>
              {MODES.map(({ key, icon: Icon }) => (
                <button key={key} type="button" role="radio" aria-checked={input.mode === key} onClick={() => set({ mode: key })}>
                  <Icon size={18} aria-hidden />
                  <strong>{content.modes[key]}</strong>
                  <small>{content.modes.hints[key]}</small>
                </button>
              ))}
            </div>
          ) : null}
          {personal ? <div className={styles.personal}><UserRound size={16} aria-hidden /> {content.modes.personal}</div> : null}

          {input.mode === "unit" ? (
            <Field label={content.modes.targetUnit} hint={content.modes.targetHint} error={errors.target_unit} required group>
              <UnitSelect units={options.units} locale={locale} value={input.target_unit} allowClear={false}
                onChange={(target_unit) => { set({ target_unit, unit: target_unit }); void previewHeads(target_unit); }}
                placeholder={content.unitSearch} emptyLabel={content.noMatch} invalid={!!errors.target_unit} />
              {heads ? (
                heads.length ? <small className={kit.hint}>{content.modes.headWill}: <strong>{heads.map((person) => person.name).join("، ")}</strong></small>
                  : <small className={kit.error}>{content.modes.noHead}</small>
              ) : null}
            </Field>
          ) : null}

          {input.mode === "person" || input.mode === "stages" ? (
            <Field label={input.mode === "stages" ? content.modes.owner : content.fields.assignees} hint={content.hints.assignees}
              error={errors.assignees} required group>
              <PersonPicker people={staff} selected={people(input.assignees)} placeholder={content.searchPeople} emptyLabel={content.noMatch}
                removeLabel={content.remove}
                onAdd={(person) => set({ assignees: [...input.assignees, person.id], watchers: input.watchers.filter((id) => id !== person.id) })}
                onRemove={(id) => set({ assignees: input.assignees.filter((value) => value !== id) })} />
            </Field>
          ) : null}

          {input.mode === "team" ? (
            <Field label={content.modes.members} hint={content.modes.membersHint} error={errors.team} required group>
              <PersonPicker people={staff} selected={people(input.team.map((member) => member.user))} placeholder={content.searchPeople}
                emptyLabel={content.noMatch} removeLabel={content.remove}
                onAdd={(person) => set({ team: [...input.team, { user: person.id, lead: input.team.length === 0, part: "", due_date: "" }] })}
                onRemove={(id) => {
                  const rest = input.team.filter((member) => member.user !== id);
                  if (rest.length && !rest.some((member) => member.lead)) rest[0] = { ...rest[0], lead: true };
                  set({ team: rest });
                }} />
              {input.team.length ? (
                <div className={styles.teamTable}>
                  {input.team.map((member) => (
                    <div key={member.user} className={styles.teamRow} data-lead={member.lead || undefined}>
                      <button type="button" className={styles.lead} aria-pressed={member.lead} title={content.modes.lead}
                        onClick={() => set({ team: input.team.map((other) => ({ ...other, lead: other.user === member.user })) })}>
                        <Crown size={15} aria-hidden />
                      </button>
                      <strong>{people([member.user])[0].name}</strong>
                      <input className={kit.input} placeholder={content.modes.part} value={member.part} maxLength={300}
                        onChange={(event) => setMember(member.user, { part: event.target.value })} />
                      <input type="date" className={kit.input} value={member.due_date} aria-label={content.modes.partDue}
                        max={input.due_date || undefined} onChange={(event) => setMember(member.user, { due_date: event.target.value })} />
                    </div>
                  ))}
                </div>
              ) : null}
            </Field>
          ) : null}

          {input.mode === "stages" ? (
            <Field label={content.modes.stagesField} hint={`${content.modes.stagesHint} ${content.modes.stageHelp}`} error={errors.stages} group>
              <ol className={styles.stages}>
                {input.stages.map((stage, index) => (
                  <li key={index}>
                    <span className={styles.stepNo}>{index + 1}</span>
                    <input className={kit.input} placeholder={content.modes.stageTitle} value={stage.title} maxLength={300}
                      onChange={(event) => setStage(index, { title: event.target.value })} />
                    <select className={kit.select} value={stage.assignee ?? ""} aria-label={content.modes.stageOwner}
                      onChange={(event) => setStage(index, { assignee: event.target.value ? Number(event.target.value) : null })}>
                      <option value="">{content.modes.sameOwner}</option>
                      {staff.map((person) => <option key={person.id} value={person.id}>{person.name}</option>)}
                    </select>
                    <input type="number" min={0} max={365} className={kit.input} value={stage.days} placeholder={content.modes.stageDays}
                      aria-label={content.modes.stageDays} onChange={(event) => setStage(index, { days: event.target.value })} />
                    <select className={kit.select} value={stage.reviewer ?? ""} aria-label={content.modes.stageReviewer}
                      onChange={(event) => setStage(index, { reviewer: event.target.value ? Number(event.target.value) : null })}>
                      <option value="">{content.modes.stageReviewer}</option>
                      {staff.map((person) => <option key={person.id} value={person.id}>{person.name}</option>)}
                    </select>
                    <button type="button" className={kit.ghost} aria-label={content.remove}
                      onClick={() => set({ stages: input.stages.filter((_, other) => other !== index) })}><X size={15} aria-hidden /></button>
                  </li>
                ))}
              </ol>
              <div className={styles.actions}>
                <button type="button" className={kit.ghost} onClick={() => set({ stages: [...input.stages, { title: "", assignee: null, due_date: "", days: "", reviewer: null }] })}>
                  <Plus size={15} aria-hidden /> {content.modes.addStage}
                </button>
                {input.stages.length === 0 ? (
                  <button type="button" className={kit.ghost} onClick={() => set({ stages: content.modes.planTemplate.map((title) => ({ title, assignee: null, due_date: "", days: "", reviewer: null })) })}>
                    {content.modes.usePlan}
                  </button>
                ) : null}
              </div>
            </Field>
          ) : null}

          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: 12 }}>
            <Field label={content.modes.approver} hint={content.hints.reviewer} error={errors.reviewer} group>
              <PersonPicker people={staff} selected={input.reviewer ? people([input.reviewer]) : []} placeholder={content.searchPeople}
                emptyLabel={content.noMatch} removeLabel={content.remove}
                onAdd={(person) => set({ reviewer: person.id })} onRemove={() => set({ reviewer: null })} />
            </Field>
            <Field label={content.modes.followers} hint={content.hints.watchers} error={errors.watchers} group>
              <PersonPicker people={staff.filter((person) => !input.assignees.includes(person.id))} selected={people(input.watchers)}
                placeholder={content.searchPeople} emptyLabel={content.noMatch} removeLabel={content.remove}
                onAdd={(person) => set({ watchers: [...input.watchers, person.id] })}
                onRemove={(id) => set({ watchers: input.watchers.filter((value) => value !== id) })} />
            </Field>
          </div>
          </>)}
        </Section>

        <Section icon={Sparkles} title={content.assistant.title} hint={content.assistant.hint}>
          <div>
            <button type="button" className={kit.ghost} disabled={asking} onClick={() => void askAssistant()}>
              <Sparkles size={16} aria-hidden /> {content.assistant.ask}
            </button>
          </div>
          {suggestion ? (
            suggestion.basis === 0 ? <small className={kit.hint}>{content.assistant.none}</small> : (
              <div className={styles.prompt}>
                {suggestion.duration_days !== null ? (
                  <span>
                    <strong>{fill(content.assistant.duration, suggestion.duration_days)}</strong>
                    {suggestion.range_days ? ` · ${content.assistant.range.replace("{a}", String(suggestion.range_days[0])).replace("{b}", String(suggestion.range_days[1]))}` : ""}
                  </span>
                ) : null}
                <small className={kit.hint}>
                  {fill(content.assistant.basis, suggestion.basis)}{suggestion.source ? ` (${content.assistant.sources[suggestion.source]})` : ""}
                </small>
                {suggestion.steps.length ? (
                  <ol style={{ margin: 0, paddingInlineStart: 20 }}>
                    {suggestion.steps.map((step) => (
                      <li key={step.title}>{step.title}{step.days ? ` — ${step.days} ${content.modes.stageDays}` : ""} <small className={kit.hint}>{fill(content.assistant.stepUsed, step.used)}</small></li>
                    ))}
                  </ol>
                ) : null}
                <div className={styles.actions}>
                  {suggestion.duration_days !== null ? (
                    <button type="button" className={kit.ghost} onClick={() => set({ due_date: daysFromToday(suggestion.duration_days ?? 0) })}>
                      {content.assistant.applyDuration}
                    </button>
                  ) : null}
                  {suggestion.steps.length && !row ? (
                    <button type="button" className={kit.ghost} onClick={() => set({ mode: "stages", stages: suggestion.steps.map((step) => ({
                      title: step.title, days: step.days ? String(step.days) : "", assignee: null, due_date: "", reviewer: null })) })}>
                      {content.assistant.applySteps}
                    </button>
                  ) : null}
                </div>
              </div>
            )
          ) : null}
        </Section>

        <Section icon={CalendarDays} title={content.sections.when}>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 12 }}>
            <Field label={content.fields.start_date} error={errors.start_date}>
              <input type="date" className={kit.input} value={input.start_date} onChange={(event) => set({ start_date: event.target.value })} />
            </Field>
            <Field label={content.fields.estimated_hours} error={errors.estimated_hours}>
              <input type="number" min="0.5" step="0.5" className={kit.input} value={input.estimated_hours}
                onChange={(event) => set({ estimated_hours: event.target.value })} />
            </Field>
            <Field label={content.fields.due_date} error={errors.due_date}>
              <input type="date" className={kit.input} value={input.due_date} min={input.start_date || (row ? undefined : today)}
                onChange={(event) => set({ due_date: event.target.value })} aria-invalid={!!errors.due_date || undefined} />
            </Field>
          </div>
        </Section>

        {!row ? (
          <Section icon={Paperclip} title={content.sections.files}>
            <Field label={content.fields.files} error={errors.files}>
              <input type="file" multiple accept=".pdf,.jpg,.jpeg,.png" className={kit.input}
                onChange={(event) => set({ files: Array.from(event.target.files ?? []) })} />
            </Field>
          </Section>
        ) : null}
      </form>
    </Sheet>
  );
}
