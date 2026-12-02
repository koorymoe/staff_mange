import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPreferences } from "@/lib/preferences";
import LetterView from "./LetterView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.detail.info} — ${dictionary.brand.collegeName}` };
}

export default async function LetterPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, archive } = dictionary;

  return <LetterView id={Number(id)} locale={locale} dictionary={{ home, brand, controls, archive }} />;
}
