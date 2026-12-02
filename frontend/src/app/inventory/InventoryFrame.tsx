"use client";

import Denied from "@/components/status/Denied";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { holdsAny } from "../administration/areas";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import { InventoryLocale } from "./locale";
import { canOpenInventoryForm, canSeeInventoryPage, inventoryPageFromPath } from "./sections";

type Props = { locale: Locale; dictionary: ShellDictionary; children: ReactNode };

const DENIED = { ar: "ليست لديك صلاحية على هذه الصفحة.", en: "You do not have access to this page." };

// إطار الأسباط نفسه؛ أقسام المخزن في الشريط الجانبي تحت «الإدارة» مثل المهام والأرشفة.
// من يفتح صفحة برابطها مباشرة دون صلاحيتها يرى رسالة بدلها؛ والخادم يرفض بياناتها على كل حال.
export default function InventoryFrame({ locale, dictionary, children }: Props) {
  const pathname = usePathname();
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => {
        const superuser = user.is_superuser === true;
        const page = inventoryPageFromPath(pathname);
        const allowed = holdsAny(permissions, superuser, "inventory.", "procurement.") && (!page || canSeeInventoryPage(page, permissions, superuser))
          && canOpenInventoryForm(pathname, permissions, superuser);
        return (
          <InventoryLocale.Provider value={{ locale, home: dictionary.home, access: { id: user.id, permissions, superuser } }}>
            <div className={`inv ${shell.systemPage}`}>
              {allowed ? children : (
                <Denied text={DENIED[locale]} />
              )}
            </div>
          </InventoryLocale.Provider>
        );
      }}
    </AppShell>
  );
}
