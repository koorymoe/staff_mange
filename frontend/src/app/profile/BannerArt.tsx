import Image from "next/image";
import college from "../../../public/home/college.jpg";
import styles from "./banner-art.module.css";

/** صورة الكلية المتلاشية مع القوس الذهبي — نفس شكل بانر المعلومات الشخصية بكل بانرات الملف */
export default function BannerArt() {
  return (
    <span className={styles.clip} aria-hidden>
      <span className={styles.art}>
        <Image src={college} alt="" fill sizes="45vw" priority className={styles.image} />
      </span>
      <span className={styles.wave} />
    </span>
  );
}
