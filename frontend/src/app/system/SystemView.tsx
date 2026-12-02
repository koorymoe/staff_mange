"use client";

import {
  Activity,
  Award,
  BookUser,
  Briefcase,
  Building2,
  ChevronLeft,
  Contact,
  FileText,
  Landmark,
  ListChecks,
  Mail,
  MapPinned,
  Network,
  ShieldCheck,
  UserCog,
  UsersRound,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { LOOKUP_KINDS, type LookupKind } from "@/lib/reference-data";
import { canSeeSystem } from "@/lib/system-sections";
import styles from "../home.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import sys from "./system.module.css";
import admin from "../administration/administration.module.css";
import cards from "../administration/hr/hr-cards.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import ServiceStatus from "../home/ServiceStatus";

const icons: Record<LookupKind, LucideIcon> = {
  "user-types": UserCog,
  organisations: Building2,
  "unit-types": Network,
  "position-kinds": Briefcase,
  "membership-types": UsersRound,
  "document-types": FileText,
  "contact-method-types": Contact,
  "correspondence-types": Mail,
  "institution-types": Landmark,
  "institution-leadership-positions": BookUser,
  "commendation-kinds": Award,
  "commendation-issuers": Landmark,
};

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "system" | "referenceData"> };

// نفس بطاقات صفحة الإدارة الأولى.
function Tile({ href, icon: Icon, title, text, action, index = 0 }: { href: string; icon: LucideIcon; title: string; text: string; action: string; index?: number }) {
  return (
    <li style={{ "--i": index } as React.CSSProperties}>
      <Link href={href} className={`${admin.card} ${cards.card}`}>
        <span className={admin.top}>
          <span className={admin.icon} aria-hidden><Icon size={22} strokeWidth={1.7} /></span>
        </span>
        <span className={admin.text}>
          <span className={admin.title}>{title}</span>
          <span className={admin.note}>{text}</span>
        </span>
        <span className={admin.footer}>
          {action}
          <ChevronLeft className={`${admin.go} ${styles.flip}`} size={16} aria-hidden />
        </span>
      </Link>
    </li>
  );
}

function Section({ id, title, text, icon: Icon, children }: { id: string; title: string; text?: string; icon: LucideIcon; children: React.ReactNode }) {
  return (
    <section className={sys.section} aria-labelledby={id}>
      <header className={sys.head}>
        <span className={sys.headIcon} aria-hidden><Icon size={18} /></span>
        <div>
          <h2 id={id}>{title}</h2>
          {text ? <p>{text}</p> : null}
        </div>
      </header>
      {children}
    </section>
  );
}

export default function SystemView({ locale, dictionary }: Props) {
  const { system: content, referenceData, home } = dictionary;

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={styles.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={styles.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>

          <PageBanner title={content.title} subtitle={content.description} icon={UserCog} />

          {canSeeSystem(permissions, user.is_superuser === true) ? (
            <>
              <Section id="lookups-title" title={content.lookupsTitle} text={content.lookupsText} icon={ListChecks}>
                <ul className={`${admin.grid} ${cards.grid}`}>
                  {LOOKUP_KINDS.map((kind, index) => (
                    <Tile key={kind} index={index} href={`/system/reference-data?kind=${kind}`} icon={icons[kind]} title={referenceData.kinds[kind]}
                      text={referenceData.kindHelp[kind]} action={content.manage} />
                  ))}
                </ul>
              </Section>

              <Section id="geo-title" title={content.geo.title} text={content.geo.cardText} icon={MapPinned}>
                <ul className={`${admin.grid} ${cards.grid}`}>
                  <Tile href="/system/institutions" index={0} icon={Landmark} title={content.institutions.title} text={content.institutions.description} action={content.manage} />
                  <Tile href="/system/geo" index={1} icon={MapPinned} title={content.geo.title} text={content.geo.description} action={content.manage} />
                </ul>
              </Section>

              <Section id="status-title" title={content.statusTitle} icon={Activity}>
                <ServiceStatus content={home.serviceStatus} locale={locale} />
              </Section>
            </>
          ) : (
            <div className={`${styles.panel} ${styles.denied}`} role="alert">
              <ShieldCheck size={28} strokeWidth={1.6} aria-hidden />
              <p>{content.denied}</p>
              <Link href="/" className={styles.secondaryButton}>
                {content.back}
              </Link>
            </div>
          )}
        </div>
      )}
    </AppShell>
  );
}
