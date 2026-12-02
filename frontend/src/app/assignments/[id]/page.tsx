import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import { notFound } from "next/navigation";
import DetailView from "./DetailView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.assignments.title} — ${dictionary.brand.collegeName}` };
}

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, assignments } = dictionary;

  return <DetailView id={Number(id)} locale={locale} dictionary={{ home, brand, controls, assignments }} />;
}
