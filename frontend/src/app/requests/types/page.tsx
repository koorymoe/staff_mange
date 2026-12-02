import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import RequestTypesView from "./RequestTypesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.requestTypes.title} — ${dictionary.brand.collegeName}` };
}

export default async function RequestTypesPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, requestTypes, administration } = dictionary;

  return <RequestTypesView locale={locale} dictionary={{ home, brand, controls, requestTypes, administration }} />;
}
