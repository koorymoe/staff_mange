import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import DocumentsView from "./DocumentsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.hr.sections.documents.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;

  return (
    <Suspense>
      <DocumentsView locale={locale} dictionary={{ home, brand, controls, administration }} />
    </Suspense>
  );
}
