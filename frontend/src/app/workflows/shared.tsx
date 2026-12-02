"use client";

import Denied from "@/components/status/Denied";
export { Denied };
import { GitBranch } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { Permissions } from "@/lib/permissions";
import { canSeeWorkflows } from "@/lib/workflow-manage";
import { kit } from "@/components/admin/Kit";
import { PageBanner } from "../profile/DocumentsHome";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";

export type Content = Dictionary["workflows"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "workflows" | "administration"> };

export function WorkflowsFrame({ locale, dictionary, crumb, children }: PageProps & {
  crumb?: ReactNode;
  children: (session: { permissions: Permissions; superuser: boolean }) => ReactNode;
}) {
  const { workflows: content, home, administration } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li>
                <Link href="/administration">{administration.title}</Link>
              </li>
              {crumb ? (
                <>
                  <li>
                    <Link href="/workflows">{content.title}</Link>
                  </li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : (
                <li aria-current="page">{content.title}</li>
              )}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={GitBranch} />
          <div className={kit.themed}>
          {canSeeWorkflows(permissions, user.is_superuser === true) ? (
            children({ permissions, superuser: user.is_superuser === true })
          ) : (
            <Denied text={content.denied} />
          )}
          </div>
        </div>
      )}
    </AppShell>
  );
}



// اسم الموضوع (نوع المعاملة) بلغة الواجهة؛ وإن لم يكن في القاموس فاسمه من الخادم
export function subjectName(content: Content, key: string, fallback: string) {
  return (content.subjects as Record<string, string>)[key] ?? fallback;
}
