import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import ThanksView from "./ThanksView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.commendations.title} — ${dictionary.brand.collegeName}` };
}

export default async function ThanksPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, commendations, administration } = dictionary;

  return <ThanksView locale={locale} dictionary={{ home, brand, controls, commendations, administration }} />;
}
