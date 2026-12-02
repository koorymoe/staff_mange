import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ReferralsView from "./ReferralsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.tracking.inbox} — ${dictionary.brand.collegeName}` };
}

export default async function ReferralsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive } = dictionary;

  return (
    <Suspense>
      <ReferralsView locale={locale} dictionary={{ home, brand, controls, archive }} />
    </Suspense>
  );
}
