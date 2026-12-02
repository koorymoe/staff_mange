"use client";

import { BriefcaseBusiness, KeyRound, Power, ShieldPlus } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { selfScopeMisses } from "@/lib/role-scope";
import { POSITION_SCOPE_TYPES, authorizationApi, label, type PositionRole, type PositionScopeType, type Role } from "@/lib/authorization";
import { named, organisationApi, type Position, type PositionKind, type Unit } from "@/lib/organisation";
import { userMessage } from "@/lib/users";
import forms from "./forms.module.css";
import shell from "../home.module.css";
import rec from "../records.module.css";

type Content = Dictionary["roles"];
type Lookups = { positions: Position[]; kinds: PositionKind[]; units: Map<number, Unit> };

// ربط المناصب بالأدوار: من يُكلَّف بالمنصب (أو بأي منصب من نوعه) يأخذ الدور بنطاق نسبي إلى وحدة المنصب، ما دام مكلَّفاً.
export default function PositionRoles({ content, locale, roles, links, onDone, onFailed }: {
  content: Content; locale: Locale; roles: Role[]; links: PositionRole[];
  onDone: (text: string) => void; onFailed: (error: ApiError) => void;
}) {
  const page = content.positionRoles;
  const [adding, setAdding] = useState(false);
  const [lookups, setLookups] = useState<Lookups | null>(null);

  useEffect(() => {
    void Promise.all([organisationApi.positions(), organisationApi.positionKinds(), organisationApi.allUnits()]).then(([positions, kinds, units]) => {
      if (positions.ok && kinds.ok && units.ok) {
        setLookups({ positions: positions.data, kinds: kinds.data, units: new Map(units.data.map((row) => [row.id, row])) });
      }
    });
  }, []);

  const target = (link: PositionRole) => link.position
    ? `${label(link.position, locale)}${link.position.unit ? ` — ${label(link.position.unit, locale)}` : ""}`
    : link.position_kind ? `${page.anyOfKind} ${label(link.position_kind, locale)}` : "";

  return (
    <>
      <p className={forms.hint}>{page.hint}</p>
      <div className={rec.toolbar}>
        <span className={rec.count}>{links.length}</span>
        <span className={rec.spacer} />
        {!adding ? (
          <button type="button" className={forms.primaryButton} onClick={() => setAdding(true)} disabled={!lookups}>
            <ShieldPlus size={17} aria-hidden /> {page.add}
          </button>
        ) : null}
      </div>
      {adding && lookups ? (
        <div className={rec.formCard}>
          <h2 className={rec.formTitle}><ShieldPlus size={18} aria-hidden /> {page.add}</h2>
          <LinkForm content={content} locale={locale} roles={roles} lookups={lookups} onCancel={() => setAdding(false)}
            onDone={(text) => { setAdding(false); onDone(text); }} />
        </div>
      ) : null}
      {links.length === 0 ? (
        <div className={rec.state}><BriefcaseBusiness size={32} strokeWidth={1.4} aria-hidden /><p>{page.none}</p></div>
      ) : (
        <ul className={rec.list}>
          {links.map((link, index) => (
            <li key={link.id} className={rec.card} data-inactive={!link.is_active || undefined} style={{ "--i": index } as React.CSSProperties}>
              <span className={rec.avatar} aria-hidden><BriefcaseBusiness size={17} /></span>
              <div className={rec.identity}>
                <span className={rec.name}>{target(link)}</span>
                <span className={rec.chips}>
                  <span className={rec.chip} data-tone="gold"><KeyRound size={11} aria-hidden /> {label(link.role, locale)}</span>
                  <span className={rec.chip}>{content.scopeTypes[link.scope_type]}</span>
                </span>
              </div>
              <span className={rec.status} data-off={!link.is_active || undefined}>{link.is_active ? content.active : content.ended}</span>
              <div className={rec.actions}>
                <button type="button" className={forms.linkButton} onClick={async () => {
                  if (link.is_active && !window.confirm(page.confirmStop)) return;
                  const result = await authorizationApi.setPositionRoleActive(link.id, !link.is_active);
                  if (result.ok) onDone(link.is_active ? page.stopped : page.restarted);
                  else onFailed(result.error);
                }}>
                  <Power size={15} aria-hidden /> {link.is_active ? page.stop : page.restart}
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function LinkForm({ content, locale, roles, lookups, onCancel, onDone }: {
  content: Content; locale: Locale; roles: Role[]; lookups: Lookups; onCancel: () => void; onDone: (text: string) => void;
}) {
  const page = content.positionRoles;
  const [input, setInput] = useState({ role: "", by: "position" as "position" | "kind", target: "", scope: "UNIT" as PositionScopeType });
  const [error, setError] = useState<string | null>(null);
  const activeRoles = roles.filter((role) => role.is_active);
  const unitOf = (position: Position) => (position.unit !== null ? lookups.units.get(position.unit) : undefined);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await authorizationApi.createPositionRole({
      role: Number(input.role), scope_type: input.scope,
      position: input.by === "position" ? Number(input.target) : null,
      position_kind: input.by === "kind" ? Number(input.target) : null,
    });
    if (result.ok) onDone(page.added);
    else setError(userMessage(result.error, content));
  }

  return (
    <form className={forms.form} onSubmit={submit}>
      <label className={forms.field}>
        <span>{page.role}</span>
        <select value={input.role} onChange={(event) => setInput({ ...input, role: event.target.value })}>
          <option value="">—</option>
          {activeRoles.map((role) => <option key={role.id} value={role.id}>{label(role, locale)}</option>)}
        </select>
      </label>
      <div className={forms.field}>
        <span>{page.by}</span>
        <div className={forms.formActions}>
          {(["position", "kind"] as const).map((by) => (
            <label key={by}>
              <input type="radio" name="by" checked={input.by === by} onChange={() => setInput({ ...input, by, target: "" })} /> {page.byOptions[by]}
            </label>
          ))}
        </div>
      </div>
      <label className={forms.field}>
        <span>{input.by === "position" ? page.position : page.kind}</span>
        <select value={input.target} onChange={(event) => setInput({ ...input, target: event.target.value })}>
          <option value="">—</option>
          {input.by === "position"
            ? lookups.positions.filter((row) => row.is_active).map((row) => {
              const where = unitOf(row);
              return <option key={row.id} value={row.id}>{named(row, locale)}{where ? ` — ${named(where, locale)}` : ""}</option>;
            })
            : lookups.kinds.map((row) => <option key={row.id} value={row.id}>{named(row, locale)}</option>)}
        </select>
      </label>
      <label className={forms.field}>
        <span>{page.scope}</span>
        <select value={input.scope} onChange={(event) => setInput({ ...input, scope: event.target.value as PositionScopeType })}>
          {POSITION_SCOPE_TYPES.map((type) => <option key={type} value={type}>{content.scopeTypes[type]} — {page.scopeHelp[type]}</option>)}
        </select>
        {selfScopeMisses(activeRoles.find((role) => String(role.id) === input.role)?.permissions ?? [], input.scope)
          ? <small className={forms.error} role="alert">{content.selfScopeWarning}</small> : null}
      </label>
      {error ? <p className={forms.error} role="alert">{error}</p> : null}
      <div className={forms.formActions}>
        <button type="submit" className={forms.primaryButton} disabled={!input.role || !input.target}>{page.add}</button>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{content.cancel}</button>
      </div>
    </form>
  );
}
