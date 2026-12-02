"use client";

import { Filter, Link2, Plus, Power, Unlink } from "lucide-react";
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  CONDITION_TYPES,
  conditionParams,
  conditionsApi,
  label,
  type Condition,
  type ConditionForm,
  type ConditionLink,
  type ConditionType,
  type Permission,
  type Role,
} from "@/lib/authorization";
import forms from "./forms.module.css";
import shell from "../home.module.css";
import rec from "../records.module.css";

// --- شروط الصلاحيات: قيد إضافي على صلاحية داخل دور. الشرط وحده لا يفعل شيئاً حتى يُربط بصلاحية في دور ---

const T = {
  ar: {
    intro: "الشرط يضيّق صلاحية داخل دور: مثلاً «يوافق فقط على طلبات وحدته» أو «فقط في أوقات الدوام». أنشئ الشرط أولاً ثم اربطه بصلاحية في دور.",
    conditions: "الشروط", links: "الشروط المربوطة بالأدوار", add: "شرط جديد", attach: "ربط شرط بصلاحية في دور",
    name: "اسم واضح للشرط", type: "نوع الشرط", save: "حفظ", cancel: "إلغاء", role: "الدور", permission: "الصلاحية", condition: "الشرط",
    pick: "— اختر —", none: "لا توجد شروط بعد.", noLinks: "لا شرط مربوط بأي دور بعد.", active: "فعّال", inactive: "معطّل",
    disable: "تعطيل", enable: "تفعيل", detach: "فكّ الربط", created: "أُنشئ الشرط.", attached: "رُبط الشرط.", detached: "فُكّ الربط.",
    toggled: "حُفظ.", confirmDetach: "فكّ هذا الشرط عن الصلاحية؟ تعود الصلاحية بلا هذا القيد فوراً.",
    types: { ORG_RELATION: "علاقة تنظيمية", OWNERSHIP: "ملكية السجل", TIME_WINDOW: "وقت محدد", RESOURCE_STATE: "حالة السجل" },
    typeHelp: {
      ORG_RELATION: "يعمل فقط على ما يخص وحدته، أو وحدته وما تحتها.",
      OWNERSHIP: "يعمل فقط على السجلات التي تخصه هو.",
      TIME_WINDOW: "يعمل فقط في ساعات أو أيام أو فترة محددة.",
      RESOURCE_STATE: "يعمل فقط عندما يكون السجل في حالة معيّنة.",
    },
    relation: "العلاقة", same_unit: "نفس وحدته فقط", subtree: "وحدته وما تحتها",
    field: "حقل صاحب السجل (تقني)", fieldHint: "مثل profile أو document__profile — يحدده المطوّر لكل نوع سجل.",
    owner: "يُقارن مع", ownerProfile: "ملفه الشخصي", ownerUser: "حسابه",
    stateField: "حقل الحالة (تقني)", allowed: "القيم المسموحة (مفصولة بفاصلة)",
    startTime: "من الساعة", endTime: "إلى الساعة", startDate: "من تاريخ", endDate: "إلى تاريخ", weekdays: "الأيام (اتركها فارغة لكل الأيام)",
    days: ["الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت", "الأحد"],
    on: "على", inRole: "في دور",
  },
  en: {
    intro: "A condition narrows a permission inside a role, e.g. “approves only their own unit's requests” or “only in working hours”. Create the condition, then attach it to a permission in a role.",
    conditions: "Conditions", links: "Conditions attached to roles", add: "New condition", attach: "Attach a condition to a role permission",
    name: "A clear name", type: "Type", save: "Save", cancel: "Cancel", role: "Role", permission: "Permission", condition: "Condition",
    pick: "— choose —", none: "No conditions yet.", noLinks: "No condition is attached yet.", active: "Active", inactive: "Inactive",
    disable: "Disable", enable: "Enable", detach: "Detach", created: "Condition created.", attached: "Condition attached.", detached: "Detached.",
    toggled: "Saved.", confirmDetach: "Detach this condition? The permission loses this limit at once.",
    types: { ORG_RELATION: "Organisational relation", OWNERSHIP: "Record ownership", TIME_WINDOW: "Time window", RESOURCE_STATE: "Record state" },
    typeHelp: {
      ORG_RELATION: "Acts only on their own unit, or their unit and below.",
      OWNERSHIP: "Acts only on records that belong to them.",
      TIME_WINDOW: "Acts only in set hours, days or period.",
      RESOURCE_STATE: "Acts only while the record is in a given state.",
    },
    relation: "Relation", same_unit: "Same unit only", subtree: "Unit and below",
    field: "Owner field (technical)", fieldHint: "e.g. profile or document__profile — set by a developer per record type.",
    owner: "Compared with", ownerProfile: "their profile", ownerUser: "their account",
    stateField: "State field (technical)", allowed: "Allowed values (comma separated)",
    startTime: "From time", endTime: "To time", startDate: "From date", endDate: "To date", weekdays: "Days (leave empty for every day)",
    days: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"],
    on: "on", inRole: "in role",
  },
};

const EMPTY: ConditionForm = {
  type: "ORG_RELATION", relation: "same_unit", field: "", owner: "profile", allowed: "",
  startTime: "", endTime: "", startDate: "", endDate: "", weekdays: [],
};

export default function Conditions({ locale, roles, permissions, onDone, onFailed }: {
  locale: Locale; roles: Role[]; permissions: Permission[];
  onDone: (text: string) => void; onFailed: (error: ApiError) => void;
}) {
  const text = T[locale];
  const [conditions, setConditions] = useState<Condition[] | null>(null);
  const [links, setLinks] = useState<ConditionLink[]>([]);
  const [adding, setAdding] = useState(false);
  const [attaching, setAttaching] = useState(false);

  const load = useCallback(async () => {
    const [list, linked] = await Promise.all([conditionsApi.list(), conditionsApi.links()]);
    if (!list.ok) return onFailed(list.error);
    if (!linked.ok) return onFailed(linked.error);
    setConditions(list.data);
    setLinks(linked.data);
  }, [onFailed]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
  }, [load]);

  const finished = (message: string) => {
    onDone(message);
    void load();
  };

  if (conditions === null) return <div className={rec.skeleton} role="status" />;

  return (
    <>
      <p className={forms.hint}>{text.intro}</p>
      <div className={rec.toolbar}>
        <span className={rec.count}>{conditions.length}</span>
        <span className={rec.spacer} />
        <button type="button" className={shell.secondaryButton} onClick={() => setAttaching(true)} disabled={!conditions.some((row) => row.is_active)}>
          <Link2 size={17} aria-hidden /> {text.attach}
        </button>
        <button type="button" className={forms.primaryButton} onClick={() => setAdding(true)}>
          <Plus size={17} aria-hidden /> {text.add}
        </button>
      </div>

      {adding ? <NewCondition text={text} onCancel={() => setAdding(false)} onSaved={() => (setAdding(false), finished(text.created))} onFailed={onFailed} /> : null}
      {attaching ? (
        <AttachForm text={text} locale={locale} roles={roles} permissions={permissions} conditions={conditions.filter((row) => row.is_active)}
          onCancel={() => setAttaching(false)} onSaved={() => (setAttaching(false), finished(text.attached))} onFailed={onFailed} />
      ) : null}

      <h3 className={rec.formTitle}><Filter size={17} aria-hidden /> {text.conditions}</h3>
      {conditions.length === 0 ? <p className={forms.hint}>{text.none}</p> : (
        <ul className={rec.list}>
          {conditions.map((row) => (
            <li key={row.id} className={rec.card}>
              <div className={rec.identity}>
                <span className={rec.name}>{row.name || text.types[row.condition_type]}</span>
                <span className={forms.hint}>{text.types[row.condition_type]} · {describe(row, text)}</span>
              </div>
              <span className={rec.status} data-off={!row.is_active || undefined}>{row.is_active ? text.active : text.inactive}</span>
              <button type="button" className={shell.secondaryButton} onClick={async () => {
                const result = await conditionsApi.setActive(row.id, !row.is_active);
                if (result.ok) finished(text.toggled); else onFailed(result.error);
              }}>
                <Power size={15} aria-hidden /> {row.is_active ? text.disable : text.enable}
              </button>
            </li>
          ))}
        </ul>
      )}

      <h3 className={rec.formTitle}><Link2 size={17} aria-hidden /> {text.links}</h3>
      {links.length === 0 ? <p className={forms.hint}>{text.noLinks}</p> : (
        <ul className={rec.list}>
          {links.map((link) => (
            <li key={link.id} className={rec.card}>
              <div className={rec.identity}>
                <span className={rec.name}>{link.condition.name || text.types[link.condition.condition_type]}</span>
                <span className={forms.hint}>
                  {text.on} «{label(link.permission, locale)}» {text.inRole} «{label(link.role, locale)}»
                </span>
              </div>
              <span className={rec.status} data-off={!link.is_active || undefined}>{link.is_active ? text.active : text.inactive}</span>
              {link.is_active ? (
                <button type="button" className={shell.secondaryButton} onClick={async () => {
                  if (!window.confirm(text.confirmDetach)) return;
                  const result = await conditionsApi.detach(link.id);
                  if (result.ok) finished(text.detached); else onFailed(result.error);
                }}>
                  <Unlink size={15} aria-hidden /> {text.detach}
                </button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

type Text = (typeof T)["ar"];

function describe(row: Condition, text: Text) {
  const p = row.params as Record<string, unknown>;
  if (row.condition_type === "ORG_RELATION") return p.relation === "subtree" ? text.subtree : text.same_unit;
  if (row.condition_type === "OWNERSHIP") return `${String(p.field)} → ${p.owner === "user" ? text.ownerUser : text.ownerProfile}`;
  if (row.condition_type === "RESOURCE_STATE") return `${String(p.field)} ∈ ${(p.allowed as unknown[] ?? []).join("، ")}`;
  const parts: string[] = [];
  if (p.start_time || p.end_time) parts.push(`${String(p.start_time ?? "")}–${String(p.end_time ?? "")}`);
  if (Array.isArray(p.weekdays)) parts.push(p.weekdays.map((day) => text.days[Number(day)]).join("، "));
  if (p.start_date || p.end_date) parts.push(`${String(p.start_date ?? "")} → ${String(p.end_date ?? "")}`);
  return parts.join(" · ");
}

function NewCondition({ text, onCancel, onSaved, onFailed }: { text: Text; onCancel: () => void; onSaved: () => void; onFailed: (error: ApiError) => void }) {
  const [name, setName] = useState("");
  const [form, setForm] = useState<ConditionForm>(EMPTY);
  const [busy, setBusy] = useState(false);
  const set = (patch: Partial<ConditionForm>) => setForm((old) => ({ ...old, ...patch }));

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    const result = await conditionsApi.create({ name: name.trim(), condition_type: form.type, params: conditionParams(form) });
    setBusy(false);
    if (result.ok) onSaved(); else onFailed(result.error);
  };

  return (
    <form className={`${rec.formCard} ${forms.form}`} onSubmit={submit}>
      <h2 className={rec.formTitle}><Plus size={18} aria-hidden /> {text.add}</h2>
      <label className={forms.field}>{text.name}<input value={name} onChange={(e) => setName(e.target.value)} required /></label>
      <fieldset className={forms.field}>
        <legend>{text.type}</legend>
        {CONDITION_TYPES.map((type: ConditionType) => (
          <label key={type} style={{ display: "flex", gap: 8, alignItems: "baseline" }}>
            <input type="radio" name="condition-type" checked={form.type === type} onChange={() => set({ type })} />
            <span><strong>{text.types[type]}</strong> — {text.typeHelp[type]}</span>
          </label>
        ))}
      </fieldset>

      {form.type === "ORG_RELATION" ? (
        <label className={forms.field}>{text.relation}
          <select value={form.relation} onChange={(e) => set({ relation: e.target.value })}>
            <option value="same_unit">{text.same_unit}</option>
            <option value="subtree">{text.subtree}</option>
          </select>
        </label>
      ) : form.type === "OWNERSHIP" ? (
        <>
          <label className={forms.field}>{text.field}<input dir="ltr" value={form.field} onChange={(e) => set({ field: e.target.value })} required />
            <span className={forms.hint}>{text.fieldHint}</span></label>
          <label className={forms.field}>{text.owner}
            <select value={form.owner} onChange={(e) => set({ owner: e.target.value })}>
              <option value="profile">{text.ownerProfile}</option>
              <option value="user">{text.ownerUser}</option>
            </select>
          </label>
        </>
      ) : form.type === "RESOURCE_STATE" ? (
        <>
          <label className={forms.field}>{text.stateField}<input dir="ltr" value={form.field} onChange={(e) => set({ field: e.target.value })} required />
            <span className={forms.hint}>{text.fieldHint}</span></label>
          <label className={forms.field}>{text.allowed}<input dir="ltr" value={form.allowed} onChange={(e) => set({ allowed: e.target.value })} required /></label>
        </>
      ) : (
        <>
          <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
            <label className={forms.field}>{text.startTime}<input type="time" value={form.startTime} onChange={(e) => set({ startTime: e.target.value })} /></label>
            <label className={forms.field}>{text.endTime}<input type="time" value={form.endTime} onChange={(e) => set({ endTime: e.target.value })} /></label>
            <label className={forms.field}>{text.startDate}<input type="date" value={form.startDate} onChange={(e) => set({ startDate: e.target.value })} /></label>
            <label className={forms.field}>{text.endDate}<input type="date" value={form.endDate} onChange={(e) => set({ endDate: e.target.value })} /></label>
          </div>
          <fieldset className={forms.field}>
            <legend>{text.weekdays}</legend>
            <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
              {text.days.map((day, index) => (
                <label key={day} style={{ display: "flex", gap: 4 }}>
                  <input type="checkbox" checked={form.weekdays.includes(index)} onChange={(e) =>
                    set({ weekdays: e.target.checked ? [...form.weekdays, index] : form.weekdays.filter((d) => d !== index) })} />
                  {day}
                </label>
              ))}
            </div>
          </fieldset>
        </>
      )}

      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={busy}>{text.save}</button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{text.cancel}</button>
      </div>
    </form>
  );
}

function AttachForm({ text, locale, roles, permissions, conditions, onCancel, onSaved, onFailed }: {
  text: Text; locale: Locale; roles: Role[]; permissions: Permission[]; conditions: Condition[];
  onCancel: () => void; onSaved: () => void; onFailed: (error: ApiError) => void;
}) {
  const [role, setRole] = useState("");
  const [permission, setPermission] = useState("");
  const [condition, setCondition] = useState("");
  const [busy, setBusy] = useState(false);
  const chosen = roles.find((row) => String(row.id) === role);
  const options = useMemo(
    () => (chosen ? permissions.filter((row) => chosen.permissions.includes(row.code)) : []),
    [chosen, permissions],
  );

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    const result = await conditionsApi.attach({ role: Number(role), permission, condition: Number(condition) });
    setBusy(false);
    if (result.ok) onSaved(); else onFailed(result.error);
  };

  return (
    <form className={`${rec.formCard} ${forms.form}`} onSubmit={submit}>
      <h2 className={rec.formTitle}><Link2 size={18} aria-hidden /> {text.attach}</h2>
      <label className={forms.field}>1. {text.role}
        <select value={role} onChange={(e) => (setRole(e.target.value), setPermission(""))} required>
          <option value="">{text.pick}</option>
          {roles.filter((row) => row.is_active).map((row) => <option key={row.id} value={row.id}>{label(row, locale)}</option>)}
        </select>
      </label>
      <label className={forms.field}>2. {text.permission}
        <select value={permission} onChange={(e) => setPermission(e.target.value)} required disabled={!chosen}>
          <option value="">{text.pick}</option>
          {options.map((row) => <option key={row.code} value={row.code}>{label(row, locale)} ({row.code})</option>)}
        </select>
      </label>
      <label className={forms.field}>3. {text.condition}
        <select value={condition} onChange={(e) => setCondition(e.target.value)} required>
          <option value="">{text.pick}</option>
          {conditions.map((row) => <option key={row.id} value={row.id}>{row.name || text.types[row.condition_type]} — {describe(row, text)}</option>)}
        </select>
      </label>
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={busy}>{text.save}</button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{text.cancel}</button>
      </div>
    </form>
  );
}
