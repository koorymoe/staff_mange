import styles from "@/components/status/status.module.css";

// هيكل مؤقت أثناء تحميل الصفحة التالية، بدل شاشة فارغة.
export default function Loading() {
  return (
    <div className={styles.skeleton} role="status" aria-busy="true" aria-label="…">
      <div className={styles.bar} style={{ width: "30%" }} />
      <div className={styles.bar} style={{ width: "55%" }} />
      <div className={`${styles.bar} ${styles.block}`} />
      <div className={`${styles.bar} ${styles.block}`} />
    </div>
  );
}
