"use client";

import { ArrowRight, LoaderCircle, LifeBuoy, Menu, Search } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { fetchCurrentUser, signOut, type CurrentUser, type CurrentUserResult } from "@/lib/auth";
import { clearAllDrafts } from "@/lib/drafts";
import { hasPermission, PERMISSIONS, permissionsOf, type Permissions } from "@/lib/permissions";
import styles from "../home.module.css";

const TRAIL_KEY = "asbat-nav-trail";
import { areasFor } from "../administration/areas";
import { navItems, searchHint, searchItems, visibleItems } from "./navigation";

// --- زر الصعود: كل صفحة تعرف أين أعلاها، فيرجع المستخدم خطوة في الهيكل لا إلى البداية ---
const UNDER_ADMINISTRATION = new Set(["users", "roles", "audit", "organisation", "policies", "archive", "inventory"]);

export function parentOf(pathname: string): string | null {
  const parts = pathname.split("/").filter(Boolean);
  if (!parts.length) return null;
  if (parts.length === 1) return UNDER_ADMINISTRATION.has(parts[0]) ? "/administration" : "/";
  return `/${parts.slice(0, -1).join("/")}`;
}
import ContentSearch from "./ContentSearch";
import NotificationsMenu from "./NotificationsMenu";
import Sidebar from "./Sidebar";
import { AccountMenu, LanguageMenu, SettingsMenu } from "./TopbarControls";

type State = { status: "loading" } | { status: "unavailable" } | { status: "ready"; user: CurrentUser };

const DRAWER_QUERY = "(max-width: 1023px)";
const SIDEBAR_HIDDEN_KEY = "asbat.sidebarHidden";

function subscribeToDrawerQuery(onChange: () => void) {
  const query = window.matchMedia(DRAWER_QUERY);
  query.addEventListener("change", onChange);
  return () => query.removeEventListener("change", onChange);
}

function readSidebarHidden() {
  try {
    return typeof window !== "undefined" && window.localStorage.getItem(SIDEBAR_HIDDEN_KEY) === "1";
  } catch {
    return false;
  }
}

function roleNames(user: CurrentUser) {
  return user.user_types.map((userType) => userType.name);
}

export type ShellDictionary = Pick<Dictionary, "home" | "brand" | "controls">;

type Props = {
  locale: Locale;
  dictionary: ShellDictionary;
  children: (session: { user: CurrentUser; permissions: Permissions }) => ReactNode;
};

export default function AppShell({ locale, dictionary, children }: Props) {
  const { home: content, brand } = dictionary;
  const pathname = usePathname();
  const up = parentOf(pathname);
  const router = useRouter();
  // سهم الرجوع: خطوة واحدة للخلف في تنقّل المستخدم داخل النظام؛ وإن فُتحت الصفحة مباشرة (لا تاريخ) فإلى الصفحة الأم.
  useEffect(() => {
    try {
      const stack: string[] = JSON.parse(sessionStorage.getItem(TRAIL_KEY) ?? "[]");
      if (stack[stack.length - 1] === pathname) return;
      if (stack[stack.length - 2] === pathname) stack.pop();
      else stack.push(pathname);
      sessionStorage.setItem(TRAIL_KEY, JSON.stringify(stack.slice(-50)));
    } catch {
      // التخزين غير متاح: يبقى الرجوع إلى الصفحة الأم
    }
  }, [pathname]);
  const goBack = (event: React.MouseEvent) => {
    try {
      const stack: string[] = JSON.parse(sessionStorage.getItem(TRAIL_KEY) ?? "[]");
      // الرجوع إلى الصفحة السابقة نفسها، لا إلى كل تبويب أو تصفية ضُغطت فيها (تغيّر الاستعلام وحده لا يُحسب خطوة).
      if (stack.length > 1 && stack[stack.length - 1] === pathname) {
        event.preventDefault();
        router.push(stack[stack.length - 2]);
      }
    } catch {
      // الرابط العادي إلى الصفحة الأم
    }
  };
  const [state, setState] = useState<State>({ status: "loading" });
  const [menuOpen, setMenuOpen] = useState(false);
  const [query, setQuery] = useState("");
  const searchInput = useRef<HTMLInputElement>(null);
  // Ctrl+K (أو ⌘K) أو «/» يفتح البحث من أي صفحة.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const typing = event.target instanceof HTMLElement && (event.target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(event.target.tagName));
      if (((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") || (event.key === "/" && !typing)) {
        event.preventDefault();
        searchInput.current?.focus();
        searchInput.current?.select();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  const [sidebarHidden, setSidebarHidden] = useState(readSidebarHidden);
  const isDrawer = useSyncExternalStore(subscribeToDrawerQuery, () => window.matchMedia(DRAWER_QUERY).matches, () => false);
  const closeMenu = useCallback(() => setMenuOpen(false), []);

  function toggleSidebar() {
    if (isDrawer) {
      setMenuOpen((open) => !open);
      return;
    }
    const hidden = !sidebarHidden;
    setSidebarHidden(hidden);
    try {
      window.localStorage.setItem(SIDEBAR_HIDDEN_KEY, hidden ? "1" : "0");
    } catch {
    }
  }

  const applyResult = useCallback(
    (result: CurrentUserResult) => {
      if (result.status === "unauthenticated") {
        router.replace("/login");
        return;
      }
      if (result.status === "ok" && result.user.must_change_password) {
        router.replace("/change-password");
        return;
      }
      if (result.status === "ok" && result.user.has_pending_policies) {
        router.replace("/policies");
        return;
      }
      setState(result.status === "ok" ? { status: "ready", user: result.user } : { status: "unavailable" });
    },
    [router],
  );

  useEffect(() => {
    let active = true;
    fetchCurrentUser().then((result) => active && applyResult(result));
    return () => {
      active = false;
    };
  }, [applyResult]);

  function retry() {
    setState({ status: "loading" });
    fetchCurrentUser().then(applyResult);
  }

  function logout() {
    // مسودات النماذج المحلية لا تبقى لمن يستعمل الجهاز بعده.
    clearAllDrafts();
    signOut();
    router.replace("/login");
  }

  if (state.status === "loading") {
    return (
      <main className={styles.statusPage}>
        <p className={styles.status} role="status">
          <LoaderCircle className={styles.spinner} size={22} aria-hidden />
          {content.loading}
        </p>
      </main>
    );
  }

  if (state.status === "unavailable") {
    return (
      <main className={styles.statusPage}>
        <div className={styles.status} role="alert">
          {content.unavailable}
          <button type="button" className={styles.secondaryButton} onClick={retry}>
            {content.retry}
          </button>
        </div>
      </main>
    );
  }

  const { user } = state;
  const permissions = permissionsOf(user);
  const allowed = visibleItems(navItems, permissions, user.is_superuser === true, areasFor(permissions, user.is_superuser === true).length > 0);
  const results = searchItems(allowed, (item) => content.nav[item.key], query);
  const roles = roleNames(user);

  return (
    <div className={styles.shell} data-sidebar-hidden={sidebarHidden || undefined}>
      <Sidebar
        content={content}
        brand={brand}
        locale={locale}
        permissions={permissions}
        superuser={user.is_superuser === true}
        open={menuOpen}
        onClose={closeMenu}
      />

      <div className={styles.main}>
        <header className={styles.topbar}>
          <button
            type="button"
            className={`${styles.iconButton} ${styles.menuButton}`}
            onClick={toggleSidebar}
            aria-label={(isDrawer ? menuOpen : !sidebarHidden) ? content.closeMenu : content.openMenu}
            aria-expanded={isDrawer ? menuOpen : !sidebarHidden}
            aria-controls="sidebar"
          >
            <Menu size={21} aria-hidden />
          </button>
          <Image src="/brand/asbat-mark.png" alt={brand.collegeName} width={30} height={37} className={styles.topbarMark} />

          <div className={styles.searchBox}>
            <label className={styles.search}>
              <Search size={18} strokeWidth={1.9} aria-hidden />
              <input
                ref={searchInput}
                type="search"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Escape") {
                    setQuery("");
                    event.currentTarget.blur();
                  }
                  if (event.key === "Enter" && results[0]?.href) {
                    router.push(results[0].href);
                    setQuery("");
                  }
                }}
                placeholder={searchHint(allowed, (item) => content.nav[item.key], locale)}
                aria-label={content.search}
                aria-expanded={query.trim() !== ""}
                aria-controls="search-results"
                role="combobox"
                autoComplete="off"
              />
            </label>
            {query.trim() ? (
              <ul id="search-results" className={styles.searchResults} role="listbox">
                {results.length ? (
                  results.map(({ key, href, icon: Icon }, index) => (
                    <li key={key} role="option" aria-selected={index === 0}>
                      <Link href={href!} data-active={index === 0 || undefined} onClick={() => setQuery("")}>
                        <Icon size={18} strokeWidth={1.8} aria-hidden />
                        {content.nav[key]}
                      </Link>
                    </li>
                  ))
                ) : query.trim().length < 2 ? (
                  <li className={styles.searchEmpty}>{content.searchEmpty}</li>
                ) : null}
                <ContentSearch query={query} locale={locale} onPick={() => setQuery("")} />
              </ul>
            ) : null}
          </div>

          <div className={styles.topbarActions}>
            <NotificationsMenu content={content} locale={locale} />
            <LanguageMenu locale={locale} content={content} />
            <SettingsMenu content={content} superuser={user.is_superuser === true} />
          </div>

          <AccountMenu name={user.display_name} email={user.email} roles={roles} content={content} onLogout={logout}
            admin={user.is_superuser === true || hasPermission(permissions, PERMISSIONS.systemAdministration)} />
        </header>

        <main className={styles.content}>
          {up ? (
            <Link href={up} className={styles.upButton} aria-label={content.goUp} title={content.goUp} onClick={goBack}>
              <ArrowRight size={18} strokeWidth={2.2} aria-hidden />
            </Link>
          ) : null}
          {children({ user, permissions })}
          <footer className={styles.footer}>
            <span>© {new Date().getFullYear()} {brand.collegeName}</span>
            <span className={styles.footerLine} aria-hidden />
            <LanguageMenu locale={locale} content={content} compact />
          </footer>
        </main>
        {/* الدعم التقني: لكل موظف، يرسل منه ملاحظاته ومشاكله على النظام */}
        <Link href="/support" className={styles.chatFab} title={content.nav.support}>
          <LifeBuoy size={20} strokeWidth={1.8} aria-hidden />
          <span className={styles.chatLabel}>{content.nav.support}</span>
        </Link>
      </div>
    </div>
  );
}
