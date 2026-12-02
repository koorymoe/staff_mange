"use client";

import { Archive, Award, ListChecks, Presentation, Search, UserRound } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import type { Recipient } from "@/lib/archive";
import forms from "../../contact-methods/contact-methods.module.css";
import { RecipientPicker } from "../[id]/Tracking";
import list from "../letters.module.css";
import { ArchiveFrame, type PageProps } from "../shared";

type Source = "archive" | "tasks" | "activities" | "commendations";
type Hit = { source: Source; id: number; title: string; number: string | null; date: string | null; url: string };
const SOURCES: { key: Source; icon: typeof Archive }[] = [
  { key: "archive", icon: Archive }, { key: "tasks", icon: ListChecks }, { key: "activities", icon: Presentation }, { key: "commendations", icon: Award },
];

export default function FinderView(props: PageProps) {
  const content = props.dictionary.archive;
  return (
    <ArchiveFrame {...props} open title={content.tracking.finder.title} description={content.tracking.finder.description}
      trail={[{ href: "/archive", label: content.title }]}>
      {() => <Finder {...props} />}
    </ArchiveFrame>
  );
}

function Finder({ locale, dictionary }: PageProps) {
  const content = dictionary.archive;
  const texts = content.tracking.finder;
  const params = useSearchParams();
  const [query, setQuery] = useState(() => params.get("q") ?? "");
  const [person, setPerson] = useState<Recipient | null>(null);
  const [results, setResults] = useState<Record<Source, Hit[]> | null>(null);
  const day = new Intl.DateTimeFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { dateStyle: "medium" });

  useEffect(() => {
    const text = query.trim();
    if (text.length < 2 && !person) {
      const timer = window.setTimeout(() => setResults(null), 0);
      return () => window.clearTimeout(timer);
    }
    let live = true;
    const timer = window.setTimeout(() => {
      void api.get<{ results: Record<Source, Hit[]> }>("/api/finder/", { q: text || undefined, person: person?.id })
        .then((result) => live && setResults(result.ok ? result.data.results : null));
    }, 300);
    return () => { live = false; window.clearTimeout(timer); };
  }, [query, person]);

  return (
          <section className={list.panel}>
            <div className={list.top}>
              <label className={list.search} style={{ flex: "1 1 360px" }}>
                <Search size={16} aria-hidden />
                <input type="search" value={query} autoFocus maxLength={100} placeholder={texts.placeholder} aria-label={texts.title} onChange={(event) => setQuery(event.target.value)} />
              </label>
              <label className={list.field} style={{ maxWidth: 280 }}>
                <span><UserRound size={13} aria-hidden /> {texts.person}</span>
                <RecipientPicker content={content} value={person} onChange={(value) => setPerson(value && value.kind === "user" ? value : null)} />
              </label>
            </div>
            {!results ? <p className={forms.hint}>{texts.hint}</p> : (
              <div className={list.groups}>
                {SOURCES.map(({ key, icon: Icon }) => (
                  <section key={key} className={list.group} aria-label={texts.sources[key]}>
                    <h2><i aria-hidden><Icon size={16} /></i> {texts.sources[key]} <span className={list.num}>{results[key].length}</span></h2>
                    {!results[key].length ? <p className={forms.empty}>{texts.empty}</p> : (
                      <ul className={list.hits}>
                        {results[key].map((hit) => (
                          <li key={`${key}-${hit.id}`}>
                            <Link href={hit.url}>{hit.number ? <span className={list.code}>{hit.number}</span> : null}<b>{hit.title}</b></Link>
                            {hit.date ? <span className={list.muted}>{day.format(new Date(`${hit.date.slice(0, 10)}T00:00:00`))}</span> : null}
                          </li>
                        ))}
                      </ul>
                    )}
                  </section>
                ))}
              </div>
            )}
          </section>
  );
}
