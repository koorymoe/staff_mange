import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import PeopleView from "./PeopleView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.commendations.people.title} — ${dictionary.brand.collegeName}` };
}

export default async function PeoplePage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, commendations, administration } = dictionary;

  return <PeopleView locale={locale} dictionary={{ home, brand, controls, commendations, administration }} />;
}
