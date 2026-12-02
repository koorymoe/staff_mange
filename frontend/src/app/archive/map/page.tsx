import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import MapView from "./MapView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.sections.map} — ${dictionary.brand.collegeName}` };
}

export default async function ArchiveMapPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive, geoMap } = dictionary;
  return (
    <Suspense>
      <MapView locale={locale} dictionary={{ home, brand, controls, archive, geoMap }} />
    </Suspense>
  );
}
