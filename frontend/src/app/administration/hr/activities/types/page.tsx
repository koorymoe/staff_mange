import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import TypesView from "./TypesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.activities.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, activities, administration } = dictionary;

  return <TypesView locale={locale} dictionary={{ home, brand, controls, activities, administration }} />;
}
