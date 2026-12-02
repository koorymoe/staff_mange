import type { Metadata } from "next";
import type { ReactNode } from "react";
import { getPreferences } from "@/lib/preferences";
import "@/inventory/inventory.css";
import InventoryFrame from "./InventoryFrame";

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.home.adminAreas.inventory} — ${dictionary.brand.collegeName}` };
}

// كل صفحات المخزن والمشتريات داخل إطار الأسباط نفسه (القائمة، الحساب، الإشعارات، الدخول).
export default async function InventoryLayout({ children }: { children: ReactNode }) {
  const { locale, dictionary } = await getPreferences();
  const { home, brand, controls } = dictionary;
  return (
    <InventoryFrame locale={locale} dictionary={{ home, brand, controls }}>
      {children}
    </InventoryFrame>
  );
}
