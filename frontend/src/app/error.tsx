"use client";

import { House, RotateCcw, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import StatusPage from "@/components/status/StatusPage";
import styles from "@/components/status/status.module.css";

// صفحة الخطأ تعمل في المتصفح ولا تقرأ تفضيلات الخادم، فتأخذ اللغة من وسم الصفحة نفسه.
const TEXT = {
  ar: { title: "حدث خطأ غير متوقع", text: "تعذّر عرض هذه الصفحة. أعد المحاولة، وإن تكرر الخطأ فأبلغ شعبة تقنيات المعلومات.", retry: "إعادة المحاولة", home: "العودة إلى الرئيسية" },
  en: { title: "Something went wrong", text: "This page could not be shown. Try again, and if it happens again tell the IT division.", retry: "Try again", home: "Back to home" },
};

export default function ErrorPage({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const [text] = useState(() => (typeof document !== "undefined" && document.documentElement.lang === "en" ? TEXT.en : TEXT.ar));
  useEffect(() => {
    console.error(error);
  }, [error]);
  return (
    <StatusPage icon={TriangleAlert} code={error.digest} title={text.title} text={text.text}>
      <button type="button" className={styles.primary} onClick={reset}><RotateCcw size={16} aria-hidden /> {text.retry}</button>
      <Link href="/" className={styles.secondary}><House size={16} aria-hidden /> {text.home}</Link>
    </StatusPage>
  );
}
