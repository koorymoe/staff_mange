"use client";

import { BriefcaseBusiness, CalendarDays, Download, FileClock, FolderCog, Info, Link2, MapPin, UserRound, VenusAndMars, type LucideIcon } from "lucide-react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { fullName, type PersonalRecord } from "@/lib/hr";
import styles from "./overview.module.css";

// --- أول صفحة بالملف: المعلومات الأساسية، والروابط السريعة. ما يتكرر بالتبويبات الثانية ---

type Row = { icon: LucideIcon; label: string; value: string; tone?: "ok" };

export default function OverviewTop({ locale, record, gender, types, onGo, onPrint, showDocuments }: {
  locale: Locale; record: PersonalRecord | null; gender: string;
  types: Dictionary["home"]["hr"]["record"]["employment"]["types"];
  onGo: (tab: "personal" | "documents") => void; onPrint: () => void; showDocuments: boolean;
}) {
  const ar = locale === "ar";
  const place = record?.birth_governorate ? (ar ? record.birth_governorate.name_ar : record.birth_governorate.name_en || record.birth_governorate.name_ar) : "";
  const person: Row[] = [
    { icon: UserRound, label: ar ? "الاسم الكامل" : "Full name", value: fullName(record, locale) },
    { icon: VenusAndMars, label: ar ? "الجنس" : "Gender", value: gender },
    { icon: CalendarDays, label: ar ? "تاريخ الولادة" : "Birth date", value: record?.birth_date ?? "" },
    { icon: MapPin, label: ar ? "محل الولادة" : "Birth place", value: place },
  ];
  const work: Row[] = [
    { icon: BriefcaseBusiness, label: ar ? "الوظيفة الحالية" : "Current job", value: record?.job_title ?? "" },
    { icon: CalendarDays, label: ar ? "تاريخ التعيين" : "Appointment date", value: record?.appointment_date ?? "" },
    { icon: UserRound, label: ar ? "نوع التعيين" : "Employment type", tone: "ok",
      value: record?.employment_type ? types[record.employment_type as keyof typeof types] ?? "" : "" },
  ];
  const links: { icon: LucideIcon; label: string; onClick: () => void }[] = [
    ...(showDocuments ? [{ icon: FolderCog, label: ar ? "إدارة الوثائق" : "Manage documents", onClick: () => onGo("documents") }] : []),
    { icon: FileClock, label: ar ? "طلب تحديث بيانات" : "Request a data update", onClick: () => onGo("personal") },
    { icon: Download, label: ar ? "تصدير الملف" : "Export file", onClick: onPrint },
  ];

  return (
    <div className={styles.top}>
      <div className={styles.column}>
      <section className={styles.basic}>
        <h3><Info size={20} aria-hidden /> {ar ? "المعلومات الأساسية" : "Basic information"}</h3>
        <div className={styles.columns}>
          {[person, work].map((rows, index) => (
            <dl key={index} className={styles.rows}>
              {rows.map(({ icon: Icon, label, value, tone }) => (
                <div key={label}>
                  <dt><Icon size={18} aria-hidden /> {label}</dt>
                  <dd>{value ? (tone ? <span className={styles.ok}>{value}</span> : value) : "—"}</dd>
                </div>
              ))}
            </dl>
          ))}
        </div>
      </section>

      {/* النبذة والملاحظات لا تظهر حتى يُبنى حفظها في الخادم: الموظف لا يرى ما لا يعمل */}
      </div>

      <div className={styles.column}>
      <section className={styles.links}>
        <h3><Link2 size={20} aria-hidden /> {ar ? "روابط سريعة" : "Quick links"}</h3>
        <div className={styles.linkGrid}>
          {links.map(({ icon: Icon, label, onClick }) => (
            <button key={label} type="button" onClick={onClick}><Icon size={22} aria-hidden /> {label}</button>
          ))}
        </div>
      </section>
      </div>
    </div>
  );
}
