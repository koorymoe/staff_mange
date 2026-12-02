"use client";

import { BellRing, CircleCheck, Pencil, Plus, Save, Scale, Search, Tags, Type, UserRound, X } from "lucide-react";
import { Choice, Field, Group, QualForm } from "@/components/QualForm";
import items from "../administration/hr/items.module.css";
import { useCallback, useEffect, useState } from "react";
import { api, type ApiError } from "@/lib/api";
import type { Options } from "@/lib/leaves";
import forms from "./admin-forms.module.css";
import shell from "./admin-shell.module.css";
import { Problem } from "./AdminTabs";
import { Failure, Loading, useLoad, type Content } from "./shared";
import u from "./usage.module.css";
import { firstPeriods, formatDay, spanText, UNIT_LABEL, type PeriodUnit } from "@/lib/usage-periods";

const UNITS = UNIT_LABEL;

// شرح حي للقاعدة: الفترتان الأوليان ومتى يُفحص
function Preview({ input, unit, typeName }: { input: { min_usage: string; min_basis: string; period_count: number; period_unit: string; starts_on: string }; unit: string; typeName: string }) {
  if (!input.min_usage || !input.starts_on || !input.period_count) return <p className={u.hint}>أكمل الحقول حتى يطلع شرح القاعدة.</p>;
  const periods = firstPeriods(input.starts_on, input.period_unit as PeriodUnit, input.period_count);
  const amount = input.min_basis === "ENTITLEMENT" ? `${input.min_usage}% من استحقاقه السنوي` : `${input.min_usage} ${unit}`;
  const span = spanText(input.period_count, input.period_unit as PeriodUnit);
  return (
    <div className={u.preview}>
      <b>يعني:</b> كل {span} لازم الموظف يستخدم {amount}{typeName ? ` من «${typeName}»` : ""} على الأقل.
      <ul>
        {periods.map((row, index) => (
          <li key={index}>الفترة {index + 1}: من {formatDay(row.from)} إلى {formatDay(row.last)} — تُفحص يوم {formatDay(row.check)}</li>
        ))}
      </ul>
      اللي استخدم أقل يوصله تنبيه (هو والأشخاص المحددين بالأسفل)، وتقررون: تعويض مالي أو يبقى رصيده.
    </div>
  );
}

// --- متابعة الرصيد غير المستخدم: كل شيء يحدده مسؤول الإجازات (الفترة، الحد، من يُشعَر، والقرار لكل موظف) ---

type Person = { id: number; name: string; employee_number: string | null };
type Policy = {
  id: number; leave_type: number; name: string; period_count: number; period_unit: string; min_usage: string; min_basis: "FIXED" | "ENTITLEMENT";
  starts_on: string; notify_employee: boolean; is_active: boolean; notify_users: Person[];
};
type Alert = {
  id: number; leave_type: string; person: Person; period_start: string; period_end: string; used: string; expected: string;
  decision: "PENDING" | "COMPENSATE" | "KEEP"; decision_label: string; compensated_amount: string | null; money: string | null;
  reference: string; note: string;
};

const BASE = "/api/leaves/usage";
const BLANK = { leave_type: 0, name: "", period_count: 1, period_unit: "YEAR", min_usage: "", min_basis: "FIXED" as "FIXED" | "ENTITLEMENT", starts_on: "",
  notify_employee: true, is_active: true, notify_users: [] as Person[] };

export function UsageTab({ options, content, canPolicies, canDecide }: {
  options: Options; content: Content; canPolicies: boolean; canDecide: boolean;
}) {
  const text = content.usage;
  return (
    <section className={shell.panel}>
      <h2 className={shell.sectionTitle}>{text.title}</h2>
      <p className={forms.hint}>{text.intro}</p>
      {canPolicies ? <Policies options={options} content={content} /> : null}
      {canDecide ? <Alerts content={content} /> : null}
      {!canPolicies && !canDecide ? <p className={forms.hint}>{content.noSettingsAccess}</p> : null}
    </section>
  );
}

function Policies({ options, content }: { options: Options; content: Content }) {
  const text = content.usage;
  const fetcher = useCallback(() => api.get<Policy[]>(`${BASE}/policies`), []);
  const { load, reload } = useLoad(fetcher, content);
  const [input, setInput] = useState<typeof BLANK & { id?: number }>(BLANK);
  const [error, setError] = useState<ApiError | null>(null);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<Person[]>([]);
  const [open, setOpen] = useState(false);
  const close = () => { setInput(BLANK); setError(null); setOpen(false); };

  useEffect(() => {
    if (query.trim().length < 2) return;
    const timer = window.setTimeout(() => {
      void api.get<Person[]>(`${BASE}/people`, { q: query.trim() }).then((result) => setFound(result.ok ? result.data : []));
    }, 300);
    return () => window.clearTimeout(timer);
  }, [query]);

  async function save() {
    const body = { ...input, notify_users: input.notify_users.map((person) => person.id) };
    const result = input.id ? await api.put(`${BASE}/policies/${input.id}`, body) : await api.post(`${BASE}/policies`, body);
    if (!result.ok) return setError(result.error ?? null);
    close();
    void reload();
  }

  async function remove(row: Policy) {
    if (!window.confirm(`حذف قاعدة «${row.name || typeName(row.leave_type)}»؟`)) return;
    const result = await api.delete(`${BASE}/policies/${row.id}`);
    if (!result.ok) return setError(result.error ?? null);
    setError(null);
    if (input.id === row.id) setInput(BLANK);
    void reload();
  }

  if (load.status === "loading") return <Loading content={content} />;
  if (load.status === "failed") return <Failure message={load.message} onRetry={() => void reload()} content={content} />;
  const typeName = (id: number) => options.types.find((row) => row.id === id)?.name_ar ?? "—";
  const unitOf = (id: number) => (options.types.find((row) => row.id === id)?.unit === "HOUR" ? "ساعات" : "أيام");

  return (
    <>
      <h2 className={shell.sectionTitle}>{text.policies}</h2>
      {load.data.length === 0 ? <p className={forms.empty}>{text.noPolicies}</p> : (
        <ul className={forms.list}>
          {load.data.map((row) => (
            <li key={row.id} className={forms.row}>
              <div className={forms.rowText}>
                <span className={forms.rowValue}>{row.name || typeName(row.leave_type)}</span>
                <span className={forms.rowMeta}>
                  {text.summary.replace("{min}", row.min_basis === "ENTITLEMENT"
                    ? (Number(row.min_usage) === 100 ? "كامل الاستحقاق السنوي" : `${Number(row.min_usage)}% من الاستحقاق السنوي`) : row.min_usage).replace("{type}", typeName(row.leave_type))
                    .replace("{n}", String(row.period_count)).replace("{unit}", text.units[row.period_unit as keyof typeof text.units] ?? row.period_unit)
                    .replace("{from}", row.starts_on)}
                  {row.notify_users.length ? ` · ${text.notifyUsers}: ${row.notify_users.map((p) => p.name).join("، ")}` : ""}
                </span>
              </div>
              <div className={forms.rowActions}>
                <span className={row.is_active ? forms.badgeActive : forms.badgeInactive}>{row.is_active ? content.yes : content.no}</span>
                <button type="button" className={forms.linkButton} onClick={() => { setInput({ ...row }); setOpen(true); }}>{text.edit}</button>
                <button type="button" className={forms.linkButton} onClick={() => void remove(row)}>حذف</button>
              </div>
            </li>
          ))}
        </ul>
      )}

      {open ? (
        <QualForm title={input.id ? text.edit : text.add} icon={input.id ? Pencil : BellRing} onSubmit={(event) => { event.preventDefault(); void save(); }}
          onCancel={close} cancel={text.cancel} submit={<><Save size={16} aria-hidden /> {text.save}</>} general={<Problem error={error} content={content} />}>
          <Group number={1} icon={Tags} title="النوع والاسم">
            <Field icon={Tags} label={`${text.leaveType} *`}>
              <select value={input.leave_type || ""} onChange={(event) => setInput({ ...input, leave_type: Number(event.target.value) })}>
                <option value="">—</option>
                {options.types.map((row) => <option key={row.id} value={row.id}>{row.name_ar}</option>)}
              </select>
            </Field>
            <Field icon={Type} label={text.name}>
              <input value={input.name} onChange={(event) => setInput({ ...input, name: event.target.value })} />
            </Field>
            <Choice icon={CircleCheck} label={text.active}>
              <input type="checkbox" checked={input.is_active} onChange={(event) => setInput({ ...input, is_active: event.target.checked })} />
            </Choice>
          </Group>
          <Group number={2} icon={Scale} title="القاعدة" hint="هاي متابعة «أقل استخدام»: تنبّه اللي ما استخدم إجازاته. مو تحديد للحد الأقصى المسموح.">
            <div className={`${u.sentence} ${items.wide}`}>
              <span>إذا الموظف ما استخدم على الأقل</span>
              <input aria-label="الحد" type="number" min={0} max={input.min_basis === "ENTITLEMENT" ? 100 : undefined} step="0.5" required
                value={input.min_usage} onChange={(event) => setInput({ ...input, min_usage: event.target.value })} />
              <select aria-label="طريقة تحديد الحد" value={input.min_basis} onChange={(event) => {
                const basis = event.target.value as "FIXED" | "ENTITLEMENT";
                setInput({ ...input, min_basis: basis, ...(basis === "ENTITLEMENT" ? { period_unit: "YEAR", min_usage: input.min_usage || "100" } : {}) });
              }}>
                <option value="FIXED">{unitOf(input.leave_type)}</option>
                <option value="ENTITLEMENT">% من استحقاقه السنوي</option>
              </select>
              <span>خلال كل</span>
              <input aria-label={text.every} type="number" min={1} required value={input.period_count}
                onChange={(event) => setInput({ ...input, period_count: Number(event.target.value) })} />
              <select aria-label={text.unit} value={input.period_unit} onChange={(event) => setInput({ ...input, period_unit: event.target.value })}>
                {Object.entries(UNITS).filter(([key]) => input.min_basis !== "ENTITLEMENT" || key === "YEAR")
                  .map(([key, label]) => <option key={key} value={key}>{label}</option>)}
              </select>
              <span>ابتداءً من</span>
              <input aria-label={text.startsOn} type="date" required value={input.starts_on} onChange={(event) => setInput({ ...input, starts_on: event.target.value })} />
              <span>← يوصله تنبيه.</span>
            </div>
            <div className={items.wide}>
              <Preview input={input} unit={unitOf(input.leave_type)} typeName={input.leave_type ? typeName(input.leave_type) : ""} />
            </div>
          </Group>
          <Group number={3} icon={BellRing} title={text.notifyUsers}>
            <Choice icon={UserRound} label={text.notifyEmployee}>
              <input type="checkbox" checked={input.notify_employee} onChange={(event) => setInput({ ...input, notify_employee: event.target.checked })} />
            </Choice>
            <Field icon={Search} label={text.searchPerson}>
              <input placeholder={text.searchPerson} value={query} onChange={(event) => { setQuery(event.target.value); if (event.target.value.trim().length < 2) setFound([]); }} />
            </Field>
            {found.length || input.notify_users.length ? (
              <div className={`${items.choices} ${items.wide}`}>
                {input.notify_users.map((person) => (
                  <button key={person.id} type="button" className={forms.badgeActive} title={text.remove}
                    onClick={() => setInput({ ...input, notify_users: input.notify_users.filter((p) => p.id !== person.id) })}>
                    {person.name} <X size={12} aria-hidden />
                  </button>
                ))}
                {found.filter((p) => !input.notify_users.some((q) => q.id === p.id)).map((person) => (
                  <button key={person.id} type="button" className={forms.linkButton}
                    onClick={() => { setInput({ ...input, notify_users: [...input.notify_users, person] }); setQuery(""); setFound([]); }}>
                    + {person.name}{person.employee_number ? ` (${person.employee_number})` : ""}
                  </button>
                ))}
              </div>
            ) : null}
          </Group>
        </QualForm>
      ) : (
        <button type="button" className={forms.primaryButton} onClick={() => { setInput(BLANK); setOpen(true); }}><Plus size={16} aria-hidden /> {text.add}</button>
      )}
    </>
  );
}

function Alerts({ content }: { content: Content }) {
  const text = content.usage;
  const [filter, setFilter] = useState("PENDING");
  const fetcher = useCallback(() => api.get<Alert[]>(`${BASE}/alerts`, filter ? { decision: filter } : {}), [filter]);
  const { load, reload } = useLoad(fetcher, content);

  return (
    <>
      <h2 className={shell.sectionTitle}>{text.alerts}</h2>
      <label className={forms.field}><span>{text.show}</span>
        <select value={filter} onChange={(event) => setFilter(event.target.value)}>
          <option value="PENDING">{text.pending}</option>
          <option value="">{text.all}</option>
        </select></label>
      {load.status === "loading" ? <Loading content={content} /> : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : load.data.length === 0 ? <p className={forms.empty}>{text.noAlerts}</p> : (
        <ul className={forms.list}>
          {load.data.map((row) => <AlertRow key={row.id} row={row} content={content} onDone={() => void reload()} />)}
        </ul>
      )}
    </>
  );
}

function AlertRow({ row, content, onDone }: { row: Alert; content: Content; onDone: () => void }) {
  const text = content.usage;
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState({ amount: "", money: "", reference: "", note: "" });
  const [error, setError] = useState<ApiError | null>(null);

  async function decide(decision: "COMPENSATE" | "KEEP") {
    const result = await api.post(`${BASE}/alerts/${row.id}/decide`, { decision, ...input });
    if (!result.ok) return setError(result.error ?? null);
    onDone();
  }

  return (
    <li className={forms.row}>
      <div className={forms.rowText}>
        <span className={forms.rowValue}>{row.person.name} — {row.leave_type}</span>
        <span className={forms.rowMeta}>
          {row.period_start} → {row.period_end} · {text.used}: {row.used} / {row.expected} · {row.decision_label}
          {row.money ? ` · ${text.money}: ${row.money}` : ""}{row.compensated_amount ? ` · ${text.amount}: ${row.compensated_amount}` : ""}
          {row.reference ? ` · ${row.reference}` : ""}
        </span>
        {open ? (
          <div className={forms.form}>
            <Problem error={error} content={content} />
            <label className={forms.field}><span>{text.amount}</span>
              <input type="number" min={0} step="0.5" value={input.amount} onChange={(event) => setInput({ ...input, amount: event.target.value })} />
              <small className={forms.hint}>{text.amountHint}</small></label>
            <label className={forms.field}><span>{text.money}</span>
              <input type="number" min={0} value={input.money} onChange={(event) => setInput({ ...input, money: event.target.value })} /></label>
            <label className={forms.field}><span>{text.reference}</span>
              <input value={input.reference} onChange={(event) => setInput({ ...input, reference: event.target.value })} /></label>
            <label className={forms.field}><span>{text.note}</span>
              <input value={input.note} onChange={(event) => setInput({ ...input, note: event.target.value })} /></label>
            <div className={forms.formActions}>
              <button type="button" className={forms.primaryButton} onClick={() => void decide("COMPENSATE")}>{text.compensate}</button>
              <button type="button" className={shell.secondaryButton} onClick={() => void decide("KEEP")}>{text.keep}</button>
            </div>
          </div>
        ) : null}
      </div>
      {row.decision === "PENDING" && !open ? (
        <div className={forms.rowActions}>
          <button type="button" className={forms.linkButton} onClick={() => setOpen(true)}>{text.decide}</button>
        </div>
      ) : null}
    </li>
  );
}
