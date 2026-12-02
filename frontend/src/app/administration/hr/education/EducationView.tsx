"use client";

import Link from "next/link";
import { MapPinned, School } from "lucide-react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ShellDictionary } from "../../../home/AppShell";
import { HR_PATH } from "../sections";
import StaffSection from "../StaffSection";
import AcademicCard from "./AcademicCard";
import styles from "./academic.module.css";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration" | "geoMap"> };

export default function EducationView({ locale, dictionary }: Props) {
  const { home } = dictionary;
  return (
    <StaffSection locale={locale} dictionary={dictionary} title={home.hr.sections.education.title} description={home.hr.edu.description} icon={School}>
      {(person) => (
        <>
          <EducationMap locale={locale} />
          <AcademicCard key={person.id} userId={person.id} locale={locale} content={home.hr.edu} loading={home.loading} />
        </>
      )}
    </StaffSection>
  );
}

// --- خريطة الجامعات: من أين تخرّج كادرنا (نفس الخريطة التفاعلية بباقي الصفحات) ---

function EducationMap({ locale }: { locale: Locale }) {
  // الخريطة صفحة كاملة (مثل خريطة الملف الشخصي) بدل نافذة منبثقة.
  const title = locale === "ar" ? "خريطة الجامعات وشهادات الكادر" : "Universities and staff degrees map";
  return (
    <div className={styles.mapBar}>
      <Link href={`${HR_PATH}/education/map`} className={styles.mapPill}>
        <MapPinned size={16} aria-hidden /> {title}
      </Link>
    </div>
  );
}
