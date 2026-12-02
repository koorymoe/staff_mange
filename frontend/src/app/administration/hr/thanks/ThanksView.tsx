"use client";

import { CalendarDays, FileText, LoaderCircle, Plus, SlidersHorizontal, Star, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { Empty, Field, kit, Notice, Pill, SearchBox, StatRing, Stats, formatDate } from "@/components/admin/Kit";
import type { Locale } from "@/i18n/dictionaries";
import { commendationsApi, localName, searchQuery, STATE_TONE, type CommendationState, type Options, type Page, type SearchInput } from "@/lib/commendations";
import { userMessage } from "@/lib/users";
import shell from "../../../home.module.css";
import { HR_PATH } from "../sections";
import CommendationForm from "./CommendationForm";
import { ThanksFrame, type Content, type PageProps } from "./shared";

type Load = { status: "loading" } | { status: "denied" } | { status: "unavailable"; message: string } | { status: "ready"; page: Page };
const STATES: CommendationState[] = ["DRAFT", "IN_REVIEW", "APPROVED", "REJECTED", "CANCELLED"];

export default function ThanksView(props: PageProps) {
  return (
    <ThanksFrame {...props}>
      <Registry content={props.dictionary.commendations} locale={props.locale} />
    </ThanksFrame>
  );
}

function Registry({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [query, setQuery] = useState("");
  const [state, setState] = useState<CommendationState | "">("");
  const [page, setPage] = useState(1);
  const [options, setOptions] = useState<Options | null>(null);
  const [creating, setCreating] = useState(false);
  const [advanced, setAdvanced] = useState(false);
  const [filters, setFilters] = useState<SearchInput>({});
  const filtering = Object.values(filters).some((value) => value?.trim());

  const reload = useCallback(async () => {
    const result = await commendationsApi.list({ page, ...searchQuery({ ...filters, q: query, state }) });
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    if (result.error.kind === "forbidden") return setLoad({ status: "denied" });
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [page, query, state, filters, content, router]);

  useEffect(() => {
    const timer = setTimeout(() => void reload(), 250);
    return () => clearTimeout(timer);
  }, [reload]);

  // قوائم النموذج متاحة لمن يملك التسجيل فقط؛ غيره لا يرى زر الإضافة (والخادم يقرر في كل حال).
  useEffect(() => {
    void commendationsApi.options().then((result) => setOptions(result.ok ? result.data : null));
  }, []);

  if (creating && options) {
    return (
      <section className={shell.panel}>
        <CommendationForm content={content} locale={locale} options={options} onCancel={() => setCreating(false)}
          onSaved={(id) => router.push(`${HR_PATH}/thanks/${id}`)} />
      </section>
    );
  }
  if (load.status === "loading") {
    return (
      <section className={shell.panel}>
        <p className={kit.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      </section>
    );
  }
  if (load.status === "denied") return <section className={shell.panel}><Notice tone="error">{content.denied}</Notice></section>;
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{load.message}</Notice>
        <button type="button" className={kit.ghost} onClick={() => void reload()}>{content.retry}</button>
      </section>
    );
  }

  const { stats, results } = load.page;
  const addButton = options ? (
    <button type="button" className={kit.primary} onClick={() => setCreating(true)}>
      <Plus size={18} aria-hidden /> {content.add}
    </button>
  ) : null;

  return (
    <section className={shell.panel}>
      {stats.total === 0 && !query && !state && !filtering ? (
        <Empty icon={Star} title={content.empty} text={content.emptyHint} action={addButton} />
      ) : (
        <>
          <Stats>
            <StatRing value={stats.total} total={stats.total} label={content.stats.total} />
            <StatRing value={stats.APPROVED} total={stats.total} label={content.stats.APPROVED} tone="success" />
            <StatRing value={stats.IN_REVIEW} total={stats.total} label={content.stats.IN_REVIEW} tone="primary" />
            <StatRing value={stats.DRAFT} total={stats.total} label={content.stats.DRAFT} tone="muted" />
            <StatRing value={stats.REJECTED + stats.CANCELLED} total={stats.total} label={`${content.stats.REJECTED} / ${content.stats.CANCELLED}`} tone="danger" />
            <StatRing value={stats.overdue} total={stats.IN_REVIEW || stats.overdue} label={content.statOverdue} tone="warning" />
          </Stats>
          <div className={kit.toolbar}>
            <SearchBox value={query} onChange={(value) => { setQuery(value); setPage(1); }} placeholder={content.search} />
            <button type="button" className={kit.ghost} aria-expanded={advanced} onClick={() => setAdvanced(!advanced)}>
              <SlidersHorizontal size={16} aria-hidden /> {content.advanced.title}
            </button>
            {addButton}
          </div>
          {advanced ? (
            <AdvancedSearch content={content} locale={locale} options={options} value={filters}
              onChange={(next) => { setFilters(next); setPage(1); }} />
          ) : null}
          <div className={kit.chips} style={{ marginBlockEnd: 14 }}>
            {(["", ...STATES] as const).map((value) => (
              <button key={value || "all"} type="button" className={kit.chip} aria-pressed={state === value}
                onClick={() => { setState(value); setPage(1); }}>
                {value ? content.state[value] : content.all}
              </button>
            ))}
          </div>
          {results.length === 0 ? <p className={kit.hint}>{content.empty}</p> : null}
          <ul className={kit.grid}>
            {results.map((row) => (
              <li key={row.id} className={kit.card} data-muted={row.state === "CANCELLED" || undefined}>
                <div className={kit.cardHead}>
                  <span className={kit.avatar} aria-hidden><Star size={20} /></span>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <h3 className={kit.cardTitle}><Link href={`${HR_PATH}/thanks/${row.id}`}>{row.title}</Link></h3>
                    <span className={kit.code}>
                      {row.serial_number ? `${row.serial_number} · ` : ""}{row.reference_number || content.noNumber}
                    </span>
                  </div>
                  <Pill tone={STATE_TONE[row.state]} dot>{content.state[row.state]}</Pill>
                </div>
                <div className={kit.cardBody}>
                  <Pill tone="primary">{localName(row.kind, locale)}</Pill>
                  <Pill><FileText size={13} aria-hidden /> {localName(row.issuer, locale)}</Pill>
                  <Pill><Users size={13} aria-hidden /> {content.recipientsCount.replace("{n}", String(row.recipients_count ?? 0))}</Pill>
                  {row.duplicate_acknowledged ? <Pill tone="warning">{content.acknowledged}</Pill> : null}
                  {row.live ? <Pill tone={row.live.overdue ? "danger" : undefined}>{content.nowAt}: {row.live.position || row.live.unit}</Pill> : null}
                  {row.live?.overdue ? <Pill tone="danger" dot>{content.overdue}</Pill> : null}
                </div>
                <span className={kit.date}>
                  <CalendarDays size={13} aria-hidden /> {content.fields.letter_date}: {formatDate(row.letter_date, locale)} · {content.createdAt}:{" "}
                  {formatDate(row.created_at, locale)}
                </span>
              </li>
            ))}
          </ul>
          {load.page.previous || load.page.next ? (
            <div className={kit.toolbar} style={{ marginBlockStart: 14 }}>
              <button type="button" className={kit.ghost} disabled={!load.page.previous} onClick={() => setPage(page - 1)}>‹</button>
              <button type="button" className={kit.ghost} disabled={!load.page.next} onClick={() => setPage(page + 1)}>›</button>
            </div>
          ) : null}
        </>
      )}
    </section>
  );
}

function AdvancedSearch({ content, locale, options, value, onChange }: {
  content: Content;
  locale: Locale;
  options: Options | null;
  value: SearchInput;
  onChange: (value: SearchInput) => void;
}) {
  const text = content.advanced;
  const put = (name: keyof SearchInput) => (event: { target: { value: string } }) => onChange({ ...value, [name]: event.target.value });
  const thisYear = new Date().getFullYear();
  return (
    <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(200px, 1fr))", gap: 12, marginBlockEnd: 14 }}>
      <Field label={text.number}><input className={kit.input} value={value.number ?? ""} onChange={put("number")} /></Field>
      <Field label={text.year}>
        <select className={kit.input} value={value.year ?? ""} onChange={put("year")}>
          <option value="">{content.all}</option>
          {Array.from({ length: 15 }, (_, index) => thisYear - index).map((year) => <option key={year} value={year}>{year}</option>)}
        </select>
      </Field>
      <Field label={text.employee}><input className={kit.input} value={value.employee ?? ""} onChange={put("employee")} placeholder={text.employeeHint} /></Field>
      <Field label={text.reason}><input className={kit.input} value={value.reason ?? ""} onChange={put("reason")} /></Field>
      {options ? (
        <>
          <Field label={text.kind}>
            <select className={kit.input} value={value.kind ?? ""} onChange={put("kind")}>
              <option value="">{content.all}</option>
              {options.kinds.map((kind) => <option key={kind.id} value={kind.id}>{localName(kind, locale)}</option>)}
            </select>
          </Field>
          <Field label={text.unit}>
            <select className={kit.input} value={value.unit ?? ""} onChange={put("unit")}>
              <option value="">{content.all}</option>
              {options.units.map((unit) => <option key={unit.id} value={unit.id}>{localName(unit, locale)}</option>)}
            </select>
          </Field>
          <Field label={text.issuer}>
            <select className={kit.input} value={value.issuer ?? ""} onChange={put("issuer")}>
              <option value="">{content.all}</option>
              {options.parties.map((party) => <option key={`P${party.id}`} value={`P:${party.id}`}>{localName(party, locale)}</option>)}
              {options.units.map((unit) => <option key={`U${unit.id}`} value={`U:${unit.id}`}>{localName(unit, locale)}</option>)}
            </select>
          </Field>
        </>
      ) : null}
      <Field label={text.from}><input type="date" className={kit.input} value={value.from ?? ""} onChange={put("from")} /></Field>
      <Field label={text.to}><input type="date" className={kit.input} value={value.to ?? ""} onChange={put("to")} /></Field>
      <div style={{ alignSelf: "end" }}>
        <button type="button" className={kit.ghost} onClick={() => onChange({})}>{text.clear}</button>
      </div>
    </div>
  );
}
