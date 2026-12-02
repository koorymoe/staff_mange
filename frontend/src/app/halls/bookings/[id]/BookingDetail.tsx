"use client";

import { ArrowLeft, Building2, CalendarClock, Check, Gavel, History, MessageSquareText, CircleDot, ClipboardList, Landmark, Repeat, Target, User, X } from "lucide-react";
import Link from "next/link";
import { useCallback, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { hallsApi, type Booking, type Hall, type RunEvent } from "@/lib/halls";
import { userMessage } from "@/lib/users";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import styles from "../../halls.module.css";
import { useLoad, Waiting, type Content } from "../../parts";
import { Gallery, TaskActions } from "../../live";
import { decisionTrail, requestTrack } from "../../week";

type Props = { id: number; locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "halls"> };

type Data = { row: Booking | null; history: RunEvent[]; hall: Hall | null };

// طلب لا يراه المستخدم يرجع 404 من الخادم: نعرض «غير موجود» بدل خطأ عام.
// ومعه سجل معاملته (تسلسل الموافقات) وصور قاعته؛ ما لا يُسمح له به يبقى فارغاً.
async function loadBooking(id: number) {
  const result = await hallsApi.booking(id);
  if (!result.ok && result.error.kind === "not_found") return { ok: true as const, data: { row: null, history: [], hall: null } };
  if (!result.ok) return result;
  const [history, hall] = await Promise.all([
    result.data.run ? hallsApi.history(result.data.run) : null,
    hallsApi.hall(result.data.hall.id),
  ]);
  return { ok: true as const, data: { row: result.data, history: history?.ok ? history.data : [], hall: hall.ok ? hall.data : null } };
}

export default function BookingDetail({ id, locale, dictionary }: Props) {
  const content = dictionary.halls;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <div className={styles.detailTop}>
            <nav aria-label={content.breadcrumb}>
              <ol className={shell.breadcrumb}>
                <li><Link href="/">{dictionary.home.nav.home}</Link></li>
                <li><Link href="/halls">{content.title}</Link></li>
                <li aria-current="page">{content.request.crumb}</li>
              </ol>
            </nav>
            <Link href="/halls?tab=mine" className={styles.backPill}>
              {content.request.back} <ArrowLeft size={16} aria-hidden />
            </Link>
          </div>
          <Detail id={id} locale={locale} content={content} />
        </div>
      )}
    </AppShell>
  );
}

function Detail({ id, locale, content }: { id: number; locale: Locale; content: Content }) {
  const text = content.request;
  const load = useCallback(() => loadBooking(id), [id]);
  const { data, failure, reload } = useLoad<Data>(load, content);
  const [acting, setActing] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (!data) return <section className={shell.panel}><Waiting content={content} failure={failure} retry={() => void reload()} /></section>;
  if (!data.row) return <section className={shell.panel}><p className={styles.empty}>{text.notFound}</p></section>;
  const row = data.row;

  async function cancel() {
    if (!window.confirm(content.confirmCancel)) return;
    setBusy(true);
    setProblem(null);
    const result = await hallsApi.cancel(row.id);
    setBusy(false);
    if (result.ok) void reload();
    else setProblem(userMessage(result.error as ApiError, content));
  }

  const dateText = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ" : "en-GB", { weekday: "long", day: "numeric", month: "long", year: "numeric", timeZone: "UTC" })
    .format(new Date(`${row.date}T00:00:00Z`));
  const submitted = row.created_at
    ? new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ" : "en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Baghdad" }).format(new Date(row.created_at))
    : "—";
  const track = requestTrack(row.status);
  const live = content.live;
  const trail = decisionTrail(data.history);
  const when = (iso: string) => new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ" : "en-GB", { dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Baghdad" }).format(new Date(iso));
  const stepLabel = (key: string) => ({
    submitted: text.stepSubmitted,
    waiting: row.now_at ? text.stepWaiting.replace("{step}", row.now_at) : text.stepWaitingAny,
    approved: text.stepApproved,
    rejected: text.stepRejected,
    cancelled: text.stepCancelled,
  })[key] ?? key;
  const tone = row.status === "APPROVED" ? "free" : row.status === "PENDING" ? "soon" : "busy";

  return (
    <>
      <div className={styles.detailHead}>
        <section className={`${shell.panel} ${styles.summary}`} aria-labelledby="request-title">
          <header className={styles.summaryHead}>
            <div>
              <h1 id="request-title" className={styles.hallName}><ClipboardList size={26} aria-hidden /> {text.title.replace("{id}", String(row.id))}</h1>
              <Link href={`/halls/${row.hall.id}`} className={styles.hallCode}>
                <Landmark size={15} aria-hidden /> {row.hall.name_ar}{row.hall.number ? ` (${row.hall.number})` : ""}
              </Link>
            </div>
            <span className={styles.badge} data-state={tone}>{row.status_label ?? content.status[row.status]}</span>
          </header>
          <dl className={styles.factList}>
            <div><dt><User size={16} aria-hidden /> {text.requester}</dt><dd>{row.requester}</dd></div>
            <div><dt><Building2 size={16} aria-hidden /> {text.unit}</dt><dd>{row.organisation_unit.name_ar}</dd></div>
            <div><dt><CalendarClock size={16} aria-hidden /> {text.when}</dt><dd>{dateText} · <bdi>{row.start_time} – {row.end_time}</bdi></dd></div>
            <div>
              <dt><Repeat size={16} aria-hidden /> {text.repeat}</dt>
              <dd>{row.repeat_weekly ? `${content.weekly} ${row.repeat_until ?? ""} (${content.occurrences.replace("{n}", String(row.occurrences))})` : text.once}</dd>
            </div>
            <div><dt><Target size={16} aria-hidden /> {text.purpose}</dt><dd>{row.purpose}</dd></div>
            {row.notes ? <div><dt><ClipboardList size={16} aria-hidden /> {text.notes}</dt><dd>{row.notes}</dd></div> : null}
            <div><dt><CalendarClock size={16} aria-hidden /> {text.submitted}</dt><dd>{submitted}</dd></div>
            {row.decided_at ? <div><dt><Gavel size={16} aria-hidden /> {live.decidedAt}</dt><dd>{when(row.decided_at)}</dd></div> : null}
            {row.decision_note ? <div><dt><MessageSquareText size={16} aria-hidden /> {live.decisionNote}</dt><dd>{row.decision_note}</dd></div> : null}
          </dl>
          {row.can_act && row.task ? (
            acting ? <TaskActions task={row.task} content={content} onDone={() => { setActing(false); void reload(); }} />
              : <button type="button" className={styles.bookWide} onClick={() => setActing(true)}><Gavel size={18} aria-hidden /> {live.act}</button>
          ) : null}
          {problem ? <p className={styles.problem} role="alert">{problem}</p> : null}
          {row.can_cancel ? (
            <button type="button" className={styles.cancelWide} disabled={busy} onClick={() => void cancel()}>
              <X size={18} aria-hidden /> {content.cancelBooking}
            </button>
          ) : null}
        </section>

        {data.hall ? <Gallery hall={{ ...data.hall, can_edit_photos: false }} content={content} onChange={() => undefined} /> : null}
      </div>

      <section className={shell.panel} aria-labelledby="track-title">
        <h2 id="track-title" className={styles.title}><CircleDot size={20} aria-hidden /> {text.track}</h2>
        <ol className={styles.track}>
          {track.map((step) => (
            <li key={step.key} data-state={step.state}>
              <span className={styles.trackDot} aria-hidden>
                {step.state === "done" ? <Check size={16} /> : step.state === "failed" ? <X size={16} /> : <CircleDot size={14} />}
              </span>
              <span>{stepLabel(step.key)}</span>
            </li>
          ))}
        </ol>
      </section>

      <section className={shell.panel} aria-labelledby="trail-title">
        <h2 id="trail-title" className={styles.title}><History size={20} aria-hidden /> {live.trail}</h2>
        {trail.length === 0 ? <p className={styles.empty}>{live.trailEmpty}</p> : (
          <ol className={styles.trail}>
            {trail.map((event) => (
              <li key={event.id} data-action={event.action}>
                <strong>{live.trailActions[event.action as keyof typeof live.trailActions] ?? event.action}</strong>
                <span className={styles.meta}>{event.actor}{event.step ? ` · ${event.step}` : ""} · {when(event.at)}</span>
                {event.comment ? <p>{event.comment}</p> : null}
              </li>
            ))}
          </ol>
        )}
      </section>
    </>
  );
}
