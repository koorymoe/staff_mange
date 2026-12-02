import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import OverviewView from "./OverviewView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.overview.title} — ${dictionary.brand.collegeName}` };
}

export default async function ArchiveOverviewPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive } = dictionary;
  return (
    <Suspense>
      <OverviewView locale={locale} dictionary={{ home, brand, controls, archive }} />
    </Suspense>
  );
}
