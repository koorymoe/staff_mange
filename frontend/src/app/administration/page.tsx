import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import AdministrationView from "./AdministrationView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.administration.title} — ${dictionary.brand.collegeName}` };
}

export default async function AdministrationPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;

  return <AdministrationView locale={locale} dictionary={{ home, brand, controls, administration }} />;
}
