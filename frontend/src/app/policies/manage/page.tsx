import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import PolicyManagerView from "./PolicyManagerView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.policyManager.title} — ${dictionary.brand.collegeName}` };
}

export default async function PolicyManagerPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, policyManager } = dictionary;

  return <PolicyManagerView locale={locale} dictionary={{ home, brand, controls, policyManager }} />;
}
