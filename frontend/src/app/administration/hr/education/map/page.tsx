import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import EducationMapView from "./EducationMapView";

export async function generateMetadata(): Promise<Metadata> {
  const { locale, dictionary } = await getPreferences();
  return { title: `${locale === "ar" ? "خريطة الجامعات وشهادات الكادر" : "Universities and staff degrees map"} — ${dictionary.brand.collegeName}` };
}

export default async function Page() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, geoMap } = dictionary;
  return <EducationMapView locale={locale} dictionary={{ home, brand, controls, geoMap }} />;
}
