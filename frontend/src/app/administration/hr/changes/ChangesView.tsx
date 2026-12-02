"use client";

import { CheckCircle2, Clock3, FileText, FolderOpen, Inbox, Pencil, LoaderCircle, Search, ShieldCheck, UserRound, XCircle, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { hrApi, type ChangeStatus, type Inbox as InboxData, type InboxRow } from "@/lib/hr";
import { useUrlChoice } from "@/lib/use-url-state";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import { PageBanner } from "../../../profile/DocumentsHome";
import { PendingPanel } from "../personal/EmployeesView";
import { HR_PATH, hrLinksFor } from "../sections";
import styles from "./changes.module.css";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };

const T = {
  ar: {
    title: "طلبات تعديل الملفات", crumb: "طلبات التعديل",
    intro: "كل تعديل على ملف موظف يحتاج موافقة يصل هنا، في نطاق صلاحيتك. القديم والجديد جنباً إلى جنب، ولا يوافق أحد على طلبه.",
    tabs: { PENDING: "بانتظار الموافقة", APPROVED: "المقبولة", REJECTED: "المرفوضة" },
    search: "ابحث باسم الموظف…", denied: "هذه الصفحة لمن يملك «الموافقة على تعديلات الملفات».",
    emptyPending: "لا طلبات بانتظارك الآن.", emptyOther: "لا شيء هنا بعد.",
    howTitle: "متى يصل طلب إلى هنا؟",
    how: [
      "عندما يعدّل الموظف قسماً سياسته «يعدّل بموافقة الموارد البشرية».",
      "عندما يعدّل موظف الموارد البشرية ملفاً محفوظاً من قبل.",
    ],
    policy: "سياسة الملف الشخصي", policyHint: "تحدد أي الأقسام تحتاج موافقة الموارد البشرية.", self: "طلبه الموظف بنفسه", hr: "من الموارد البشرية", mine: "طلبك أنت — يراجعه غيرك",
    reviewed: "راجعه {name} في {date}", reason: "سبب الرفض:", noMatch: "لا نتائج لهذا البحث.",
  },
  en: {
    title: "Record change requests", crumb: "Change requests",
    intro: "Every record change that needs approval lands here, within your scope. Old and new side by side; nobody approves their own.",
    tabs: { PENDING: "Pending", APPROVED: "Approved", REJECTED: "Rejected" },
    search: "Search an employee…", denied: "This page needs “Approve record changes”.",
    emptyPending: "Nothing waiting for you.", emptyOther: "Nothing here yet.",
    howTitle: "When does a request arrive?",
    how: ["When staff edit a section set to “edit with HR approval”.", "When HR edits a record that was already saved."],
    policy: "Profile policy", policyHint: "Decides which sections need HR approval.", self: "Requested by the employee", hr: "From HR", mine: "Your own request — someone else reviews it",
    reviewed: "Reviewed by {name} on {date}", reason: "Rejection reason:", noMatch: "No matches.",
  },
};

const STATUSES: ChangeStatus[] = ["PENDING", "APPROVED", "REJECTED"];
const ICONS: Record<ChangeStatus, LucideIcon> = { PENDING: Clock3, APPROVED: CheckCircle2, REJECTED: XCircle };

export default function ChangesView({ locale, dictionary }: Props) {
  const { home, administration } = dictionary;
  const text = T[locale];
  const [status, setStatus] = useUrlChoice("status", STATUSES, "PENDING");
  const [data, setData] = useState<InboxData | null>(null);
  const [denied, setDenied] = useState(false);
  const [query, setQuery] = useState("");
  const when = (value: string) => new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));

  const load = useCallback(async () => {
    const result = await hrApi.inbox(status);
    if (result.ok) setData(result.data);
    else if (result.error.kind === "forbidden") setDenied(true);
    else setData({ counts: { PENDING: 0, APPROVED: 0, REJECTED: 0 }, results: [] });
  }, [status]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
  }, [load]);

  const term = query.trim().toLowerCase();
  const rows = (data?.results ?? []).filter((row) => !term || `${row.person.name} ${row.person.username}`.toLowerCase().includes(term));

  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{home.hr.title}</Link></li>
              <li aria-current="page">{text.crumb}</li>
            </ol>
          </nav>
          <PageBanner title={text.title} subtitle={text.intro} icon={Inbox} />

          {denied ? <p className={styles.denied}><ShieldCheck size={18} aria-hidden /> {text.denied}</p> : (
            <>
              <div className={styles.stats} role="tablist">
                {STATUSES.map((key) => {
                  const Icon = ICONS[key];
                  return (
                    <button key={key} type="button" role="tab" aria-selected={status === key} className={styles.stat} data-tone={key}
                      onClick={() => { setData(null); setStatus(key); }}>
                      <span className={styles.statText}>
                        <strong>{data ? data.counts[key] : "—"}</strong>
                        <span>{text.tabs[key]}</span>
                      </span>
                      <span className={styles.statIcon} aria-hidden><Icon size={20} /></span>
                    </button>
                  );
                })}
              </div>

              <section className={styles.panel}>
                <label className={styles.search}>
                  <Search size={16} aria-hidden />
                  <input type="search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={text.search} />
                </label>

                {data === null ? <LoaderCircle size={20} className={styles.spin} aria-hidden /> : rows.length === 0 ? (
                  <div className={styles.empty}>
                    <span className={styles.emptyIcon} aria-hidden><FolderOpen size={34} strokeWidth={1.6} /><Pencil size={18} className={styles.emptyPen} /></span>
                    <strong>{term ? text.noMatch : status === "PENDING" ? text.emptyPending : text.emptyOther}</strong>
                    {status === "PENDING" && !term ? (
                      <div className={styles.how}>
                        <div className={styles.howItem}>
                          <UserRound size={22} aria-hidden />
                          <span><b>{text.howTitle}</b><small>{text.how[0]}</small></span>
                        </div>
                        <div className={styles.howItem}>
                          <FileText size={22} aria-hidden />
                          <span><b>{text.hr}</b><small>{text.how[1]}</small></span>
                        </div>
                        {hrLinksFor(permissions, user.is_superuser === true).policy ? (
                          <Link href={`${HR_PATH}/policy`} className={styles.howItem}>
                            <ShieldCheck size={22} aria-hidden />
                            <span><b>{text.policy}</b><small>{text.policyHint}</small></span>
                          </Link>
                        ) : null}
                      </div>
                    ) : null}
                  </div>
                ) : (
                  <ul className={styles.list}>
                    {rows.map((row) => <Request key={row.id} row={row} text={text} home={home} when={when} onDone={load} />)}
                  </ul>
                )}
              </section>
            </>
          )}
        </div>
      )}
    </AppShell>
  );
}

function Request({ row, text, home, when, onDone }: {
  row: InboxRow; text: (typeof T)["ar"]; home: ShellDictionary["home"]; when: (value: string) => string; onDone: () => Promise<void>;
}) {
  const name = row.person.name || row.person.username;
  return (
    <li className={styles.item} data-status={row.status}>
      <header className={styles.itemHead}>
        <span className={styles.avatar} aria-hidden>{name.trim().slice(0, 1)}</span>
        <span className={styles.who}>
          <strong>{name}</strong>
          <span>@{row.person.username} · {when(row.created_at)}</span>
        </span>
        <span className={styles.source} data-self={row.self_request || undefined}>
          <UserRound size={13} aria-hidden /> {row.mine ? text.mine : row.self_request ? text.self : text.hr}
        </span>
      </header>
      {row.status === "PENDING" ? (
        <PendingPanel change={row} canApprove={!row.mine} content={home.hr}
          onReview={async (decision, reason) => {
            const result = await hrApi.review(row.person.id, row.id, decision, reason);
            if (!result.ok) return result.error.kind === "validation" ? Object.values(result.error.fields)[0]?.[0] ?? home.hr.record.failed
              : result.error.kind === "forbidden" ? result.error.detail ?? home.hr.record.failed : home.hr.record.failed;
            void onDone();
            return null;
          }} />
      ) : (
        <div className={styles.done}>
          <span>{Object.keys(row.changes).length} · {row.reviewed_by && row.reviewed_at
            ? text.reviewed.replace("{name}", row.reviewed_by.name).replace("{date}", when(row.reviewed_at)) : ""}</span>
          {row.rejection_reason ? <span className={styles.reason}>{text.reason} {row.rejection_reason}</span> : null}
        </div>
      )}
    </li>
  );
}
