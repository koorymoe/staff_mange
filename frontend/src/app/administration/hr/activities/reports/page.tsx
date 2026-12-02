import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import ReportsView from "./ReportsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.activities.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, activities, administration } = dictionary;

  return <ReportsView locale={locale} dictionary={{ home, brand, controls, activities, administration }} />;
}
