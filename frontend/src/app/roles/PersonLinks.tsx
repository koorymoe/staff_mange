"use client";

import { Building2, Check, KeyRound, LoaderCircle, Plus, UserMinus, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { PersonAccess } from "@/lib/access";
import type { ApiError } from "@/lib/api";
import { selfScopeMisses } from "@/lib/role-scope";
import { authorizationApi, type Anchor, type Permission, type Role, type ScopeType } from "@/lib/authorization";
import { organisationApi, type AssignmentType, type MembershipType, type Position } from "@/lib/organisation";
import styles from "./access.module.css";

type Content = Dictionary["roles"];
type Data = { permissions: Permission[]; roles: Role[]; anchors: { organisations: Anchor[]; units: Anchor[] } };
type Props = { access: PersonAccess; content: Content; locale: Locale; data: Data; onChanged: (message: string) => void;
  onFailed: (error: ApiError) => void };

const today = () => new Date().toISOString().slice(0, 10);

function anchorName(row: { name_en: string; name_ar: string | null; code: string }, locale: Locale) {
  return (locale === "ar" ? row.name_ar : null) || row.name_en || row.code;
}

// --- الوحدات والمناصب: إضافة وإنهاء من ملف الشخص (القواعد كلها في الخادم: الانتماء يغطي فترة التكليف، الوكالة الخارجية بسبب ورقم) ---

export function PlacesPanel({ access, content, locale, data, onChanged, onFailed }: Props) {
  const text = content.center.links;
  const [form, setForm] = useState<"member" | "seat" | null>(null);
  const units = useMemo(() => [...data.anchors.units].sort((a, b) => anchorName(a, locale).localeCompare(anchorName(b, locale))), [data, locale]);
  const positions = access.positions.filter((row) => row.current);
  const memberships = access.memberships.filter((row) => row.current);

  async function endMembership(id: number) {
    if (!window.confirm(text.confirmEndMembership)) return;
    const result = await organisationApi.endMembership(id, today());
    if (result.ok) onChanged(text.membershipEnded);
    else onFailed(result.error);
  }

  async function endPosition(id: number) {
    if (!window.confirm(text.confirmEndPosition)) return;
    const result = await organisationApi.endAssignment(id, today());
    if (result.ok) onChanged(text.positionEnded);
    else onFailed(result.error);
  }

  return (
    <section className={styles.block}>
      <h3 className={styles.blockTitle}><Building2 size={17} aria-hidden /> {content.center.placesTitle}</h3>
      <ul className={styles.rows}>
        {positions.map((row) => (
          <li key={`p${row.id}`}>
            <span className={styles.rowText}>
              <strong>{row.position.name}</strong>
              <span className={styles.muted}>{row.unit.name} · {row.type === "ACTING" ? content.center.acting : content.center.regular} · {text.since} {row.start_date}</span>
            </span>
            <span className={styles.badge} data-tone="success">{content.center.position}</span>
            <button type="button" className={styles.dangerLink} onClick={() => void endPosition(row.id)}><UserMinus size={14} aria-hidden /> {text.end}</button>
          </li>
        ))}
        {memberships.map((row) => (
          <li key={`m${row.id}`}>
            <span className={styles.rowText}><strong>{row.unit.name}</strong><span className={styles.muted}>{row.type} · {text.since} {row.start_date}</span></span>
            <span className={styles.badge}>{content.center.member}</span>
            <button type="button" className={styles.dangerLink} onClick={() => void endMembership(row.id)}><UserMinus size={14} aria-hidden /> {text.end}</button>
          </li>
        ))}
        {!positions.length && !memberships.length ? <li className={styles.empty}>{content.center.noPlaces}</li> : null}
      </ul>
      <div className={styles.formActions}>
        <button type="button" className={styles.secondary} onClick={() => setForm(form === "member" ? null : "member")}><Plus size={15} aria-hidden /> {text.addMembership}</button>
        <button type="button" className={styles.secondary} onClick={() => setForm(form === "seat" ? null : "seat")} disabled={!access.user.is_active}>
          <Plus size={15} aria-hidden /> {text.assignPosition}
        </button>
      </div>
      {form === "member" ? (
        <MembershipForm userId={access.user.id} units={units} content={content} locale={locale} onCancel={() => setForm(null)}
          onDone={() => { setForm(null); onChanged(text.membershipAdded); }} onFailed={onFailed} />
      ) : null}
      {form === "seat" ? (
        <SeatForm access={access} units={units} content={content} locale={locale} onCancel={() => setForm(null)}
          onDone={() => { setForm(null); onChanged(text.positionAssigned); }} onFailed={onFailed} />
      ) : null}
    </section>
  );
}

function MembershipForm({ userId, units, content, locale, onCancel, onDone, onFailed }: {
  userId: number; units: Anchor[]; content: Content; locale: Locale; onCancel: () => void; onDone: () => void; onFailed: (error: ApiError) => void;
}) {
  const text = content.center.links;
  const [types, setTypes] = useState<MembershipType[]>([]);
  const [input, setInput] = useState({ unit: "", type: "", start: today(), note: "" });
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void organisationApi.membershipTypes().then((result) => {
      if (!result.ok) return;
      const active = result.data.filter((row) => row.is_active);
      setTypes(active);
      setInput((current) => ({ ...current, type: current.type || String(active.find((row) => row.is_primary)?.id ?? active[0]?.id ?? "") }));
    });
  }, []);

  async function submit() {
    setBusy(true);
    const result = await organisationApi.addMembership({ user: userId, organisation_unit: Number(input.unit), membership_type: Number(input.type),
      start_date: input.start, end_date: null, note: input.note.trim() });
    setBusy(false);
    if (result.ok) onDone();
    else onFailed(result.error);
  }

  return (
    <div className={styles.grantForm}>
      <strong>{text.addMembership}</strong>
      <div className={styles.formRow}>
        <label><span>{content.unit}</span>
          <select value={input.unit} onChange={(event) => setInput({ ...input, unit: event.target.value })}>
            <option value="">{content.center.chooseUnit}</option>
            {units.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
          </select></label>
        <label><span>{text.membershipType}</span>
          <select value={input.type} onChange={(event) => setInput({ ...input, type: event.target.value })}>
            {types.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}{row.is_primary ? ` (${text.primary})` : ""}</option>)}
          </select></label>
        <label><span>{text.from}</span>
          <input type="date" value={input.start} onChange={(event) => setInput({ ...input, start: event.target.value })} /></label>
        <label><span>{text.note}</span>
          <input value={input.note} onChange={(event) => setInput({ ...input, note: event.target.value })} /></label>
      </div>
      <p className={styles.muted}>{text.membershipHint}</p>
      <div className={styles.formActions}>
        <button type="button" className={styles.primary} disabled={busy || !input.unit || !input.type || !input.start} onClick={() => void submit()}>
          {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Check size={15} aria-hidden />} {text.save}
        </button>
        <button type="button" className={styles.secondary} onClick={onCancel}><X size={15} aria-hidden /> {content.cancel}</button>
      </div>
    </div>
  );
}

function SeatForm({ access, units, content, locale, onCancel, onDone, onFailed }: {
  access: PersonAccess; units: Anchor[]; content: Content; locale: Locale; onCancel: () => void; onDone: () => void; onFailed: (error: ApiError) => void;
}) {
  const text = content.center.links;
  const [positions, setPositions] = useState<Position[]>([]);
  const [input, setInput] = useState({ unit: "", position: "", type: "REGULAR" as AssignmentType, start: today(), end: "" });
  const [waiver, setWaiver] = useState({ reason: "", reference: "" });
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void organisationApi.positions().then((result) => result.ok && setPositions(result.data.filter((row) => row.is_active)));
  }, []);

  const unitId = Number(input.unit) || null;
  const member = access.memberships.some((row) => row.current && row.unit.id === unitId);
  const external = input.type === "ACTING" && !member;
  const waiverMissing = external && (!waiver.reason.trim() || !waiver.reference.trim());
  const seats = positions.filter((row) => row.unit === unitId);

  async function submit() {
    setBusy(true);
    const result = await organisationApi.assign({
      user: access.user.id, position: Number(input.position), assignment_type: input.type, start_date: input.start, end_date: input.end || null,
      ...(external ? { waiver_reason: waiver.reason.trim(), waiver_reference: waiver.reference.trim() } : {}),
    });
    setBusy(false);
    if (result.ok) onDone();
    else onFailed(result.error);
  }

  return (
    <div className={styles.grantForm}>
      <strong>{text.assignPosition}</strong>
      <div className={styles.formRow}>
        <label><span>{content.unit}</span>
          <select value={input.unit} onChange={(event) => setInput({ ...input, unit: event.target.value, position: "" })}>
            <option value="">{content.center.chooseUnit}</option>
            {units.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
          </select></label>
        <label><span>{text.position}</span>
          <select value={input.position} disabled={!unitId} onChange={(event) => setInput({ ...input, position: event.target.value })}>
            <option value="">{unitId && !seats.length ? text.noPositions : "—"}</option>
            {seats.map((row) => (
              <option key={row.id} value={row.id}>
                {anchorName(row, locale)} — {row.holders.length ? `${content.center.wizard.heldBy} ${row.holders.map((holder) => holder.name).join("، ")}` : content.center.wizard.vacant}
              </option>
            ))}
          </select></label>
        <label><span>{content.center.wizard.fields.assignment_type}</span>
          <select value={input.type} onChange={(event) => setInput({ ...input, type: event.target.value as AssignmentType })}>
            <option value="REGULAR">{content.center.regular}</option>
            <option value="ACTING">{content.center.acting}</option>
          </select></label>
        <label><span>{text.from}</span>
          <input type="date" value={input.start} onChange={(event) => setInput({ ...input, start: event.target.value })} /></label>
        <label><span>{text.to}</span>
          <input type="date" value={input.end} onChange={(event) => setInput({ ...input, end: event.target.value })} /></label>
      </div>
      {unitId && !member && input.type === "REGULAR" ? <p className={styles.warn}>{text.notMember}</p> : null}
      {external ? (
        <div className={styles.formRow}>
          <label><span>{text.waiverReason} *</span>
            <input value={waiver.reason} onChange={(event) => setWaiver({ ...waiver, reason: event.target.value })} /></label>
          <label><span>{text.waiverReference} *</span>
            <input value={waiver.reference} onChange={(event) => setWaiver({ ...waiver, reference: event.target.value })} /></label>
        </div>
      ) : null}
      <div className={styles.formActions}>
        <button type="button" className={styles.primary} disabled={busy || !input.position || !input.start || waiverMissing} onClick={() => void submit()}>
          {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Check size={15} aria-hidden />} {text.save}
        </button>
        <button type="button" className={styles.secondary} onClick={onCancel}><X size={15} aria-hidden /> {content.cancel}</button>
      </div>
    </div>
  );
}

// --- منح أي دور (لا الباقات فقط) بنطاق يختاره المدير ---

export function CustomRoleForm({ access, content, locale, data, onChanged, onFailed }: Props) {
  const text = content.center.links;
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState({ role: "", scope: "SELF" as ScopeType, unit: "", organisation: String(data.anchors.organisations[0]?.id ?? ""), until: "" });
  const [busy, setBusy] = useState(false);
  const roles = data.roles.filter((row) => row.is_active && !row.code.startsWith("personal-u"));
  const picked = roles.find((row) => String(row.id) === input.role);
  const needsUnit = input.scope === "UNIT" || input.scope === "SUBTREE";

  async function submit() {
    setBusy(true);
    const result = await authorizationApi.assign({
      role: Number(input.role), user: access.user.id, scope_type: input.scope,
      organisation: input.scope === "ORGANISATION" ? Number(input.organisation) : null,
      organisation_unit: needsUnit ? Number(input.unit) : null, valid_until: input.until || null,
    });
    setBusy(false);
    if (result.ok) { setOpen(false); onChanged(text.roleGranted); } else onFailed(result.error);
  }

  if (!open) {
    return (
      <button type="button" className={styles.secondary} onClick={() => setOpen(true)} disabled={!access.user.is_active}>
        <KeyRound size={15} aria-hidden /> {text.customRole}
      </button>
    );
  }
  return (
    <div className={styles.grantForm}>
      <strong>{text.customRole}</strong>
      <div className={styles.formRow}>
        <label><span>{content.role}</span>
          <select value={input.role} onChange={(event) => setInput({ ...input, role: event.target.value })}>
            <option value="">{content.chooseRole}</option>
            {roles.map((row) => <option key={row.id} value={row.id}>{(locale === "ar" ? row.name_ar : row.name_en) || row.code}</option>)}
          </select></label>
        <label><span>{content.scope}</span>
          <select value={input.scope} onChange={(event) => setInput({ ...input, scope: event.target.value as ScopeType })}>
            {(["SELF", "UNIT", "SUBTREE", "ORGANISATION", "GLOBAL"] as ScopeType[]).map((type) => (
              <option key={type} value={type}>{content.scopeTypes[type]} — {content.scopeHelp[type]}</option>
            ))}
          </select>
          {picked && selfScopeMisses(picked.permissions, input.scope) ? <small className={styles.warn} role="alert">{content.selfScopeWarning}</small> : null}</label>
        {needsUnit ? (
          <label><span>{content.unit}</span>
            <select value={input.unit} onChange={(event) => setInput({ ...input, unit: event.target.value })}>
              <option value="">{content.center.chooseUnit}</option>
              {data.anchors.units.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
            </select></label>
        ) : null}
        {input.scope === "ORGANISATION" ? (
          <label><span>{content.organisation}</span>
            <select value={input.organisation} onChange={(event) => setInput({ ...input, organisation: event.target.value })}>
              {data.anchors.organisations.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
            </select></label>
        ) : null}
        <label><span>{content.validUntil}</span>
          <input type="date" value={input.until} onChange={(event) => setInput({ ...input, until: event.target.value })} /></label>
      </div>
      {picked ? <div className={styles.codes}>{picked.permissions.length ? picked.permissions.map((code) => <code key={code}>{code}</code>) : <span className={styles.muted}>{content.noPermissions}</span>}</div> : null}
      <div className={styles.formActions}>
        <button type="button" className={styles.primary} disabled={busy || !input.role || (needsUnit && !input.unit)} onClick={() => void submit()}>
          {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Check size={15} aria-hidden />} {text.save}
        </button>
        <button type="button" className={styles.secondary} onClick={() => setOpen(false)}><X size={15} aria-hidden /> {content.cancel}</button>
      </div>
    </div>
  );
}
