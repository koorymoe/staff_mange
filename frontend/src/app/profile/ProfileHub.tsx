"use client";

import {
  Award, BriefcaseBusiness, Info, CalendarDays, ChevronLeft, FolderOpen, LoaderCircle, Trophy, Network, type LucideIcon,
} from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import folderArt from "../../../public/profile/folder.webp";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { hrApi, type ProfileSummary } from "@/lib/hr";
import styles from "./hub.module.css";

// --- الملف الوظيفي الموحّد: كل ما يخص الموظف في صفحة واحدة، وكل بطاقة تفتح تفاصيلها ---

type Tab = "personal" | "documents" | "education";

const T = {
  ar: {
    completeness: "اكتمال الملف الوظيفي", missing: "ينقص", complete: "الملف مكتمل",
    docs: "الوثائق", docsLine: "{done} من {total} مكتملة", update: "{n} تحتاج تحديثاً", lastUpdate: "آخر تحديث",
    positions: "المناصب الحالية", noPositions: "لا منصب حالياً", acting: "بالوكالة", regular: "بالأصالة", since: "منذ",
    units: "الوحدات", noUnits: "غير منتمٍ لوحدة بعد", primary: "أساسي",
    leaves: "الإجازات", approved: "معتمدة هذا العام", pending: "قيد الموافقة", onLeave: "في إجازة اليوم",
    thanks: "الشكر والتقدير", activities: "الأنشطة والإنجازات", none: "لا شيء بعد",
    open: "فتح", personal: "المعلومات الشخصية", education: "التعليم",
  },
  en: {
    completeness: "Record completeness", missing: "Missing", complete: "Record complete",
    docs: "Documents", docsLine: "{done} of {total} complete", update: "{n} need updating", lastUpdate: "Last update",
    positions: "Current positions", noPositions: "No position now", acting: "Acting", regular: "Regular", since: "since",
    units: "Units", noUnits: "Not a member of a unit yet", primary: "primary",
    leaves: "Leaves", approved: "approved this year", pending: "pending", onLeave: "On leave today",
    thanks: "Commendations", activities: "Activities and achievements", none: "Nothing yet",
    open: "Open", personal: "Personal information", education: "Education",
  },
};

function Card({ icon: Icon, title, children, action, tone, slot }: {
  icon: LucideIcon; slot?: string; title: string; children: React.ReactNode; action?: React.ReactNode; tone?: string;
}) {
  return (
    <article className={styles.card} data-tone={tone} data-slot={slot}>
      <header>
        <span className={styles.icon} aria-hidden><Icon size={18} /></span>
        <h3>{title}</h3>
        {action}
      </header>
      <div className={styles.cardBody}>{children}</div>
    </article>
  );
}

export default function ProfileHub({ locale, onGo }: { locale: Locale; onGo: (tab: Tab) => void }) {
  const text = T[locale];
  const [data, setData] = useState<ProfileSummary | null | "error">(null);
  const date = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });

  useEffect(() => {
    let live = true;
    void hrApi.summary("me").then((result) => { if (live) setData(result.ok ? result.data : "error"); });
    return () => { live = false; };
  }, []);

  if (data === null) return <LoaderCircle size={20} className={styles.spin} aria-hidden />;
  if (data === "error") return null;
  const go = (tab: Tab) => (
    <button type="button" className={styles.chev} aria-label={text.open} onClick={() => onGo(tab)}><ChevronLeft size={16} aria-hidden /></button>
  );

  return (
    <div className={styles.hub}>
      <section className={styles.hero}>
        <div className={styles.ring} style={{ "--p": `${data.completeness.percent}%` } as React.CSSProperties} aria-hidden>
          <span>{data.completeness.percent}%</span>
        </div>
        <div className={styles.heroText}>
          <h2>
            {data.completeness.percent === 100 ? text.complete : text.completeness}
            {data.completeness.missing.length ? <span className={styles.missingPill}><Info size={14} aria-hidden /> {text.missing} {data.completeness.missing.length} {locale === "ar" ? "عنصر" : "items"}</span> : null}
          </h2>
          {data.completeness.missing.length ? <MissingList items={data.completeness.missing} locale={locale} /> : null}
        </div>
        <span className={styles.heroArt} aria-hidden>
          <Image src={folderArt} alt="" sizes="330px" className={styles.artImg} />
        </span>
      </section>

      <div className={styles.grid}>
        {data.documents ? (
        <Card slot="docs" icon={FolderOpen} title={text.docs} action={go("documents")} tone={data.documents.needs_update ? "warn" : undefined}>
          <strong className={styles.big}>{data.documents.done}<small>/{data.documents.total}</small></strong>
          <span>{text.docsLine.replace("{done}", String(data.documents.done)).replace("{total}", String(data.documents.total))}</span>
          {data.documents.needs_update ? <span className={styles.warn}>{text.update.replace("{n}", String(data.documents.needs_update))}</span> : null}
          {data.documents.last_updated ? <span className={styles.muted}>{text.lastUpdate}: {date.format(new Date(data.documents.last_updated))}</span> : null}
        </Card>
        ) : null}

        <Card slot="positions" icon={BriefcaseBusiness} title={text.positions} action={<span className={styles.chev} aria-hidden><ChevronLeft size={16} /></span>}>
          {data.positions.length ? (
            <ul className={styles.list}>
              {data.positions.map((row, index) => (
                <li key={index}><strong>{row.position}</strong><span>{row.unit} · {row.type === "ACTING" ? text.acting : text.regular} · {text.since} {date.format(new Date(row.since))}</span></li>
              ))}
            </ul>
          ) : <span className={styles.muted}>{text.noPositions}</span>}
        </Card>

        <Card slot="units" icon={Network} title={text.units} action={<span className={styles.chev} aria-hidden><ChevronLeft size={16} /></span>}>
          {data.memberships.length ? (
            <ul className={styles.list}>
              {data.memberships.map((row, index) => (
                <li key={index}><strong>{row.unit}</strong><span>{row.type}{row.primary ? ` · ${text.primary}` : ""} · {text.since} {date.format(new Date(row.since))}</span></li>
              ))}
            </ul>
          ) : <span className={styles.muted}>{text.noUnits}</span>}
        </Card>

        {data.leaves ? (
          <Card slot="last" icon={CalendarDays} title={text.leaves} action={<Link href="/leaves" className={styles.chev} aria-label={text.open}><ChevronLeft size={16} aria-hidden /></Link>}>
            <div className={styles.pair}>
              <span><strong className={styles.big}>{data.leaves.approved_this_year}</strong>{text.approved}</span>
              <span><strong className={styles.big}>{data.leaves.pending}</strong>{text.pending}</span>
            </div>
            {data.leaves.on_leave_today ? <span className={styles.badge}>{text.onLeave}</span> : null}
          </Card>
        ) : null}

        <Card icon={Award} title={text.thanks} action={<span className={styles.chev} aria-hidden><ChevronLeft size={16} /></span>}>
          <strong className={styles.big}>{data.commendations.total}</strong>
          {data.commendations.latest.length ? (
            <ul className={styles.list}>{data.commendations.latest.map((row, index) => <li key={index}><span>{row.title}</span></li>)}</ul>
          ) : <span className={styles.muted}>{text.none}</span>}
        </Card>

        <Card slot="activities" icon={Trophy} title={text.activities} action={<span className={styles.chev} aria-hidden><ChevronLeft size={16} /></span>}>
          <strong className={styles.big}>{data.activities.total}</strong>
          {data.activities.latest.length ? (
            <ul className={styles.list}>{data.activities.latest.map((row, index) => <li key={index}><span>{row.title} · {date.format(new Date(row.date))}</span></li>)}</ul>
          ) : <span className={styles.muted}>{text.none}</span>}
        </Card>
      </div>
    </div>
  );
}

// --- النواقص: عدد واضح، وقائمة مرتبة تُطوى بعد أول ستة ---

function MissingList({ items, locale }: { items: { key: string; label: string }[]; locale: "ar" | "en" }) {
  const [all, setAll] = useState(false);
  const shown = all ? items : items.slice(0, 6);
  return (
    <div className={styles.missingBox}>
      <ul className={styles.missingList}>
        {shown.map((row) => <li key={row.key}>{row.label}</li>)}
      </ul>
      {items.length > 6 ? (
        <button type="button" className={styles.moreLink} onClick={() => setAll((value) => !value)}>
          {all ? (locale === "ar" ? "عرض أقل" : "Show less") : (locale === "ar" ? `عرض الكل (${items.length})` : `Show all (${items.length})`)}
          <ChevronLeft size={14} aria-hidden />
        </button>
      ) : null}
    </div>
  );
}
