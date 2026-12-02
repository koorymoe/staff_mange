import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import HrView from "./HrView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.hr.title} — ${dictionary.brand.collegeName}` };
}

export default async function HrPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;

  return <HrView locale={locale} dictionary={{ home, brand, controls, administration }} />;
}
