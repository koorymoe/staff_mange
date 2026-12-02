"use client";

import { Check, Search, UserRound, X } from "lucide-react";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import type { Person } from "@/lib/activities";
import styles from "./activities.module.css";
import { normalize } from "./UnitSelect";

/** اختيار شخص من الموظفين بالكتابة: اسم أو رقم وظيفي، والمطابق مظلَّل. المختارون شرائح قابلة للإزالة. */
export default function PersonPicker({ people, selected, onAdd, onRemove, placeholder, emptyLabel, removeLabel }: {
  people: Person[];
  selected: Person[];
  onAdd: (person: Person) => void;
  onRemove: (id: number) => void;
  placeholder: string;
  emptyLabel: string;
  removeLabel: string;
}) {
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const list = useId();
  const chosen = new Set(selected.map((person) => person.id));

  const shown = useMemo(() => {
    const wanted = normalize(query);
    if (!wanted) return people.slice(0, 50);
    return people.filter((person) => normalize(`${person.name} ${person.employee_number ?? ""}`).includes(wanted)).slice(0, 50);
  }, [query, people]);

  useEffect(() => {
    if (!open) return;
    const close = (event: MouseEvent) => {
      if (box.current && !box.current.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const pick = (person: Person) => {
    if (chosen.has(person.id)) onRemove(person.id);
    else onAdd(person);
    setQuery("");
  };

  return (
    <div className={styles.combo} ref={box}>
      {selected.length ? (
        <div className={styles.picked}>
          {selected.map((person) => (
            <span key={person.id} className={styles.pickedChip}>
              <UserRound size={13} aria-hidden /> {person.name}
              <button type="button" aria-label={`${removeLabel} ${person.name}`} onClick={() => onRemove(person.id)}><X size={12} aria-hidden /></button>
            </span>
          ))}
        </div>
      ) : null}
      <label className={styles.comboButton} data-open={open || undefined}>
        <Search size={16} aria-hidden className={styles.comboIcon} />
        <input className={styles.comboInput} value={query} placeholder={placeholder} role="combobox" aria-controls={list} aria-expanded={open}
          onFocus={() => setOpen(true)}
          onChange={(event) => { setQuery(event.target.value); setOpen(true); setActive(0); }}
          onKeyDown={(event) => {
            if (event.key === "ArrowDown") { event.preventDefault(); setActive(Math.min(active + 1, shown.length - 1)); }
            if (event.key === "ArrowUp") { event.preventDefault(); setActive(Math.max(active - 1, 0)); }
            if (event.key === "Enter" && shown[active]) { event.preventDefault(); pick(shown[active]); }
            if (event.key === "Escape") setOpen(false);
          }} />
      </label>
      {open ? (
        <div className={styles.comboPanel}>
          <ul id={list} role="listbox" className={styles.comboList}>
            {shown.length === 0 ? <li className={styles.comboEmpty}>{emptyLabel}</li> : shown.map((person, index) => (
              <li key={person.id} role="option" aria-selected={chosen.has(person.id)} data-active={index === active || undefined}
                className={styles.comboOption} onMouseEnter={() => setActive(index)}
                onMouseDown={(event) => { event.preventDefault(); pick(person); }}>
                <span className={styles.comboText}>
                  <span>{person.name}</span>
                  {person.employee_number ? <small>{person.employee_number}</small> : null}
                </span>
                {chosen.has(person.id) ? <Check size={15} aria-hidden /> : null}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  );
}
