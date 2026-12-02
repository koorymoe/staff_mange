"use client";

import { Award, CalendarDays, Download, Eye, LoaderCircle, Printer, Star } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { kit, Notice, Pill, formatDate } from "@/components/admin/Kit";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { commendationsApi, localName, type CommendationDetail } from "@/lib/commendations";
import { PageBanner } from "../../profile/DocumentsHome";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";

type Props = { id: number; locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "achievements" | "commendations"> };

// تفاصيل كتاب من كتبي المعتمدة: الخادم لا يعيده إلا لمستفيده (أو لمن يملك العرض)، ولا يكشف أسماء غيري.
export default function AchievementView({ id, locale, dictionary }: Props) {
  const { achievements: content, commendations: letters, home } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user }) => (
        <div className={shell.systemPage}>
          <nav aria-label={letters.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/achievements">{content.title}</Link></li>
              <li aria-current="page">#{id}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={Award} />
          <div className={kit.themed}>
            <Detail id={id} me={user.id} content={content} letters={letters} locale={locale} />
          </div>
        </div>
      )}
    </AppShell>
  );
}

function Detail({ id, me, content, letters, locale }: {
  id: number;
  me: number;
  content: Dictionary["achievements"];
  letters: Dictionary["commendations"];
  locale: Locale;
}) {
  const router = useRouter();
  const [row, setRow] = useState<CommendationDetail | null>(null);
  const [failure, setFailure] = useState<string | null>(null);

  useEffect(() => {
    void commendationsApi.get(id).then((result) => {
      if (result.ok) return setRow(result.data);
      if (result.error.kind === "unauthenticated") return router.replace("/login");
      setFailure(result.error.kind === "not_found" ? letters.notFound : content.unavailable);
    });
  }, [id, content, letters, router]);

  async function open(attachment: boolean) {
    const file = attachment ? await commendationsApi.fileDownload(id) : await commendationsApi.file(id);
    if (!file.ok) return setFailure(content.unavailable);
    const url = URL.createObjectURL(file.data.blob);
    if (!attachment) return void window.open(url, "_blank", "noopener");
    const link = document.createElement("a");
    link.href = url;
    link.download = file.data.filename ?? `commendation-${id}`;
    link.click();
  }

  if (failure) {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{failure}</Notice>
        <Link href="/achievements" className={kit.ghost}>{content.back}</Link>
      </section>
    );
  }
  if (!row) return <section className={shell.panel}><p className={kit.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p></section>;

  return (
    <section className={shell.panel}>
      <div className={kit.toolbar}>
        <Link href="/achievements" className={kit.ghost}>{content.back}</Link>
        <span className={kit.spacer} />
        {row.has_file ? (
          <>
            <button type="button" className={kit.ghost} onClick={() => void open(false)}><Eye size={16} aria-hidden /> {content.download}</button>
            <button type="button" className={kit.ghost} onClick={() => void open(true)}><Download size={16} aria-hidden /> {content.save}</button>
          </>
        ) : null}
        <Link href={`/print/commendations/${id}?template=certificate&recipient=${me}`} className={kit.primary}>
          <Printer size={16} aria-hidden /> {content.certificate}
        </Link>
      </div>
      <div className={kit.cardHead} style={{ marginBlock: 8 }}>
        <span className={kit.avatar} aria-hidden><Star size={20} /></span>
        <div style={{ flex: 1, minWidth: 0 }}>
          <h2 className={kit.cardTitle}>{row.title}</h2>
          <span className={kit.code}>
            {row.serial_number ? `${row.serial_number} · ` : ""}{row.reference_number || letters.noNumber}
          </span>
        </div>
        <Pill tone="primary">{localName(row.kind, locale)}</Pill>
      </div>
      <div className={kit.cardBody}>
        <Pill>{letters.sections.issuer}: {localName(row.issuer, locale)}</Pill>
        <Pill><CalendarDays size={13} aria-hidden /> {formatDate(row.letter_date, locale)}</Pill>
        {row.recipients[0]?.unit_at_issue ? <Pill>{letters.unitAtIssue}: {localName(row.recipients[0].unit_at_issue, locale)}</Pill> : null}
      </div>
      <p style={{ whiteSpace: "pre-wrap", lineHeight: 1.9 }}>{row.reason}</p>
    </section>
  );
}
