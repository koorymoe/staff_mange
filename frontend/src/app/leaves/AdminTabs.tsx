"use client";

import { BellRing, BriefcaseBusiness, CalendarDays, CalendarPlus, CalendarRange, Clock3, Coins, FileText, Hash, History, KeyRound, Landmark, Languages, ListChecks, Paperclip, Pencil, Plus, Save, Scale, Settings2, Tags, Type, UsersRound, Workflow, type LucideIcon } from "lucide-react";
import { Choice, Field, Group, QualForm } from "@/components/QualForm";
import items from "../administration/hr/items.module.css";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { ApiError } from "@/lib/api";
import { amount, leavesApi, type Employee, type LeaveType, type Options, type Rule } from "@/lib/leaves";
import { userMessage } from "@/lib/users";
import forms from "./admin-forms.module.css";
import bal from "./balances.module.css";
import shell from "./admin-shell.module.css";
import { balanceLine, errorsOf, Failure, Loading, useLoad, type Content } from "./shared";

export function Problem({ error, content }: { error: ApiError | null; content: Content }) {
  if (!error) return null;
  const { fields, general } = errorsOf(error);
  const all = [...general, ...Object.entries(fields).map(([key, value]) => `${key}: ${value.join(" ")}`)];
  return <p className={forms.error} role="alert">{error.kind === "validation" ? all.join(" — ") || content.failed : userMessage(error, content)}</p>;
}

// --- الأنواع والقواعد ---

const FLAGS = ["is_active", "allows_half_day", "has_balance", "deducts", "excludes_weekends", "excludes_holidays", "requires_document",
  "allows_past"] as const;
const BLANK_TYPE: Partial<LeaveType> = { code: "", name_ar: "", name_en: "", description: "", unit: "DAY", workflow_code: "", document_note: "",
  is_active: true, allows_half_day: false, has_balance: false, deducts: false, excludes_weekends: false, excludes_holidays: false,
  requires_document: false, allows_past: false, user_types: [], balance_from: null, sort_order: 0 };

export function TypesTab({ options, content }: { options: Options; content: Content }) {
  const fetcher = useCallback(() => leavesApi.types(), []);
  const { load, reload } = useLoad(fetcher, content);
  const [editing, setEditing] = useState<Partial<LeaveType> | null>(null);
  const [rulesOf, setRulesOf] = useState<LeaveType | null>(null);
  const canTypes = options.can.manage_leavetype;

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "failed") return <Failure message={load.message} onRetry={() => void reload()} content={content} />;

  return (
    <section className={shell.panel}>
      {editing ? (
        <TypeForm initial={editing} types={load.data} options={options} content={content} onDone={() => { setEditing(null); void reload(); }} />
      ) : canTypes ? (
        <button type="button" className={forms.primaryButton} onClick={() => setEditing(BLANK_TYPE)}><Plus size={16} aria-hidden /> {content.types.add}</button>
      ) : null}
      <ul className={forms.list}>
        {load.data.map((kind) => (
          <li key={kind.id} className={forms.row}>
            <div className={forms.rowText}>
              <span className={forms.rowValue}>{kind.name_ar} <small>({kind.code})</small></span>
              <span className={forms.rowMeta}>
                {content.unit[kind.unit]} · {FLAGS.filter((flag) => flag !== "is_active" && kind[flag]).map((flag) => content.types[flag]).join(" · ")}
              </span>
              <span className={forms.rowMeta}>{content.types.workflow_code}: {kind.workflow_code || "—"}</span>
            </div>
            <div className={forms.rowActions}>
              <span className={kind.is_active ? forms.badgeActive : forms.badgeInactive}>{kind.is_active ? content.types.is_active : "—"}</span>
              {canTypes ? <button type="button" className={forms.linkButton} onClick={() => setEditing(kind)}>{content.types.edit}</button> : null}
              <button type="button" className={forms.linkButton} onClick={() => setRulesOf(rulesOf?.id === kind.id ? null : kind)}>{content.rules.title}</button>
            </div>
          </li>
        ))}
      </ul>
      {rulesOf ? <RulesPanel kind={rulesOf} options={options} content={content} /> : null}
    </section>
  );
}

function TypeForm({ initial, types, options, content, onDone }: { initial: Partial<LeaveType>; types: LeaveType[]; options: Options; content: Content; onDone: () => void }) {
  const [input, setInput] = useState<Partial<LeaveType>>(initial);
  const [error, setError] = useState<ApiError | null>(null);
  const ICON = { code: KeyRound, name_ar: Type, name_en: Languages, description: FileText, workflow_code: Workflow, document_note: Paperclip } as const;
  const text = (field: "code" | "name_ar" | "name_en" | "description" | "workflow_code" | "document_note", wide = false) => (
    <Field icon={ICON[field]} label={content.types[field]} wide={wide}>
      <input value={String(input[field] ?? "")} onChange={(event) => setInput({ ...input, [field]: event.target.value })} />
    </Field>
  );

  async function submit(event: FormEvent) {
    event.preventDefault();
    const result = await leavesApi.saveType(input, initial.id);
    if (result.ok) onDone();
    else setError(result.error);
  }

  return (
    <QualForm title={initial.id ? content.types.edit : content.types.add} icon={initial.id ? Pencil : Plus} onSubmit={submit} onCancel={onDone}
      cancel={content.cancel} submit={<><Save size={16} aria-hidden /> {content.save}</>} general={<Problem error={error} content={content} />}>
      <Group number={1} icon={Tags} title={content.qual.typeBasic}>
        {text("code")}{text("name_ar")}{text("name_en")}
        {text("description", true)}
      </Group>
      <Group number={2} icon={Settings2} title={content.qual.typeSetup}>
        <Field icon={Workflow} label={content.types.workflow_code} hint={content.types.workflowHint}>
          <select value={input.workflow_code ?? ""} onChange={(event) => setInput({ ...input, workflow_code: event.target.value })}>
            <option value="">{content.types.noWorkflow}</option>
            {options.workflows.map((row) => <option key={row.code} value={row.code}>{row.name} ({row.code})</option>)}
            {input.workflow_code && !options.workflows.some((row) => row.code === input.workflow_code)
              ? <option value={input.workflow_code}>{input.workflow_code} — {content.types.workflowMissing}</option> : null}
          </select>
        </Field>
        <Field icon={Clock3} label={content.types.unit}>
          <select value={input.unit} onChange={(event) => setInput({ ...input, unit: event.target.value as LeaveType["unit"] })}>
            <option value="DAY">{content.unit.DAY}</option>
            <option value="HOUR">{content.unit.HOUR}</option>
          </select>
        </Field>
        <Field icon={Coins} label={content.types.balance_from}>
          <select value={input.balance_from ?? ""} onChange={(event) => setInput({ ...input, balance_from: event.target.value ? Number(event.target.value) : null })}>
            <option value="">—</option>
            {types.filter((row) => row.id !== initial.id && row.has_balance).map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
          </select>
        </Field>
      </Group>
      <Group number={3} icon={ListChecks} title={content.qual.typeFlags}>
        <div className={`${items.choices} ${items.wide}`}>
          {FLAGS.map((flag) => (
            <Choice key={flag} label={content.types[flag]}>
              {/* الأنواع الحساسة يديرها أصحاب صلاحيات القواعد (يفرضه الخادم أيضاً). */}
              <input type="checkbox" checked={!!input[flag]} onChange={(event) => setInput({ ...input, [flag]: event.target.checked })} />
            </Choice>
          ))}
        </div>
        {input.requires_document ? text("document_note", true) : null}
      </Group>
      <Group number={4} icon={UsersRound} title={content.types.user_types}>
        <div className={`${items.choices} ${items.wide}`}>
          {options.user_types.map((row) => (
            <Choice key={row.id} label={row.name}>
              <input type="checkbox" checked={input.user_types?.includes(row.id) ?? false}
                onChange={(event) => setInput({ ...input, user_types: event.target.checked ? [...(input.user_types ?? []), row.id] : (input.user_types ?? []).filter((id) => id !== row.id) })} />
            </Choice>
          ))}
        </div>
      </Group>
    </QualForm>
  );
}

const BLANK_RULE = { key: "", value: "", user_type: "", source: "", reference_number: "", reference_date: "", issuer: "", description: "",
  effective_from: "", effective_to: "", supersedes: "" };

function RulesPanel({ kind, options, content }: { kind: LeaveType; options: Options; content: Content }) {
  const fetcher = useCallback(() => leavesApi.rules(kind.id), [kind.id]);
  const { load, reload } = useLoad(fetcher, content);
  const [input, setInput] = useState(BLANK_RULE);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);
  const userType = (id: number | null) => options.user_types.find((row) => row.id === id)?.name ?? content.rules.allTypes;

  async function create(event: FormEvent) {
    event.preventDefault();
    const body = Object.fromEntries(Object.entries({ ...input, leave_type: kind.id }).filter(([, value]) => value !== ""));
    const result = await leavesApi.createRule(body);
    if (!result.ok) return setError(result.error);
    setError(null);
    setAdding(false);
    setInput(BLANK_RULE);
    void reload();
  }

  async function act(rule: Rule, action: "approve" | "retire") {
    const reason = window.prompt(content.rules.reason) ?? "";
    if (action === "retire" && !reason.trim()) return;
    // إيقاف قاعدة ملزمة يتطلب رقم مستند إلغائها (يفرضه الخادم أيضاً).
    const reference = action === "retire" && rule.binding ? window.prompt(content.rules.repealReference) ?? "" : "";
    if (action === "retire" && rule.binding && !reference.trim()) return;
    const result = await leavesApi.ruleAction(rule.id, action, reason, reference);
    if (!result.ok) return setError(result.error);
    setError(null);
    void reload();
  }

  const RULE_ICON: Partial<Record<keyof typeof BLANK_RULE, LucideIcon>> = {
    value: Hash, reference_number: Hash, reference_date: CalendarDays, issuer: Landmark, effective_from: CalendarDays, effective_to: CalendarDays, description: FileText,
  };
  const field = (name: keyof typeof BLANK_RULE, type = "text", wide = false) => (
    <Field icon={RULE_ICON[name] ?? FileText} label={content.rules[name as keyof Content["rules"]] as string} wide={wide}>
      <input type={type} value={input[name]} onChange={(event) => setInput({ ...input, [name]: event.target.value })} />
    </Field>
  );

  return (
    <div>
      <h3 className={shell.sectionTitle}>{content.rules.title}: {kind.name_ar}</h3>
      <p className={forms.hint}>{content.rules.noValues}</p>
      <Problem error={error} content={content} />
      {load.status === "loading" ? <Loading content={content} /> : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : load.data.length === 0 ? <p className={forms.empty}>{content.rules.empty}</p> : (
        <ul className={forms.list}>
          {load.data.map((rule) => (
            <li key={rule.id} className={forms.row}>
              <div className={forms.rowText}>
                <span className={forms.rowValue} title={options.rule_keys.find((row) => row.key === rule.key)?.help}>{rule.key_label}: {amount(rule.value)}</span>
                <span className={forms.rowMeta}>{userType(rule.user_type)} · {rule.source_label}{rule.reference_number ? ` (${rule.reference_number})` : ""}</span>
                <span className={forms.rowMeta}>{rule.effective_from} → {rule.effective_to ?? "…"}</span>
              </div>
              <div className={forms.rowActions}>
                <span className={rule.status === "APPROVED" ? forms.badgeActive : forms.badgeInactive}>{content.rules.status[rule.status]}</span>
                {options.can.approve_rules && rule.status === "DRAFT" ? (
                  <button type="button" className={forms.linkButton} onClick={() => void act(rule, "approve")}>{content.rules.approve}</button>
                ) : null}
                {options.can.approve_rules && rule.status === "APPROVED" ? (
                  <button type="button" className={forms.linkButton} onClick={() => void act(rule, "retire")}>{content.rules.retire}</button>
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      )}
      {options.can.manage_rules ? (
        adding ? (
          <QualForm title={`${content.rules.add}: ${kind.name_ar}`} icon={Scale} onSubmit={create} onCancel={() => setAdding(false)}
            cancel={content.cancel} submit={<><Save size={16} aria-hidden /> {content.save}</>}>
            <Group number={1} icon={Scale} title={content.qual.ruleValue}>
              <Field icon={Settings2} label={content.rules.key} hint={options.rule_keys.find((row) => row.key === input.key)?.help}>
                <select value={input.key} onChange={(event) => setInput({ ...input, key: event.target.value })}>
                  <option value="">{content.choose}</option>
                  {options.rule_keys.map((row) => <option key={row.key} value={row.key}>{row.label}</option>)}
                </select>
              </Field>
              {field("value", "number")}
              <Field icon={UsersRound} label={content.rules.user_type}>
                <select value={input.user_type} onChange={(event) => setInput({ ...input, user_type: event.target.value })}>
                  <option value="">{content.rules.allTypes}</option>
                  {options.user_types.map((row) => <option key={row.id} value={row.id}>{row.name}</option>)}
                </select>
              </Field>
            </Group>
            <Group number={2} icon={FileText} title={content.qual.ruleSource}>
              <Field icon={Landmark} label={content.rules.source}>
                <select value={input.source} onChange={(event) => setInput({ ...input, source: event.target.value })}>
                  <option value="">{content.choose}</option>
                  {options.rule_sources.map((row) => <option key={row.key} value={row.key}>{row.label}</option>)}
                </select>
              </Field>
              {field("reference_number")}{field("reference_date", "date")}{field("issuer")}
            </Group>
            <Group number={3} icon={CalendarDays} title={content.qual.ruleTime}>
              {field("effective_from", "date")}{field("effective_to", "date")}
              <Field icon={History} label={content.rules.supersedes}>
                <select value={input.supersedes} onChange={(event) => setInput({ ...input, supersedes: event.target.value })}>
                  <option value="">—</option>
                  {load.status === "ready" ? load.data.filter((rule) => rule.status === "APPROVED").map((rule) => (
                    <option key={rule.id} value={rule.id}>{rule.key_label}: {amount(rule.value)} ({rule.effective_from})</option>
                  )) : null}
                </select>
              </Field>
              {field("description", "text", true)}
            </Group>
          </QualForm>
        ) : (
          <button type="button" className={forms.primaryButton} onClick={() => setAdding(true)}><Plus size={16} aria-hidden /> {content.rules.add}</button>
        )
      ) : null}
    </div>
  );
}

// --- العطل وأسبوع العمل ---

export function CalendarTab({ content, canEdit }: { content: Content; canEdit: boolean }) {
  const [year, setYear] = useState(new Date().getFullYear());
  const fetcher = useCallback(() => leavesApi.calendar(year), [year]);
  const { load, reload } = useLoad(fetcher, content);
  const [holiday, setHoliday] = useState({ date: "", name: "", source_note: "" });
  const [addingHoliday, setAddingHoliday] = useState(false);
  const [week, setWeek] = useState({ weekend_days: [] as number[], effective_from: "", source_note: "" });
  const [error, setError] = useState<ApiError | null>(null);

  async function run(promise: Promise<{ ok: boolean; error?: ApiError }>) {
    const result = await promise;
    if (!result.ok) { setError(result.error ?? null); return false; }
    setError(null);
    void reload();
    return true;
  }

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "failed") return <Failure message={load.message} onRetry={() => void reload()} content={content} />;
  const current = load.data.workweeks[0];

  const days = content.calendar.days;
  const holidays = [...load.data.holidays].sort((x, y) => x.date.localeCompare(y.date));

  return (
    <section className={shell.panel}>
      <div className={bal.guide}>
        <strong>ليش هالصفحة؟</strong>
        <p>حتى النظام يحسب مدة الإجازة صح. مثال: موظف طلب إجازة من الخميس إلى الأحد = 4 أيام بالتقويم، بس إذا الجمعة والسبت عطلة
          تنحسب عليه <b>يومين بس</b>. وإذا بيها عطلة رسمية (مثل عيد) ما تنحسب هم.</p>
        <p>هذا يطبّق فقط على أنواع الإجازة المفعّل بيها «لا تُحتسب العطل الأسبوعية» أو «لا تُحتسب العطل الرسمية» من «الأنواع والقواعد».</p>
      </div>
      <Problem error={error} content={content} />

      <div className={bal.card} style={{ marginTop: 16 }}>
        <h4>١. العطلة الأسبوعية</h4>
        <p>الأيام اللي ما بيها دوام كل أسبوع.</p>
        {current ? (
          <div className={bal.dayRow} aria-label="العطلة الحالية">
            {days.map((name, day) => <span key={name} data-off={current.weekend_days.includes(day) || undefined}>{name}</span>)}
          </div>
        ) : <p className={forms.error}>{content.calendar.noWorkweek} — حدّدها حتى تنحسب الإجازات صح.</p>}
        {current ? <p>المعتمدة حالياً من {current.effective_from}{current.source_note ? ` · ${current.source_note}` : ""}. الأيام الملوّنة = عطلة.</p> : null}
        {canEdit ? (
          <details className={bal.more}>
            <summary>تغيير العطلة الأسبوعية</summary>
            <QualForm title={content.qual.weekTitle} icon={CalendarRange} onSubmit={(event) => { event.preventDefault(); void run(leavesApi.addWorkweek(week)); }}
              submit={<><Save size={16} aria-hidden /> {content.calendar.addWorkweek}</>} disabled={!week.effective_from}>
              <Group number={1} icon={CalendarDays} title={content.qual.weekDays}>
                <div className={`${bal.dayRow} ${items.wide}`}>
                  {days.map((name, day) => (
                    <button key={name} type="button" aria-pressed={week.weekend_days.includes(day)} data-off={week.weekend_days.includes(day) || undefined}
                      onClick={() => setWeek({ ...week, weekend_days: week.weekend_days.includes(day) ? week.weekend_days.filter((d) => d !== day) : [...week.weekend_days, day] })}>
                      {name}</button>
                  ))}
                </div>
              </Group>
              <Group number={2} icon={FileText} title={content.qual.weekSource} hint={content.qual.weekNote}>
                <Field icon={CalendarDays} label={content.qual.from}>
                  <input type="date" required value={week.effective_from} onChange={(event) => setWeek({ ...week, effective_from: event.target.value })} />
                </Field>
                <Field icon={Hash} label={content.qual.reference}>
                  <input value={week.source_note} onChange={(event) => setWeek({ ...week, source_note: event.target.value })} />
                </Field>
              </Group>
            </QualForm>
          </details>
        ) : null}
      </div>

      <div className={bal.card} style={{ marginTop: 12 }}>
        <h4>٢. العطل الرسمية</h4>
        <p>أعياد ومناسبات وعطل تعلنها الحكومة أو الجامعة. أي يوم هنا ما ينحسب من الإجازة.</p>
        <label className={bal.yearPick}><span>السنة</span>
          <input type="number" value={year} onChange={(event) => setYear(Number(event.target.value) || year)} /></label>
        {holidays.length === 0 ? <p className={forms.empty}>ما مضافة عطل رسمية لسنة {year}.</p> : (
          <ul className={bal.holidays}>
            {holidays.map((row) => (
              <li key={row.id} data-off={!row.is_active || undefined}>
                <time>{row.date}</time>
                <span><strong>{row.name}</strong>{row.source_note ? <small>{row.source_note}</small> : null}</span>
                {!row.is_active ? <em>ملغاة</em> : null}
                {canEdit ? (
                  <button type="button" className={forms.linkButton} onClick={() => void run(leavesApi.toggleHoliday(row.id, !row.is_active))}>
                    {row.is_active ? "إلغاء العطلة" : "إرجاعها"}</button>
                ) : null}
              </li>
            ))}
          </ul>
        )}
        {canEdit ? (
          addingHoliday ? (
            <QualForm title={content.calendar.addHoliday} icon={CalendarPlus} onCancel={() => setAddingHoliday(false)} cancel={content.cancel}
              onSubmit={(event) => { event.preventDefault(); void run(leavesApi.addHoliday(holiday)).then((ok) => { if (ok) { setHoliday({ date: "", name: "", source_note: "" }); setAddingHoliday(false); } }); }}
              submit={<><Save size={16} aria-hidden /> {content.calendar.addHoliday}</>} disabled={!holiday.date || !holiday.name.trim()}>
              <Group number={1} icon={CalendarDays} title={content.qual.holiday} hint={content.qual.holidayNote}>
                <Field icon={CalendarDays} label={`${content.qual.date} *`}>
                  <input type="date" required value={holiday.date} onChange={(event) => setHoliday({ ...holiday, date: event.target.value })} />
                </Field>
                <Field icon={Type} label={`${content.qual.holidayName} *`}>
                  <input required placeholder="مثال: عيد الفطر — اليوم الأول" value={holiday.name} onChange={(event) => setHoliday({ ...holiday, name: event.target.value })} />
                </Field>
                <Field icon={Hash} label={content.qual.reference}>
                  <input placeholder="رقم كتاب الإعلان" value={holiday.source_note} onChange={(event) => setHoliday({ ...holiday, source_note: event.target.value })} />
                </Field>
              </Group>
            </QualForm>
          ) : (
            <button type="button" className={forms.primaryButton} onClick={() => setAddingHoliday(true)}><Plus size={16} aria-hidden /> {content.calendar.addHoliday}</button>
          )
        ) : null}
      </div>

      <div className={bal.card} style={{ marginTop: 12 }}>
        <h4>٣. تذكير الموافقين</h4>
        <p>إذا طلب إجازة بقى ينتظر موافقة أكثر من المدة المحددة، يوصل تذكير للي لازم يوافق. فارغ = بدون تذكير.</p>
        <ReminderSetting content={content} canEdit={canEdit} onError={setError} />
      </div>
    </section>
  );
}

// إعداد تشغيلي: تذكير الموافق بالطلب المتأخر (فارغ = لا تذكير)
function ReminderSetting({ content, canEdit, onError }: { content: Content; canEdit: boolean; onError: (error: ApiError | null) => void }) {
  const [days, setDays] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  useEffect(() => {
    void leavesApi.settings().then((result) => setDays(result.ok ? String(result.data.remind_after_days ?? "") : ""));
  }, []);
  if (days === null) return null;
  return (
    <QualForm title={content.calendar.general} icon={BellRing} onSubmit={(event) => {
      event.preventDefault();
      if (!canEdit) return;
      void leavesApi.saveSettings(days.trim() ? Number(days) : null).then((result) => {
        if (!result.ok) return onError(result.error ?? null);
        onError(null); setSaved(true);
      });
    }} submit={<><Save size={16} aria-hidden /> {saved ? content.staff.done : content.calendar.save}</>} disabled={!canEdit}>
      <Group number={1} icon={BellRing} title={content.calendar.remindAfter}>
        <Field icon={Clock3} label={content.calendar.remindAfter} hint={content.calendar.remindHint}>
          <input type="number" min={1} value={days} disabled={!canEdit} onChange={(event) => { setDays(event.target.value); setSaved(false); }} />
        </Field>
      </Group>
    </QualForm>
  );
}

// --- الأرصدة ---

export function BalancesTab({ options, content }: { options: Options; content: Content }) {
  const [query, setQuery] = useState("");
  const [applied, setApplied] = useState("");
  const [year, setYear] = useState(new Date().getFullYear());
  const fetcher = useCallback(() => leavesApi.employees(applied, year), [applied, year]);
  const { load, reload } = useLoad(fetcher, content);
  const [selected, setSelected] = useState<number[]>([]);
  const [open, setOpen] = useState<number | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [outcome, setOutcome] = useState("");
  const balanceTypes = options.types.filter((row) => row.has_balance);
  const [bulkType, setBulkType] = useState("");
  const [busy, setBusy] = useState(false);
  const people = load.status === "ready" ? load.data.employees : [];
  const allChosen = people.length > 0 && people.every((person) => selected.includes(person.id));
  const isReady = (person: Employee) => Boolean(person.profile?.user_type && person.profile?.service_start);
  const missing = people.filter((person) => !isReady(person)).length;
  const empty = people.filter((person) => !person.balances.some((row) => row.configured)).length;
  const typeName = (id: number) => balanceTypes.find((kind) => kind.id === id)?.name_ar ?? "";

  async function bulk(action: "grant" | "close-year") {
    const kind = typeName(Number(bulkType));
    const question = action === "grant"
      ? `منح الاستحقاق السنوي لـ«${kind}» لسنة ${year} إلى ${selected.length} موظف حسب القواعد المعتمدة؟`
      : `إقفال سنة ${year} لـ«${kind}» عند ${selected.length} موظف؟ يُرحَّل المسموح به لسنة ${year + 1} ويسقط الزائد، ولا يمكن التراجع.`;
    if (!window.confirm(question)) return;
    setBusy(true);
    const result = await leavesApi.balanceAction(action, { leave_type: Number(bulkType), year, users: selected });
    setBusy(false);
    if (!result.ok) return setError(result.error);
    setError(null);
    const data = result.data as { done: unknown[]; refused: { user: number; reason: string }[] };
    setOutcome(`${content.staff.done}: ${data.done.length} · ${content.staff.refused}: ${data.refused.length}${data.refused.length ? ` — ${data.refused.map((row) => row.reason).join("؛ ")}` : ""}`);
    void reload();
  }

  return (
    <section className={shell.panel}>
      <div className={bal.guide}>
        <strong>الأرصدة: كم يوم إجازة عند كل موظف</strong>
        <p>الرصيد يتكوّن من: الرصيد الافتتاحي (اللي عنده قبل النظام) + الاستحقاق السنوي − اللي استخدمه. اشتغل بهالترتيب:</p>
        <div className={bal.steps}>
          <div><b>١</b><span><strong>بيانات الخدمة</strong>اضغط «أكمل بيانات الخدمة» يم الموظف وحدّد فئته وتاريخ تعيينه.</span></div>
          <div><b>٢</b><span><strong>الرصيد الافتتاحي</strong>إذا عنده أيام متراكمة من قبل، اضغط «تعديل» ← «رصيد افتتاحي» واكتب العدد ورقم الكتاب.</span></div>
          <div><b>٣</b><span><strong>بداية السنة</strong>علّم الموظفين ← اختر النوع ← «منح استحقاق». يحتاج قاعدة «الاستحقاق السنوي» معتمدة بالأنواع والقواعد.</span></div>
          <div><b>٤</b><span><strong>نهاية السنة</strong>علّمهم ← «إقفال السنة»: يرحّل المسموح للسنة الجاية ويسقط الزائد.</span></div>
        </div>
      </div>

      <form className={bal.filters} onSubmit={(event) => { event.preventDefault(); setApplied(query); setSelected([]); }}>
        <label><span>الموظف</span>
          <input placeholder="الاسم أو الرقم الوظيفي" value={query} onChange={(event) => setQuery(event.target.value)} /></label>
        <label className={bal.year}><span>السنة</span>
          <input type="number" value={year} onChange={(event) => { setYear(Number(event.target.value) || year); setSelected([]); }} /></label>
        <button type="submit" className={shell.secondaryButton}>{content.staff.search}</button>
      </form>

      <Problem error={error} content={content} />
      {outcome ? <p className={forms.hint} role="status">{outcome}</p> : null}

      {load.status === "loading" ? <Loading content={content} /> : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : people.length === 0 ? <p className={forms.empty}>{content.staff.empty}</p> : (
        <>
          <div className={bal.summary}>
            <span data-tone={missing ? "warn" : "ok"}>ناقص بيانات خدمة: <b>{missing}</b></span>
            <span data-tone={empty ? "warn" : "ok"}>بلا رصيد لسنة {year}: <b>{empty}</b></span>
            <span data-tone="ok">عندهم رصيد: <b>{people.length - empty}</b></span>
          </div>
          <div className={bal.bulk} data-active={selected.length > 0 || undefined}>
            <label className={bal.pickAll}>
              <input type="checkbox" checked={allChosen} onChange={() => setSelected(allChosen ? [] : people.map((person) => person.id))} />
              {selected.length ? `محدد ${selected.length}` : "تحديد الكل"}
            </label>
            <select aria-label={content.fields.leave_type} value={bulkType} onChange={(event) => setBulkType(event.target.value)}>
              <option value="">اختر نوع الإجازة…</option>
              {balanceTypes.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
            </select>
            <button type="button" className={forms.primaryButton} disabled={busy || !bulkType || !selected.length} onClick={() => void bulk("grant")}
              title="يضيف الاستحقاق السنوي حسب القواعد المعتمدة">منح استحقاق {year}</button>
            <button type="button" className={shell.secondaryButton} disabled={busy || !bulkType || !selected.length} onClick={() => void bulk("close-year")}
              title="ترحيل المسموح وإسقاط الزائد">إقفال سنة {year}</button>
            {!selected.length ? <small>حدّد موظفين من القائمة حتى تفعل الإجراءات الجماعية.</small>
              : !bulkType ? <small>اختر نوع الإجازة.</small> : null}
            {!balanceTypes.length ? <small>لا يوجد نوع إجازة «له رصيد» بعد — فعّله من «الأنواع والقواعد».</small> : null}
          </div>

          <ul className={bal.people}>
            {people.map((person) => {
              const kind = options.user_types.find((row) => row.id === person.profile?.user_type)?.name;
              const ready = Boolean(kind && person.profile?.service_start);
              const rows = person.balances.filter((row) => row.configured);
              return (
                <li key={person.id} data-open={open === person.id || undefined}>
                  <div className={bal.person}>
                    <input type="checkbox" aria-label={person.name} checked={selected.includes(person.id)}
                      onChange={(event) => setSelected(event.target.checked ? [...selected, person.id] : selected.filter((id) => id !== person.id))} />
                    <div className={bal.who}>
                      <strong>{person.name}{person.employee_number ? <small> · {person.employee_number}</small> : null}</strong>
                      <span>{kind ?? "الفئة غير محددة"} · بداية الخدمة: {person.profile?.service_start ?? "غير محددة"}</span>
                      {!ready ? <em className={bal.warn}>ناقص بيانات الخدمة — ما يُحسب له استحقاق</em> : null}
                    </div>
                    <div className={bal.chips}>
                      {rows.length ? rows.map((row) => (
                        <span key={row.leave_type} className={bal.chip} title={balanceLine(row, content)}>
                          {typeName(row.leave_type)} <b>{amount(row.available)}</b> متاح
                        </span>
                      )) : <span className={bal.none}>لا رصيد مسجّل لسنة {year}</span>}
                    </div>
                    <button type="button" className={!ready || !rows.length ? forms.primaryButton : shell.secondaryButton} onClick={() => setOpen(open === person.id ? null : person.id)}>
                      {open === person.id ? "إغلاق" : !ready ? "١ أكمل بيانات الخدمة" : !rows.length ? "٢ أدخل الرصيد" : "تعديل"}</button>
                  </div>
                  {open === person.id ? (
                    <EmployeeEditor person={person} year={year} options={options} content={content} onSaved={() => void reload()} />
                  ) : null}
                </li>
              );
            })}
          </ul>
        </>
      )}
    </section>
  );
}

function EmployeeEditor({ person, year, options, content, onSaved }: { person: Employee; year: number; options: Options; content: Content; onSaved: () => void }) {
  const [profile, setProfile] = useState({ user_type: person.profile?.user_type ?? null, service_start: person.profile?.service_start ?? "",
    source_note: person.profile?.source_note ?? "" });
  const [entry, setEntry] = useState({ action: "opening" as "opening" | "adjust", leave_type: "", amount: "", reference: "", note: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const [saved, setSaved] = useState("");

  async function run(promise: Promise<{ ok: boolean; error?: ApiError }>, done: string) {
    const result = await promise;
    setSaved(result.ok ? done : "");
    setError(result.ok ? null : result.error ?? null);
    if (result.ok) onSaved();
  }

  return (
    <div className={bal.editor}>
      <Problem error={error} content={content} />
      {saved ? <p className={forms.success} role="status">{saved}</p> : null}
      <QualForm title="بيانات الخدمة" icon={BriefcaseBusiness} onSubmit={(event) => { event.preventDefault(); void run(leavesApi.saveProfile(person.id, profile), "حُفظت بيانات الخدمة."); }}
        submit={<><Save size={16} aria-hidden /> {content.save}</>}>
        <Group number={1} icon={BriefcaseBusiness} title="بيانات الخدمة" hint="منها يُحسب الاستحقاق السنوي (حسب الفئة ومدة الخدمة).">
          <Field icon={UsersRound} label={content.staff.user_type}>
            <select value={profile.user_type ?? ""} onChange={(event) => setProfile({ ...profile, user_type: event.target.value ? Number(event.target.value) : null })}>
              <option value="">—</option>
              {options.user_types.map((row) => <option key={row.id} value={row.id}>{row.name}</option>)}
            </select>
          </Field>
          <Field icon={CalendarDays} label={content.staff.service_start}>
            <input type="date" value={profile.service_start} onChange={(event) => setProfile({ ...profile, service_start: event.target.value })} />
          </Field>
          <Field icon={Hash} label={content.staff.source_note}>
            <input placeholder="مثال: أمر إداري 123 في 2020/1/1" value={profile.source_note} onChange={(event) => setProfile({ ...profile, source_note: event.target.value })} />
          </Field>
        </Group>
      </QualForm>
      <QualForm title={`حركة على الرصيد (${year})`} icon={Coins} onSubmit={(event) => {
        event.preventDefault();
        void run(leavesApi.balanceAction(entry.action, { user: person.id, year, leave_type: Number(entry.leave_type), amount: entry.amount,
          reference: entry.reference, note: entry.note }), "سُجّلت الحركة في الرصيد.");
      }} submit={<><Save size={16} aria-hidden /> تسجيل الحركة</>}>
        <Group number={1} icon={Coins} title="نوع الحركة" hint={entry.action === "opening"
          ? "الرصيد اللي عند الموظف قبل بداية العمل بالنظام. يُدخل مرة وحدة لكل سنة."
          : "زيادة (رقم موجب) أو نقصان (رقم سالب) على الرصيد بكتاب رسمي، مثل تصحيح خطأ."}>
          <span className={`${bal.segmented} ${items.wide}`} role="radiogroup">
            <button type="button" role="radio" aria-checked={entry.action === "opening"} onClick={() => setEntry({ ...entry, action: "opening" })}>رصيد افتتاحي</button>
            <button type="button" role="radio" aria-checked={entry.action === "adjust"} onClick={() => setEntry({ ...entry, action: "adjust" })}>تصحيح (+ أو −)</button>
          </span>
        </Group>
        <Group number={2} icon={FileText} title="التفاصيل">
          <Field icon={Tags} label={`${content.fields.leave_type} *`}>
            <select required value={entry.leave_type} onChange={(event) => setEntry({ ...entry, leave_type: event.target.value })}>
              <option value="">{content.choose}</option>
              {options.types.filter((row) => row.has_balance).map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
            </select>
          </Field>
          <Field icon={Hash} label="المقدار (أيام) *">
            <input required type="number" step="0.5" value={entry.amount} onChange={(event) => setEntry({ ...entry, amount: event.target.value })} />
          </Field>
          <Field icon={Landmark} label={`${content.staff.reference} *`}>
            <input required placeholder="رقم الكتاب أو الأمر الإداري" value={entry.reference} onChange={(event) => setEntry({ ...entry, reference: event.target.value })} />
          </Field>
          <Field icon={FileText} label={content.staff.note} wide>
            <input value={entry.note} onChange={(event) => setEntry({ ...entry, note: event.target.value })} />
          </Field>
        </Group>
      </QualForm>
    </div>
  );
}

// --- التقارير ---

export function ReportsTab({ content }: { content: Content }) {
  const [year, setYear] = useState(new Date().getFullYear());
  const fetcher = useCallback(() => leavesApi.report(year), [year]);
  const { load, reload } = useLoad(fetcher, content);
  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "failed") return <Failure message={load.message} onRetry={() => void reload()} content={content} />;
  const report = load.data;
  const sum = (key: "approved" | "pending" | "rejected") => report.by_type.reduce((total, row) => total + Number(row[key] || 0), 0);
  const maxDays = Math.max(1, ...report.by_type.map((row) => Number(row.days) || 0));
  const maxUnit = Math.max(1, ...report.by_unit.map((row) => Number(row.days) || 0));
  return (
    <section className={shell.panel}>
      <div className={bal.guide}>
        <strong>تقارير الإجازات</strong>
        <p>ملخص سنوي: كم طلب انقدّم، وكم انوافق عليه، وأي أنواع الإجازة أكثر استخداماً، وأي وحدة أخذت إجازات أكثر.</p>
      </div>
      <div className={bal.yearStep}>
        <button type="button" onClick={() => setYear(year - 1)} aria-label="السنة السابقة">&#8250;</button>
        <strong>{year}</strong>
        <button type="button" onClick={() => setYear(year + 1)} aria-label="السنة التالية">&#8249;</button>
      </div>
      <div className={bal.stats}>
        <div><b>{report.total}</b><span>كل الطلبات</span></div>
        <div data-tone="ok"><b>{sum("approved")}</b><span>موافق عليها</span></div>
        <div data-tone="warn"><b>{sum("pending")}</b><span>بانتظار الموافقة</span></div>
        <div data-tone="bad"><b>{sum("rejected")}</b><span>مرفوضة</span></div>
      </div>
      {report.total === 0 ? <p className={forms.empty}>ما اكو طلبات إجازة بسنة {year}.</p> : (
        <>
          <h3 className={bal.reportTitle}>حسب نوع الإجازة</h3>
          <div className={bal.table}>
            <div className={bal.head}><span>النوع</span><span>الطلبات</span><span>موافق</span><span>معلّق</span><span>مرفوض</span><span>الأيام المأخوذة</span></div>
            {report.by_type.map((row) => (
              <div key={row.leave_type__name_ar}>
                <span>{row.leave_type__name_ar}</span><span>{row.requests}</span><span>{row.approved}</span><span>{row.pending}</span><span>{row.rejected}</span>
                <span className={bal.bar}><i style={{ width: `${(Number(row.days) / maxDays) * 100}%` }} />{amount(row.days)} {content.unit[row.leave_type__unit]}</span>
              </div>
            ))}
          </div>
          <h3 className={bal.reportTitle}>حسب الوحدة (الطلبات الموافق عليها)</h3>
          {report.by_unit.length === 0 ? <p className={forms.empty}>ما اكو طلبات موافق عليها بعد.</p> : (
            <div className={bal.table} data-cols="3">
              <div className={bal.head}><span>الوحدة</span><span>الطلبات</span><span>الأيام</span></div>
              {report.by_unit.map((row) => (
                <div key={row.organisation_unit__name_ar}>
                  <span>{row.organisation_unit__name_ar}</span><span>{row.requests}</span>
                  <span className={bal.bar}><i style={{ width: `${(Number(row.days) / maxUnit) * 100}%` }} />{amount(row.days)}</span>
                </div>
              ))}
            </div>
          )}
        </>
      )}
    </section>
  );
}
