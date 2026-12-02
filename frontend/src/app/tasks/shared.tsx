"use client";

import { Inbox } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { kit } from "@/components/admin/Kit";
import { PageBanner } from "../profile/DocumentsHome";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";

export type Content = Dictionary["inbox"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "inbox" | "myRequests"> };

export function TasksFrame({ locale, dictionary, crumb, children }: PageProps & { crumb?: string; children: ReactNode }) {
  const { inbox: content, home } = dictionary;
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
                    <Link href="/tasks">{content.title}</Link>
                  </li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : (
                <li aria-current="page">{content.title}</li>
              )}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Inbox} />
          <div className={kit.themed}>{children}</div>
        </div>
      )}
    </AppShell>
  );
}
