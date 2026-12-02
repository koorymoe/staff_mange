"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import shell from "@/app/home.module.css";
import { PageBanner } from "@/app/profile/DocumentsHome";
import { useInventoryLocale } from "@/app/inventory/locale";
import { INVENTORY_PATH, inventoryPageFromPath } from "@/app/inventory/sections";

// عنوان الصفحة بشكل الأسباط: مسار التنقل، ثم الأيقونة والعنوان والوصف، والأزرار جانبًا.
export function PageHeader({ title, description, actions }: { title: ReactNode; description?: ReactNode; actions?: ReactNode }) {
  const pathname = usePathname();
  const context = useInventoryLocale();
  const locale = context?.locale ?? "ar";
  const page = inventoryPageFromPath(pathname);
  const Icon = page?.icon;
  const area = context?.home.adminAreas.inventory ?? "المخزن والمشتريات";

  return (
    <>
      <nav aria-label={locale === "ar" ? "مسار التنقل" : "Breadcrumb"}>
        <ol className={shell.breadcrumb}>
          <li><Link href="/">{context?.home.nav.home ?? "الرئيسية"}</Link></li>
          <li><Link href="/administration">{context?.home.nav.administration ?? "الإدارة"}</Link></li>
          {pathname === INVENTORY_PATH ? (
            <li aria-current="page">{area}</li>
          ) : (
            <>
              <li><Link href={INVENTORY_PATH}>{area}</Link></li>
              <li aria-current="page">{page && pathname !== page.href ? <Link href={page.href}>{page.label[locale]}</Link> : page?.label[locale]}</li>
            </>
          )}
        </ol>
      </nav>
      {typeof title === "string" ? (
        <>
          <PageBanner title={title} subtitle={typeof description === "string" ? description : ""} icon={Icon} />
          {actions ? <div className="page-actions inv-page-actions inv-banner-actions">{actions}</div> : null}
        </>
      ) : (
        <header className={`${shell.pageHeader} inv-page-header`}>
          {Icon ? (
            <span className={shell.pageIcon} aria-hidden>
              <Icon size={24} strokeWidth={1.8} />
            </span>
          ) : null}
          <div>
            <h1 className={shell.pageTitle}>{title}</h1>
            {description ? <p className={shell.pageDescription}>{description}</p> : null}
          </div>
          {actions ? <div className="page-actions inv-page-actions">{actions}</div> : null}
        </header>
      )}
    </>
  );
}
