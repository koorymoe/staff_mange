"use client";

import { CheckCheck } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { notificationsApi, type InboxSummary } from "@/lib/notifications";
import { relativeTime } from "@/lib/relative-time";
import styles from "../home.module.css";

export const NOTIFICATIONS_CHANGED = "notifications:changed";
const REFRESH_MS = 60_000;
const tones = { URGENT: "danger", IMPORTANT: "gold", NORMAL: "info" } as const;

export default function NotificationsMenu({ content, locale }: { content: Dictionary["home"]; locale: Locale }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [summary, setSummary] = useState<InboxSummary | null>(null);
  const box = useRef<HTMLDivElement>(null);

  const refresh = useCallback(() => {
    void notificationsApi.summary().then((result) => {
      if (result.ok) setSummary(result.data);
    });
  }, []);

  // --- تحديث دوري وعند العودة للصفحة ---
  useEffect(() => {
    refresh();
    // الصفحة المخفية (تبويب آخر أو شاشة مقفلة) لا تسأل الخادم؛ تحدّث فور العودة إليها.
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") refresh();
    }, REFRESH_MS);
    const onVisible = () => {
      if (document.visibilityState === "visible") refresh();
    };
    document.addEventListener("visibilitychange", onVisible);
    window.addEventListener("focus", refresh);
    window.addEventListener(NOTIFICATIONS_CHANGED, refresh);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("focus", refresh);
      window.removeEventListener(NOTIFICATIONS_CHANGED, refresh);
    };
  }, [refresh]);

  // --- الإغلاق بالنقر خارجاً أو Esc ---
  useEffect(() => {
    if (!open) return;
    const close = (event: MouseEvent | KeyboardEvent) => {
      if (event instanceof KeyboardEvent ? event.key === "Escape" : !box.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);

  async function openItem(id: number, unread: boolean) {
    setOpen(false);
    if (unread) await notificationsApi.read(id);
    refresh();
    router.push(`/notifications?open=${id}`);
  }

  async function readAll() {
    await notificationsApi.readAll();
    refresh();
    window.dispatchEvent(new Event(NOTIFICATIONS_CHANGED));
  }

  const unread = summary?.unread ?? 0;
  const badge = unread > 99 ? "99+" : String(unread);

  return (
    <div className={styles.menuBox} ref={box}>
      <button
        type="button"
        className={styles.iconButton}
        aria-label={unread ? `${content.notifications} (${unread} ${content.bell.unread})` : content.notifications}
        aria-expanded={open}
        aria-haspopup="dialog"
        onClick={() => setOpen((value) => !value)}
      >
        <span className={styles.emoji} aria-hidden>🔔</span>
        {unread ? <span className={styles.bellBadge}>{badge}</span> : null}
      </button>
      {open ? (
        <div className={styles.menuPanel} role="dialog" aria-label={content.bell.title}>
          <header className={styles.menuHeader}>
            <span>{content.bell.title}</span>
            {unread ? (
              <button type="button" className={styles.menuAction} onClick={() => void readAll()}>
                <CheckCheck size={15} aria-hidden />
                {content.bell.markAllRead}
              </button>
            ) : null}
          </header>
          {summary && summary.latest.length ? (
            <ul className={styles.bellList}>
              {summary.latest.map((item) => (
                <li key={item.id}>
                  <button type="button" className={styles.bellItem} data-unread={!item.read_at} onClick={() => void openItem(item.id, !item.read_at)}>
                    <span className={styles.alertDot} data-tone={tones[item.notification.priority]} aria-hidden />
                    <span className={styles.bellText}>
                      <span className={styles.itemTitle}>{item.notification.title}</span>
                      <span className={styles.itemText}>
                        {item.notification.sender_title || item.notification.sender_name} · {relativeTime(item.notification.publish_at, locale)}
                      </span>
                    </span>
                    {item.notification.priority !== "NORMAL" ? (
                      <span className={styles.bellPriority} data-tone={tones[item.notification.priority]}>
                        {item.notification.priority === "URGENT" ? content.bell.urgent : content.bell.important}
                      </span>
                    ) : null}
                  </button>
                </li>
              ))}
            </ul>
          ) : (
            <p className={styles.bellEmpty}>{content.bell.empty}</p>
          )}
          <Link href="/notifications" className={styles.bellFooter} onClick={() => setOpen(false)}>
            {content.bell.viewAll}
          </Link>
        </div>
      ) : null}
    </div>
  );
}
