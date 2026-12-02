import PreferenceControls from "@/components/PreferenceControls";
import { getPreferences } from "@/lib/preferences";
import BrandPanel from "./BrandPanel";
import LoginForm from "./LoginForm";
import Ornaments from "./Ornaments";
import styles from "./login.module.css";

const emailLoginEnabled = () => process.env.EMAIL_LOGIN_ENABLED === "true";
const phoneLoginEnabled = () => process.env.PHONE_LOGIN_ENABLED === "true";

export default async function LoginPage() {
  const { locale, dictionary } = await getPreferences();

  return (
    <main className={styles.page}>
      <Ornaments />

      <div className={styles.controls}>
        <PreferenceControls locale={locale} labels={dictionary.controls} />
      </div>

      <section className={styles.card}>
        <BrandPanel content={dictionary.brand} />
        <div className={styles.formPanel}>
          <LoginForm content={dictionary.login} emailLogin={emailLoginEnabled()} phoneLogin={phoneLoginEnabled()} />
        </div>
      </section>

      <p className={styles.help}>{dictionary.help}</p>
    </main>
  );
}
