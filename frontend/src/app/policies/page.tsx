import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import PoliciesView from "./PoliciesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.policies.title} — ${dictionary.brand.collegeName}` };
}

export default async function PoliciesPage() {
  const { locale, dictionary } = await getPreferences();
  const { policies, brand, controls } = dictionary;

  return <PoliciesView locale={locale} content={policies} brand={brand} controls={controls} />;
}
