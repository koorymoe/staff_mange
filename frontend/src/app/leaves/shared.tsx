"use client";

import { CalendarDays, LoaderCircle } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError, ApiResult } from "@/lib/api";
import { amount, routingNotice, statusTone, type Balance, type LeaveRow, type LeaveStatus } from "@/lib/leaves";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import { PageBanner } from "../profile/DocumentsHome";
import t from "./theme.module.css";
import { kit } from "@/components/admin/Kit";
import AppShell, { type ShellDictionary } from "../home/AppShell";

export type Content = Dictionary["leaves"];
export type PageProps = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "leaves"> };

export function LeavesFrame({ locale, dictionary, crumb, children }: PageProps & { crumb?: string; children: ReactNode }) {
  const { leaves: content, home } = dictionary;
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
                    <Link href="/leaves">{content.title}</Link>
                  </li>
                  <li aria-current="page">{crumb}</li>
                </>
              ) : (
                <li aria-current="page">{content.title}</li>
              )}
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={CalendarDays} />
          <div className={`${kit.themed} ${t.scope}`}>
          {children}
          </div>
        </div>
      )}
    </AppShell>
  );
}

export function StatusBadge({ status, content }: { status: LeaveStatus; content: Content }) {
  const tone = statusTone(status);
  return <span className={tone === "success" || tone === "info" ? forms.badgeActive : forms.badgeInactive}>{content.status[status]}</span>;
}

// حالة التوجيه منفصلة عن حالة الطلب: الطلب يبقى «قيد الموافقة»، والشارة تحذير فقط.
export function RoutingBadge({ row, content }: { row: Pick<LeaveRow, "status" | "routing">; content: Content }) {
  const notice = routingNotice(row);
  if (!notice) return null;
  return <span className={forms.badgeInactive} title={content.routing[notice].note}>⚠ {content.routing[notice].label}</span>;
}

export function Loading({ content }: { content: Content }) {
  return (
    <p className={forms.hint} role="status">
      <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
    </p>
  );
}

export function Failure({ message, onRetry, content }: { message: string; onRetry?: () => void; content: Content }) {
  return (
    <div role="alert">
      <p className={forms.error}>{message}</p>
      {onRetry ? (
        <button type="button" className={shell.secondaryButton} onClick={onRetry}>
          {content.retry}
        </button>
      ) : null}
    </div>
  );
}

export function formatDate(value: string | null, locale: Locale) {
  if (!value) return "";
  return new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}

export type Load<T> = { status: "loading" } | { status: "failed"; message: string } | { status: "ready"; data: T };

// يحمّل بيانات ويعيد حالتها؛ غير المسجّل يُحوَّل إلى الدخول.
export function useLoad<T>(fetcher: () => Promise<ApiResult<T>>, content: Content) {
  const router = useRouter();
  const [load, setLoad] = useState<Load<T>>({ status: "loading" });
  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const result = await fetcher();
    if (result.ok) return setLoad({ status: "ready", data: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "failed", message: userMessage(result.error, content) });
  }, [fetcher, content, router]);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);
  return { load, reload };
}

export function errorsOf(error: ApiError | null): { fields: Record<string, string[]>; general: string[] } {
  if (!error || error.kind !== "validation") return { fields: {}, general: [] };
  const { detail, non_field_errors, ...fields } = error.fields;
  return { fields, general: [...(detail ?? []), ...(non_field_errors ?? []), ...(error.detail ? [error.detail] : [])] };
}

export function balanceLine(row: Balance, content: Content) {
  const parts: [keyof Content["balance"], string][] = [["opening", row.opening], ["accrual", row.accrual], ["carryover", row.carryover],
    ["adjust", row.adjust], ["expired", row.expired], ["carried_out", row.carried_out], ["used", row.used], ["reserved", row.reserved]];
  return parts.filter(([, value]) => Number(value) !== 0).map(([key, value]) => `${content.balance[key]} ${amount(value)}`).join(" · ");
}

