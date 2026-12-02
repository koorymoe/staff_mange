import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ReferenceDataView from "./ReferenceDataView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.referenceData.title} — ${dictionary.brand.collegeName}` };
}

export default async function ReferenceDataPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, referenceData, system } = dictionary;

  return (
    <Suspense>
      <ReferenceDataView locale={locale} dictionary={{ home, brand, controls, referenceData, system }} />
    </Suspense>
  );
}
