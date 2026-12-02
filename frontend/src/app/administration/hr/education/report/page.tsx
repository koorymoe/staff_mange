import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ReportView from "./ReportView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `تقرير التطوير الأكاديمي — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;
  return (
    <Suspense>
      <ReportView locale={locale} dictionary={{ home, brand, controls, administration }} />
    </Suspense>
  );
}
