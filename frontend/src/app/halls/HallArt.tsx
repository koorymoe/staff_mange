import Image from "next/image";
import hero from "../../../public/halls/hero.webp";
import styles from "./halls.module.css";

// صورة القاعة في جهة اللافتة المقابلة للنص؛ تتلاشى نحو النص، وألوانها مقرَّبة من ألوان النظام بالـ CSS.
export default function HallArt() {
  return (
    <div className={styles.heroPhoto} aria-hidden>
      <Image src={hero} alt="" fill sizes="(max-width: 860px) 100vw, 60vw" priority className={styles.heroImage} />
    </div>
  );
}
