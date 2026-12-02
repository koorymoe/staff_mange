import type { Metadata, Viewport } from "next";
import { IBM_Plex_Sans_Arabic } from "next/font/google";
import { getPreferences } from "@/lib/preferences";
// خطوط الكتب الرسمية مضمّنة في النظام (تُحمَّل فقط عند استعمالها)
import "@fontsource/amiri/400.css";
import "@fontsource/amiri/700.css";
import "@fontsource/noto-naskh-arabic/400.css";
import "@fontsource/noto-naskh-arabic/700.css";
import "@fontsource/noto-kufi-arabic/400.css";
import "@fontsource/noto-kufi-arabic/700.css";
import "@fontsource/cairo/400.css";
import "@fontsource/cairo/700.css";
import "./globals.css";

const plexArabic = IBM_Plex_Sans_Arabic({
  subsets: ["arabic", "latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-sans",
  display: "swap",
});

export async function generateMetadata(): Promise<Metadata> {
  const { dictionary } = await getPreferences();
  return {
    title: dictionary.meta.title,
    description: dictionary.meta.description,
    appleWebApp: { capable: true, title: "الأسباط", statusBarStyle: "black-translucent" },
  };
}

// لون شريط المتصفح على الموبايل، ويتبع الوضع الليلي.
export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#0f4d34" },
    { media: "(prefers-color-scheme: dark)", color: "#0b2a1e" },
  ],
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const { locale, dir, theme } = await getPreferences();

  return (
    <html lang={locale} dir={dir} data-theme={theme} className={plexArabic.variable}>
      <body>{children}</body>
    </html>
  );
}
