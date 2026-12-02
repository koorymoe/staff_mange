import type { Metadata } from "next";
import { getPreferences } from "@/lib/preferences";
import ChangePasswordView from "./ChangePasswordView";

export async function generateMetadata(): Promise<Metadata> {
  const { locale, dictionary } = await getPreferences();
  return { title: `${locale === "ar" ? "تغيير كلمة المرور" : "Change password"} — ${dictionary.brand.collegeName}` };
}

export default async function ChangePasswordPage() {
  const { locale, dictionary } = await getPreferences();
  return <ChangePasswordView locale={locale} brand={dictionary.brand} controls={dictionary.controls} />;
}
