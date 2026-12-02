import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import styles from "./status.module.css";

// صفحة حالة كاملة (غير موجودة، خطأ): الشعار والأيقونة والعنوان والشرح والأزرار، بنمط الأسباط.
export default function StatusPage({ icon: Icon, code, title, text, children }: {
  icon: LucideIcon; code?: string; title: string; text: string; children?: ReactNode;
}) {
  return (
    <main className={styles.page}>
      <section className={styles.card} aria-labelledby="status-title">
        <span className={styles.icon} aria-hidden><Icon size={34} strokeWidth={1.6} /></span>
        {code ? <span className={styles.code} dir="ltr">{code}</span> : null}
        <h1 id="status-title" className={styles.title}>{title}</h1>
        <p className={styles.text}>{text}</p>
        {children ? <div className={styles.actions}>{children}</div> : null}
      </section>
    </main>
  );
}
