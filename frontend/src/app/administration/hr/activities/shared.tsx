"use client";

import { BarChart3, CalendarDays, ChartPie, List, LoaderCircle, Megaphone, Tags } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { kit, Notice, Section } from "@/components/admin/Kit";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { activitiesApi, localName, type Filters, type Options } from "@/lib/activities";
import { userMessage } from "@/lib/users";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import frame from "./frame.module.css";
import UnitSelect from "./UnitSelect";
import { PageBanner } from "../../../profile/DocumentsHome";
import { HR_PATH } from "../sections";

export type Content = Dictionary["activities"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "activities" | "administration"> };
export const BASE = `${HR_PATH}/activities`;

export function ActivitiesFrame({ locale, dictionary, crumb, children }: PageProps & { crumb?: string; children: ReactNode }) {
  const { activities: content, home, administration } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{content.hr}</Link></li>
              {crumb ? (
                <>
                  <li><Link href={BASE}>{content.title}</Link></li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : <li aria-current="page">{content.title}</li>}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Megaphone} />
          <div className={kit.themed}>
            <Tabs content={content} locale={locale} />
            <Stage>{children}</Stage>
          </div>
        </div>
      )}
    </AppShell>
  );
}

function Tabs({ content, locale }: { content: Content; locale: Locale }) {
  const pathname = usePathname();
  // المؤشر يتحرك فور الضغط (قبل اكتمال تحميل الصفحة)، ثم يتبع المسار الفعلي.
  const [pending, setPending] = useState<{ index: number; from: string } | null>(null);
  const tabs = [
    { href: BASE, label: content.tabs.list, icon: List, active: pathname === BASE || /\/activities\/\d+$/.test(pathname) || pathname.includes("/activities/people") },
    { href: `${BASE}/calendar`, label: content.tabs.calendar, icon: CalendarDays, active: pathname.startsWith(`${BASE}/calendar`) },
    { href: `${BASE}/reports`, label: content.tabs.reports, icon: ChartPie, active: pathname.startsWith(`${BASE}/reports`) },
    { href: `${BASE}/types`, label: content.tabs.types, icon: Tags, active: pathname.startsWith(`${BASE}/types`) },
  ];
  const current = Math.max(0, tabs.findIndex((tab) => tab.active));
  const index = pending && pending.from === pathname ? pending.index : current;
  const style = { "--count": tabs.length, "--index": index, "--dir": locale === "ar" ? -1 : 1 } as CSSProperties;
  return (
    <nav className={frame.tabs} style={style} aria-label={content.title}>
      <span className={frame.indicator} aria-hidden />
      {tabs.map((tab, position) => {
        const Icon = tab.icon;
        return (
          <Link key={tab.href} href={tab.href} prefetch className={frame.tab} aria-current={position === index ? "page" : undefined}
            onClick={() => setPending({ index: position, from: pathname })}>
            <Icon size={17} aria-hidden />
            <span>{tab.label}</span>
          </Link>
        );
      })}
    </nav>
  );
}

export type OptionsLoad = { status: "loading" } | { status: "denied" } | { status: "error"; message: string } | { status: "ready"; options: Options };

// قوائم الفلاتر والنموذج (والرؤية: options يتطلب صلاحية العرض بأي نطاق).
export function useOptions(content: Content) {
  const router = useRouter();
  const [load, setLoad] = useState<OptionsLoad>({ status: "loading" });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let alive = true;
    void activitiesApi.options().then((result) => {
      if (!alive) return;
      if (result.ok) return setLoad({ status: "ready", options: result.data });
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
      setLoad({ status: "error", message: userMessage(result.error, content) });
    });
    return () => { alive = false; };
  }, [content, router, tick]);
  return { load, reload: () => setTick((value) => value + 1) };
}

export function Loading({ content }: { content: Content }) {
  return (
    <section className={shell.panel}>
      <p className={kit.hint} role="status"><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>
    </section>
  );
}

export function Failed({ message, onRetry, retry }: { message: string; onRetry?: () => void; retry?: string }) {
  return (
    <section className={shell.panel}>
      <Notice tone="error">{message}</Notice>
      {onRetry ? <button type="button" className={kit.ghost} onClick={onRetry}>{retry}</button> : null}
    </section>
  );
}

// لوحة الفلاتر المشتركة بين القائمة والإحصائيات والتقويم.
export function FiltersPanel({ content, locale, options, value, onChange, hide = [] }: {
  content: Content;
  locale: Locale;
  options: Options;
  value: Filters;
  onChange: (value: Filters) => void;
  hide?: (keyof Filters)[];
}) {
  const text = content.filters;
  const put = (name: keyof Filters) => (event: { target: { value: string } }) => onChange({ ...value, [name]: event.target.value });
  const shown = (name: keyof Filters) => !hide.includes(name);
  const thisYear = new Date().getFullYear();
  const select = (name: keyof Filters, label: string, rows: { value: string; label: string }[]) => (
    <Field label={label}>
      <select className={kit.select} value={value[name] ?? ""} onChange={put(name)}>
        <option value="">{content.all}</option>
        {rows.map((row) => <option key={row.value} value={row.value}>{row.label}</option>)}
      </select>
    </Field>
  );
  return (
    <div style={{ display: "grid", gap: 8, marginBlockEnd: 14 }}>
      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(190px, 1fr))", gap: 12 }}>
        {shown("type") ? select("type", text.type, options.types.map((row) => ({ value: String(row.id), label: localName(row, locale) }))) : null}
        {shown("employee") ? (
          <Field label={text.employee}>
            <input className={kit.input} value={value.employee ?? ""} onChange={put("employee")} placeholder={text.employeeHint} />
          </Field>
        ) : null}
        {shown("role") ? select("role", text.role, options.roles.map((row) => ({ value: row.value, label: content.roles[row.value] }))) : null}
        {shown("unit") ? (
          <Field label={text.unit}>
            <UnitSelect units={options.units} locale={locale} value={value.unit ?? ""} onChange={(unit) => onChange({ ...value, unit })}
              placeholder={content.unitSearch} emptyLabel={content.noMatch} clearLabel={content.remove} />
          </Field>
        ) : null}
        {shown("organizing_unit") ? (
          <Field label={text.organizing_unit}>
            <UnitSelect units={options.units} locale={locale} value={value.organizing_unit ?? ""}
              onChange={(unit) => onChange({ ...value, organizing_unit: unit })}
              placeholder={content.unitSearch} emptyLabel={content.noMatch} clearLabel={content.remove} />
          </Field>
        ) : null}
        {shown("year") ? select("year", text.year, Array.from({ length: 15 }, (_, index) => String(thisYear - index)).map((year) => ({ value: year, label: year }))) : null}
        {shown("month") ? select("month", text.month, content.months.map((name, index) => ({ value: String(index + 1), label: name }))) : null}
        {shown("from") ? <Field label={text.from}><input type="date" className={kit.input} value={value.from ?? ""} onChange={put("from")} /></Field> : null}
        {shown("to") ? <Field label={text.to}><input type="date" className={kit.input} value={value.to ?? ""} onChange={put("to")} /></Field> : null}
        {shown("state") ? select("state", text.state, [{ value: "ACTIVE", label: content.state.ACTIVE }, { value: "CANCELLED", label: content.state.CANCELLED }]) : null}
      </div>
      <div className={kit.toolbar} style={{ marginBlock: 0 }}>
        {shown("no_attachment") ? (
          <label className={kit.hint} style={{ display: "inline-flex", gap: 6, alignItems: "center" }}>
            <input type="checkbox" checked={value.no_attachment === "true"} onChange={(event) => onChange({ ...value, no_attachment: event.target.checked ? "true" : "" })} />
            {text.noAttachment}
          </label>
        ) : null}
        {value.unit ? (
          <label className={kit.hint} style={{ display: "inline-flex", gap: 6, alignItems: "center" }}>
            <input type="checkbox" checked={value.subunits !== "false"} onChange={(event) => onChange({ ...value, subunits: event.target.checked ? "" : "false" })} />
            {text.subunits}
          </label>
        ) : null}
        <span className={kit.spacer} />
        <button type="button" className={kit.ghost} onClick={() => onChange({})}>{text.clear}</button>
      </div>
      <small className={kit.hint}>{text.dateNote}</small>
    </div>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className={kit.field} role="group" aria-label={label}>
      <span className={kit.label}>{label}</span>
      {children}
    </div>
  );
}

export type Bar = { key: string; label: string; count: number; extra?: string };

export function Bars({ title, rows, limit = 12 }: { title: string; rows: Bar[]; limit?: number }) {
  const top = Math.max(1, ...rows.map((row) => row.count));
  return (
    <Section icon={BarChart3} title={title}>
      <ul className={kit.rows}>
        {rows.slice(0, limit).map((row) => (
          <li key={row.key} style={{ display: "grid", gap: 4 }}>
            <span style={{ display: "flex", justifyContent: "space-between", gap: 8, fontSize: "0.9rem" }}>
              <span>{row.label}</span>
              <span><strong>{row.count}</strong>{row.extra ? <small className={kit.hint}> · {row.extra}</small> : null}</span>
            </span>
            <span style={{ height: 8, borderRadius: 999, background: "var(--border)", overflow: "hidden" }}>
              <span style={{ display: "block", height: "100%", width: `${(row.count / top) * 100}%`, background: "var(--primary)", borderRadius: 999 }} />
            </span>
          </li>
        ))}
      </ul>
    </Section>
  );
}

export function fill(template: string, n: number | string) {
  return template.replace("{n}", String(n));
}

// المحتوى يدخل بحركة ناعمة عند كل انتقال بين الأقسام (المفتاح هو المسار).
function Stage({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  return <div key={pathname} className={frame.stage}>{children}</div>;
}
