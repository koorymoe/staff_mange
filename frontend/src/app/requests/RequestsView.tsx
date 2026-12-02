"use client";

import { Activity, Building2, CalendarDays, CircleCheck, CircleX, ClipboardList, FileText, Hourglass, LoaderCircle, MapPin, Plus, Save, Shapes, Type, Undo2, X, Ban, Inbox } from "lucide-react";
import items from "../administration/hr/items.module.css";
import list from "../archive/letters.module.css";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { StatRing, Stats } from "@/components/admin/Kit";
import { localName, requestsApi, type Named, type Page, type RequestRow, type RequestStats, type RequestTypeOption } from "@/lib/requests";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import ItemPicker, { type PickedItem } from "./ItemPicker";
import { formatDate, RequestsFrame, StageBadge, type Content, type PageProps } from "./shared";

type Load = { status: "loading" } | { status: "unavailable"; message: string } | { status: "ready"; page: Page<RequestRow> & { stats: RequestStats } };

export default function RequestsView(props: PageProps) {
  return (
    <RequestsFrame {...props}>
      <List content={props.dictionary.myRequests} locale={props.locale} />
    </RequestsFrame>
  );
}

function List({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [page, setPage] = useState(1);
  const [creating, setCreating] = useState(false);

  const reload = useCallback(async () => {
    setLoad({ status: "loading" });
    const result = await requestsApi.mine(page);
    if (result.ok) return setLoad({ status: "ready", page: result.data });
    if (result.error.kind === "unauthenticated") return router.replace("/login");
    setLoad({ status: "unavailable", message: userMessage(result.error, content) });
  }, [page, content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  return (
    <section className={list.panel}>
      {creating ? (
        <NewRequest content={content} locale={locale} onCancel={() => setCreating(false)} onCreated={(id) => router.push(`/requests/${id}`)} />
      ) : null}
      <div className={list.top}>
        {!creating ? (
          <button type="button" className={forms.primaryButton} onClick={() => setCreating(true)}>
            <Plus size={18} aria-hidden /> {content.add}
          </button>
        ) : null}
        <strong className={list.heading}>{content.listTitle}</strong>
      </div>
      {load.status === "loading" ? (
        <p className={forms.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      ) : load.status === "unavailable" ? (
        <div role="alert">
          <p className={forms.error}>{load.message}</p>
          <button type="button" className={shell.secondaryButton} onClick={() => void reload()}>
            {content.retry}
          </button>
        </div>
      ) : (
        <>
          {load.page.stats.total > 0 ? (
            <Stats>
              <StatRing value={load.page.stats.total} total={load.page.stats.total} label={content.statTotal} icon={ClipboardList} />
              <StatRing value={load.page.stats.in_progress} total={load.page.stats.total} label={content.stage.with_handler} icon={Hourglass} />
              <StatRing value={load.page.stats.returned} total={load.page.stats.total} label={content.stage.returned} tone="warning" icon={Undo2} />
              <StatRing value={load.page.stats.approved} total={load.page.stats.total} label={content.stage.approved} tone="success" icon={CircleCheck} />
              <StatRing value={load.page.stats.rejected} total={load.page.stats.total} label={content.stage.rejected} tone="danger" icon={CircleX} />
              <StatRing value={load.page.stats.withdrawn} total={load.page.stats.total} label={content.stage.withdrawn} tone="muted" icon={Ban} />
            </Stats>
          ) : null}
          {load.page.count === 0 ? (
            <p className={forms.empty}><Inbox size={22} aria-hidden /> {content.empty}</p>
          ) : (
            <div className={list.tableWrap}>
              <table className={list.table}>
                <thead>
                  <tr>
                    <th>#</th>
                    <th><FileText size={15} aria-hidden /> {content.colTitle}</th>
                    <th><Shapes size={15} aria-hidden /> {content.colType}</th>
                    <th><Building2 size={15} aria-hidden /> {content.colUnit}</th>
                    <th><CalendarDays size={15} aria-hidden /> {content.colDate}</th>
                    <th><MapPin size={15} aria-hidden /> {content.colNow}</th>
                    <th><Activity size={15} aria-hidden /> {content.colState}</th>
                  </tr>
                </thead>
                <tbody>
                  {load.page.results.map((row, index) => {
                    const live = row.live_steps[0];
                    return (
                      <tr key={row.id}>
                        <td><span className={list.num}>{index + 1}</span></td>
                        <td><span className={list.subject}><i aria-hidden><ClipboardList size={15} /></i><Link href={`/requests/${row.id}`}>{row.title}</Link></span></td>
                        <td>{localName(row.request_type, locale)}</td>
                        <td className={list.muted}>{localName(row.organisation_unit, locale)}</td>
                        <td className={list.muted}>{formatDate(row.created_at, locale)}</td>
                        <td className={list.muted}>{live && live.step_type !== "START" && (live.position || live.unit) ? live.position ?? live.unit : "—"}</td>
                        <td className={list.states}><StageBadge row={row} content={content} /></td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          {load.page.previous || load.page.next ? (
            <div className={forms.formActions}>
              <button type="button" className={shell.secondaryButton} disabled={!load.page.previous} onClick={() => setPage(page - 1)}>
                {content.previous}
              </button>
              <button type="button" className={shell.secondaryButton} disabled={!load.page.next} onClick={() => setPage(page + 1)}>
                {content.next}
              </button>
            </div>
          ) : null}
        </>
      )}
    </section>
  );
}

function NewRequest({ content, locale, onCancel, onCreated }: {
  content: Content;
  locale: Locale;
  onCancel: () => void;
  onCreated: (id: number) => void;
}) {
  const [options, setOptions] = useState<{ units: Named[]; types: RequestTypeOption[] } | null>(null);
  const [picked, setPicked] = useState<PickedItem[]>([]);
  const [failure, setFailure] = useState<string | null>(null);
  const [input, setInput] = useState({ request_type: "", organisation_unit: "", title: "", body: "" });
  const [error, setError] = useState<ApiError | null>(null);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? [userMessage(error, content)] : error?.kind === "validation" && error.detail ? [error.detail] : [];

  useEffect(() => {
    void Promise.all([requestsApi.units(), requestsApi.types()]).then(([units, types]) => {
      if (units.ok && types.ok) {
        setOptions({ units: units.data, types: types.data });
        // اختيار تلقائي حين لا يوجد إلا خيار واحد.
        setInput((current) => ({
          ...current,
          organisation_unit: units.data.length === 1 ? String(units.data[0].id) : current.organisation_unit,
          request_type: types.data.length === 1 ? String(types.data[0].id) : current.request_type,
        }));
      } else {
        const failed = !units.ok ? units.error : !types.ok ? types.error : null;
        setFailure(failed ? userMessage(failed, content) : content.unavailable);
      }
    });
  }, [content]);

  // نوع «طلب تجهيز»: تُختار المواد من الكتالوج.
  const wantsItems = options?.types.find((kind) => String(kind.id) === input.request_type)?.asks_for_items === true;

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    const result = await requestsApi.submit({
      organisation_unit: Number(input.organisation_unit) || 0,
      request_type: Number(input.request_type) || 0,
      title: input.title.trim(),
      body: input.body.trim(),
      ...(wantsItems ? { items: picked.map((row) => ({ item: row.item, quantity: row.quantity })) } : {}),
    });
    if (result.ok) onCreated(result.data.id);
    else setError(result.error);
  }

  if (failure) return <p className={forms.error} role="alert">{failure}</p>;
  if (!options) {
    return (
      <p className={forms.hint} role="status">
        <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
      </p>
    );
  }

  const fieldError = (name: string) => (errors[name] ? <small className={items.fieldError}>{errors[name].join(" ")}</small> : null);
  const select = (name: "request_type" | "organisation_unit", rows: Named[]) => {
    const Icon = name === "request_type" ? Shapes : Building2;
    return (
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><Icon size={14} /></i> {content.fields[name]} *</span>
        <select value={input[name]} disabled={!rows.length} onChange={(event) => setInput({ ...input, [name]: event.target.value })} aria-invalid={!!errors[name] || undefined}>
          <option value="">{content.choose}</option>
          {rows.map((row) => <option key={row.id} value={row.id}>{localName(row, locale)}</option>)}
        </select>
        {!rows.length ? <small className={items.blockHint}>{name === "request_type" ? content.noTypes : content.noUnits}</small> : null}
        {fieldError(name)}
      </label>
    );
  };
  const ready = options.types.length > 0 && options.units.length > 0;

  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={submit} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><ClipboardList size={18} /></span>
        <strong>{content.newTitle}</strong>
        <button type="button" className={items.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
        <section className={items.formGroup}>
          <h4><b>1</b><span><ClipboardList size={18} aria-hidden /> {content.sections.basic}</span></h4>
          <div className={items.grid3}>
            {select("request_type", options.types)}
            {select("organisation_unit", options.units)}
            <label className={items.field}>
              <span><i className={items.labelIcon} aria-hidden><Type size={14} /></i> {content.fields.title} *</span>
              <input value={input.title} maxLength={200} onChange={(event) => setInput({ ...input, title: event.target.value })} aria-invalid={!!errors.title || undefined} />
              {fieldError("title")}
            </label>
          </div>
        </section>
        {wantsItems ? (
          <section className={items.formGroup}>
            <h4><b>2</b><span><Shapes size={18} aria-hidden /> {content.sections.items}</span></h4>
            <ItemPicker content={content} value={picked} onChange={setPicked} error={errors.items} />
          </section>
        ) : null}
        <section className={items.formGroup}>
          <h4><b>{wantsItems ? 3 : 2}</b><span><FileText size={18} aria-hidden /> {content.sections.details}</span></h4>
          <label className={`${items.field} ${items.wide}`}>
            <span><i className={items.labelIcon} aria-hidden><FileText size={14} /></i> {content.fields.body}</span>
            <textarea rows={5} value={input.body} onChange={(event) => setInput({ ...input, body: event.target.value })} aria-invalid={!!errors.body || undefined} />
            {fieldError("body")}
          </label>
        </section>
        {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      </div>
      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={onCancel}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton} disabled={!ready}><Save size={16} aria-hidden /> {content.submit}</button>
      </footer>
    </form>
  );
}
