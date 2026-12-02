"use client";

import { Activity, LoaderCircle, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { fetchHealth, type ServiceHealth } from "@/lib/health";
import styles from "../home.module.css";

type Content = Dictionary["home"]["serviceStatus"];
type State = { status: "checking" } | (ServiceHealth & { checkedAt: Date });

export default function ServiceStatus({ content, locale }: { content: Content; locale: Locale }) {
  const [state, setState] = useState<State>({ status: "checking" });

  const check = useCallback(async () => {
    setState({ status: "checking" });
    const health = await fetchHealth();
    setState({ ...health, checkedAt: new Date() });
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void check();
  }, [check]);

  const time = state.status === "checking" ? null : state.checkedAt.toLocaleTimeString(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB");

  return (
    <section className={`${styles.panel} ${styles.serviceStatus}`} aria-labelledby="service-status-title">
      <header className={styles.panelHeader}>
        <h2 id="service-status-title" className={styles.panelTitle}>
          <Activity className={styles.goldIcon} size={20} strokeWidth={1.8} aria-hidden />
          {content.title}
        </h2>
        <button
          type="button"
          className={styles.iconButton}
          onClick={() => void check()}
          disabled={state.status === "checking"}
          aria-label={content.recheck}
          title={content.recheck}
        >
          <RefreshCw size={18} aria-hidden />
        </button>
      </header>
      <p className={styles.serviceLine} role="status">
        {state.status === "checking" ? (
          <>
            <LoaderCircle className={styles.spinner} size={18} aria-hidden />
            {content.checking}
          </>
        ) : (
          <>
            <span className={styles.alertDot} data-tone={state.status} aria-hidden />
            {content[state.status]}
          </>
        )}
      </p>
      {time ? <p className={styles.itemText}>{content.checkedAt.replace("{time}", time)}</p> : null}
      <p className={styles.itemText}>{content.scope}</p>
    </section>
  );
}
