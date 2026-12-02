import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import FinderView from "./FinderView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.tracking.finder.title} — ${dictionary.brand.collegeName}` };
}

export default async function SearchPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive } = dictionary;
  return (
    <Suspense>
      <FinderView locale={locale} dictionary={{ home, brand, controls, archive }} />
    </Suspense>
  );
}
