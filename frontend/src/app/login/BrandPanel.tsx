import { LockKeyhole, ShieldCheck, TriangleAlert } from "lucide-react";
import Image from "next/image";
import type { Dictionary } from "@/i18n/dictionaries";
import styles from "./login.module.css";

const tipIcons = [ShieldCheck, LockKeyhole, TriangleAlert];

export default function BrandPanel({ content }: { content: Dictionary["brand"] }) {
  return (
    <>
      <div className={styles.brandSurface} aria-hidden>
        <svg className={styles.brandArches} viewBox="0 0 400 460" fill="none">
          {[0, 34, 68].map((inset) => (
            <path
              key={inset}
              d={`M${inset} 460V${210 + inset * 0.6}C${inset} ${120 + inset} ${110 + inset * 0.4} ${60 + inset} 200 ${inset}C${290 - inset * 0.4} ${60 + inset} ${400 - inset} ${120 + inset} ${400 - inset} ${210 + inset * 0.6}V460`}
            />
          ))}
        </svg>
      </div>

      <header className={styles.brandHead}>
        <div className={styles.identity}>
          <Image src="/brand/asbat-mark-light.png" alt="" width={56} height={68} priority className={styles.logo} />
          <div>
            <p className={styles.collegeName}>{content.collegeName}</p>
            <p className={styles.collegeAlt} lang={content.collegeNameAlt.lang}>
              {content.collegeNameAlt.text}
            </p>
          </div>
        </div>

        <p className={styles.eyebrow}>{content.eyebrow}</p>
        <h1 className={styles.portalTitle}>{content.title}</h1>
        <p className={styles.intro}>{content.intro}</p>
      </header>

      <div className={styles.brandDetails}>
        <ul className={styles.tips}>
          {content.tips.map((tip, index) => {
            const Icon = tipIcons[index];
            return (
              <li key={tip.title} className={styles.tip} style={{ "--i": index } as React.CSSProperties}>
                <span className={styles.tipIcon}>
                  <Icon size={20} strokeWidth={1.7} aria-hidden />
                </span>
                <span>
                  <strong className={styles.tipTitle}>{tip.title}</strong>
                  <span className={styles.tipText}>{tip.text}</span>
                </span>
              </li>
            );
          })}
        </ul>

        <footer className={styles.brandFooter}>
          © {new Date().getFullYear()} — {content.footer}
        </footer>
      </div>
    </>
  );
}
