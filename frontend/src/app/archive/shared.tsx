"use client";

import { Archive, LoaderCircle, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { Paginated } from "@/lib/api";
import { archiveApi, archiveMessage, type CategoryRow, type LetterType, type Level, type LetterState, type LevelRow, type Options, type Party } from "@/lib/archive";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import frame from "../administration/hr/activities/frame.module.css";
import styles from "./archive.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import { kit } from "@/components/admin/Kit";
import { archiveSectionFromPath, archiveSectionsFor } from "./sections";

export type Content = Dictionary["archive"];
export type ArchiveDictionary = ShellDictionary & Pick<Dictionary, "archive"> & Partial<Pick<Dictionary, "geoMap">>;
export type PageProps = { locale: Locale; dictionary: ArchiveDictionary };

// --- إطار الصفحة ---

export function ArchiveFrame({ locale, dictionary, trail, title, description, actions, open, icon = Archive, children }: PageProps & {
  icon?: LucideIcon;
  /** open: الصفحة متاحة لمن لا يملك رموز الأرشيف (أطراف الإحالة)، والخادم يقرر ما يظهر. */
  open?: boolean;
  trail?: { href: string; label: string }[];
  title: string;
  description?: string;
  actions?: ReactNode;
  children: (options: Options) => ReactNode;
}) {
  const { archive: content, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              {(trail ?? []).map((step) => <li key={step.href}><Link href={step.href}>{step.label}</Link></li>)}
              <li aria-current="page">{title}</li>
            </ol>
          </nav>
          <div className={styles.headerRow}>
            <PageBanner title={title} subtitle={description ?? ""} icon={icon} />
            {actions}
          </div>
          <div className={kit.themed}><OptionsGate content={content} open={open}>{children}</OptionsGate></div>
        </div>
      )}
    </AppShell>
  );
}

function OptionsGate({ content, open, children }: { content: Content; open?: boolean; children: (options: Options) => ReactNode }) {
  const [state, setState] = useState<{ status: "loading" } | { status: "error"; message: string } | { status: "ready"; options: Options }>({ status: "loading" });

  useEffect(() => {
    void archiveApi.options().then((result) => {
      setState(result.ok ? { status: "ready", options: result.data } : { status: "error", message: archiveMessage(result.error, content.errors) });
    });
  }, [content]);

  if (state.status === "loading") return <Loading content={content} />;
  if (state.status === "error") return <p className={forms.error} role="alert">{state.message}</p>;
  if (!state.options.codes.length && !open) return <p className={forms.empty}>{content.noAccess}</p>;
  return (
    <>
      <SectionTabs content={content} codes={state.options.codes} />
      <div key={"stage"} className={frame.stage}>{children(state.options)}</div>
    </>
  );
}

function SectionTabs({ content, codes }: { content: Content; codes: string[] }) {
  const pathname = usePathname();
  const current = archiveSectionFromPath(pathname);
  const tabs = archiveSectionsFor(codes);
  const index = Math.max(0, tabs.findIndex((tab) => tab.key === current));
  const style = { "--count": tabs.length, "--index": index, "--dir": -1, width: "100%" } as CSSProperties;
  return (
    <nav className={frame.tabs} style={style} aria-label={content.title}>
      <span className={frame.indicator} aria-hidden />
      {tabs.map(({ key, icon: Icon, href }, position) => (
        <Link key={key} href={href} prefetch className={frame.tab} aria-current={position === index ? "page" : undefined} title={content.sections[key]}>
          <Icon size={17} aria-hidden />
          <span>{content.sections[key]}</span>
        </Link>
      ))}
    </nav>
  );
}

// --- عناصر صغيرة ---

export function Loading({ content }: { content: Content }) {
  return <p className={forms.hint} role="status"><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p>;
}

export function StateChip({ state, content }: { state: LetterState; content: Content }) {
  return <span className={styles.chip} data-tone={state}>{content.state[state]}</span>;
}

export function LevelChip({ level }: { level: Level }) {
  return <span className={styles.chip} data-rank={level.rank}>{level.name}</span>;
}

export function useDates(locale: Locale) {
  const tag = locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB";
  const day = new Intl.DateTimeFormat(tag, { dateStyle: "medium" });
  const moment = new Intl.DateTimeFormat(tag, { dateStyle: "medium", timeStyle: "short" });
  return {
    day: (value: string | null) => (value ? day.format(new Date(`${value.slice(0, 10)}T00:00:00`)) : "—"),
    moment: (value: string | null) => (value ? moment.format(new Date(value)) : "—"),
  };
}

export function fill(template: string, values: Record<string, string | number>) {
  return template.replace(/\{(\w+)\}/g, (_, key: string) => String(values[key] ?? ""));
}

export function Pager<T>({ page, data, onPage }: { page: number; data: Paginated<T>; onPage: (page: number) => void }) {
  if (!data.next && !data.previous) return null;
  return (
    <div className={styles.pager}>
      <button type="button" className={forms.linkButton} disabled={!data.previous} onClick={() => onPage(page - 1)}>‹</button>
      <span>{page} / {Math.max(1, Math.ceil(data.count / 20))}</span>
      <button type="button" className={forms.linkButton} disabled={!data.next} onClick={() => onPage(page + 1)}>›</button>
    </div>
  );
}

// --- نافذة التأكيد ---

export function Dialog({ open, title, onClose, children, wide }: { open: boolean; title: string; onClose: () => void; children: ReactNode; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog ref={ref} className={styles.dialog} data-wide={wide || undefined} onClose={onClose} aria-labelledby="archive-dialog-title">
      {open ? (
        <div className={styles.dialogBody}>
          <h2 id="archive-dialog-title" className={styles.dialogTitle}>{title}</h2>
          {children}
        </div>
      ) : null}
    </dialog>
  );
}

// --- القوائم المستخدمة في النماذج ---

export type Lookups = { parties: Party[]; types: LetterType[]; categories: CategoryRow[]; levels: LevelRow[] };

export function useLookups() {
  const [lookups, setLookups] = useState<Lookups>({ parties: [], types: [], categories: [], levels: [] });

  useEffect(() => {
    void Promise.all([
      archiveApi.catalog("parties"),
      archiveApi.catalog("letter-types"),
      archiveApi.catalog("categories"),
      archiveApi.catalog("confidentiality"),
    ]).then(([parties, types, categories, levels]) => {
      setLookups({
        parties: parties.ok ? parties.data : [],
        types: types.ok ? types.data : [],
        categories: categories.ok ? categories.data : [],
        levels: levels.ok ? [...levels.data].sort((a, b) => a.rank - b.rank) : [],
      });
    });
  }, []);

  return lookups;
}

export function rowName(row: { name_ar: string; name_en: string }, locale: Locale) {
  return (locale === "ar" ? row.name_ar || row.name_en : row.name_en || row.name_ar) || "—";
}
