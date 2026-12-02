"use client";

import { Award, ChevronLeft, LoaderCircle, UserRound } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, kit, Notice, Pill, SearchBox } from "@/components/admin/Kit";
import { commendationsApi, type PersonRow } from "@/lib/commendations";
import { userMessage } from "@/lib/users";
import shell from "../../../../home.module.css";
import { HR_PATH } from "../../sections";
import { ThanksFrame, type Content, type PageProps } from "../shared";

type Load = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; rows: PersonRow[]; next: boolean; previous: boolean };

export default function PeopleView(props: PageProps) {
  return (
    <ThanksFrame {...props}>
      <People content={props.dictionary.commendations} />
    </ThanksFrame>
  );
}

function People({ content }: { content: Content }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);

  const reload = useCallback(async () => {
    const result = await commendationsApi.people({ page, ...(query.trim() ? { q: query.trim() } : {}) });
    if (result.ok) return setLoad({ status: "ready", rows: result.data.results, next: !!result.data.next, previous: !!result.data.previous });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "error", message: result.error.kind === "forbidden" ? content.denied : userMessage(result.error, content) });
  }, [page, query, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 250);
    return () => clearTimeout(timer);
  }, [reload]);

  return (
    <section className={shell.panel}>
      <p className={kit.hint}>{content.people.hint}</p>
      <div className={kit.toolbar}>
        <SearchBox value={query} onChange={(value) => { setQuery(value); setPage(1); }} placeholder={content.people.search} />
      </div>
      {load.status === "loading" ? <p className={kit.hint}><LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}</p> : null}
      {load.status === "error" ? <Notice tone="error">{load.message}</Notice> : null}
      {load.status === "ready" && load.rows.length === 0 ? <Empty icon={UserRound} title={content.people.empty} /> : null}
      {load.status === "ready" ? (
        <ul className={kit.rows}>
          {load.rows.map((person) => (
            <li key={person.id} className={kit.rowItem}>
              <span className={kit.avatar} aria-hidden><UserRound size={18} /></span>
              <div className={kit.rowMain}>
                <Link href={`${HR_PATH}/thanks/people/${person.id}`} className={kit.rowTitle}>{person.name}</Link>
                <span className={kit.rowMeta}>{person.employee_number ? <Pill>{person.employee_number}</Pill> : null}</span>
              </div>
              <Pill tone={person.approved ? "success" : undefined}>
                <Award size={13} aria-hidden /> {content.people.approved.replace("{n}", String(person.approved))}
              </Pill>
              <Link href={`${HR_PATH}/thanks/people/${person.id}`} className={kit.iconButton} aria-label={person.name}><ChevronLeft size={18} /></Link>
            </li>
          ))}
        </ul>
      ) : null}
      {load.status === "ready" && (load.next || load.previous) ? (
        <div className={kit.toolbar} style={{ marginBlockStart: 14 }}>
          <button type="button" className={kit.ghost} disabled={!load.previous} onClick={() => setPage(page - 1)}>‹</button>
          <button type="button" className={kit.ghost} disabled={!load.next} onClick={() => setPage(page + 1)}>›</button>
        </div>
      ) : null}
    </section>
  );
}
