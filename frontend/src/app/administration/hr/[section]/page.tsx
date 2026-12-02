import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getPreferences } from "@/lib/preferences";
import HrView from "../HrView";
import { HR_SECTIONS, type HrSectionKey } from "../sections";

function sectionOf(value: string): HrSectionKey | null {
  return HR_SECTIONS.some((row) => row.key === value) ? (value as HrSectionKey) : null;
}

export async function generateMetadata({ params }: { params: Promise<{ section: string }> }): Promise<Metadata> {
  const section = sectionOf((await params).section);
  const { dictionary } = await getPreferences();
  const title = section ? dictionary.home.hr.sections[section].title : dictionary.home.hr.title;
  return { title: `${title} — ${dictionary.brand.collegeName}` };
}

export default async function HrSectionPage({ params }: { params: Promise<{ section: string }> }) {
  const section = sectionOf((await params).section);
  if (!section) notFound();
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, administration } = dictionary;

  return <HrView locale={locale} dictionary={{ home, brand, controls, administration }} section={section} />;
}
