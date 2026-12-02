import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import UsersView from "./UsersView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.users.title} — ${dictionary.brand.collegeName}` };
}

export default async function UsersPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, users, geoMap } = dictionary;

  return (
    <Suspense>
      <UsersView locale={locale} dictionary={{ home, brand, controls, users, geoMap }} />
    </Suspense>
  );
}
