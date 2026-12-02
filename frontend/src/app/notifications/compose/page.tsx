import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import ComposeView from "./ComposeView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.notificationsCenter.composer.title} — ${dictionary.brand.collegeName}` };
}

export default async function ComposePage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, notificationsCenter } = dictionary;

  return <ComposeView locale={locale} dictionary={{ home, brand, controls, notificationsCenter }} />;
}
