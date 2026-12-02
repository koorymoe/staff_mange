"use client";

import { Award, BarChart3, Check, ChevronDown, FileText, Star } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { kit } from "@/components/admin/Kit";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import { PageBanner } from "../../../profile/DocumentsHome";
import { HR_PATH } from "../sections";

export type Content = Dictionary["commendations"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "commendations" | "administration"> };

export function ThanksFrame({ locale, dictionary, crumb, children }: PageProps & { crumb?: string; children: ReactNode }) {
  const { commendations: content, home, administration } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li>
                <Link href="/administration">{administration.title}</Link>
              </li>
              <li>
                <Link href={HR_PATH}>{content.hr}</Link>
              </li>
              {crumb ? (
                <>
                  <li>
                    <Link href={`${HR_PATH}/thanks`}>{content.title}</Link>
                  </li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : (
                <li aria-current="page">{content.title}</li>
              )}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Star} />
          <div className={kit.themed}>
            <Tabs content={content} />
            {children}
          </div>
        </div>
      )}
    </AppShell>
  );
}

// تبويبات الكارت: الكتب، وسجل التكريمات لكل موظف، والتقارير.
function Tabs({ content }: { content: Content }) {
  const pathname = usePathname();
  const base = `${HR_PATH}/thanks`;
  const tabs = [
    { href: base, icon: FileText, label: content.tabs.letters, active: pathname === base || /\/thanks\/\d+$/.test(pathname) },
    { href: `${base}/people`, icon: Award, label: content.tabs.people, active: pathname.startsWith(`${base}/people`) },
    { href: `${base}/reports`, icon: BarChart3, label: content.tabs.reports, active: pathname.startsWith(`${base}/reports`) },
  ];
  return (
    <nav className={kit.chips} style={{ marginBlockEnd: 16 }} aria-label={content.title}>
      {tabs.map((tab) => (
        <Link key={tab.href} href={tab.href} className={kit.chip} aria-pressed={tab.active} aria-current={tab.active ? "page" : undefined}
          style={{ textDecoration: "none" }}>
          <tab.icon size={16} aria-hidden /> {tab.label}
        </Link>
      ))}
    </nav>
  );
}

// قائمة منسدلة بألوان النظام (بدل قائمة المتصفح الزرقاء): تنسدل بنعومة، وتُغلق بالضغط خارجها أو Esc
export function SoftSelect({ label, value, options, onChange }: {
  label: string; value: string; options: { value: string; label: string }[]; onChange: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (event: MouseEvent) => { if (!box.current?.contains(event.target as Node)) setOpen(false); };
    const esc = (event: KeyboardEvent) => { if (event.key === "Escape") setOpen(false); };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", esc);
    return () => { document.removeEventListener("mousedown", close); document.removeEventListener("keydown", esc); };
  }, [open]);
  const current = options.find((option) => option.value === value) ?? options[0];
  return (
    <div className={kit.field} style={{ minWidth: 170 }} ref={box}>
      <span className={kit.label}>{label}</span>
      <div className={kit.softSelect} data-open={open || undefined}>
        <button type="button" className={kit.softTrigger} aria-haspopup="listbox" aria-expanded={open} onClick={() => setOpen(!open)}>
          <span>{current?.label}</span><ChevronDown size={16} aria-hidden />
        </button>
        <ul className={kit.softMenu} role="listbox" aria-label={label}>
          {options.map((option) => (
            <li key={option.value} role="option" aria-selected={option.value === value}
              onClick={() => { onChange(option.value); setOpen(false); }}>
              {option.label}{option.value === value ? <Check size={14} aria-hidden /> : null}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
