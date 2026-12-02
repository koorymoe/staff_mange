import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import GeoManageView from "./GeoManageView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.system.geo.title} — ${dictionary.brand.collegeName}` };
}

export default async function GeoManagePage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, system, geoMap } = dictionary;
  return (
    <Suspense>
      <GeoManageView locale={locale} dictionary={{ home, brand, controls, system, geoMap }} />
    </Suspense>
  );
}
