import { cookies } from "next/headers";
import { LOCALE_COOKIE, defaultLocale, dictionaries, isLocale } from "@/i18n/dictionaries";
import { THEME_COOKIE, isTheme } from "./theme";

export async function getPreferences() {
  const store = await cookies();
  const localeValue = store.get(LOCALE_COOKIE)?.value;
  const themeValue = store.get(THEME_COOKIE)?.value;
  const locale = isLocale(localeValue) ? localeValue : defaultLocale;

  return {
    locale,
    dir: locale === "ar" ? "rtl" : "ltr",
    theme: isTheme(themeValue) ? themeValue : undefined,
    dictionary: dictionaries[locale],
  } as const;
}
