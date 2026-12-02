import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import OrganisationView from "./OrganisationView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.organisation.title} — ${dictionary.brand.collegeName}` };
}

export default async function OrganisationPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, organisation } = dictionary;

  return (
    <Suspense>
      <OrganisationView locale={locale} dictionary={{ home, brand, controls, organisation }} />
    </Suspense>
  );
}
