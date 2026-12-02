import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import SearchView from "./SearchView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `بحث الوثائق — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;
  return (
    <Suspense>
      <SearchView locale={locale} dictionary={{ home, brand, controls, administration }} />
    </Suspense>
  );
}
