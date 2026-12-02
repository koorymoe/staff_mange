import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import NotificationsView from "./NotificationsView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.notificationsCenter.title} — ${dictionary.brand.collegeName}` };
}

export default async function NotificationsPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, notificationsCenter, geoMap } = dictionary;

  return (
    <Suspense>
      <NotificationsView locale={locale} dictionary={{ home, brand, controls, notificationsCenter, geoMap }} />
    </Suspense>
  );
}
