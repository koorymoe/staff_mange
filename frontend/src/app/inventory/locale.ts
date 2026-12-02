"use client";

import { createContext, useContext } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { InventoryAccess } from "@/inventory/lib/access";

export const InventoryLocale = createContext<{ locale: Locale; home: Dictionary["home"]; access: InventoryAccess } | null>(null);

export function useInventoryLocale() {
  return useContext(InventoryLocale);
}

// من يفتح الصفحة: رقمه وصلاحياته؛ بلا إطار (اختبار مثلاً) لا يُعرض شيء محمي.
const NOBODY: InventoryAccess = { id: 0, permissions: null, superuser: false };

export function useInventoryAccess() {
  return useContext(InventoryLocale)?.access ?? NOBODY;
}
