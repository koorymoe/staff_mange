import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import LeavesView from "./LeavesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.leaves.title} — ${dictionary.brand.collegeName}` };
}

export default async function LeavesPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, leaves } = dictionary;

  return <LeavesView locale={locale} dictionary={{ home, brand, controls, leaves }} />;
}
