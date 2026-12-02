import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ChangesView from "./ChangesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `طلبات تعديل الملفات — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;
  return (
    <Suspense>
      <ChangesView locale={locale} dictionary={{ home, brand, controls, administration }} />
    </Suspense>
  );
}
