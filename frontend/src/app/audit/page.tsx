import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import AuditView from "./AuditView";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.auditLog.title} — ${dictionary.brand.collegeName}` };
}

export default async function AuditPage() {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls, auditLog } = dictionary;

  return <AuditView locale={locale} dictionary={{ home, brand, controls, auditLog }} />;
}
