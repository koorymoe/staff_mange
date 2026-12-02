import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import HomeView from "./HomeView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.title} — ${dictionary.brand.collegeName}` };
}

export default async function Home() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls } = dictionary;

  return <HomeView locale={locale} dictionary={{ home, brand, controls }} />;
}
