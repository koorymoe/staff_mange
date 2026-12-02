import { Bell, ChevronLeft, House, Zap } from "lucide-react";
import { PageBanner } from "../profile/DocumentsHome";
import Image from "next/image";
import Link from "next/link";
import college from "../../../public/home/college.jpg";
import UniversityCalendar from "./UniversityCalendar";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { notificationsApi, type InboxItem } from "@/lib/notifications";
import { hasPermission, PERMISSIONS, type Permissions } from "@/lib/permissions";
import { relativeTime } from "@/lib/relative-time";
import { useEffect, useState } from "react";
import styles from "../home.module.css";
import { hasNoPermissions, quickActions, visibleItems } from "./navigation";
import RecentActivity from "./RecentActivity";
import SummaryCards from "./SummaryCards";
import TasksCard from "./TasksCard";

type HomeContent = Dictionary["home"];

type Props = {
  content: HomeContent;
  locale: Locale;
  name: string;
  permissions: Permissions;
  superuser: boolean;
};

export default function Dashboard({ content, locale, name, permissions, superuser }: Props) {
  const canSeeActivity = superuser || hasPermission(permissions, PERMISSIONS.viewAudit);
  // «إرسال إشعار» لمن يسمح له الخادم بالإرسال فقط.
  const [canSend, setCanSend] = useState(false);
  useEffect(() => {
    let current = true;
    void notificationsApi.options().then((result) => {
      if (current && result.ok) setCanSend(result.data.can_send);
    });
    return () => {
      current = false;
    };
  }, []);
  // الموظف بلا صلاحيات: المهام مخفية من القائمة، فتنخفي بطاقاتها هنا أيضاً
  const basic = hasNoPermissions(permissions, superuser);
  const services = fewServices(visibleItems(quickActions, permissions, superuser).filter((item) => item.key !== "sendNotice" || canSend));

  if (basic) {
    return (
      <div className={`${styles.dashboard} ${styles.board}`}>
        <div className={styles.welcomeBanner}>
          <PageBanner title={`${content.welcome} ${name}`} subtitle={`${content.brand.college} · ${content.brand.together}`} icon={House} />
        </div>
        <SummaryCards content={content} locale={locale} showTasks={false} />
        <div className={styles.basicRow}>
          <LatestNotifications content={content} locale={locale} />
          <UniversityCalendar content={content.calendar} locale={locale} />
        </div>
      </div>
    );
  }

  return (
    <div className={`${styles.dashboard} ${styles.board}`}>
      {/* ترحيب بالموظف الداخل، وصورة الكلية تتلاشى في الأخضر */}
      <div className={styles.welcomeBanner}>
        <PageBanner title={`${content.welcome} ${name}`} subtitle={`${content.brand.college} · ${content.brand.together}`} icon={House} />
      </div>

      {/* كل شخص يرى ما يخصه: الإحصائيات فقط لمن يسمح له الخادم */}
      <SummaryCards content={content} locale={locale} showTasks={!basic} />

      <div className={styles.mainColumn}>
        {services.length ? (
          <section className={`${styles.panel} ${styles.quickPanel}`} aria-labelledby="quick-title">
            <span className={styles.quickPhoto} aria-hidden>
              <Image src={college} alt="" fill sizes="320px" className={styles.quickImage} />
            </span>
            <h2 id="quick-title" className={styles.quickTitle}>
              <Zap className={styles.goldIcon} size={20} strokeWidth={1.8} aria-hidden />
              {content.quickActions.title}
            </h2>
            <ul className={styles.serviceGrid}>
              {services.map(({ key, icon: Icon, href }) => (
                <li key={key}>
                  {href ? (
                    <Link href={href} className={styles.serviceTile}>
                      <Icon size={22} strokeWidth={1.7} aria-hidden />
                      <span>{content.quickActions[key]}</span>
                    </Link>
                  ) : (
                    <span className={styles.serviceTile} aria-disabled="true" title={content.notAvailable}>
                      <Icon size={22} strokeWidth={1.7} aria-hidden />
                      <span>{content.quickActions[key]}</span>
                      <span className={styles.soon}>{content.soon}</span>
                    </span>
                  )}
                </li>
              ))}
            </ul>
          </section>
        ) : null}
        <div className={styles.pairRow}>
          {basic ? null : <TasksCard content={content} locale={locale} />}
          <LatestNotifications content={content} locale={locale} />
        </div>
      </div>

      <aside className={styles.sideColumn}>
        <UniversityCalendar content={content.calendar} locale={locale} />
        {/* أحدث النشاطات: للمدير العام ولمن مُنح صلاحية السجل فقط. */}
        {canSeeActivity ? <RecentActivity content={content} locale={locale} superuser={canSeeActivity} /> : null}
        <section className={styles.brandCard} aria-label={content.brand.college}>
          <span className={styles.brandPhoto} aria-hidden>
            <Image src={college} alt="" fill sizes="320px" className={styles.quickImage} />
          </span>
          <p className={styles.brandName}>{content.brand.college}</p>
          <p className={styles.brandMotto}>{content.brand.motto}</p>
        </section>
      </aside>
    </div>
  );
}

// --- الخدمات العاملة أولاً، ومعها خدمتان قريباً على الأكثر ---

function fewServices<T extends { href?: string }>(items: T[]) {
  return [...items.filter((item) => item.href), ...items.filter((item) => !item.href).slice(0, 2)];
}

// --- أحدث الإشعارات (بيانات حقيقية) ---

function LatestNotifications({ content, locale }: { content: HomeContent; locale: Locale }) {
  const [items, setItems] = useState<InboxItem[] | "error" | null>(null);

  useEffect(() => {
    let current = true;
    void notificationsApi.summary().then((result) => current && setItems(result.ok ? result.data.latest.slice(0, 4) : "error"));
    return () => {
      current = false;
    };
  }, []);

  return (
    <section className={styles.panel} aria-labelledby="latest-title">
      <header className={styles.panelHeader}>
        <h2 id="latest-title" className={styles.panelTitle}>
          <Bell className={styles.goldIcon} size={19} strokeWidth={1.8} aria-hidden />
          {content.latest.title}
        </h2>
        <Link href="/notifications" className={styles.panelLink}>
          {content.latest.viewAll}
          <ChevronLeft className={styles.flip} size={15} aria-hidden />
        </Link>
      </header>
      {items === null ? <p className={styles.itemText}>{content.activity.loading}</p> : null}
      {items === "error" ? <p className={styles.itemText}>{content.latest.unavailable}</p> : null}
      {Array.isArray(items) && !items.length ? <p className={styles.itemText}>{content.latest.empty}</p> : null}
      {Array.isArray(items) && items.length ? (
        <ul className={styles.alertList}>
          {items.map((item) => (
            <li key={item.id}>
              <Link href={`/notifications?open=${item.id}`} className={styles.latestItem}>
                <span className={styles.alertDot} data-tone={item.read_at ? "ok" : item.notification.priority === "NORMAL" ? "gold" : "unreachable"} aria-hidden />
                <span className={styles.latestText}>
                  <span className={styles.itemTitle}>{item.notification.title}</span>
                  <span className={styles.itemText}>{item.notification.sender_title || item.notification.sender_name}</span>
                </span>
                <time className={styles.latestTime} dateTime={item.notification.publish_at}>{relativeTime(item.notification.publish_at, locale)}</time>
              </Link>
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}

