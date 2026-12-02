import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import HallDetail from "./HallDetail";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.halls.detail.crumb} — ${dictionary.brand.collegeName}` };
}

export default async function HallPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, halls } = dictionary;

  return <HallDetail id={Number(id)} locale={locale} dictionary={{ home, brand, controls, halls }} />;
}
