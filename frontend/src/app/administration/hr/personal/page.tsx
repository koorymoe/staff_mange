import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import EmployeesView from "./EmployeesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.hr.sections.personal.title} — ${dictionary.brand.collegeName}` };
}

export default async function PersonalInfoPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;

  return (
    <Suspense>
      <EmployeesView locale={locale} dictionary={{ home, brand, controls, administration }} />
    </Suspense>
  );
}
