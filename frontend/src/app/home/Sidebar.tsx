"use client";

import { ChevronDown, X } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { Permissions } from "@/lib/permissions";
import { tasksApi } from "@/lib/tasks";
import styles from "../home.module.css";
import { ADMIN_AREAS, areasFor } from "../administration/areas";
import { HR_PATH, HR_SECTIONS, HR_SUBS, sectionFromPath } from "../administration/hr/sections";
import { taskSectionFromPath, visibleTaskSections } from "../assignments/sections";
import { ARCHIVE_SECTIONS, archiveSectionFromPath } from "../archive/sections";
import { inventoryGroupFromPath, inventoryGroupsFor, inventoryPageFromPath } from "../inventory/sections";
import { archiveApi } from "@/lib/archive";
import { navItems, visibleItems } from "./navigation";

const IN_SETTINGS = new Set(["policies", "notifications", "archive", "users", "roles", "audit", "structure"]);

// --- يبقى اختيار الفتح والطي محفوظاً عند التنقل بين الصفحات ---
const remembered: { admin?: boolean; archive?: boolean } = {};

type Props = {
  content: Dictionary["home"];
  brand: Dictionary["brand"];
  locale: Locale;
  permissions: Permissions;
  superuser: boolean;
  open: boolean;
  onClose: () => void;
};

export default function Sidebar({ content, brand, locale, permissions, superuser, open, onClose }: Props) {
  const pathname = usePathname();
  const inAdmin = ADMIN_AREAS.some((area) => pathname === area.href || pathname.startsWith(`${area.href}/`)) || pathname.startsWith("/administration");
  const [expanded, setExpandedState] = useState(() => remembered.admin ?? inAdmin);
  const setExpanded = (update: (value: boolean) => boolean) => setExpandedState((value) => (remembered.admin = update(value)));
  const params = useSearchParams();
  const section = sectionFromPath(pathname);
  const part = params.get("part");
  const SectionIcon = HR_SECTIONS.find((row) => row.key === section)?.icon ?? ChevronDown;
  const taskSection = taskSectionFromPath(pathname);
  const archiveSection = archiveSectionFromPath(pathname);
  // المخزن: أقسامه تظهر داخله، والقسم المفتوح تظهر صفحاته تحته.
  const inventoryGroup = inventoryGroupFromPath(pathname);
  const inventoryPage = inventoryPageFromPath(pathname);
  // أقسام الأرشفة تنفتح وتنغلق بالسهم؛ تبدأ مفتوحة داخل الأرشيف، ويُحفظ اختيار المستخدم أثناء التنقل.
  const [archiveOpen, setArchiveOpenState] = useState(() => remembered.archive ?? archiveSection !== null);
  const toggleArchive = () => setArchiveOpenState((value) => (remembered.archive = !value));
  // الكتب المحالة إليّ والمنتظرة: شارة على «إدارة الأرشفة» وعلى قسمها.
  const [referred, setReferred] = useState(0);
  useEffect(() => {
    let live = true;
    void archiveApi.referralCount().then((result) => {
      if (live) setReferred(result.ok ? result.data.waiting : 0);
    });
    return () => {
      live = false;
    };
  }, [pathname]);
  // عدد ما ينتظر المستخدم؛ يتحدث عند الانتقال بين الصفحات.
  const [waiting, setWaiting] = useState(0);
  useEffect(() => {
    let live = true;
    void tasksApi.inbox().then((result) => {
      if (live) setWaiting(result.ok ? result.data.count : 0);
    });
    return () => {
      live = false;
    };
  }, [pathname]);

  useEffect(() => {
    if (!open) return;
    const closeOnEscape = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    document.addEventListener("keydown", closeOnEscape);
    return () => document.removeEventListener("keydown", closeOnEscape);
  }, [open, onClose]);

  return (
    <>
      <div className={styles.backdrop} data-open={open || undefined} onClick={onClose} aria-hidden />
      <aside id="sidebar" className={styles.sidebar} data-open={open || undefined}>
        <div className={styles.sidebarHead}>
          <Link href="/" className={styles.sidebarBrand} onClick={onClose}>
            <Image src="/brand/asbat-mark-light.png" alt="" width={72} height={88} priority />
            <span>
              <span className={styles.sidebarName}>{brand.collegeName}</span>
              <span className={styles.sidebarAlt} lang={brand.collegeNameAlt.lang}>
                {brand.collegeNameAlt.text}
              </span>
            </span>
          </Link>
          <button type="button" className={styles.drawerClose} onClick={onClose} aria-label={content.closeMenu}>
            <X size={20} aria-hidden />
          </button>
        </div>

        <nav className={styles.nav} aria-label={content.mainNav}>
          <ul>
            {visibleItems(navItems, permissions, superuser, areasFor(permissions, superuser).length > 0).filter((item) => !IN_SETTINGS.has(item.key)).map(({ key, icon: Icon, href }) => (
              <li key={key}>
                {key === "administration" && href ? (
                  <>
                    <div className={styles.navGroup}>
                      <Link href={href} className={styles.navItem} aria-current={pathname === href ? "page" : undefined} onClick={onClose}>
                        <Icon size={20} strokeWidth={1.8} aria-hidden />
                        {content.nav[key]}
                      </Link>
                      <button type="button" className={styles.navToggle} aria-expanded={expanded} aria-controls="nav-admin"
                        aria-label={content.nav.administration} onClick={() => setExpanded((value) => !value)}>
                        <ChevronDown size={16} aria-hidden />
                      </button>
                    </div>
                    {expanded ? (
                      <ul id="nav-admin" className={styles.subNav}>
                        {areasFor(permissions, superuser).map(({ key: area, icon: AreaIcon, href: areaHref }, index) => (
                          <li key={area} style={{ "--i": index } as React.CSSProperties}>
                            <div className={area === "archive" ? styles.subGroup : undefined}>
                            <Link href={areaHref} className={styles.subItem}
                              aria-current={pathname === areaHref || (area !== "hr" && area !== "tasks" && area !== "archive" && area !== "inventory" && pathname.startsWith(`${areaHref}/`)) ? "page" : undefined}
                              onClick={onClose}>
                              <AreaIcon size={16} strokeWidth={1.8} aria-hidden />
                              {content.adminAreas[area]}
                              {area === "tasks" && waiting > 0 && !taskSection ? <span className={styles.soon}>{waiting}</span> : null}
                              {area === "archive" && referred > 0 && !archiveOpen ? <span className={styles.soon}>{referred}</span> : null}
                            </Link>
                            {area === "archive" ? (
                              <button type="button" className={styles.subToggle} aria-expanded={archiveOpen} aria-controls="nav-archive"
                                aria-label={content.adminAreas.archive} onClick={toggleArchive}>
                                <ChevronDown size={14} aria-hidden />
                              </button>
                            ) : null}
                            </div>
                            {area === "archive" && archiveOpen ? (
                              <ul id="nav-archive" className={`${styles.subNav} ${styles.subNavInner}`}>
                                {ARCHIVE_SECTIONS.filter((row) => superuser || !row.need.length || row.need.some((code) => permissions?.has(code))).map(({ key: sub, icon: SubIcon, href: subHref }, subIndex) => (
                                  <li key={sub} style={{ "--i": subIndex } as React.CSSProperties}>
                                    <Link href={subHref} className={`${styles.subItem} ${styles.subLeaf}`}
                                      aria-current={archiveSection === sub ? "page" : undefined} onClick={onClose}>
                                      <SubIcon size={13} strokeWidth={1.8} aria-hidden />
                                      {content.archiveSections[sub]}
                                      {sub === "referrals" && referred > 0 ? <span className={styles.soon}>{referred}</span> : null}
                                    </Link>
                                  </li>
                                ))}
                              </ul>
                            ) : null}
                            {area === "tasks" && taskSection ? (
                              <ul className={`${styles.subNav} ${styles.subNavInner}`}>
                                {visibleTaskSections(permissions, superuser).map(({ key: sub, icon: SubIcon, href: subHref }, subIndex) => (
                                  <li key={sub} style={{ "--i": subIndex } as React.CSSProperties}>
                                    <Link href={subHref} className={`${styles.subItem} ${styles.subLeaf}`}
                                      aria-current={taskSection === sub ? "page" : undefined} onClick={onClose}>
                                      <SubIcon size={13} strokeWidth={1.8} aria-hidden />
                                      {content.taskSections[sub]}
                                      {sub === "workflow" && waiting > 0 ? <span className={styles.soon}>{waiting}</span> : null}
                                    </Link>
                                  </li>
                                ))}
                              </ul>
                            ) : null}
                            {area === "inventory" && inventoryGroup ? (
                              <ul className={`${styles.subNav} ${styles.subNavInner}`}>
                                {inventoryGroupsFor(permissions, superuser).map((group, groupIndex) => (
                                  <li key={group.key} style={{ "--i": groupIndex } as React.CSSProperties}>
                                    <Link href={group.pages[0].href} className={`${styles.subItem} ${styles.subLeaf}`}
                                      aria-current={group.pages.length === 1 && inventoryPage === group.pages[0] ? "page" : undefined} onClick={onClose}>
                                      <group.icon size={13} strokeWidth={1.8} aria-hidden />
                                      {group.label[locale]}
                                    </Link>
                                    {group.key === inventoryGroup.key && group.pages.length > 1 ? (
                                      <ul className={`${styles.subNav} ${styles.subNavInner}`}>
                                        {group.pages.map((page, pageIndex) => (
                                          <li key={page.href} style={{ "--i": pageIndex } as React.CSSProperties}>
                                            <Link href={page.href} className={`${styles.subItem} ${styles.subLeaf}`}
                                              aria-current={inventoryPage === page ? "page" : undefined} onClick={onClose}>
                                              <page.icon size={12} strokeWidth={1.8} aria-hidden />
                                              {page.label[locale]}
                                            </Link>
                                          </li>
                                        ))}
                                      </ul>
                                    ) : null}
                                  </li>
                                ))}
                              </ul>
                            ) : null}
                            {area === "hr" && section ? (
                              <ul className={`${styles.subNav} ${styles.subNavInner}`}>
                                <li>
                                  <Link href={`${HR_PATH}/${section}`} className={styles.subItem} aria-current={!part ? "page" : undefined} onClick={onClose}>
                                    <SectionIcon size={14} strokeWidth={1.8} aria-hidden />
                                    {content.hr.sections[section].title}
                                  </Link>
                                </li>
                                {(HR_SUBS[section] ?? []).map(({ key: sub, icon: SubIcon }, subIndex) => (
                                  <li key={sub} style={{ "--i": subIndex + 1 } as React.CSSProperties}>
                                    <Link href={`${HR_PATH}/${section}?part=${sub}`} className={`${styles.subItem} ${styles.subLeaf}`}
                                      aria-current={part === sub ? "page" : undefined} onClick={onClose}>
                                      <SubIcon size={13} strokeWidth={1.8} aria-hidden />
                                      {content.hr.record.sections[sub]}
                                    </Link>
                                  </li>
                                ))}
                              </ul>
                            ) : null}
                          </li>
                        ))}
                      </ul>
                    ) : null}
                  </>
                ) : href ? (
                  <Link href={href} className={styles.navItem} aria-current={href === pathname ? "page" : undefined} onClick={onClose}>
                    <Icon size={20} strokeWidth={1.8} aria-hidden />
                    {content.nav[key]}
                  </Link>
                ) : (
                  <span className={styles.navItem} aria-disabled="true" title={content.notAvailable}>
                    <Icon size={20} strokeWidth={1.8} aria-hidden />
                    {content.nav[key]}
                    <span className={styles.soon}>{content.soon}</span>
                  </span>
                )}
              </li>
            ))}
          </ul>
        </nav>

        {/* القوس الذهبي في نهاية المحتوى: ينزل مع القائمة حين تنفتح أقسامها. */}
        <svg className={styles.sidebarArt} viewBox="0 0 130 125" fill="none" aria-hidden>
          <defs>
            <linearGradient id="sidebar-gold" x1="1" y1="0" x2="0" y2="1">
              <stop offset="0" style={{ stopColor: "var(--gold)", stopOpacity: 0.55 }} />
              <stop offset="0.5" style={{ stopColor: "var(--gold-soft)" }} />
              <stop offset="1" style={{ stopColor: "var(--gold)" }} />
            </linearGradient>
          </defs>
          <path d="M130 12A120 113 0 0 1 10 125H130Z" className={styles.sidebarArtFill} />
          <path d="M130 12A120 113 0 0 1 10 125" stroke="url(#sidebar-gold)" strokeWidth="4.5" strokeLinecap="round" />
        </svg>
      </aside>
    </>
  );
}
