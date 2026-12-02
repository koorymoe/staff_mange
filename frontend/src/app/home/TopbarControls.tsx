"use client";

import { Check, ChevronDown, Globe, LogOut, UserRound } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { LOCALE_COOKIE, locales, type Dictionary, type Locale } from "@/i18n/dictionaries";
import { THEME_COOKIE, type Theme } from "@/lib/theme";
import { contactMethodsApi } from "@/lib/contact-methods";
import styles from "../home.module.css";

const ONE_YEAR = 60 * 60 * 24 * 365;

function setCookie(name: string, value: string) {
  document.cookie = `${name}=${value}; path=/; max-age=${ONE_YEAR}; samesite=lax`;
}

type HomeContent = Dictionary["home"];

// --- قائمة منسدلة تُغلق بالنقر خارجها أو Escape ---

function Menu({ button, label, className, children }: { button: ReactNode; label: string; className?: string; children: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => !ref.current?.contains(event.target as Node) && setOpen(false);
    const escape = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("mousedown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  return (
    <div ref={ref} className={styles.menuWrap}>
      <button type="button" className={className} aria-haspopup="menu" aria-expanded={open} aria-label={label} onClick={() => setOpen((value) => !value)}>
        {button}
      </button>
      {open ? <div className={styles.dropdown} role="menu">{children(() => setOpen(false))}</div> : null}
    </div>
  );
}

// --- اللغة ---

export function LanguageMenu({ locale, content, compact = false }: { locale: Locale; content: HomeContent; compact?: boolean }) {
  const router = useRouter();

  function choose(next: Locale) {
    if (next === locale) return;
    setCookie(LOCALE_COOKIE, next);
    router.refresh();
  }

  return (
    <Menu label={content.language.label} className={compact ? styles.footerLanguage : styles.iconButton}
      button={compact ? <><Globe size={15} strokeWidth={1.8} aria-hidden /><span>{content.language[locale]}</span><ChevronDown size={15} aria-hidden /></>
        : <span className={styles.emoji} aria-hidden>🌐</span>}>
      {(close) => locales.map((option) => (
        <button key={option} type="button" role="menuitemradio" aria-checked={option === locale} className={styles.dropdownItem} lang={option}
          onClick={() => { close(); choose(option); }}>
          {content.language[option]}
          {option === locale ? <Check size={15} aria-hidden /> : null}
        </button>
      ))}
    </Menu>
  );
}

// --- الوضع الفاتح والداكن ---

function currentTheme(): Theme {
  const root = document.documentElement;
  if (root.dataset.theme === "dark" || root.dataset.theme === "light") return root.dataset.theme;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  setCookie(THEME_COOKIE, theme);
}

// --- قائمة الحساب ---

export function AccountMenu({ name, email, roles, content, admin, onLogout }: { name: string; email: string; roles: string[]; content: HomeContent; admin: boolean; onLogout: () => void }) {
  return (
    <Menu label={content.accountMenu} className={styles.userChip}
      button={(
        <>
          <span className={styles.userAvatar} aria-hidden><UserRound size={19} strokeWidth={1.8} /></span>
          <span className={styles.userText}>
            <span className={styles.userName}>{name}</span>
            {roles.length ? <span className={styles.userRoles}>{roles.join(" · ")}</span> : null}
          </span>
          <ChevronDown className={styles.userCaret} size={15} aria-hidden />
        </>
      )}>
      {(close) => (
        <>
          <div className={styles.accountHead}>
            <b>{name}</b>
            {roles.length ? <small>{roles.join(" · ")}</small> : null}
          </div>
          <MyContact name={name} email={email} content={content} />
          {admin ? (
            <Link href="/system" role="menuitem" className={styles.dropdownItem} onClick={close}>
              <span className={styles.dropdownLabel}><span className={styles.menuEmoji} aria-hidden>🔑</span> {content.systemAdministration}</span>
            </Link>
          ) : null}
          <span className={styles.dropdownSeparator} role="separator" />
          <button type="button" role="menuitem" className={`${styles.dropdownItem} ${styles.dropdownDanger}`} onClick={() => { close(); onLogout(); }}>
            <LogOut className={styles.mirror} size={16} aria-hidden /> {content.logout}
          </button>
        </>
      )}
    </Menu>
  );
}

// --- قائمة الإعدادات ---

// الوضع الداكن والسياسات (اللغة لها زر 🌐 مستقل)؛ إعدادات النظام والخروج في قائمة الحساب.
export function SettingsMenu({ content, superuser }: { content: HomeContent; superuser: boolean }) {
  const [theme, setTheme] = useState<Theme | null>(null);

  function chooseTheme(next: Theme) {
    applyTheme(next);
    setTheme(next);
  }


  const active = theme ?? (typeof document === "undefined" ? "light" : currentTheme());

  return (
    <Menu label={content.settings} className={styles.iconButton} button={<span className={styles.emoji} aria-hidden>⚙️</span>}>
      {(close) => (
        <>
          <button type="button" role="menuitemcheckbox" aria-checked={active === "dark"} className={styles.dropdownItem}
            onClick={() => chooseTheme(active === "dark" ? "light" : "dark")}>
            <span className={styles.dropdownLabel}><span className={styles.menuEmoji} aria-hidden>🌙</span> {content.theme.dark}</span>
            <span className={styles.switch} aria-hidden />
          </button>
          <Link href={superuser ? "/policies/manage" : "/policies"} role="menuitem" className={styles.dropdownItem} onClick={close}>
            <span className={styles.dropdownLabel}><span className={styles.menuEmoji} aria-hidden>📄</span> {content.nav.policies}</span>
          </Link>
        </>
      )}
    </Menu>
  );
}

// الملف الشخصي المختصر: الاسم والموبايل والبريد فقط (الموبايل من وسائل الاتصال إن وُجد)
function MyContact({ name, email, content }: { name: string; email: string; content: HomeContent }) {
  const [phone, setPhone] = useState<string | null>(null);
  useEffect(() => {
    let alive = true;
    void contactMethodsApi.list().then((result) => {
      if (!alive || !result.ok) return;
      const row = result.data.find((method) => method.is_active && /phone|mobile|موبايل|هاتف/i.test(`${method.contact_method_type.code} ${method.contact_method_type.name_ar ?? ""}`));
      setPhone(row?.resolved_value || row?.value || "");
    }).catch(() => undefined);
    return () => { alive = false; };
  }, []);
  return (
    <dl className={styles.myContact} aria-label={content.myProfile}>
      <div><dt><span aria-hidden>👤</span> {content.contact.name}</dt><dd>{name}</dd></div>
      <div><dt><span aria-hidden>📱</span> {content.contact.phone}</dt><dd dir="ltr">{phone || "—"}</dd></div>
      <div><dt><span aria-hidden>✉️</span> {content.contact.email}</dt><dd dir="ltr">{email || "—"}</dd></div>
    </dl>
  );
}
