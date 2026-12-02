import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ArchiveView from "../ArchiveView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.title} — ${dictionary.brand.collegeName}` };
}

export default async function ArchivePage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive, geoMap } = dictionary;

  return (
    <Suspense>
      <ArchiveView locale={locale} dictionary={{ home, brand, controls, archive, geoMap }} />
    </Suspense>
  );
}
