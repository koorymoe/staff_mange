"use client";

import { ArrowLeft, Check, LoaderCircle, LogOut } from "lucide-react";
import { IBM_Plex_Sans_Arabic } from "next/font/google";
import Image from "next/image";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import PreferenceControls from "@/components/PreferenceControls";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import {
  acceptPolicies,
  fetchCurrentUser,
  fetchMyPolicies,
  fetchPendingPolicies,
  signOut,
  type PendingPoliciesResult,
  type MyPolicy,
  type PendingPolicy,
} from "@/lib/auth";
import styles from "./policies.module.css";

const policyFont = IBM_Plex_Sans_Arabic({ subsets: ["arabic", "latin"], weight: ["400", "500", "600"], display: "swap" });

type State =
  | { status: "loading" }
  | { status: "unavailable" }
  | { status: "ready"; policies: PendingPolicy[] }
  // ماكو شي معلّق: نعرض السياسات النافذة للقراءة بدل ما نرجّعه للرئيسية
  | { status: "read"; policies: MyPolicy[] };

type Props = {
  locale: Locale;
  content: Dictionary["policies"];
  brand: Dictionary["brand"];
  controls: Dictionary["controls"];
};

export default function PoliciesView({ locale, content, brand, controls }: Props) {
  const router = useRouter();
  const [state, setState] = useState<State>({ status: "loading" });
  const [confirmed, setConfirmed] = useState<ReadonlySet<number>>(new Set());
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");

  const apply = useCallback(
    async (result: PendingPoliciesResult) => {
      if (result.status === "unauthenticated") {
        router.replace("/login");
        return;
      }
      if (result.status === "unavailable") {
        setState({ status: "unavailable" });
        return;
      }
      if (result.policies.length === 0) {
        const mine = await fetchMyPolicies();
        setState(mine ? { status: "read", policies: mine } : { status: "unavailable" });
        return;
      }
      setConfirmed(new Set());
      setState({ status: "ready", policies: result.policies });
    },
    [router],
  );

  useEffect(() => {
    let active = true;
    fetchPendingPolicies().then((result) => {
      if (active) apply(result);
    });
    return () => {
      active = false;
    };
  }, [apply]);

  async function reload() {
    apply(await fetchPendingPolicies());
  }

  function toggle(id: number) {
    setConfirmed((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function retry() {
    setState({ status: "loading" });
    reload();
  }

  function logout() {
    signOut();
    router.replace("/login");
  }

  async function accept(policies: PendingPolicy[]) {
    setSubmitting(true);
    setError("");
    const result = await acceptPolicies(policies.map((policy) => policy.id));

    if (result.status === "unauthenticated") {
      router.replace("/login");
      return;
    }
    if (result.status === "ok") {
      const me = await fetchCurrentUser();
      if (me.status === "unauthenticated") {
        router.replace("/login");
        return;
      }
      if (me.status === "ok" && !me.user.has_pending_policies) {
        router.replace("/");
        return;
      }
    }
    setSubmitting(false);
    if (result.status === "rejected") setError(content.rejected);
    else if (result.status === "unavailable") setError(content.unavailable);
    await reload();
  }

  const header = (
    <>
      <div className={styles.controls}>
        <PreferenceControls locale={locale} labels={controls} />
      </div>
      <div className={styles.brand}>
        <Image src="/brand/asbat-mark.png" alt="" width={40} height={49} priority />
        <span>{brand.collegeName}</span>
      </div>
    </>
  );

  if (state.status === "read") {
    const date = (value: string) => new Date(value).toLocaleDateString(locale === "ar" ? "ar-IQ" : "en-GB");
    return (
      <main className={styles.page}>
        {header}
        <section className={styles.card} aria-labelledby="policies-title">
          <h1 id="policies-title" className={styles.title}>
            {content.readTitle}
          </h1>
          <p className={styles.intro}>{state.policies.length ? content.readIntro : content.empty}</p>
          <ol className={`${styles.list} ${policyFont.className}`}>
            {state.policies.map((policy) => (
              <li key={policy.id} className={styles.policy} data-confirmed={policy.accepted_at ? true : undefined}>
                <div className={styles.policyHead}>
                  <h2 className={styles.policyTitle}>{policy.title}</h2>
                  <span className={styles.version}>{content.version.replace("{version}", String(policy.version))}</span>
                </div>
                <p className={styles.policyText}>{policy.content}</p>
                <p className={styles.progress}>
                  {policy.accepted_at ? content.acceptedOn.replace("{date}", date(policy.accepted_at)) : content.notAccepted}
                </p>
              </li>
            ))}
          </ol>
          <div className={styles.actions}>
            <button type="button" className={styles.secondary} onClick={() => router.push("/")}>
              {content.back}
            </button>
          </div>
        </section>
      </main>
    );
  }

  if (state.status !== "ready") {
    return (
      <main className={styles.page}>
        {header}
        <div className={styles.status} role={state.status === "loading" ? "status" : "alert"}>
          {state.status === "loading" ? (
            <>
              <LoaderCircle className={styles.spinner} size={22} aria-hidden />
              {content.loading}
            </>
          ) : (
            <>
              {content.unavailable}
              <button type="button" className={styles.secondary} onClick={retry}>
                {content.retry}
              </button>
            </>
          )}
        </div>
      </main>
    );
  }

  const { policies } = state;
  const allConfirmed = policies.every((policy) => confirmed.has(policy.id));
  const progress = content.progress
    .replace("{done}", String(policies.filter((policy) => confirmed.has(policy.id)).length))
    .replace("{total}", String(policies.length));

  return (
    <main className={styles.page}>
      {header}
      <section className={styles.card} aria-labelledby="policies-title">
        <h1 id="policies-title" className={styles.title}>
          {content.title}
        </h1>
        <p className={styles.intro}>{content.intro}</p>

        <ol className={`${styles.list} ${policyFont.className}`}>
          {policies.map((policy) => (
            <li key={policy.id} className={styles.policy} data-confirmed={confirmed.has(policy.id) || undefined}>
              <div className={styles.policyHead}>
                <h2 className={styles.policyTitle}>{policy.title}</h2>
                <span className={styles.version}>{content.version.replace("{version}", String(policy.version))}</span>
              </div>
              <p className={styles.policyText}>{policy.content}</p>
              <label className={styles.checkbox}>
                <input
                  type="checkbox"
                  checked={confirmed.has(policy.id)}
                  onChange={() => toggle(policy.id)}
                  disabled={submitting}
                />
                <span className={styles.checkboxBox} aria-hidden>
                  <Check size={14} strokeWidth={3} />
                </span>
                {content.confirm}
              </label>
            </li>
          ))}
        </ol>

        <div className={styles.footer}>
          {error && (
            <p className={styles.error} role="alert">
              {error}
            </p>
          )}
          <div className={styles.actions}>
            <button
              type="button"
              className={styles.submit}
              disabled={!allConfirmed || submitting}
              onClick={() => accept(policies)}
            >
              {submitting ? (
                <>
                  <LoaderCircle className={styles.spinner} size={20} aria-hidden />
                  {content.accepting}
                </>
              ) : (
                <>
                  {content.accept}
                  <ArrowLeft className={styles.arrow} size={20} strokeWidth={2} aria-hidden />
                </>
              )}
            </button>
            <span className={styles.progress} aria-live="polite">
              {progress}
            </span>
            <button type="button" className={styles.secondary} onClick={logout}>
              <LogOut className={styles.mirror} size={18} strokeWidth={1.8} aria-hidden />
              {content.logout}
            </button>
          </div>
        </div>
      </section>
    </main>
  );
}
