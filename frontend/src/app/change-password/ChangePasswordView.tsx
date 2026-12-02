"use client";

import { KeyRound, LogOut } from "lucide-react";
import Image from "next/image";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import PreferenceControls from "@/components/PreferenceControls";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { changeOwnPassword, fetchCurrentUser, signOut } from "@/lib/auth";
import styles from "../policies/policies.module.css";
import forms from "../contact-methods/contact-methods.module.css";

// --- تغيير كلمة المرور: إلزامي لمن أُعطي كلمة مرور من المدير، ومتاح لأي موظف يريد تغييرها ---

const TEXT = {
  ar: {
    title: "تغيير كلمة المرور", required: "كلمة المرور الحالية أعطتك إياها الإدارة. غيّرها بكلمة تعرفها أنت وحدك قبل استخدام النظام.",
    optional: "غيّر كلمة مرورك.", current: "كلمة المرور الحالية", next: "كلمة المرور الجديدة", repeat: "أعد كتابة الجديدة",
    hint: "8 أحرف على الأقل، ولا تكون أرقاماً فقط أو شائعة.", mismatch: "الكلمتان الجديدتان غير متطابقتين.",
    save: "تغيير وكمّل", saving: "جارٍ الحفظ…", failed: "تعذّر الحفظ، حاول مرة أخرى.", signOut: "تسجيل الخروج",
  },
  en: {
    title: "Change password", required: "Your current password was given by the administration. Replace it with one only you know before using the system.",
    optional: "Change your password.", current: "Current password", next: "New password", repeat: "Repeat the new password",
    hint: "At least 8 characters, not only digits or a common one.", mismatch: "The new passwords do not match.",
    save: "Change and continue", saving: "Saving…", failed: "Could not save, try again.", signOut: "Sign out",
  },
};

type Props = { locale: Locale; brand: Dictionary["brand"]; controls: Dictionary["controls"] };

export default function ChangePasswordView({ locale, brand, controls }: Props) {
  const text = TEXT[locale === "ar" ? "ar" : "en"];
  const router = useRouter();
  const [required, setRequired] = useState(true);
  const [values, setValues] = useState({ current: "", next: "", repeat: "" });
  const [errors, setErrors] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void fetchCurrentUser().then((result) => {
      if (result.status === "unauthenticated") router.replace("/login");
      else if (result.status === "ok") setRequired(Boolean(result.user.must_change_password));
    });
  }, [router]);

  const set = (field: keyof typeof values) => (event: { target: { value: string } }) =>
    setValues((current) => ({ ...current, [field]: event.target.value }));

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (values.next !== values.repeat) return setErrors([text.mismatch]);
    setBusy(true);
    setErrors([]);
    const result = await changeOwnPassword(values.current, values.next);
    setBusy(false);
    if (result.status === "ok") return router.replace("/");
    if (result.status === "unauthenticated") return router.replace("/login");
    if (result.status === "invalid") return setErrors(Object.values(result.fields).flat().map(String));
    setErrors([text.failed]);
  }

  return (
    <main className={styles.page}>
      <div className={styles.controls}>
        <PreferenceControls locale={locale} labels={controls} />
      </div>
      <div className={styles.brand}>
        <Image src="/brand/asbat-mark.png" alt="" width={40} height={49} priority />
        <span>{brand.collegeName}</span>
      </div>
      <section className={styles.card} aria-labelledby="password-title">
        <h1 id="password-title" className={styles.title}><KeyRound size={22} aria-hidden /> {text.title}</h1>
        <p className={styles.intro}>{required ? text.required : text.optional}</p>
        <form className={forms.form} onSubmit={submit}>
          <label className={forms.field}>
            <span>{text.current}</span>
            <input type="password" required autoComplete="current-password" value={values.current} onChange={set("current")} dir="ltr" />
          </label>
          <label className={forms.field}>
            <span>{text.next}</span>
            <input type="password" required minLength={8} autoComplete="new-password" value={values.next} onChange={set("next")} dir="ltr" />
            <small className={forms.hint}>{text.hint}</small>
          </label>
          <label className={forms.field}>
            <span>{text.repeat}</span>
            <input type="password" required minLength={8} autoComplete="new-password" value={values.repeat} onChange={set("repeat")} dir="ltr" />
          </label>
          {errors.length ? <p className={forms.error} role="alert">{errors.join(" ")}</p> : null}
          <div className={styles.actions}>
            <button type="submit" className={styles.submit} disabled={busy}>{busy ? text.saving : text.save}</button>
            <button type="button" className={styles.secondary} onClick={() => { signOut(); router.replace("/login"); }}>
              <LogOut size={16} aria-hidden /> {text.signOut}
            </button>
          </div>
        </form>
      </section>
    </main>
  );
}
