import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import ArchivePrint from "./ArchivePrint";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.archive.tracking.policy.print} — ${dictionary.brand.collegeName}` };
}

// نسخة طباعة بلا إطار النظام. فتح الصفحة نفسه يسجّل الطباعة في سجل الكتاب، ويحتاج صلاحية الطباعة.
export default async function ArchivePrintPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  return (
    <Suspense>
      <ArchivePrint id={Number(id)} locale={locale} content={dictionary.archive} brand={dictionary.brand} />
    </Suspense>
  );
}
