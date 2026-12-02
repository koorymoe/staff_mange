import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import PolicyView from "./PolicyView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `سياسة الملف الشخصي — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;
  return (
    <Suspense>
      <PolicyView locale={locale} dictionary={{ home, brand, controls, administration }} />
    </Suspense>
  );
}
