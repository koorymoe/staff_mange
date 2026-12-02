import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ReportsView from "./ReportsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.tracking.insights.title} — ${dictionary.brand.collegeName}` };
}

export default async function ArchiveReportsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive } = dictionary;

  return (
    <Suspense>
      <ReportsView locale={locale} dictionary={{ home, brand, controls, archive }} />
    </Suspense>
  );
}
