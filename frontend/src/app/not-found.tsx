import { House, SearchX } from "lucide-react";
import Link from "next/link";
import StatusPage from "@/components/status/StatusPage";
import styles from "@/components/status/status.module.css";
import { getPreferences } from "@/lib/preferences";

export async function generateMetadata() {
  const { dictionary } = await getPreferences();
  return { title: `${dictionary.status.notFoundTitle} — ${dictionary.brand.collegeName}` };
}

export default async function NotFound() {
  const { dictionary } = await getPreferences();
  const text = dictionary.status;
  return (
    <StatusPage icon={SearchX} code="404" title={text.notFoundTitle} text={text.notFoundText}>
      <Link href="/" className={styles.primary}><House size={16} aria-hidden /> {text.home}</Link>
    </StatusPage>
  );
}
