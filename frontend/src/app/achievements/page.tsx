import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import AchievementsView from "./AchievementsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.achievements.title} — ${dictionary.brand.collegeName}` };
}

export default async function AchievementsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, achievements, commendations } = dictionary;

  return <AchievementsView locale={locale} dictionary={{ home, brand, controls, achievements, commendations }} />;
}
