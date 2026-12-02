import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import BoxView from "../BoxView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.assignments.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, assignments } = dictionary;

  return <BoxView locale={locale} dictionary={{ home, brand, controls, assignments }} box="outgoing" />;
}
