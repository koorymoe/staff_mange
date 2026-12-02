import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import BookingDetail from "./BookingDetail";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.halls.request.crumb} — ${dictionary.brand.collegeName}` };
}

export default async function BookingPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, halls } = dictionary;

  return <BookingDetail id={Number(id)} locale={locale} dictionary={{ home, brand, controls, halls }} />;
}
