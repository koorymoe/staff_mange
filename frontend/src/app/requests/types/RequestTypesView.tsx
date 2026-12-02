"use client";

import Denied from "@/components/status/Denied";
import { CalendarDays, CircleAlert, CircleCheck, FileText, GitBranch, Layers, Route, ListChecks, LoaderCircle, Pencil, Plus, Power, Users } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Chips, Empty, Field, kit, Notice, Options, Pill, SearchBox, Section, Sheet, StatRing, Stats, Switch, TreePicker, formatDate } from "@/components/admin/Kit";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import {
  canManageRequestTypes,
  requestTypesApi,
  typeName,
  typeValues,
  type Audience,
  type RequestTypeInput,
  type RequestTypeRow,
  type WorkflowChoice,
  type WorkflowState,
} from "@/lib/request-types";
import { userMessage } from "@/lib/users";
import { PageBanner } from "../../profile/DocumentsHome";
import t from "./types.module.css";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";

type Content = Dictionary["requestTypes"];
type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "requestTypes" | "administration"> };
type Load =
  | { status: "loading" }
  | { status: "denied" }
  | { status: "unavailable"; message: string }
  | { status: "ready"; rows: RequestTypeRow[]; workflows: WorkflowChoice[]; audience: Audience };
type Notice = { tone: "success" | "error"; text: string } | null;

export default function RequestTypesView({ locale, dictionary }: Props) {
  const { requestTypes: content, home, administration } = dictionary;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{home.nav.home}</Link>
              </li>
              <li>
                <Link href="/administration">{administration.title}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <PageBanner title={content.title} subtitle={content.description} icon={ListChecks} />
          <div className={kit.themed}>
          {canManageRequestTypes(permissions, user.is_superuser === true) ? (
            <Manager content={content} locale={locale} />
          ) : (
            <Denied text={content.denied} />
          )}
          </div>
        </div>
      )}
    </AppShell>
  );
}


function StateBadge({ state, content }: { state: WorkflowState; content: Content }) {
  if (state === "ACTIVE") return <Pill tone="success" dot>{content.state.ACTIVE}</Pill>;
  if (state === "DRAFT") return <Pill tone="warning" dot>{content.state.DRAFT}</Pill>;
  return <Pill tone="danger" dot>{content.state.missing}</Pill>;
}

function Manager({ content, locale }: { content: Content; locale: Locale }) {
  const router = useRouter();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [form, setForm] = useState<{ row: RequestTypeRow | null } | null>(null);
  const [notice, setNotice] = useState<Notice>(null);
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const [ready, setReady] = useState("");

  const failed = useCallback(
    (error: ApiError) => {
      if (error.kind === "unauthenticated") return router.replace("/login");
      setNotice({ tone: "error", text: userMessage(error, content) });
    },
    [router, content],
  );

  const reload = useCallback(async () => {
    const [rows, workflows, audience] = await Promise.all([requestTypesApi.list(), requestTypesApi.workflows(), requestTypesApi.audience()]);
    if (rows.ok && workflows.ok && audience.ok) {
      return setLoad({ status: "ready", rows: rows.data, workflows: workflows.data, audience: audience.data });
    }
    const error = !rows.ok ? rows.error : !workflows.ok ? workflows.error : !audience.ok ? audience.error : null;
    if (error?.kind === "unauthenticated") return router.replace("/login");
    if (error?.kind === "forbidden") return setLoad({ status: "denied" });
    setLoad({ status: "unavailable", message: error ? userMessage(error, content) : content.unavailable });
  }, [content, router]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload();
  }, [reload]);

  const saved = (text: string) => {
    setForm(null);
    setNotice({ tone: "success", text });
    void reload();
  };

  if (load.status === "loading") {
    return (
      <section className={shell.panel}>
        <p className={kit.hint} role="status">
          <LoaderCircle className={shell.spinner} size={18} aria-hidden /> {content.loading}
        </p>
      </section>
    );
  }
  if (load.status === "denied") return <Denied text={content.denied} />;
  if (load.status === "unavailable") {
    return (
      <section className={shell.panel}>
        <Notice tone="error">{load.message}</Notice>
        <button type="button" className={kit.ghost} onClick={() => void reload()}>
          {content.retry}
        </button>
      </section>
    );
  }

  const wanted = query.trim().toLowerCase();
  const rows = load.rows.filter((row) =>
    (!wanted || [row.code, row.name_en, row.name_ar ?? ""].some((text) => text.toLowerCase().includes(wanted)))
    && (!status || String(row.is_active) === status)
    && (!ready || (ready === "ACTIVE" ? row.workflow_state === "ACTIVE" : row.workflow_state !== "ACTIVE")));
  const addButton = (
    <button type="button" className={kit.primary} onClick={() => setForm({ row: null })}>
      <Plus size={18} aria-hidden />
      {content.add}
    </button>
  );

  if (form) {
    return (
      <section className={shell.panel}>
        <TypeForm content={content} locale={locale} row={form.row} workflows={load.workflows} audience={load.audience}
          onCancel={() => setForm(null)} onSaved={saved} onFailed={failed} />
      </section>
    );
  }

  return (
    <section className={shell.panel}>
      {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}
      {load.rows.length === 0 ? (
        <Empty icon={ListChecks} title={content.empty} text={content.emptyHint} action={addButton} />
      ) : (
        <>
          <Stats>
            <StatRing value={load.rows.length} total={load.rows.length} label={content.statTotal} icon={Layers} />
            <StatRing value={load.rows.filter((row) => row.is_active).length} total={load.rows.length} label={content.statActive} tone="success" icon={CircleCheck} />
            <StatRing value={load.rows.filter((row) => row.workflow_state === "ACTIVE").length} total={load.rows.length}
              label={content.statReady} tone="primary" icon={Route} />
            <StatRing value={load.rows.filter((row) => row.workflow_state !== "ACTIVE").length} total={load.rows.length}
              label={content.statNotReady} tone="warning" icon={CircleAlert} />
          </Stats>
          <div className={t.tools}>
            <select className={t.select} aria-label={content.readiness} value={ready} onChange={(event) => setReady(event.target.value)}>
              <option value="">{content.readiness}: {content.allStates}</option>
              <option value="ACTIVE">{content.statReady}</option>
              <option value="NOT">{content.statNotReady}</option>
            </select>
            <select className={t.select} aria-label={content.colStatus} value={status} onChange={(event) => setStatus(event.target.value)}>
              <option value="">{content.colStatus}: {content.allStates}</option>
              <option value="true">{content.active}</option>
              <option value="false">{content.inactive}</option>
            </select>
            <SearchBox value={query} onChange={setQuery} placeholder={content.searchTypes} />
            <span className={t.add}>{addButton}</span>
          </div>
          <div className={t.wrap}>
            <table className={t.table}>
              <thead>
                <tr>
                  <th>{content.colType}</th>
                  <th><GitBranch size={15} aria-hidden /> {content.fields.workflow_code}</th>
                  <th><Users size={15} aria-hidden /> {content.audience}</th>
                  <th><CircleCheck size={15} aria-hidden /> {content.colStatus}</th>
                  <th><CalendarDays size={15} aria-hidden /> {content.createdAt}</th>
                  <th>{content.colActions}</th>
                </tr>
              </thead>
              <tbody>
                {rows.length === 0 ? (
                  <tr><td colSpan={6} className={t.none}>{content.noMatch}</td></tr>
                ) : rows.map((row) => (
                  <tr key={row.id} data-muted={!row.is_active || undefined}>
                    <th scope="row">
                      <span className={t.type}>
                        <span className={t.icon} aria-hidden><FileText size={18} /></span>
                        <span><b>{typeName(row, locale)}</b><code dir="ltr">{row.code}</code></span>
                      </span>
                    </th>
                    <td>
                      <span className={t.path}>
                        <span dir="ltr">{row.workflow_code}</span>
                        <StateBadge state={row.workflow_state} content={content} />
                      </span>
                    </td>
                    <td><span className={t.muted}>{audienceText(row, load.audience, content, locale)}</span></td>
                    <td><span className={t.status} data-on={row.is_active || undefined}>{row.is_active ? content.active : content.inactive}</span></td>
                    <td className={t.muted}>{formatDate(row.created_at, locale)}</td>
                    <td>
                      <span className={t.actions}>
                        <button type="button" className={t.iconButton} onClick={() => setForm({ row })} aria-label={content.edit} title={content.edit}>
                          <Pencil size={15} aria-hidden />
                        </button>
                        <button type="button" className={t.toggle} data-on={row.is_active || undefined}
                          onClick={async () => {
                            if (row.is_active && !window.confirm(content.confirmDeactivate.replace("{name}", typeName(row, locale)))) return;
                            const result = await requestTypesApi.update(row.id, { is_active: !row.is_active });
                            if (result.ok) saved(row.is_active ? content.deactivated : content.reactivated);
                            else failed(result.error);
                          }}>
                          <Power size={15} aria-hidden /> {row.is_active ? content.deactivate : content.reactivate}
                        </button>
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className={t.foot}>{content.total.replace("{n}", String(load.rows.length))}</p>
        </>
      )}
    </section>
  );
}

function audienceText(row: RequestTypeRow, audience: Audience, content: Content, locale: Locale) {
  const kinds = audience.user_types.filter((kind) => row.allowed_user_types.includes(kind.id)).map((kind) => kind.name);
  const units = audience.units.filter((unit) => row.allowed_units.includes(unit.id)).map((unit) => typeName({ ...unit, code: "" }, locale));
  const parts = [kinds.join("، "), units.join("، ") + (units.length && row.include_descendants ? ` + ${content.underThem}` : "")];
  return parts.filter(Boolean).join(" · ") || content.everyone;
}

function TypeForm({
  content,
  locale,
  row,
  workflows,
  audience,
  onCancel,
  onSaved,
  onFailed,
}: {
  content: Content;
  locale: Locale;
  row: RequestTypeRow | null;
  workflows: WorkflowChoice[];
  audience: Audience;
  onCancel: () => void;
  onSaved: (text: string) => void;
  onFailed: (error: ApiError) => void;
}) {
  const [input, setInput] = useState<RequestTypeInput>({
    code: row?.code ?? "",
    name_ar: row?.name_ar ?? "",
    name_en: row?.name_en ?? "",
    workflow_code: row?.workflow_code ?? "",
    allowed_user_types: row?.allowed_user_types ?? [],
    allowed_units: row?.allowed_units ?? [],
    include_descendants: row?.include_descendants ?? false,
    asks_for_items: row?.asks_for_items ?? false,
  });
  const [error, setError] = useState<ApiError | null>(null);
  const [busy, setBusy] = useState(false);
  const errors = error?.kind === "validation" ? error.fields : {};
  const general = error && error.kind !== "validation" ? [userMessage(error, content)] : error?.kind === "validation" && error.detail ? [error.detail] : [];
  const chosen = workflows.find((choice) => choice.code === input.workflow_code);
  // المسار الحالي يبقى في القائمة حتى لو لم يعد صالحاً، كي لا يتغير صامتاً عند حفظ الاسم.
  const options: { code: string; state: WorkflowState }[] =
    row && !chosen && row.workflow_code ? [...workflows, { code: row.workflow_code, state: null }] : workflows;
  const set = (patch: Partial<RequestTypeInput>) => setInput({ ...input, ...patch });

  async function submit(event?: FormEvent) {
    event?.preventDefault();
    setError(null);
    setBusy(true);
    const values = typeValues(input, row === null);
    const result = row ? await requestTypesApi.update(row.id, values) : await requestTypesApi.create(values);
    setBusy(false);
    if (result.ok) onSaved(row ? content.saved : content.created);
    else if (result.error.kind === "validation") setError(result.error);
    else onFailed(result.error);
  }

  return (
    <Sheet
      title={row ? content.editTitle.replace("{name}", typeName(row, locale)) : content.newTitle}
      subtitle={content.formHint}
      onClose={onCancel}
      closeLabel={content.cancel}
      footer={
        <>
          <button type="button" className={kit.primary} disabled={busy} onClick={() => void submit()}>
            {busy ? <LoaderCircle className={shell.spinner} size={16} aria-hidden /> : null}
            {content.save}
          </button>
          <button type="button" className={kit.ghost} onClick={onCancel}>
            {content.cancel}
          </button>
        </>
      }
    >
      <form onSubmit={submit} noValidate style={{ display: "contents" }}>
        {general.length ? <Notice tone="error">{general.join(" ")}</Notice> : null}

        <Section icon={FileText} title={content.basics}>
          {row === null ? (
            <Field label={content.fields.code} hint={content.codeHint} error={errors.code} required>
              <input className={kit.input} dir="ltr" value={input.code} placeholder="general-administrative-request"
                onChange={(event) => set({ code: event.target.value })} aria-invalid={!!errors.code || undefined} />
            </Field>
          ) : (
            <Field label={content.fields.code} group>
              <span className={kit.code}>{row.code}</span>
            </Field>
          )}
          <div className={kit.row2}>
            <Field label={content.fields.name_ar} error={errors.name_ar}>
              <input className={kit.input} value={input.name_ar} placeholder="طلب إداري عام" onChange={(event) => set({ name_ar: event.target.value })} />
            </Field>
            <Field label={content.fields.name_en} error={errors.name_en} required>
              <input className={kit.input} dir="ltr" value={input.name_en} placeholder="General request"
                onChange={(event) => set({ name_en: event.target.value })} aria-invalid={!!errors.name_en || undefined} />
            </Field>
          </div>
        </Section>

        <Section icon={GitBranch} title={content.fields.workflow_code} hint={content.workflowHint}>
          {options.length === 0 ? (
            <Notice tone="warning">{content.noWorkflows}</Notice>
          ) : (
            <Options
              label={content.fields.workflow_code}
              value={input.workflow_code}
              onChange={(value) => set({ workflow_code: value })}
              options={options.map((choice) => ({ value: choice.code, title: choice.code, badge: <StateBadge state={choice.state} content={content} /> }))}
            />
          )}
          {errors.workflow_code ? <small className={kit.error}>{errors.workflow_code.join(" ")}</small> : null}
          {chosen?.state === "DRAFT" ? <Notice tone="warning">{content.draftWarning}</Notice> : null}
          <Switch
            checked={input.asks_for_items ?? false}
            onChange={(value) => set({ asks_for_items: value })}
            title={content.asksForItems}
            hint={content.asksForItemsHint}
          />
        </Section>

        <Section icon={Users} title={content.audience} hint={content.audienceHint}>
          <Field label={content.userTypes} error={errors.allowed_user_types} group>
            <Chips
              options={audience.user_types.map((kind) => ({ value: kind.id, label: kind.name }))}
              selected={input.allowed_user_types ?? []}
              onToggle={(id) => {
                const current = input.allowed_user_types ?? [];
                set({ allowed_user_types: current.includes(id) ? current.filter((value) => value !== id) : [...current, id] });
              }}
            />
          </Field>
          <Field label={content.units} error={errors.allowed_units} group>
            <TreePicker
              items={audience.units.map((unit) => ({ id: unit.id, label: typeName({ ...unit, code: "" }, locale), parent: unit.parent }))}
              selected={input.allowed_units ?? []}
              onChange={(ids) => set({ allowed_units: ids })}
              cascade={input.include_descendants ?? false}
              labels={{
                search: content.searchUnits, empty: content.noMatch, remove: content.remove, included: content.included,
                all: content.allUnits, units: content.units, open: content.openUnit, selectLevel: content.selectLevel,
              }}
            />
          </Field>
          <Switch
            checked={input.include_descendants ?? false}
            onChange={(value) => set({ include_descendants: value })}
            title={content.includeDescendants}
            hint={content.includeDescendantsHint}
            disabled={(input.allowed_units ?? []).length === 0}
          />
        </Section>
      </form>
    </Sheet>
  );
}
