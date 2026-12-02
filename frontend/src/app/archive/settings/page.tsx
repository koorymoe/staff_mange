import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import SettingsView from "./SettingsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.setup.title} — ${dictionary.brand.collegeName}` };
}

export default async function ArchiveSettingsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive } = dictionary;

  return (
    <Suspense>
      <SettingsView locale={locale} dictionary={{ home, brand, controls, archive }} />
    </Suspense>
  );
}
