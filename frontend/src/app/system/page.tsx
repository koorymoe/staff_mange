import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import SystemView from "./SystemView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.system.title} — ${dictionary.brand.collegeName}` };
}


export default async function SystemPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, system, referenceData } = dictionary;

  return <SystemView locale={locale} dictionary={{ home, brand, controls, system, referenceData }} />;
}
