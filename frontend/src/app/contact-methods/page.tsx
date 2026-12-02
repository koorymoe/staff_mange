import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import ContactMethodsView from "./ContactMethodsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.contactMethods.title} — ${dictionary.brand.collegeName}` };
}

export default async function ContactMethodsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, contactMethods } = dictionary;

  return <ContactMethodsView locale={locale} dictionary={{ home, brand, controls, contactMethods }} />;
}
