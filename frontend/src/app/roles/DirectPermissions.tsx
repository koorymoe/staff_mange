"use client";

import { ChevronLeft, ChevronRight, KeyRound, LoaderCircle, Search, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { directApi, type Anchor, type Permission, type ScopeType } from "@/lib/authorization";
import styles from "./direct.module.css";

// --- الصلاحيات المباشرة: مثل لوحة Django — كل الصلاحيات يميناً، المختارة يساراً، ثم حفظ.
// تُحفظ في دور شخصي واحد باسم الشخص بنطاق واحد، فيقرؤها المحرك كأي دور. ---

const T = {
  ar: {
    title: "الصلاحيات المباشرة", hint: "اختر الصلاحيات من القائمة اليمنى بالضغط عليها فتنتقل إلى «المختارة». احفظ فيصير للشخص ما في «المختارة» بالضبط (إضافة إلى ما يأتيه من باقاته ومناصبه).",
    available: "الصلاحيات المتوفرة", chosen: "الصلاحيات المختارة", filter: "تصفية…", chooseAll: "اختيار الكل", removeAll: "إزالة الكل",
    scope: "تعمل هذه الصلاحيات على", unit: "الوحدة", save: "حفظ", saved: "حُفظت الصلاحيات المباشرة.", unsaved: "تغييرات غير محفوظة",
    none: "لا شيء مختار", empty: "لا نتائج",
    scopes: { SELF: "ما يخصه هو فقط", UNIT: "وحدة محددة فقط", SUBTREE: "وحدة محددة وما تحتها", ORGANISATION: "المؤسسة كلها", GLOBAL: "كل النظام" },
  },
  en: {
    title: "Direct permissions", hint: "Click permissions on the right to move them to “Chosen”. Save and the person holds exactly what is chosen (on top of bundles and positions).",
    available: "Available permissions", chosen: "Chosen permissions", filter: "Filter…", chooseAll: "Choose all", removeAll: "Remove all",
    scope: "These permissions apply to", unit: "Unit", save: "Save", saved: "Direct permissions saved.", unsaved: "Unsaved changes",
    none: "Nothing chosen", empty: "No matches",
    scopes: { SELF: "Their own records only", UNIT: "One unit only", SUBTREE: "A unit and below", ORGANISATION: "The whole organisation", GLOBAL: "The whole system" },
  },
};

const SCOPES: ScopeType[] = ["SELF", "UNIT", "SUBTREE", "ORGANISATION", "GLOBAL"];

function name(row: Permission, locale: Locale) {
  return (locale === "ar" ? row.name_ar : row.name_en) || row.name_en || row.code;
}

function matches(row: Permission, query: string, locale: Locale) {
  const q = query.trim().toLowerCase();
  return !q || row.code.toLowerCase().includes(q) || name(row, locale).toLowerCase().includes(q);
}

export default function DirectPermissions({ userId, locale, permissions, units, organisations, disabled, onSaved, onFailed }: {
  userId: number; locale: Locale; permissions: Permission[]; units: Anchor[]; organisations: Anchor[]; disabled?: boolean;
  onSaved: (message: string) => void; onFailed: (error: ApiError) => void;
}) {
  const text = T[locale];
  const [saved, setSaved] = useState<string[] | null>(null);
  const [chosen, setChosen] = useState<string[]>([]);
  const [scope, setScope] = useState<ScopeType>("UNIT");
  const [unit, setUnit] = useState("");
  const [savedScope, setSavedScope] = useState("");
  const [left, setLeft] = useState("");
  const [right, setRight] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    void directApi.get(userId).then((result) => {
      if (!live) return;
      if (!result.ok) return onFailed(result.error);
      setSaved(result.data.codes);
      setChosen(result.data.codes);
      if (result.data.scope) {
        setScope(result.data.scope.type);
        setUnit(result.data.scope.unit ? String(result.data.scope.unit) : "");
        setSavedScope(`${result.data.scope.type}:${result.data.scope.unit ?? ""}`);
      }
    });
    return () => { live = false; };
  }, [userId, onFailed]);

  const active = useMemo(() => permissions.filter((row) => row.is_active).sort((a, b) => a.code.localeCompare(b.code)), [permissions]);
  const chosenSet = new Set(chosen);
  const availableRows = active.filter((row) => !chosenSet.has(row.code) && matches(row, left, locale));
  const chosenRows = active.filter((row) => chosenSet.has(row.code) && matches(row, right, locale));
  const needsUnit = scope === "UNIT" || scope === "SUBTREE";
  const dirty = saved !== null && (chosen.slice().sort().join() !== saved.slice().sort().join()
    || (chosen.length > 0 && `${scope}:${needsUnit ? unit : ""}` !== savedScope));

  const grouped = (rows: Permission[]) => {
    const groups = new Map<string, Permission[]>();
    for (const row of rows) {
      const app = row.code.split(".")[0];
      groups.set(app, [...(groups.get(app) ?? []), row]);
    }
    return [...groups];
  };

  async function save() {
    setBusy(true);
    const result = await directApi.save(userId, {
      codes: chosen, scope_type: chosen.length ? scope : "",
      organisation: scope === "ORGANISATION" ? organisations[0]?.id ?? null : null,
      unit: needsUnit && unit ? Number(unit) : null,
    });
    setBusy(false);
    if (!result.ok) return onFailed(result.error);
    setSaved(result.data.codes);
    setChosen(result.data.codes);
    setSavedScope(result.data.scope ? `${result.data.scope.type}:${result.data.scope.unit ?? ""}` : "");
    onSaved(text.saved);
  }

  if (saved === null) return <p className={styles.loading}><LoaderCircle size={16} className={styles.spin} aria-hidden /></p>;

  const list = (rows: Permission[], side: "left" | "right") => (
    rows.length === 0 ? <p className={styles.empty}>{side === "right" && chosen.length === 0 ? text.none : text.empty}</p> : (
      grouped(rows).map(([app, items]) => (
        <div key={app}>
          <span className={styles.app}>{app}</span>
          {items.map((row) => (
            <button key={row.code} type="button" className={styles.item} disabled={disabled}
              onClick={() => setChosen(side === "left" ? [...chosen, row.code] : chosen.filter((code) => code !== row.code))}>
              <span className={styles.itemText}>
                <strong>{name(row, locale)}</strong>
                <code>{row.code}</code>
              </span>
              {side === "left" ? <ChevronLeft size={16} className={styles.arrow} aria-hidden /> : <X size={15} className={styles.arrow} aria-hidden />}
            </button>
          ))}
        </div>
      ))
    )
  );

  return (
    <section className={styles.box}>
      <h3 className={styles.title}><KeyRound size={17} aria-hidden /> {text.title}</h3>
      <p className={styles.hint}>{text.hint}</p>
      <div className={styles.columns}>
        <div className={styles.column}>
          <header className={styles.head}>{text.available} <span>{availableRows.length}</span></header>
          <label className={styles.filter}><Search size={14} aria-hidden />
            <input type="search" placeholder={text.filter} value={left} onChange={(event) => setLeft(event.target.value)} /></label>
          <div className={styles.scroll}>{list(availableRows, "left")}</div>
          <button type="button" className={styles.bulk} disabled={disabled || availableRows.length === 0}
            onClick={() => setChosen([...chosen, ...availableRows.map((row) => row.code)])}>{text.chooseAll} <ChevronLeft size={14} aria-hidden /></button>
        </div>
        <div className={styles.column} data-chosen>
          <header className={styles.head}>{text.chosen} <span>{chosen.length}</span></header>
          <label className={styles.filter}><Search size={14} aria-hidden />
            <input type="search" placeholder={text.filter} value={right} onChange={(event) => setRight(event.target.value)} /></label>
          <div className={styles.scroll}>{list(chosenRows, "right")}</div>
          <button type="button" className={styles.bulk} disabled={disabled || chosen.length === 0}
            onClick={() => setChosen([])}><ChevronRight size={14} aria-hidden /> {text.removeAll}</button>
        </div>
      </div>

      <div className={styles.footer}>
        {chosen.length ? (
          <>
            <label className={styles.field}>{text.scope}
              <select value={scope} onChange={(event) => setScope(event.target.value as ScopeType)} disabled={disabled}>
                {SCOPES.map((key) => <option key={key} value={key}>{text.scopes[key]}</option>)}
              </select>
            </label>
            {needsUnit ? (
              <label className={styles.field}>{text.unit}
                <select value={unit} onChange={(event) => setUnit(event.target.value)} disabled={disabled}>
                  <option value="">—</option>
                  {units.map((row) => <option key={row.id} value={row.id}>{(locale === "ar" ? row.name_ar : null) || row.name_en || row.code}</option>)}
                </select>
              </label>
            ) : null}
          </>
        ) : null}
        <span className={styles.spacer} />
        {dirty ? <span className={styles.dirty}>{text.unsaved}</span> : null}
        <button type="button" className={styles.save} onClick={() => void save()}
          disabled={disabled || busy || !dirty || (chosen.length > 0 && needsUnit && !unit)}>
          {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : null} {text.save}
        </button>
      </div>
    </section>
  );
}
