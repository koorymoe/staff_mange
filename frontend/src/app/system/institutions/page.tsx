import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import InstitutionsView from "./InstitutionsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.system.institutions.title} — ${dictionary.brand.collegeName}` };
}

export default async function InstitutionsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, system } = dictionary;
  return (
    <Suspense>
      <InstitutionsView locale={locale} dictionary={{ home, brand, controls, system }} />
    </Suspense>
  );
}
