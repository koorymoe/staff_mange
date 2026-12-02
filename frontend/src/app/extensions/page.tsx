import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import ExtensionsView from "./ExtensionsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.nav.extensions} — ${dictionary.brand.collegeName}` };
}

export default async function ExtensionsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls } = dictionary;
  return <ExtensionsView locale={locale} dictionary={{ home, brand, controls }} />;
}
