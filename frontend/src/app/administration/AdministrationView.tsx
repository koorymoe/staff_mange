"use client";

import { Building2, ChevronLeft } from "lucide-react";
import Link from "next/link";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import styles from "./administration.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import cardsStyle from "./hr/hr-cards.module.css";
import { areasFor } from "./areas";
import { SYSTEM_GROUPS, SYSTEM_TABLES_TEXT as tablesText } from "./systemTables";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };


export default function AdministrationView({ locale, dictionary }: Props) {
  const { administration: content, home } = dictionary;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => {
        const cards = areasFor(permissions, user.is_superuser === true);
        return (
          <div className={shell.systemPage}>
            <nav aria-label={content.breadcrumb}>
              <ol className={shell.breadcrumb}>
                <li><Link href="/">{home.nav.home}</Link></li>
                <li aria-current="page">{content.title}</li>
              </ol>
            </nav>

            <PageBanner title={content.title} subtitle={content.description} icon={Building2} />

            <ul className={`${styles.grid} ${cardsStyle.grid}`}>
              {cards.map(({ key, icon: Icon, href }, index) => {
                const body = (
                  <>
                    <span className={styles.top}>
                      <span className={styles.icon} aria-hidden><Icon size={22} strokeWidth={1.7} /></span>
                      {href ? null : <span className={shell.soon}>{home.soon}</span>}
                    </span>
                    <span className={styles.text}>
                      <span className={styles.title}>{content.cards[key].title}</span>
                      <span className={styles.note}>{content.cards[key].note}</span>
                    </span>
                    <span className={styles.footer}>
                      {href ? content.open : home.notAvailable}
                      {href ? <ChevronLeft className={`${styles.go} ${shell.flip}`} size={16} aria-hidden /> : null}
                    </span>
                  </>
                );
                return (
                  <li key={key} style={{ "--i": index } as React.CSSProperties}>
                    {href ? (
                      <Link href={href} className={`${styles.card} ${cardsStyle.card}`}>{body}</Link>
                    ) : (
                      <span className={`${styles.card} ${cardsStyle.card}`} aria-disabled="true" title={home.notAvailable}>{body}</span>
                    )}
                  </li>
                );
              })}
            </ul>

            {user.is_superuser === true ? (
              <section className={styles.tables} aria-labelledby="system-tables-title">
                <header className={styles.tablesHead}>
                  <h2 id="system-tables-title">{tablesText.title[locale]}</h2>
                  <p>{tablesText.note[locale]}</p>
                </header>
                <div className={styles.groups}>
                  {SYSTEM_GROUPS.map(({ label, icon: Icon, tables }) => (
                    <article key={label.en} className={styles.group}>
                      <h3 className={styles.groupTitle}>
                        <span className={styles.groupIcon} aria-hidden><Icon size={18} strokeWidth={1.8} /></span>
                        {label[locale]}
                      </h3>
                      <ul className={styles.rows}>
                        {tables.map((table, index) => (
                          <li key={table.label.en}>
                            {table.href ? (
                              <Link href={table.href} className={`${styles.row} ${index === 0 && label.en === "Users and access" ? styles.rowMain : ""}`}>
                                <span className={styles.rowText}>
                                  <span className={styles.rowLabel}>{table.label[locale]}</span>
                                  <span className={styles.rowHint}>{table.hint[locale]}</span>
                                </span>
                                <ChevronLeft className={shell.flip} size={16} aria-hidden />
                              </Link>
                            ) : (
                              <span className={`${styles.row} ${styles.rowOff}`} aria-disabled="true">
                                <span className={styles.rowText}>
                                  <span className={styles.rowLabel}>{table.label[locale]}</span>
                                  <span className={styles.rowHint}>{table.hint[locale]}</span>
                                </span>
                                <span className={styles.badge}>{tablesText.missing[locale]}</span>
                              </span>
                            )}
                          </li>
                        ))}
                      </ul>
                    </article>
                  ))}
                </div>
                <p className={styles.footNote}>{tablesText.djangoNote[locale]}</p>
              </section>
            ) : null}
          </div>
        );
      }}
    </AppShell>
  );
}
