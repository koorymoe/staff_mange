"use client";

import { GitBranch, Link2, Paperclip, Unlink } from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { ARCHIVE, archiveApi, archiveMessage, holds, type Letter, type LetterRow, type ThreadLetter } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import shell from "../../home.module.css";
import styles from "../archive.module.css";
import { fill, useDates, type Content } from "../shared";
import { Hint } from "./hints";
import track from "../tracking.module.css";

type Kind = "REPLY" | "FOLLOW_UP" | "RELATED";
const KINDS: Kind[] = ["RELATED", "FOLLOW_UP", "REPLY"];

/** سلسلة الكتب المترابطة: الأصل والرد والمتابعات، مع مرفقات كل كتاب، مما يراه الشخص فقط. */
export default function ThreadPanel({ letter, content, locale, codes }: { letter: Letter; content: Content; locale: Locale; codes: readonly string[] }) {
  const texts = content.tracking.thread;
  const dates = useDates(locale);
  const canLink = holds(codes, ARCHIVE.link) && !letter.disposed_at;
  const [rows, setRows] = useState<ThreadLetter[]>([]);
  const [hidden, setHidden] = useState(0);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<LetterRow[]>([]);
  const [kind, setKind] = useState<Kind>("RELATED");
  const [message, setMessage] = useState("");

  const apply = (data: { letters: ThreadLetter[]; hidden: number }) => { setRows(data.letters); setHidden(data.hidden); };
  const load = useCallback(async () => {
    const result = await archiveApi.thread(letter.id);
    if (result.ok) apply(result.data);
  }, [letter.id]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load, letter.reply_letter?.id]);

  useEffect(() => {
    if (!canLink || query.trim().length < 2) {
      const timer = window.setTimeout(() => setFound([]), 0);
      return () => window.clearTimeout(timer);
    }
    const timer = window.setTimeout(() => {
      void archiveApi.letters({ search: query.trim() }).then((result) => {
        setFound(result.ok ? result.data.results.filter((row) => row.id !== letter.id && row.state !== "DRAFT").slice(0, 6) : []);
      });
    }, 300);
    return () => window.clearTimeout(timer);
  }, [query, canLink, letter.id]);

  async function change(target: number, remove: boolean) {
    setMessage("");
    const result = await archiveApi.link(letter.id, target, kind, remove);
    if (!result.ok) return setMessage(archiveMessage(result.error, content.errors));
    apply(result.data);
    setQuery("");
  }

  if (rows.length <= 1 && !canLink) return null;
  return (
    <section id="letter-thread" className={shell.panel} aria-labelledby="archive-thread">
      <h2 id="archive-thread" className={styles.sectionTitle}><GitBranch size={16} aria-hidden /> {texts.title}</h2>
      <Hint locale={locale} part="thread" />
      {rows.length <= 1 ? <p className={forms.empty}>{texts.empty}</p> : (
        <ol className={track.list}>
          {rows.map((row) => (
            <li key={row.id} className={track.card} data-status={row.current ? undefined : "FORWARDED"}>
              <div className={track.head}>
                {row.current ? <strong>{row.registry_number} — {row.subject}</strong>
                  : <Link className={track.letterLink} href={`/archive/${row.id}`}>{row.registry_number} — {row.subject}</Link>}
                <span className={track.meta}>
                  <span className={track.state} data-state={row.direction === "IN" ? "REFERRED" : "ANSWERED"}>{content.direction[row.direction]}</span>
                  {row.link ? <span className={track.state} data-state="NEW">{texts.kinds[row.link]}</span> : null}
                  {row.current ? <span className={track.state}>{texts.current}</span> : null}
                </span>
              </div>
              <div className={track.meta}>
                <span>{dates.day(row.letter_date)}</span>
                {row.party ? <span>{row.party}</span> : null}
                {row.files.length ? <span><Paperclip size={13} aria-hidden /> {row.files.map((file) => file.original_name).join("، ")}</span> : null}
              </div>
              {canLink && !row.current && row.link ? (
                <div className={track.buttons}>
                  <button type="button" className={forms.linkButton} onClick={() => void change(row.id, true)}><Unlink size={14} aria-hidden /> {texts.unlink}</button>
                </div>
              ) : null}
            </li>
          ))}
        </ol>
      )}
      {hidden ? <p className={forms.hint}>{fill(texts.hidden, { n: hidden })}</p> : null}
      {message ? <p className={forms.error} role="alert">{message}</p> : null}
      {canLink ? (
        <div className={track.buttons} style={{ marginTop: 10 }}>
          <select value={kind} onChange={(event) => setKind(event.target.value as Kind)} aria-label={texts.kind}>
            {KINDS.map((key) => <option key={key} value={key}>{texts.kinds[key]}</option>)}
          </select>
          <div className={track.picker} style={{ flex: 1, minWidth: 220 }}>
            <input value={query} placeholder={texts.search} onChange={(event) => setQuery(event.target.value)} />
            {found.length ? (
              <ul className={track.options}>
                {found.map((row) => (
                  <li key={row.id}>
                    <button type="button" className={track.option} onClick={() => void change(row.id, false)}>
                      <span><Link2 size={13} aria-hidden /> {row.registry_number} — {row.subject}</span>
                      <small>{content.direction[row.direction]} · {dates.day(row.letter_date)}</small>
                    </button>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>
        </div>
      ) : null}
    </section>
  );
}
