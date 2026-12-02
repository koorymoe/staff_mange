import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import RequestsView from "./RequestsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.myRequests.title} — ${dictionary.brand.collegeName}` };
}

export default async function RequestsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, myRequests } = dictionary;

  return <RequestsView locale={locale} dictionary={{ home, brand, controls, myRequests }} />;
}
