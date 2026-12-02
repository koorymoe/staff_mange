"use client";

import Link from "next/link";
import GeoStatsMap from "@/components/GeoStatsMap";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import AppShell, { type ShellDictionary } from "../../../../home/AppShell";
import shell from "../../../../home.module.css";
import { HR_PATH } from "../../sections";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "geoMap"> };

/** خريطة الجامعات وشهادات الكادر في صفحة كاملة، بنفس شكل خريطة الملف الشخصي. */
export default function EducationMapView({ locale, dictionary }: Props) {
  const { home } = dictionary;
  const title = locale === "ar" ? "خريطة الجامعات وشهادات الكادر" : "Universities and staff degrees map";
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={title}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href={`${HR_PATH}/education`}>{home.hr.sections.education.title}</Link></li>
              <li aria-current="page">{title}</li>
            </ol>
          </nav>
          <GeoStatsMap source="institutions" content={dictionary.geoMap} locale={locale} initialMetric="graduates" />
        </div>
      )}
    </AppShell>
  );
}
