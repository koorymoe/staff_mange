import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import EducationView from "./EducationView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.hr.sections.education.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration, geoMap } = dictionary;

  return (
    <Suspense>
      <EducationView locale={locale} dictionary={{ home, brand, controls, administration, geoMap }} />
    </Suspense>
  );
}
