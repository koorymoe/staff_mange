import type { Metadata } from "next";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ProfileView from "./ProfileView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.profile.title} — ${dictionary.brand.collegeName}` };
}

export default async function ProfilePage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls } = dictionary;

  return (
    <Suspense>
      <ProfileView locale={locale} dictionary={{ home, brand, controls }} />
    </Suspense>
  );
}
