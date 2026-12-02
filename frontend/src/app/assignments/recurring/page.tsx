import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import RecurringView from "./RecurringView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.assignments.recurring.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, assignments } = dictionary;

  return <RecurringView locale={locale} dictionary={{ home, brand, controls, assignments }} />;
}
