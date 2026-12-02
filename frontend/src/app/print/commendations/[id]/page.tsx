import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { getPreferences } from "@/lib/preferences";
import PrintView from "./PrintView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.commendations.printing.title} — ${dictionary.brand.collegeName}` };
}

// صفحة طباعة بلا إطار النظام: معاينة ثم «طباعة» أو «حفظ كـ PDF» من المتصفح.
export default async function PrintPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[0-9]{1,18}$/.test(id)) notFound();
  const { locale, dictionary } = await getPreferences();
  return (
    <Suspense>
      <PrintView id={Number(id)} locale={locale} content={dictionary.commendations} brand={dictionary.brand} />
    </Suspense>
  );
}
