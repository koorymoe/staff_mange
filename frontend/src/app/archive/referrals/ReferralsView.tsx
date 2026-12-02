"use client";

import { AlarmClock, CornerDownLeft } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import { archiveApi, archiveMessage, type Referral, type ReferralBox } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import r from "./referrals.module.css";
import { ArchiveFrame, Loading, fill, useDates, type PageProps } from "../shared";
import track from "../tracking.module.css";

const BOXES: ReferralBox[] = ["mine", "sent", "done"];

export default function ReferralsView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} open title={content.tracking.inbox} description={content.tracking.inboxDescription}
      trail={[{ href: "/archive", label: content.title }]}>
      {() => <Inbox {...props} />}
    </ArchiveFrame>
  );
}

function Inbox({ locale, dictionary }: PageProps) {
  const content = dictionary.archive;
  const dates = useDates(locale);
  const [box, setBox] = useState<ReferralBox>("mine");
  const [late, setLate] = useState(false);
  const [rows, setRows] = useState<Referral[] | null>(null);
  const [message, setMessage] = useState("");
  const [counts, setCounts] = useState({ waiting: 0, overdue: 0 });

  useEffect(() => {
    let alive = true;
    const timer = window.setTimeout(() => {
      setRows(null);
      void archiveApi.inbox(box, late).then((result) => {
        if (!alive) return;
        if (result.ok) {
          setRows(result.data);
          setMessage("");
        } else {
          setRows([]);
          setMessage(archiveMessage(result.error, content.errors));
        }
      });
      void archiveApi.referralCount().then((result) => alive && result.ok && setCounts(result.data));
    }, 0);
    return () => { alive = false; window.clearTimeout(timer); };
  }, [box, late, content]);

  return (
    <section className={r.panel}>
      <div className={r.top}>
        <div className={r.tabs} role="group" aria-label={content.tracking.inbox}>
          {BOXES.map((key) => (
            <button key={key} type="button" aria-pressed={box === key} onClick={() => setBox(key)}>
              {content.tracking.boxes[key]}
              {key === "mine" && counts.waiting ? <span className={r.count}>{counts.waiting}</span> : null}
            </button>
          ))}
        </div>
        {box !== "done" ? (
          <button type="button" role="switch" aria-checked={late} className={r.toggle} onClick={() => setLate(!late)}>
            <span className={r.switch} aria-hidden />
            <AlarmClock size={15} aria-hidden />
            {content.tracking.onlyOverdue}{counts.overdue && box === "mine" ? ` (${counts.overdue})` : ""}
          </button>
        ) : null}
      </div>
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      {rows === null ? <Loading content={content} /> : !rows.length ? <p className={forms.empty}>{content.tracking.noneHere}</p> : (
        <ul className={r.list}>
          {rows.map((row) => (
            <li key={row.id} className={`${track.card} ${r.card}`} data-status={row.status} data-late={row.overdue || undefined}>
              <div className={track.head}>
                <Link className={track.letterLink} href={`/archive/${row.letter.id}`}>
                  {row.letter.registry_number} — {row.letter.subject}
                </Link>
                <span className={track.state} data-state={row.overdue ? "late" : row.status === "ANSWERED" ? "ANSWERED" : row.status === "PENDING" ? "REFERRED" : "IN_PROGRESS"}>
                  {row.overdue ? content.tracking.overdue : content.tracking.status[row.status]}
                </span>
              </div>
              <div className={track.route}>
                {row.from_user?.name ?? content.none} <CornerDownLeft size={14} aria-hidden />
                {row.to_user?.name ?? (row.to_unit ? `${content.tracking.unit}: ${row.to_unit.name}` : content.none)}
              </div>
              <p className={track.text}>{row.instruction}</p>
              <div className={track.meta}>
                {row.letter.party ? <span>{row.letter.party.name}</span> : null}
                <span>{dates.moment(row.created_at)}</span>
                {row.due_date ? <span>{fill(content.tracking.dueOn, { date: dates.day(row.due_date) })}</span> : null}
              </div>
              {row.answer ? <p className={track.answer}>{row.answer}</p> : null}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
