"use client";

import { ClipboardList } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { stageOf, type RequestRow } from "@/lib/requests";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import { kit } from "@/components/admin/Kit";
import AppShell, { type ShellDictionary } from "../home/AppShell";

export type Content = Dictionary["myRequests"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "myRequests"> };

export function RequestsFrame({ locale, dictionary, crumb, children }: PageProps & { crumb?: string; children: ReactNode }) {
  const { myRequests: content, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              {crumb ? (
                <>
                  <li>
                    <Link href="/requests">{content.title}</Link>
                  </li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : (
                <li aria-current="page">{content.title}</li>
              )}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={ClipboardList} />
          <div className={kit.themed}>{children}</div>
        </div>
      )}
    </AppShell>
  );
}

// المنتهي بنجاح أخضر، وما ينتظر صاحب الطلب أو توقف أو رُفض بلون التنبيه.
export function StageBadge({ row, content }: { row: Pick<RequestRow, "status" | "live_steps">; content: Content }) {
  const stage = stageOf(row);
  const good = stage === "approved" || stage === "with_handler";
  return <span className={good ? forms.badgeActive : forms.badgeInactive}>{content.stage[stage]}</span>;
}

export function formatDate(value: string | null, locale: Locale) {
  if (!value) return "";
  return new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}
