"use client";

import Image from "next/image";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { commendationsApi, localName, type CommendationDetail } from "@/lib/commendations";
import styles from "./print.module.css";

type Content = Dictionary["commendations"];
type Template = "letter" | "certificate";

const date = (value: string | null | undefined, locale: Locale) =>
  value ? new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "long" }).format(new Date(value)) : "";

// البيانات من الخادم بالصلاحيات نفسها: من يرى الكتاب، أو مستفيده بعد اعتماده. لا شيء يُكتب.
export default function PrintView({ id, locale, content, brand }: { id: number; locale: Locale; content: Content; brand: Dictionary["brand"] }) {
  const router = useRouter();
  const params = useSearchParams();
  const text = content.printing;
  const [row, setRow] = useState<CommendationDetail | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [template, setTemplate] = useState<Template>(params.get("template") === "certificate" ? "certificate" : "letter");
  const [recipient, setRecipient] = useState(params.get("recipient") ?? "all");

  useEffect(() => {
    void commendationsApi.get(id).then((result) => {
      if (result.ok) return setRow(result.data);
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      setFailure(result.error.kind === "not_found" ? content.notFound : content.unavailable);
    });
  }, [id, content, router]);

  if (failure) return <div className={styles.screen}><p className={styles.notice}>{failure}</p></div>;
  if (!row) return <div className={styles.screen}><p className={styles.notice} style={{ color: "#6d7570" }}>{content.loading}</p></div>;

  const people = recipient === "all" ? row.recipients : row.recipients.filter((person) => String(person.id) === recipient);
  const issuer = localName(row.issuer, locale);
  const header = (
    <header className={styles.head}>
      <div className={styles.brand}>
        <Image src="/brand/asbat-mark.png" alt="" width={46} height={57} />
        <div>
          <strong>{brand.collegeName}</strong>
          <span>{brand.collegeNameAlt.text}</span>
        </div>
      </div>
      <div className={styles.meta}>
        <div>{text.number}: {row.serial_number || "—"}</div>
        {row.reference_number ? <div>{text.issuerNumber}: {row.reference_number}</div> : null}
        <div>{text.date}: {date(row.letter_date, locale)}</div>
      </div>
    </header>
  );

  return (
    <div className={styles.screen} dir={locale === "ar" ? "rtl" : "ltr"}>
      <div className={styles.toolbar}>
        <select value={template} onChange={(event) => setTemplate(event.target.value as Template)} aria-label={text.template}>
          <option value="letter">{text.letter}</option>
          <option value="certificate">{text.certificate}</option>
        </select>
        {row.recipients.length > 1 ? (
          <select value={recipient} onChange={(event) => setRecipient(event.target.value)} aria-label={text.recipient}>
            <option value="all">{text.allRecipients}</option>
            {row.recipients.map((person) => <option key={person.id} value={person.id}>{person.name}</option>)}
          </select>
        ) : null}
        <span className={styles.spacer} />
        {row.state !== "APPROVED" ? <strong style={{ color: "#b5432b" }}>{text.notApproved}</strong> : null}
        <button type="button" className={styles.print} onClick={() => window.print()}>{text.print}</button>
        <button type="button" onClick={() => router.back()}>{text.back}</button>
      </div>

      {template === "letter" ? (
        <article className={styles.page}>
          {header}
          <h1 className={styles.title}>{row.title}</h1>
          <div className={styles.body}>
            <p>{text.letterIntro.replace("{issuer}", issuer)}</p>
            <p style={{ whiteSpace: "pre-wrap" }}>{row.reason}</p>
            <table className={styles.table}>
              <thead>
                <tr><th>#</th><th>{text.name}</th><th>{text.employeeNumber}</th><th>{text.unit}</th></tr>
              </thead>
              <tbody>
                {people.map((person, index) => (
                  <tr key={person.id}>
                    <td>{index + 1}</td><td>{person.name}</td><td>{person.employee_number ?? ""}</td><td>{localName(person.unit_at_issue, locale)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <p>{text.letterClosing}</p>
          </div>
          <div className={styles.sign}>
            <div>{issuer}<br />{text.signature}</div>
          </div>
        </article>
      ) : (
        people.map((person) => (
          <article key={person.id} className={`${styles.page} ${styles.certificate}`}>
            <Image src="/brand/asbat-mark.png" alt="" width={70} height={86} />
            <div>{brand.collegeName}</div>
            <div className={styles.heading}>{text.certificateTitle}</div>
            <div className={styles.text}>{text.certificateIntro}</div>
            <div className={styles.name}>{person.name}</div>
            <div className={styles.text}>{text.certificateFor.replace("{reason}", row.reason)}</div>
            <div className={styles.foot}>
              <span>{text.number}: {row.serial_number || "—"}</span>
              <span>{issuer}</span>
              <span>{date(row.letter_date, locale)}</span>
            </div>
          </article>
        ))
      )}
    </div>
  );
}
