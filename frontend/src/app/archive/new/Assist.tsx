"use client";

import { FileText, Sparkles } from "lucide-react";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { archiveApi, type Direction, type LetterTemplate, type OptionUnit, type Suggestion } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import type { FormValues } from "../LetterForm";
import styles from "../archive.module.css";
import { fill, rowName, type Content, type Lookups } from "../shared";
import track from "../tracking.module.css";

/** قوالب الصادر: تملأ الموضوع والنص والنوع والتصنيف والموقّع؛ كل شيء قابل للتعديل بعدها. */
export function TemplatePicker({ direction, content, onPick }: { direction: Direction; content: Content; onPick: (row: LetterTemplate) => void }) {
  const [rows, setRows] = useState<LetterTemplate[]>([]);
  useEffect(() => {
    if (direction !== "OUT") return;
    let live = true;
    void archiveApi.templates().then((result) => live && setRows(result.ok ? result.data : []));
    return () => { live = false; };
  }, [direction]);
  if (direction !== "OUT" || !rows.length) return null;
  return (
    <div className={`${styles.wide} ${track.buttons}`} role="group" aria-label={content.tracking.templates.start}>
      <span className={track.meta}><FileText size={14} aria-hidden /> {content.tracking.templates.start}:</span>
      {rows.map((row) => <button key={row.id} type="button" className={track.box} onClick={() => onPick(row)}>{row.name}</button>)}
    </div>
  );
}

/** اقتراح النوع والتصنيف والوحدة من كتب سابقة مشابهة؛ لا يُطبَّق شيء إلا بضغط الموظف. */
export function Suggestions({ values, units, lookups, content, locale, onApply, onUnit }: {
  values: FormValues; units: OptionUnit[]; lookups: Lookups; content: Content; locale: Locale;
  onApply: (patch: Partial<FormValues>) => void; onUnit: (id: string) => void;
}) {
  const texts = content.tracking.suggest;
  const [found, setFound] = useState<Suggestion | null>(null);

  useEffect(() => {
    const subject = values.subject.trim();
    if (subject.length < 6 && !values.party) {
      const timer = window.setTimeout(() => setFound(null), 0);
      return () => window.clearTimeout(timer);
    }
    let live = true;
    const timer = window.setTimeout(() => {
      void archiveApi.suggest({ subject: subject || undefined, party: values.party ? Number(values.party) : undefined })
        .then((result) => live && setFound(result.ok ? result.data : null));
    }, 600);
    return () => { live = false; window.clearTimeout(timer); };
  }, [values.subject, values.party]);

  if (!found || !found.based_on) return null;
  const type = found.letter_type ? lookups.types.find((row) => row.id === found.letter_type!.id) : undefined;
  const category = found.category ? lookups.categories.find((row) => row.id === found.category!.id) : undefined;
  const unit = found.owning_unit ? units.find((row) => row.id === found.owning_unit!.id) : undefined;
  const items = [
    type && String(type.id) !== values.letter_type ? { label: texts.type, name: rowName(type, locale), share: found.letter_type!.share, apply: () => onApply({ letter_type: String(type.id) }) } : null,
    category && String(category.id) !== values.category ? { label: texts.category, name: rowName(category, locale), share: found.category!.share, apply: () => onApply({ category: String(category.id) }) } : null,
    unit ? { label: texts.unit, name: unit.name, share: found.owning_unit!.share, apply: () => onUnit(String(unit.id)) } : null,
  ].filter(Boolean) as { label: string; name: string; share: number; apply: () => void }[];
  if (!items.length) return null;
  return (
    <aside className={`${styles.notice} ${styles.wide}`} aria-live="polite">
      <strong><Sparkles size={15} aria-hidden /> {texts.title}</strong>
      <span className={track.meta}>{fill(texts.basedOn, { n: found.based_on })}</span>
      <div className={track.buttons} style={{ marginTop: 6 }}>
        {items.map((item) => (
          <button key={item.label} type="button" className={forms.linkButton} onClick={item.apply}>
            {item.label}: <strong>{item.name}</strong> ({item.share}%) — {texts.apply}
          </button>
        ))}
      </div>
    </aside>
  );
}
