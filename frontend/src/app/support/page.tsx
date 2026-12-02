import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import SupportView from "./SupportView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.nav.support} — ${dictionary.brand.collegeName}` };
}

export default async function SupportPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls } = dictionary;
  return <SupportView locale={locale} dictionary={{ home, brand, controls }} />;
}
