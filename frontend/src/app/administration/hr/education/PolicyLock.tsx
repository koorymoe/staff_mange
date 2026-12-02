"use client";

import { LoaderCircle, Lock, Unlock } from "lucide-react";
import { useEffect, useState } from "react";
import { hrApi, type PolicySection } from "@/lib/hr";
import styles from "./academic.module.css";

// --- تنبيه «القسم مقفول على الموظفين» حين يكون كذلك فعلاً، مع زر تفعيل لمدير السياسة (والخادم يقرر الصلاحية) ---

export default function PolicyLock({ section, locked, locale, onEnabled }: {
  section: PolicySection; locked: boolean; locale: "ar" | "en"; onEnabled: () => void;
}) {
  const ar = locale === "ar";
  const [canManage, setCanManage] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!locked) return;
    let live = true;
    void hrApi.policy().then((result) => { if (live && result.ok) setCanManage(result.data.can_manage); });
    return () => { live = false; };
  }, [locked]);

  if (!locked) return null;
  return (
    <div className={styles.locked}>
      <Lock size={16} aria-hidden />
      <span>{ar ? "هذا القسم مقفول على الموظفين حسب سياسة الملف؛ الموارد البشرية تضيف فيه." : "This section is closed to staff by the profile policy."}</span>
      {canManage ? (
        <button type="button" className={styles.primary} disabled={busy} onClick={async () => {
          setBusy(true);
          const result = await hrApi.savePolicy({ [section]: "direct" });
          setBusy(false);
          if (result.ok) onEnabled();
        }}>
          {busy ? <LoaderCircle size={15} className={styles.spin} aria-hidden /> : <Unlock size={15} aria-hidden />}
          {ar ? "فعّل الإضافة للموظفين" : "Let staff add here"}
        </button>
      ) : null}
    </div>
  );
}
