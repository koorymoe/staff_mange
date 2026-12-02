import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import RolesView from "./RolesView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.roles.title} — ${dictionary.brand.collegeName}` };
}

export default async function RolesPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, roles } = dictionary;

  return (
    <Suspense>
      <RolesView locale={locale} dictionary={{ home, brand, controls, roles }} />
    </Suspense>
  );
}
