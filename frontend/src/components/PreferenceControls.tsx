"use client";

import { Languages, Moon, Sun } from "lucide-react";
import { useRouter } from "next/navigation";
import { LOCALE_COOKIE, type Locale } from "@/i18n/dictionaries";
import { THEME_COOKIE, type Theme } from "@/lib/theme";
import styles from "./PreferenceControls.module.css";

const ONE_YEAR = 60 * 60 * 24 * 365;

function setCookie(name: string, value: string) {
  document.cookie = `${name}=${value}; path=/; max-age=${ONE_YEAR}; samesite=lax`;
}

function currentTheme(): Theme {
  const explicit = document.documentElement.dataset.theme;
  if (explicit === "light" || explicit === "dark") return explicit;
  return matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

type Props = {
  locale: Locale;
  labels: { switchLanguage: string; switchTheme: string };
};

export default function PreferenceControls({ locale, labels }: Props) {
  const router = useRouter();
  const nextLocale: Locale = locale === "ar" ? "en" : "ar";

  function toggleTheme() {
    const next: Theme = currentTheme() === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    setCookie(THEME_COOKIE, next);
  }

  function toggleLocale() {
    setCookie(LOCALE_COOKIE, nextLocale);
    router.refresh();
  }

  return (
    <div className={styles.controls}>
      <button type="button" className={styles.button} onClick={toggleTheme} aria-label={labels.switchTheme}>
        <Sun className={styles.sun} size={20} strokeWidth={1.8} aria-hidden />
        <Moon className={styles.moon} size={19} strokeWidth={1.8} aria-hidden />
      </button>
      <button type="button" className={styles.button} onClick={toggleLocale} aria-label={labels.switchLanguage}>
        <span className={styles.code}>{nextLocale.toUpperCase()}</span>
        <Languages size={19} strokeWidth={1.8} aria-hidden />
      </button>
    </div>
  );
}
