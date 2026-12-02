"use client";

import { FolderOpen, GraduationCap, Home, PhoneCall } from "lucide-react";
import { useEffect, useState } from "react";
import type { Dictionary } from "@/i18n/dictionaries";
import { DEGREES, documentsApi, educationApi, expiryState, type PersonalDocument, type PersonalRecord, type Qualification } from "@/lib/hr";
import { profileApi, type PersonalProfile } from "@/lib/profile";
import styles from "./profile-stats.module.css";

type Content = Dictionary["home"]["profile"]["stats"];
const CORE = ["first_name_ar", "second_name_ar", "third_name_ar", "surname_ar", "mother_first_name_ar", "mother_second_name_ar", "birth_date", "birth_governorate"] as const;

// --- لمحة عن بيانات الملف: نسبة الاكتمال، الوثائق، الشهادات، العنوان والطوارئ ---

export default function ProfileStats({ record, content, degrees, showDocuments = true, showEducation = true }: {
  record: PersonalRecord | null; content: Content; degrees: Dictionary["home"]["hr"]["edu"]["degrees"];
  showDocuments?: boolean; showEducation?: boolean;
}) {
  const [docs, setDocs] = useState<PersonalDocument[]>([]);
  const [quals, setQuals] = useState<Qualification[]>([]);
  const [extra, setExtra] = useState<PersonalProfile | null>(null);

  useEffect(() => {
    let live = true;
    void Promise.all([documentsApi.list("me"), educationApi.list("me"), profileApi.get("me")]).then(([d, q, p]) => {
      if (!live) return;
      if (d.ok) setDocs(d.data.results);
      if (q.ok) setQuals(q.data.results);
      if (p.ok) setExtra(p.data.profile);
    });
    return () => {
      live = false;
    };
  }, []);

  const checks = [
    ...CORE.map((field) => Boolean(record?.[field])),
    Boolean(extra?.gender), Boolean(extra?.marital_status), Boolean(extra?.nationality),
    Boolean(extra?.address?.administrative_division), Boolean(extra?.emergency_contacts.some((row) => row.is_active)),
    docs.some((doc) => doc.kind === "national_id"), quals.length > 0,
  ];
  const rate = Math.round((checks.filter(Boolean).length / checks.length) * 100);
  const verified = docs.filter((doc) => doc.verification_status === "VERIFIED").length;
  const pending = docs.filter((doc) => doc.verification_status === "PENDING").length;
  const problems = docs.filter((doc) => doc.verification_status === "REJECTED" || expiryState(doc.expiry_date) === "expired").length;
  const highest = [...quals].filter((row) => row.status === "graduated" && row.degree !== "other")
    .sort((a, b) => DEGREES.indexOf(b.degree) - DEGREES.indexOf(a.degree))[0];
  const contacts = extra?.emergency_contacts.filter((row) => row.is_active).length ?? 0;

  const cards: { key: string; icon: typeof FolderOpen; title: string; value: string; note: string; tone: string }[] = [
    { key: "docs", icon: FolderOpen, title: content.documents, value: String(docs.length), tone: "blue",
      note: `${content.docsDetail.replace("{verified}", String(verified)).replace("{pending}", String(pending))}${problems ? ` · ${content.problems.replace("{count}", String(problems))}` : ""}` },
    { key: "quals", icon: GraduationCap, title: content.qualifications, value: String(quals.length), tone: "green",
      note: highest ? `${content.highest}: ${degrees[highest.degree]}` : content.noneYet },
    { key: "address", icon: Home, title: content.address, value: extra?.address?.administrative_division ? "✓" : "—", tone: "gold",
      note: extra?.address?.path.length ? extra.address.path.map((row) => row.name_ar).join(" – ") : content.noneYet },
    { key: "contacts", icon: PhoneCall, title: content.contacts, value: String(contacts), tone: "blue",
      note: contacts ? content.contactsNote : content.noneYet },
  ];

  return (
    <section className={styles.wrap} aria-label={content.title}>
      <div className={styles.card} data-tone="gold">
        <svg className={styles.ring} viewBox="0 0 42 42" aria-hidden>
          <circle cx="21" cy="21" r="16" className={styles.track} />
          <circle cx="21" cy="21" r="16" className={styles.value} strokeDasharray={`${(rate / 100) * 100.5} 100.5`} />
          <text x="21" y="21" className={styles.ringText}>{rate}%</text>
        </svg>
        <div className={styles.text}>
          <span className={styles.title}>{content.completion}</span>
          <small>{content.completionNote.replace("{done}", String(checks.filter(Boolean).length)).replace("{all}", String(checks.length))}</small>
        </div>
      </div>
      {cards.filter((card) => (card.key !== "docs" || showDocuments) && (card.key !== "quals" || showEducation)).map(({ key, icon: Icon, title, value, note, tone }) => (
        <div key={key} className={styles.card} data-tone={tone}>
          <span className={styles.icon} aria-hidden><Icon size={30} strokeWidth={1.6} /></span>
          <div className={styles.text}>
            <span className={styles.title}>{title}</span>
            <strong className={styles.number}>{value}</strong>
            <small>{note}</small>
          </div>
        </div>
      ))}
    </section>
  );
}
