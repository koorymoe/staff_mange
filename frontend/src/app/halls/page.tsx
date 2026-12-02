import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import HallsView from "./HallsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.halls.title} — ${dictionary.brand.collegeName}` };
}

export default async function HallsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, halls } = dictionary;

  return (
    <Suspense>
      <HallsView locale={locale} dictionary={{ home, brand, controls, halls }} />
    </Suspense>
  );
}
