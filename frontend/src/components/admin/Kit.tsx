"use client";

import { ArrowRight, Building2, Check, ChevronDown, CircleAlert, CircleCheck, Info, Search, TriangleAlert, X, type LucideIcon } from "lucide-react";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import styles from "./kit.module.css";

export { styles as kit };

// --- عناصر صغيرة مشتركة لصفحات الإدارة الحديثة. لا منطق أعمال هنا. ---

export function Pill({ tone, children, dot = false }: { tone?: "success" | "warning" | "danger" | "primary"; children: ReactNode; dot?: boolean }) {
  return (
    <span className={styles.pill} data-tone={tone}>
      {dot ? <span className={styles.dot} aria-hidden /> : null}
      {children}
    </span>
  );
}

const NOTICE_ICONS: Record<string, LucideIcon> = { success: CircleCheck, error: CircleAlert, warning: TriangleAlert, info: Info };

export function Notice({ tone, children }: { tone: "success" | "error" | "warning" | "info"; children: ReactNode }) {
  const Icon = NOTICE_ICONS[tone];
  return (
    <div className={styles.notice} data-tone={tone} role={tone === "error" ? "alert" : "status"}>
      <Icon size={18} aria-hidden />
      <div>{children}</div>
    </div>
  );
}

export function Empty({ icon: Icon, title, text, action }: { icon: LucideIcon; title: string; text?: string; action?: ReactNode }) {
  return (
    <div className={styles.empty}>
      <span className={styles.emptyIcon} aria-hidden>
        <Icon size={26} strokeWidth={1.7} />
      </span>
      <p className={styles.emptyTitle}>{title}</p>
      {text ? <p style={{ margin: 0 }}>{text}</p> : null}
      {action}
    </div>
  );
}

export function SearchBox({ value, onChange, placeholder }: { value: string; onChange: (value: string) => void; placeholder: string }) {
  return (
    <label className={styles.search}>
      <Search size={18} aria-hidden />
      <input type="search" value={value} placeholder={placeholder} aria-label={placeholder} onChange={(event) => onChange(event.target.value)} />
    </label>
  );
}

// نموذج داخل الصفحة نفسها (تبقى القائمة الجانبية والشريط العلوي): يحل محل المحتوى حتى يُحفظ أو يُلغى.
// يُغلق بزر الإغلاق أو بمفتاح Escape، وشريط الحفظ يبقى ظاهراً أسفل الشاشة أثناء التمرير.
export function Sheet({ title, subtitle, onClose, footer, children, closeLabel }: {
  title: string;
  subtitle?: string;
  onClose: () => void;
  footer: ReactNode;
  children: ReactNode;
  closeLabel: string;
}) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    window.scrollTo({ top: 0, behavior: "smooth" });
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <section className={styles.sheet} aria-label={title}>
      <header className={styles.sheetHead}>
        <button type="button" className={styles.iconButton} onClick={onClose} aria-label={closeLabel}>
          <ArrowRight size={20} className={styles.back} />
        </button>
        <div style={{ flex: 1 }}>
          <h2 className={styles.sheetTitle}>{title}</h2>
          {subtitle ? <p className={styles.sheetSubtitle}>{subtitle}</p> : null}
        </div>
      </header>
      <div className={styles.sheetBody}>{children}</div>
      <footer className={styles.sheetFoot}>{footer}</footer>
    </section>
  );
}

export function Section({ icon: Icon, title, hint, children }: { icon: LucideIcon; title: string; hint?: string; children: ReactNode }) {
  return (
    <section className={styles.section}>
      <div>
        <div className={styles.sectionHead}>
          <span className={styles.sectionIcon} aria-hidden>
            <Icon size={16} />
          </span>
          <h3 className={styles.sectionTitle}>{title}</h3>
        </div>
        {hint ? <p className={styles.sectionHint} style={{ marginBlockStart: 6 }}>{hint}</p> : null}
      </div>
      {children}
    </section>
  );
}

// group: حقل يضم أزراراً (شرائح، منتقٍ) فلا يكون label، كي لا يضغط عنوانه أول زر فيه.
export function Field({ label, hint, error, required, group = false, children }: {
  label: string;
  hint?: string;
  error?: string[];
  required?: boolean;
  group?: boolean;
  children: ReactNode;
}) {
  const body = (
    <>
      <span className={`${styles.label} ${required ? styles.required : ""}`}>{label}</span>
      {children}
      {error?.length ? <small className={styles.error}>{error.join(" ")}</small> : hint ? <small className={styles.hint}>{hint}</small> : null}
    </>
  );
  return group ? (
    <div className={styles.field} role="group" aria-label={label}>
      {body}
    </div>
  ) : (
    <label className={styles.field}>{body}</label>
  );
}

export function Chips<T extends string | number>({ options, selected, onToggle }: {
  options: { value: T; label: string }[];
  selected: T[];
  onToggle: (value: T) => void;
}) {
  return (
    <div className={styles.chips}>
      {options.map((option) => {
        const on = selected.includes(option.value);
        return (
          <button key={String(option.value)} type="button" className={styles.chip} aria-pressed={on} onClick={() => onToggle(option.value)}>
            {on ? <Check size={14} aria-hidden /> : null}
            {option.label}
          </button>
        );
      })}
    </div>
  );
}

// اختيار واحد على شكل بطاقات (بديل القائمة المنسدلة حين تكون الخيارات قليلة ومهمة).
export function Options<T extends string>({ options, value, onChange, label }: {
  options: { value: T; title: string; hint?: string; badge?: ReactNode }[];
  value: T;
  onChange: (value: T) => void;
  label: string;
}) {
  return (
    <div className={styles.options} role="radiogroup" aria-label={label}>
      {options.map((option) => (
        <button key={option.value} type="button" role="radio" aria-checked={option.value === value} className={styles.option}
          onClick={() => onChange(option.value)}>
          <span className={styles.radio} aria-hidden />
          <span className={styles.optionText}>
            <span className={styles.optionTitle}>{option.title}</span>
            {option.hint ? <span className={styles.optionHint}>{option.hint}</span> : null}
          </span>
          {option.badge}
        </button>
      ))}
    </div>
  );
}

export function Switch({ checked, onChange, title, hint, disabled }: {
  checked: boolean;
  onChange: (value: boolean) => void;
  title: string;
  hint?: string;
  disabled?: boolean;
}) {
  return (
    <div className={styles.switchRow} onClick={() => !disabled && onChange(!checked)}>
      <span className={styles.switchText}>
        <span className={styles.label}>{title}</span>
        {hint ? <span className={styles.hint}>{hint}</span> : null}
      </span>
      <button type="button" role="switch" aria-checked={checked} aria-label={title} className={styles.switch} disabled={disabled}
        onClick={(event) => {
          event.stopPropagation();
          onChange(!checked);
        }} />
    </div>
  );
}

// منتقي عناصر كثيرة (الوحدات): بحث، والمختار شرائح قابلة للإزالة، وقائمة بعلامات اختيار.
export function MultiPicker({ items, selected, onChange, searchLabel, emptyLabel, removeLabel }: {
  items: { id: number; label: string }[];
  selected: number[];
  onChange: (ids: number[]) => void;
  searchLabel: string;
  emptyLabel: string;
  removeLabel: string;
}) {
  const [query, setQuery] = useState("");
  const shown = useMemo(() => {
    const wanted = query.trim().toLowerCase();
    return wanted ? items.filter((item) => item.label.toLowerCase().includes(wanted)) : items;
  }, [items, query]);
  const byId = new Map(items.map((item) => [item.id, item]));
  const toggle = (id: number) => onChange(selected.includes(id) ? selected.filter((value) => value !== id) : [...selected, id]);

  return (
    <div className={styles.picker}>
      {selected.length ? (
        <div className={styles.chips}>
          {selected.map((id) => (
            <span key={id} className={styles.chipRemove}>
              {byId.get(id)?.label ?? `#${id}`}
              <button type="button" aria-label={`${removeLabel} ${byId.get(id)?.label ?? id}`} onClick={() => toggle(id)}>
                <X size={13} />
              </button>
            </span>
          ))}
        </div>
      ) : null}
      <SearchBox value={query} onChange={setQuery} placeholder={searchLabel} />
      <div className={styles.pickerList} role="listbox" aria-multiselectable="true" aria-label={searchLabel}>
        {shown.length === 0 ? <p className={styles.pickerEmpty}>{emptyLabel}</p> : null}
        {shown.map((item) => {
          const on = selected.includes(item.id);
          return (
            <button key={item.id} type="button" role="option" aria-selected={on} aria-checked={on} className={styles.pickerItem}
              onClick={() => toggle(item.id)}>
              <span className={styles.check} aria-hidden>
                {on ? <Check size={14} /> : null}
              </span>
              {item.label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

type TreeItem = { id: number; label: string; parent: number | null };

// منتقي الوحدات بالتنقل: مستوى واحد في كل مرة، ومسار علوي للرجوع. يُختار أي مستوى؛
// مع cascade تظهر فروع المختار «مشمولة». البحث يعرض النتائج مسطّحة مع مسار كل وحدة.
export function TreePicker({ items, selected, onChange, cascade, labels }: {
  items: TreeItem[];
  selected: number[];
  onChange: (ids: number[]) => void;
  cascade: boolean;
  labels: { search: string; empty: string; remove: string; included: string; all: string; units: string; open: string; selectLevel: string };
}) {
  const [query, setQuery] = useState("");
  const [at, setAt] = useState<number | null>(null);
  const ids = useMemo(() => new Set(items.map((item) => item.id)), [items]);
  const byId = useMemo(() => new Map(items.map((item) => [item.id, item])), [items]);
  const children = useMemo(() => {
    const map = new Map<number | null, TreeItem[]>();
    for (const item of items) {
      const key = item.parent !== null && ids.has(item.parent) ? item.parent : null;
      map.set(key, [...(map.get(key) ?? []), item]);
    }
    return map;
  }, [items, ids]);
  const chosen = new Set(selected);

  const ancestors = (id: number | null) => {
    const chain: TreeItem[] = [];
    let current = id !== null ? byId.get(id) : undefined;
    while (current) {
      chain.unshift(current);
      current = current.parent !== null ? byId.get(current.parent) : undefined;
    }
    return chain;
  };
  const covered = (item: TreeItem) => cascade && ancestors(item.parent).some((above) => chosen.has(above.id));
  const toggle = (id: number) => onChange(chosen.has(id) ? selected.filter((value) => value !== id) : [...selected, id]);

  const wanted = query.trim().toLowerCase();
  const rows = wanted ? items.filter((item) => item.label.toLowerCase().includes(wanted)) : children.get(at) ?? [];
  const levelIds = rows.map((item) => item.id);
  const allOn = levelIds.length > 0 && levelIds.every((id) => chosen.has(id));
  const path = ancestors(at);

  return (
    <div className={styles.picker}>
      {selected.length ? (
        <div className={styles.chips}>
          {selected.map((id) => (
            <span key={id} className={styles.chipRemove}>
              {byId.get(id)?.label ?? `#${id}`}
              <button type="button" aria-label={`${labels.remove} ${byId.get(id)?.label ?? id}`} onClick={() => toggle(id)}>
                <X size={13} />
              </button>
            </span>
          ))}
        </div>
      ) : null}
      <SearchBox value={query} onChange={setQuery} placeholder={labels.search} />
      <div className={styles.drill}>
        {!wanted ? (
          <div className={styles.drillHead}>
            <nav className={styles.crumbs} aria-label={labels.units}>
              <button type="button" className={styles.crumb} data-current={at === null || undefined} onClick={() => setAt(null)}>
                <Building2 size={15} aria-hidden /> {labels.all}
              </button>
              {path.map((item) => (
                <span key={item.id} className={styles.crumbStep}>
                  <ChevronDown size={14} className={styles.crumbArrow} aria-hidden />
                  <button type="button" className={styles.crumb} data-current={item.id === at || undefined} onClick={() => setAt(item.id)}>
                    {item.label}
                  </button>
                </span>
              ))}
            </nav>
            {levelIds.length > 1 ? (
              <button type="button" className={styles.levelAll} onClick={() =>
                onChange(allOn ? selected.filter((id) => !levelIds.includes(id)) : [...new Set([...selected, ...levelIds])])}>
                {allOn ? <Check size={14} aria-hidden /> : null} {labels.selectLevel}
              </button>
            ) : null}
          </div>
        ) : null}
        {rows.length === 0 ? <p className={styles.pickerEmpty}>{labels.empty}</p> : null}
        <ul className={styles.drillList}>
          {rows.map((item) => {
            const kids = children.get(item.id) ?? [];
            const on = chosen.has(item.id);
            const implied = !on && covered(item);
            const where = wanted ? ancestors(item.parent).map((above) => above.label).join(" › ") : "";
            return (
              <li key={item.id} className={styles.drillRow} data-on={on || undefined}>
                <button type="button" role="checkbox" aria-checked={on} className={styles.drillCheck} onClick={() => toggle(item.id)}
                  data-implied={implied || undefined}>
                  <span className={styles.check} aria-hidden>
                    {on || implied ? <Check size={14} /> : null}
                  </span>
                  <span className={styles.drillText}>
                    <span className={styles.drillLabel}>{item.label}</span>
                    {where ? <span className={styles.drillWhere}>{where}</span> : null}
                    {implied ? <span className={styles.treeNote}>{labels.included}</span> : null}
                  </span>
                </button>
                {kids.length ? (
                  <button type="button" className={styles.drillOpen} onClick={() => { setQuery(""); setAt(item.id); }}
                    aria-label={`${labels.open} ${item.label}`}>
                    <span>{kids.length}</span>
                    <ChevronDown size={16} className={styles.drillChevron} aria-hidden />
                  </button>
                ) : null}
              </li>
            );
          })}
        </ul>
      </div>
    </div>
  );
}

// --- دوائر الإحصاء: الرقم في الوسط، والدائرة تمتلئ بنسبته من الكل ---

export type StatTone = "primary" | "success" | "warning" | "danger" | "muted";
const TONE_COLOR: Record<StatTone, string> = {
  primary: "var(--primary)",
  success: "var(--success)",
  warning: "var(--gold)",
  danger: "var(--danger)",
  muted: "var(--text-soft)",
};

export function StatRing({ value, total, label, tone = "primary", icon: Icon }: { value: number; total: number; label: string; tone?: StatTone; icon?: LucideIcon }) {
  const radius = 26;
  const length = 2 * Math.PI * radius;
  const share = total > 0 ? Math.min(value / total, 1) : 0;
  return (
    <div className={styles.stat}>
      <svg width="68" height="68" viewBox="0 0 68 68" aria-hidden>
        <circle cx="34" cy="34" r={radius} fill="none" stroke="var(--border)" strokeWidth="7" />
        <circle cx="34" cy="34" r={radius} fill="none" stroke={TONE_COLOR[tone]} strokeWidth="7" strokeLinecap="round"
          strokeDasharray={`${length * share} ${length}`} transform="rotate(-90 34 34)" className={styles.statArc} />
        <text x="34" y="39" textAnchor="middle" className={styles.statValue}>{value}</text>
      </svg>
      <span className={styles.statLabel}>{label}</span>
      {Icon ? <span className={styles.statIcon} data-tone={tone} aria-hidden><Icon size={18} /></span> : null}
    </div>
  );
}

export function Stats({ children }: { children: ReactNode }) {
  return <div className={styles.stats}>{children}</div>;
}

export function formatDate(value: string | null | undefined, locale: "ar" | "en", withTime = false) {
  if (!value) return "";
  return new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB",
    withTime ? { dateStyle: "medium", timeStyle: "short" } : { dateStyle: "medium" }).format(new Date(value));
}
