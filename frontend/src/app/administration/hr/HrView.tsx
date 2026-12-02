"use client";

import { Building2, ChevronLeft, type LucideIcon } from "lucide-react";
import Link from "next/link";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import styles from "../administration.module.css";
import { PageBanner } from "../../profile/DocumentsHome";
import cards from "./hr-cards.module.css";
import { HR_PATH, HR_SECTIONS, hrSectionsFor, READY_SECTIONS, SECTION_LINKS, type HrSectionKey } from "./sections";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration">; section?: HrSectionKey };

// --- صفحة الموارد البشرية، أو قسم واحد منها؛ الأقسام نفسها في القائمة الجانبية ---

export default function HrView({ locale, dictionary, section }: Props) {
  const { administration, home } = dictionary;
  const content = home.hr;
  const current = section ? HR_SECTIONS.find((row) => row.key === section) : undefined;
  const Icon: LucideIcon = current?.icon ?? Building2;
  const title = section ? content.sections[section].title : content.title;
  const note = section ? content.sections[section].note : content.description;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              {section ? <li><Link href={HR_PATH}>{content.title}</Link></li> : null}
              <li aria-current="page">{title}</li>
            </ol>
          </nav>

          <PageBanner key={section ?? "hr"} title={title} subtitle={note} icon={Icon} />

          {section ? (
            <section key={`body-${section}`} className={styles.placeholder}>
              <span className={styles.placeholderIcon} aria-hidden><Icon size={30} strokeWidth={1.5} /></span>
              <strong>{content.building}</strong>
              <p>{content.buildingNote}</p>
              <span className={shell.soon}>{home.soon}</span>
            </section>
          ) : (
            <ul className={`${styles.grid} ${cards.grid}`}>
              {hrSectionsFor(permissions, user.is_superuser === true).map(({ key, icon: CardIcon }, index) => (
                <li key={key} style={{ "--i": index } as React.CSSProperties}>
                  <Link href={SECTION_LINKS[key] ?? `${HR_PATH}/${key}`} className={`${styles.card} ${cards.card}`} data-ready={READY_SECTIONS.includes(key) || !!SECTION_LINKS[key] || undefined}>
                    <span className={styles.top}>
                      <span className={styles.icon} aria-hidden><CardIcon size={22} strokeWidth={1.7} /></span>
                      {READY_SECTIONS.includes(key) || SECTION_LINKS[key] ? null : <span className={shell.soon}>{home.soon}</span>}
                    </span>
                    <span className={styles.text}>
                      <span className={styles.title}>{content.sections[key].title}</span>
                      <span className={styles.note}>{content.sections[key].note}</span>
                    </span>
                    <span className={styles.footer}>
                      {administration.open}
                      <ChevronLeft className={`${styles.go} ${shell.flip}`} size={16} aria-hidden />
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </AppShell>
  );
}
