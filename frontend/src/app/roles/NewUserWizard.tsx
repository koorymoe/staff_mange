"use client";

import PasswordInput from "@/components/PasswordInput";
import { Building2, Check, ChevronLeft, ChevronRight, KeyRound, LoaderCircle, Sparkles, UserRound, X, UserPlus } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { BUNDLES, applyBundle, bundlePlan, type BundleKey } from "@/lib/access";
import type { ApiError } from "@/lib/api";
import type { Anchor, Permission, Role } from "@/lib/authorization";
import { organisationApi, type AssignmentType, type MembershipType, type Position } from "@/lib/organisation";
import { createPayload, userMessage, usersApi, type UserType } from "@/lib/users";
import styles from "./access.module.css";

type Content = Dictionary["roles"];
type Data = { permissions: Permission[]; roles: Role[]; anchors: { organisations: Anchor[]; units: Anchor[] } };
type Step = 0 | 1 | 2 | 3 | 4;
type Outcome = { label: string; ok: boolean; message?: string };

const today = () => new Date().toISOString().slice(0, 10);

function anchorName(row: { name_en: string; name_ar: string | null; code: string }, locale: Locale) {
  return (locale === "ar" ? row.name_ar : null) || row.name_en || row.code;
}

export function NewUserWizard({ content, locale, data, onCancel, onCreated, onFailed }: {
  content: Content; locale: Locale; data: Data; onCancel: () => void; onCreated: (person: { id: number; name: string }) => void;
  onFailed: (error: ApiError) => void;
}) {
  const text = content.center.wizard;
  const [step, setStep] = useState<Step>(0);
  const [account, setAccount] = useState({ display_name: "", username: "", email: "", phone: "", password: "", employee_number: "", user_types: [] as string[] });
  const [place, setPlace] = useState({ unit: null as number | null, membershipType: null as number | null, start: today() });
  const [seat, setSeat] = useState({ position: null as number | null, type: "REGULAR" as AssignmentType });
  const [bundles, setBundles] = useState<Set<BundleKey>>(new Set(["requester"]));
  const [types, setTypes] = useState<UserType[]>([]);
  const [membershipTypes, setMembershipTypes] = useState<MembershipType[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [busy, setBusy] = useState(false);
  const [outcomes, setOutcomes] = useState<Outcome[] | null>(null);
  const [problem, setProblem] = useState("");

  useEffect(() => {
    void Promise.all([usersApi.types(), organisationApi.membershipTypes(), organisationApi.positions()]).then(([t, m, p]) => {
      if (t.ok) setTypes(t.data);
      if (m.ok) {
        const active = m.data.filter((row) => row.is_active);
        setMembershipTypes(active);
        setPlace((current) => ({ ...current, membershipType: current.membershipType ?? active.find((row) => row.is_primary)?.id ?? active[0]?.id ?? null }));
      }
      if (p.ok) setPositions(p.data.filter((row) => row.is_active));
    });
  }, []);

  const units = useMemo(() => [...data.anchors.units].sort((a, b) => anchorName(a, locale).localeCompare(anchorName(b, locale))), [data, locale]);
  const unitPositions = positions.filter((row) => row.unit === place.unit);
  // يشترطها الخادم: الاسم واسم المستخدم والموبايل ونوع حساب واحد على الأقل.
  // يشترطها الخادم: الاسم واسم المستخدم والموبايل ونوع حساب واحد على الأقل. تُعرض الناقصة بوضوح بدل تعطيل الزر بصمت.
  const missing = [
    !account.display_name.trim() && "display_name",
    !account.username.trim() && "username",
    !account.phone.trim() && "phone",
    !account.user_types.length && "user_types",
  ].filter(Boolean) as ("display_name" | "username" | "phone" | "user_types")[];
  const accountOk = missing.length === 0;
  const [tried, setTried] = useState(false);
  const flag = (field: (typeof missing)[number]) => (tried && missing.includes(field) ? true : undefined);

  function go(target: Step) {
    if (target > 0 && !accountOk) {
      setTried(true);
      setStep(0);
      return;
    }
    setStep(target);
  }
  const steps = [
    { icon: UserRound, label: text.steps.account },
    { icon: Building2, label: text.steps.unit },
    { icon: KeyRound, label: text.steps.position },
    { icon: Sparkles, label: text.steps.permissions },
    { icon: Check, label: text.steps.review },
  ];
  const unitName = units.find((row) => row.id === place.unit);
  const positionName = positions.find((row) => row.id === seat.position);

  function toggleBundle(key: BundleKey) {
    setBundles((current) => {
      const next = new Set(current);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  }

  async function create() {
    setBusy(true);
    setProblem("");
    const results: Outcome[] = [];
    const made = await usersApi.create(createPayload({
      username: account.username, password: account.password, email: account.email, first_name: "", last_name: "",
      display_name: account.display_name, student_number: "", employee_number: account.employee_number, user_types: account.user_types,
      phone: account.phone.trim(), phone_country: null,
    }));
    if (!made.ok) {
      setBusy(false);
      if (made.error.kind === "validation") {
        setProblem(Object.entries(made.error.fields).map(([field, messages]) => `${field}: ${messages.join(" ")}`).join(" — ") || userMessage(made.error, content));
      } else onFailed(made.error);
      return;
    }
    const user = made.data;
    results.push({ label: text.results.account, ok: true });
    if (place.unit && place.membershipType) {
      const joined = await organisationApi.addMembership({ user: user.id, organisation_unit: place.unit, membership_type: place.membershipType,
        start_date: place.start, end_date: null, note: "" });
      results.push({ label: text.results.unit, ok: joined.ok, message: joined.ok ? undefined : userMessage(joined.error, content) });
    }
    if (seat.position) {
      const seated = await organisationApi.assign({ user: user.id, position: seat.position, start_date: place.start, assignment_type: seat.type });
      results.push({ label: text.results.position, ok: seated.ok, message: seated.ok ? undefined : userMessage(seated.error, content) });
    }
    const roles = data.roles;
    for (const key of bundles) {
      const bundle = BUNDLES.find((row) => row.key === key)!;
      const labels = content.center.bundles[key];
      const scope = bundle.scopes.includes("UNIT") && place.unit ? "UNIT" : bundle.scope;
      const applied = await applyBundle({
        bundle, labels: { name_ar: labels.name, name_en: labels.nameEn, description: labels.description }, roles, permissions: data.permissions,
        user: user.id, scopeType: scope, organisation: data.anchors.organisations[0]?.id ?? null, unit: place.unit, validUntil: "",
      });
      const message = applied.ok ? undefined : "missing" in applied ? `${content.center.missingCodes}: ${applied.missing?.join("، ")}`
        : applied.error ? userMessage(applied.error, content) : undefined;
      results.push({ label: labels.name, ok: applied.ok, message });
    }
    setBusy(false);
    setOutcomes(results);
    if (results.every((row) => row.ok)) onCreated({ id: user.id, name: user.display_name || user.username });
  }

  if (outcomes) {
    return (
      <div className={styles.wizard}>
        <h2 className={styles.wizardTitle}>{text.doneTitle}</h2>
        <ul className={styles.results}>
          {outcomes.map((row) => (
            <li key={row.label} data-ok={row.ok || undefined}>
              {row.ok ? <Check size={16} aria-hidden /> : <X size={16} aria-hidden />} <strong>{row.label}</strong>
              {row.message ? <span className={styles.muted}> — {row.message}</span> : null}
            </li>
          ))}
        </ul>
        <p className={styles.muted}>{text.partialHint}</p>
        <div className={styles.formActions}><button type="button" className={styles.secondary} onClick={onCancel}>{content.cancel}</button></div>
      </div>
    );
  }

  return (
    <div className={styles.wizard}>
      <div className={styles.wizardHead}>
        <h2 className={styles.wizardTitle}><span className={styles.wizardIcon} aria-hidden><UserPlus size={18} /></span>{text.title}</h2>
        <button type="button" className={styles.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={18} /></button>
      </div>
      <ol className={styles.stepper}>
        {steps.map(({ icon: Icon, label }, index) => (
          <li key={label} data-state={index < step ? "done" : index === step ? "now" : undefined}>
            <button type="button" onClick={() => go(index as Step)}>
              <span className={styles.stepDot}>{index < step ? <Check size={14} /> : <Icon size={14} />}</span>
              <span>{label}</span>
            </button>
          </li>
        ))}
      </ol>

      <div className={styles.stepBody}>
        {step === 0 ? (
          <div className={styles.formGrid}>
            <label><span>{text.fields.display_name} *</span>
              <input aria-invalid={flag("display_name")} value={account.display_name} onChange={(event) => setAccount({ ...account, display_name: event.target.value })} /></label>
            <label><span>{text.fields.username} *</span>
              <input dir="ltr" aria-invalid={flag("username")} value={account.username} onChange={(event) => setAccount({ ...account, username: event.target.value.trim() })} /></label>
            <label><span>{text.fields.email}</span>
              <input dir="ltr" type="email" value={account.email} onChange={(event) => setAccount({ ...account, email: event.target.value })} /></label>
            <label><span>{text.fields.phone} *</span>
              <input dir="ltr" inputMode="tel" aria-invalid={flag("phone")} placeholder="07XXXXXXXXX" value={account.phone} onChange={(event) => setAccount({ ...account, phone: event.target.value })} /></label>
            <label><span>{text.fields.employee_number}</span>
              <input value={account.employee_number} onChange={(event) => setAccount({ ...account, employee_number: event.target.value })} /></label>
            <label><span>{text.fields.password}</span>
              <PasswordInput value={account.password} locale={locale} onChange={(password) => setAccount({ ...account, password })} />
              <small className={styles.muted}>{text.passwordHint}</small></label>
            <div className={styles.fullRow}>
              <span className={styles.fieldLabel}>{text.fields.user_types} *</span>
              <div className={styles.chips} data-invalid={flag("user_types")}>
                {types.length === 0 ? <span className={styles.muted}>{content.loading}</span> : null}
                {types.map((row) => (
                  <button key={row.code} type="button" aria-pressed={account.user_types.includes(row.code)} className={styles.chip}
                    onClick={() => setAccount({ ...account, user_types: [row.code] })}>
                    {row.name}
                  </button>
                ))}
              </div>
            </div>
          </div>
        ) : null}

        {step === 1 ? (
          <div className={styles.formGrid}>
            <p className={`${styles.muted} ${styles.fullRow}`}>{text.unitHint}</p>
            <label><span>{content.unit}</span>
              <select value={place.unit ?? ""} onChange={(event) => { setPlace({ ...place, unit: event.target.value ? Number(event.target.value) : null }); setSeat({ ...seat, position: null }); }}>
                <option value="">{text.noUnit}</option>
                {units.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
              </select></label>
            <label><span>{text.fields.membership_type}</span>
              <select value={place.membershipType ?? ""} disabled={!place.unit} onChange={(event) => setPlace({ ...place, membershipType: Number(event.target.value) })}>
                {membershipTypes.map((row) => <option key={row.id} value={row.id}>{anchorName(row, locale)}</option>)}
              </select></label>
            <label><span>{text.fields.start}</span>
              <input type="date" value={place.start} onChange={(event) => setPlace({ ...place, start: event.target.value })} /></label>
          </div>
        ) : null}

        {step === 2 ? (
          <div className={styles.formGrid}>
            <p className={`${styles.muted} ${styles.fullRow}`}>{place.unit ? text.positionHint : text.positionNeedsUnit}</p>
            {place.unit ? (
              <>
                <div className={styles.fullRow}>
                  <div className={styles.cardsPick}>
                    <button type="button" className={styles.pickCard} aria-pressed={seat.position === null} onClick={() => setSeat({ ...seat, position: null })}>
                      <strong>{text.noPosition}</strong><span className={styles.muted}>{text.noPositionHint}</span>
                    </button>
                    {unitPositions.map((row) => (
                      <button key={row.id} type="button" className={styles.pickCard} aria-pressed={seat.position === row.id}
                        onClick={() => setSeat({ ...seat, position: row.id })}>
                        <strong>{anchorName(row, locale)}</strong>
                        <span className={styles.muted}>
                          {row.is_leadership ? text.leadership : text.ordinary} · {row.holders.length ? `${text.heldBy} ${row.holders.map((h) => h.name).join("، ")}` : text.vacant}
                        </span>
                      </button>
                    ))}
                  </div>
                </div>
                {seat.position ? (
                  <label><span>{text.fields.assignment_type}</span>
                    <select value={seat.type} onChange={(event) => setSeat({ ...seat, type: event.target.value as AssignmentType })}>
                      <option value="REGULAR">{content.center.regular}</option>
                      <option value="ACTING">{content.center.acting}</option>
                    </select></label>
                ) : null}
              </>
            ) : null}
          </div>
        ) : null}

        {step === 3 ? (
          <div>
            <p className={styles.muted}>{text.permissionsHint}</p>
            <div className={styles.bundles}>
              {BUNDLES.map((bundle) => {
                const plan = bundlePlan(bundle, data.roles, data.permissions);
                const labels = content.center.bundles[bundle.key];
                const on = bundles.has(bundle.key);
                return (
                  <button key={bundle.key} type="button" className={styles.bundle} data-owned={on || undefined} disabled={!plan.ready}
                    aria-pressed={on} onClick={() => toggleBundle(bundle.key)}>
                    <span className={styles.bundleHead}>
                      <strong>{labels.name}</strong>
                      <span className={styles.checkbox} data-on={on || undefined}>{on ? <Check size={13} /> : null}</span>
                    </span>
                    <span className={styles.bundleText}>{labels.description}</span>
                    <span className={styles.muted}>{content.scopeTypes[bundle.scopes.includes("UNIT") && place.unit ? "UNIT" : bundle.scope]}
                      {bundle.scopes.includes("UNIT") && unitName ? `: ${anchorName(unitName, locale)}` : ""}</span>
                    {!plan.ready ? <span className={styles.warn}>{content.center.missingCodes}</span> : null}
                  </button>
                );
              })}
            </div>
          </div>
        ) : null}

        {step === 4 ? (
          <dl className={styles.review}>
            <div><dt>{text.steps.account}</dt><dd>{account.display_name} <span className={styles.muted} dir="ltr">@{account.username}</span></dd></div>
            <div><dt>{text.steps.unit}</dt><dd>{unitName ? anchorName(unitName, locale) : text.none}</dd></div>
            <div><dt>{text.steps.position}</dt><dd>{positionName ? `${anchorName(positionName, locale)} (${seat.type === "ACTING" ? content.center.acting : content.center.regular})` : text.none}</dd></div>
            <div><dt>{text.steps.permissions}</dt><dd>{bundles.size ? [...bundles].map((key) => content.center.bundles[key].name).join("، ") : text.none}</dd></div>
          </dl>
        ) : null}
        {step === 0 && tried && !accountOk ? (
          <p className={styles.problem} role="alert">{text.fillFirst}: {missing.map((field) => text.fields[field]).join("، ")}</p>
        ) : null}
        {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}
      </div>

      <div className={styles.wizardFoot}>
        <button type="button" className={styles.secondary} onClick={() => (step === 0 ? onCancel() : setStep((step - 1) as Step))}>
          <ChevronRight size={16} aria-hidden /> {step === 0 ? content.cancel : text.back}
        </button>
        {step < 4 ? (
          <button type="button" className={styles.primary} onClick={() => go((step + 1) as Step)}>
            {step === 1 && !place.unit ? text.skip : step === 2 && !seat.position ? text.skip : text.next} <ChevronLeft size={16} aria-hidden />
          </button>
        ) : (
          <button type="button" className={styles.primary} disabled={busy || !accountOk} onClick={() => void create()}>
            {busy ? <LoaderCircle size={16} className={styles.spin} aria-hidden /> : <Check size={16} aria-hidden />} {text.create}
          </button>
        )}
      </div>
    </div>
  );
}
