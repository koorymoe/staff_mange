"use client";

import { Building2, Check, ChevronDown, Search, X } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { localName, type Named } from "@/lib/activities";
import styles from "./activities.module.css";

type Unit = Named & { parent: number | null };

// حروف عربية متقاربة تُعامل واحدة في البحث (أ/إ/آ/ا، ة/ه، ى/ي).
export function normalize(text: string) {
  return text.toLowerCase().replace(/[أإآ]/g, "ا").replace(/ة/g, "ه").replace(/ى/g, "ي").replace(/\s+/g, " ").trim();
}

// مسار كل وحدة من الأعلى: «الكلية › التقنيات › الموقع الإلكتروني».
export function unitPaths(units: Unit[], locale: Locale) {
  const byId = new Map(units.map((unit) => [unit.id, unit]));
  const paths = new Map<number, { name: string; trail: string[]; depth: number }>();
  for (const unit of units) {
    const trail: string[] = [];
    let parent = unit.parent;
    const seen = new Set<number>();
    while (parent && byId.has(parent) && !seen.has(parent)) {
      seen.add(parent);
      const row = byId.get(parent)!;
      trail.unshift(localName(row, locale));
      parent = row.parent;
    }
    paths.set(unit.id, { name: localName(unit, locale), trail, depth: trail.length });
  }
  return paths;
}

/** اختيار وحدة بالبحث: يكفي حرف ليظهر كل ما يحتويه (الوحدة أو أي وحدة فوقها)، مع مسارها كاملاً. */
export default function UnitSelect({ units, locale, value, onChange, placeholder, emptyLabel, clearLabel, allowClear = true, invalid }: {
  units: Unit[];
  locale: Locale;
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
  emptyLabel: string;
  clearLabel?: string;
  allowClear?: boolean;
  invalid?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const list = useId();
  const paths = useMemo(() => unitPaths(units, locale), [units, locale]);
  const chosen = value ? paths.get(Number(value)) : undefined;

  const shown = useMemo(() => {
    const wanted = normalize(query);
    const rows = units.map((unit) => ({ unit, path: paths.get(unit.id)! }));
    if (!wanted) return rows;
    // ما يطابق اسمه أولاً، ثم ما يطابق مساره (أي وحدة تحت ما بحثتِ عنه).
    const own = rows.filter((row) => normalize(row.path.name).includes(wanted));
    const under = rows.filter((row) => !own.includes(row) && row.path.trail.some((part) => normalize(part).includes(wanted)));
    return [...own, ...under];
  }, [query, units, paths]);

  useEffect(() => {
    if (!open) return;
    const close = (event: MouseEvent) => {
      if (box.current && !box.current.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const pick = (id: number) => {
    onChange(String(id));
    setOpen(false);
    setQuery("");
  };

  const highlight = (text: string) => {
    const wanted = normalize(query);
    if (!wanted) return text;
    const at = normalize(text).indexOf(wanted);
    if (at < 0) return text;
    return <>{text.slice(0, at)}<mark>{text.slice(at, at + wanted.length)}</mark>{text.slice(at + wanted.length)}</>;
  };

  return (
    <div className={styles.combo} ref={box} data-invalid={invalid || undefined}>
      <button type="button" className={styles.comboButton} aria-haspopup="listbox" aria-expanded={open}
        onClick={() => { setOpen(!open); setActive(0); setTimeout(() => input.current?.focus(), 0); }}>
        <Building2 size={16} aria-hidden className={styles.comboIcon} />
        {chosen ? (
          <span className={styles.comboValue}>
            {chosen.trail.length ? <small>{chosen.trail.join(" › ")} ›</small> : null}
            <strong>{chosen.name}</strong>
          </span>
        ) : <span className={styles.comboPlaceholder}>{placeholder}</span>}
        {chosen && allowClear ? (
          <span role="button" tabIndex={0} aria-label={clearLabel} className={styles.comboClear}
            onClick={(event) => { event.stopPropagation(); onChange(""); }}
            onKeyDown={(event) => { if (event.key === "Enter") { event.stopPropagation(); onChange(""); } }}>
            <X size={14} aria-hidden />
          </span>
        ) : <ChevronDown size={16} aria-hidden className={styles.comboIcon} />}
      </button>
      {open ? (
        <div className={styles.comboPanel}>
          <label className={styles.comboSearch}>
            <Search size={15} aria-hidden />
            <input ref={input} value={query} placeholder={placeholder} role="combobox" aria-controls={list} aria-expanded
              aria-activedescendant={shown[active] ? `${list}-${shown[active].unit.id}` : undefined}
              onChange={(event) => { setQuery(event.target.value); setActive(0); }}
              onKeyDown={(event) => {
                if (event.key === "ArrowDown") { event.preventDefault(); setActive(Math.min(active + 1, shown.length - 1)); }
                if (event.key === "ArrowUp") { event.preventDefault(); setActive(Math.max(active - 1, 0)); }
                if (event.key === "Enter" && shown[active]) { event.preventDefault(); pick(shown[active].unit.id); }
                if (event.key === "Escape") setOpen(false);
              }} />
          </label>
          <ul id={list} role="listbox" className={styles.comboList}>
            {shown.length === 0 ? <li className={styles.comboEmpty}>{emptyLabel}</li> : shown.slice(0, 200).map((row, index) => (
              <li key={row.unit.id} id={`${list}-${row.unit.id}`} role="option" aria-selected={String(row.unit.id) === value}
                data-active={index === active || undefined} className={styles.comboOption}
                style={{ paddingInlineStart: query ? 12 : 12 + Math.min(row.path.depth, 5) * 14 }}
                onMouseEnter={() => setActive(index)} onMouseDown={(event) => { event.preventDefault(); pick(row.unit.id); }}>
                <span className={styles.comboText}>
                  <span>{highlight(row.path.name)}</span>
                  {query && row.path.trail.length ? <small>{row.path.trail.join(" › ")}</small> : null}
                </span>
                {String(row.unit.id) === value ? <Check size={15} aria-hidden /> : null}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  );
}
