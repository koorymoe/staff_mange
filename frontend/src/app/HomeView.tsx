"use client";

import type { Locale } from "@/i18n/dictionaries";
import AppShell, { type ShellDictionary } from "./home/AppShell";
import Dashboard from "./home/Dashboard";

type Props = { locale: Locale; dictionary: ShellDictionary };

export default function HomeView({ locale, dictionary }: Props) {
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <Dashboard
          content={dictionary.home}
          locale={locale}
          name={user.display_name}
          permissions={permissions}
          superuser={user.is_superuser === true}
        />
      )}
    </AppShell>
  );
}
