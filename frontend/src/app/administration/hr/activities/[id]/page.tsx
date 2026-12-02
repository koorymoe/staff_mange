import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPreferences } from "@/lib/preferences";
import DetailView from "./DetailView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.activities.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, activities, administration } = dictionary;

  return <DetailView id={Number(id)} locale={locale} dictionary={{ home, brand, controls, activities, administration }} />;
}
