import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPreferences } from "@/lib/preferences";
import AchievementView from "./AchievementView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.achievements.title} — ${dictionary.brand.collegeName}` };
}

export default async function AchievementPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, achievements, commendations } = dictionary;

  return <AchievementView id={Number(id)} locale={locale} dictionary={{ home, brand, controls, achievements, commendations }} />;
}
