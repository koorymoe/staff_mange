"use client";

import { BarChart3, Building2, CalendarDays, Coins, Layers, LayoutDashboard, ListChecks, CalendarRange, Clock3, FileText, Paperclip, Plus, Send, Settings, Tags, X } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import type { Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { amount, eligible, leavesApi, period, type LeaveRow, type NewLeave, type Options, type Part, type Preview } from "@/lib/leaves";
import { userMessage } from "@/lib/users";
import forms from "../contact-methods/contact-methods.module.css";
import bal from "./balances.module.css";
import items from "../administration/hr/items.module.css";
import t from "./theme.module.css";
import list from "../archive/letters.module.css";
import ref from "../system/reference-data/reference.module.css";
import shell from "../home.module.css";
import { BalancesTab, CalendarTab, ReportsTab, TypesTab } from "./AdminTabs";
import { DashboardTab } from "./DashboardTab";
import { UsageTab } from "./UsageTab";
import { balanceLine, errorsOf, Failure, LeavesFrame, Loading, RoutingBadge, StatusBadge, useLoad, type Content, type PageProps } from "./shared";

type Tab = "dashboard" | "mine" | "team" | "types" | "calendar" | "balances" | "usage" | "reports";
const TAB_ICONS: Record<Tab, typeof CalendarDays> = {
  dashboard: LayoutDashboard, mine: FileText, team: ListChecks, types: Layers, calendar: CalendarDays, balances: Coins, usage: BarChart3, reports: BarChart3,
};
const SETTINGS_TABS: Tab[] = ["types", "calendar", "balances", "usage"];

// صفحتان: «الإجازات» لتقديم الطلبات ومتابعتها، و«إعدادات الإجازات» للأنواع والقواعد والعطل والأرصدة (كل شيء يحدده المسؤول)
export default function LeavesView(props: PageProps & { area?: "requests" | "settings" }) {
  const area = props.area ?? "requests";
  const content = props.dictionary.leaves;
  const { load, reload } = useLoad(leavesApi.options, content);
  const [tab, setTab] = useState<Tab>(area === "settings" ? "types" : "dashboard");
  const [startNew, setStartNew] = useState(false);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const wanted = (params.get("new") === "1" ? "mine" : params.get("tab")) as Tab | null;
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (wanted && (area === "settings") === SETTINGS_TABS.includes(wanted)) setTab(wanted);
    if (params.get("new") === "1") setStartNew(true);
  }, [area]);

  function newRequest() {
    setStartNew(true);
    setTab("mine");
  }

  const tabs = useMemo(() => {
    if (load.status !== "ready") return (area === "settings" ? [] : ["dashboard"]) as Tab[];
    const can = load.data.can;
    const out: Tab[] = [];
    if (area === "requests") {
      out.push("dashboard", "mine");
      if (can.view_request) out.push("team");
      if (can.view_reports) out.push("reports");
    } else {
      if (can.manage_leavetype || can.manage_rules || can.approve_rules) out.push("types", "calendar");
      if (can.manage_balances) out.push("balances");
      if (can.manage_leavetype || can.manage_balances) out.push("usage");
    }
    return out;
  }, [load, area]);
  const active = tabs.includes(tab) ? tab : (tabs[0] ?? "dashboard");
  const canSettings = load.status === "ready" && (load.data.can.manage_leavetype || load.data.can.manage_rules
    || load.data.can.approve_rules || load.data.can.manage_balances);

  return (
    <LeavesFrame {...props}>
      {load.status === "loading" ? (
        <Loading content={content} />
      ) : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : (
        <>
          {load.data.catalog_missing.length ? (
            <p className={forms.error} role="alert">{content.catalogMissing}: {load.data.catalog_missing.join("، ")}</p>
          ) : null}
          {area === "settings" && !tabs.length ? <p className={forms.hint}>{content.noSettingsAccess}</p> : null}
          <div className={t.topBar}>
            {tabs.length > 1 ? (
              <nav className={ref.tabs} role="tablist">
                {tabs.map((key) => (
                  <button key={key} type="button" role="tab" className={ref.tab} aria-selected={active === key} onClick={() => setTab(key)}>
                    {(() => { const Icon = TAB_ICONS[key]; return <Icon size={16} aria-hidden />; })()} {content.tabs[key]}
                  </button>
                ))}
              </nav>
            ) : <span />}
            {area === "requests" && canSettings ? (
              <Link href="/leaves/settings" className={t.settings}><Settings size={16} aria-hidden /> {content.settingsPage}</Link>
            ) : area === "settings" ? (
              <Link href="/leaves" className={t.settings}><CalendarDays size={16} aria-hidden /> {content.requestsPage}</Link>
            ) : null}
          </div>
          {active === "dashboard" ? (
            <DashboardTab content={content} locale={props.locale} onNewRequest={newRequest} onOpenTeam={() => setTab("team")} />
          ) : null}
          {active === "mine" ? <Mine key={String(startNew)} options={load.data} content={content} locale={props.locale} startNew={startNew} /> : null}
          {active === "team" ? <Team content={content} locale={props.locale} /> : null}
          {active === "types" ? <TypesTab options={load.data} content={content} /> : null}
          {active === "calendar" ? <CalendarTab content={content} canEdit={load.data.can.manage_leavetype} /> : null}
          {active === "balances" ? <BalancesTab options={load.data} content={content} /> : null}
          {active === "usage" ? <UsageTab options={load.data} content={content} canPolicies={load.data.can.manage_leavetype} canDecide={load.data.can.manage_balances} /> : null}
          {active === "reports" ? <ReportsTab content={content} /> : null}
        </>
      )}
    </LeavesFrame>
  );
}

// --- طلباتي ---

function Mine({ options, content, locale, startNew }: { options: Options; content: Content; locale: Locale; startNew: boolean }) {
  const router = useRouter();
  const [creating, setCreating] = useState(startNew);
  const { load, reload } = useLoad(leavesApi.mine, content);
  const balances = useLoad(useCallback(() => leavesApi.balance(), []), content);

  return (
    <section className={shell.panel}>
      <h2 className={shell.sectionTitle}>{content.myBalance}</h2>
      {balances.load.status === "ready" ? (
        balances.load.data.balances.some((row) => row.configured) ? (
          <ul className={forms.list}>
            {balances.load.data.balances.filter((row) => row.configured).map((row) => (
              <li key={row.leave_type.id} className={forms.row}>
                <div className={forms.rowText}>
                  <span className={forms.rowValue}>{row.leave_type.name_ar}</span>
                  <span className={forms.rowMeta}>{balanceLine(row, content)}</span>
                </div>
                <span className={forms.badgeActive}>
                  {content.balance.available}: {amount(row.available)} {content.unit[row.leave_type.unit]}
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className={forms.hint}>{content.noBalances}</p>
        )
      ) : null}

      {creating ? (
        <NewLeaveForm options={options} content={content} onCancel={() => setCreating(false)}
          onCreated={(id) => { void reload(); router.push(`/leaves/${id}`); }} />
      ) : (
        <button type="button" className={forms.primaryButton} onClick={() => setCreating(true)}>
          <Plus size={18} aria-hidden /> {content.newRequest}
        </button>
      )}

      {load.status === "loading" ? <Loading content={content} /> : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : (
        <RequestList rows={load.data} content={content} locale={locale} />
      )}
    </section>
  );
}

function RequestList({ rows, content, locale, showRequester = false }: { rows: LeaveRow[]; content: Content; locale: Locale; showRequester?: boolean }) {
  if (rows.length === 0) return <p className={forms.empty}>{content.empty}</p>;
  const day = (value: string) => new Date(value).toLocaleDateString(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB");
  return (
    <div className={list.tableWrap}>
      <table className={list.table}>
        <thead>
          <tr>
            <th>#</th>
            <th>{content.fields.leave_type}</th>
            {showRequester ? <th>{content.requester}</th> : null}
            <th>{content.fields.organisation_unit}</th>
            <th>{content.period}</th>
            <th>{content.submittedAt}</th>
            <th>{content.statusLabel}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => (
            <tr key={row.id}>
              <td><span className={list.num}>{index + 1}</span></td>
              <td><Link href={`/leaves/${row.id}`} className={list.subject}>{row.leave_type.name_ar}</Link></td>
              {showRequester ? <td>{row.requester.name}</td> : null}
              <td className={list.muted}>{row.organisation_unit.name}</td>
              <td>{period(row)} · {amount(row.amount)} {content.unit[row.leave_type.unit]}</td>
              <td className={list.muted}>{day(row.created_at)}</td>
              <td className={list.states}><StatusBadge status={row.status} content={content} /> <RoutingBadge row={row} content={content} /></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const EMPTY = { leave_type: "", organisation_unit: "", start_date: "", end_date: "", part: "FULL" as Part, hours: "", reason: "" };

function NewLeaveForm({ options, content, onCancel, onCreated }: { options: Options; content: Content; onCancel: () => void; onCreated: (id: number) => void }) {
  const [input, setInput] = useState({ ...EMPTY, organisation_unit: options.units.length === 1 ? String(options.units[0].id) : "" });
  const [files, setFiles] = useState<File[]>([]);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [busy, setBusy] = useState(false);
  const kind = options.types.find((row) => String(row.id) === input.leave_type);

  useEffect(() => {
    if (!kind || !input.start_date || !eligible(kind)) return;
    let live = true;
    void leavesApi.preview({ leave_type: kind.id, start_date: input.start_date, end_date: input.end_date || input.start_date, part: input.part,
      hours: input.hours }).then((result) => { if (live) setPreview(result.ok ? result.data : null); });
    return () => { live = false; };
  }, [kind, input.start_date, input.end_date, input.part, input.hours]);

  // ليست أخطاء اتصال: بيانات لم تُعَدّ بعد. رسالة توضيحية وزر إغلاق، لا «إعادة المحاولة».
  if (options.types.length === 0 || options.units.length === 0) {
    return (
      <div role="status">
        <p className={forms.hint}>{options.types.length === 0 ? content.noTypes : content.noUnits}</p>
        <button type="button" className={shell.secondaryButton} onClick={onCancel}>{content.cancel}</button>
      </div>
    );
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!kind) return;
    setBusy(true);
    setError(null);
    const values: NewLeave = { leave_type: kind.id, organisation_unit: Number(input.organisation_unit) || 0, start_date: input.start_date,
      end_date: input.end_date || input.start_date, part: input.part, hours: input.hours, reason: input.reason.trim(), files };
    const result = await leavesApi.submit(values);
    setBusy(false);
    if (result.ok) onCreated(result.data.id);
    else setError(result.error);
  }

  const { fields, general } = errorsOf(error);
  const fieldError = (name: string) => (fields[name] ? <small className={forms.fieldError}>{fields[name].join(" ")}</small> : null);
  const hourly = kind?.unit === "HOUR";

  return (
    <form className={`${items.editor} ${items.qualForm}`} onSubmit={submit} noValidate>
      <header className={items.editorHead}>
        <span className={items.editorIcon} aria-hidden><CalendarDays size={18} /></span>
        <strong>{content.newRequest}</strong>
        <button type="button" className={items.iconButton} onClick={onCancel} aria-label={content.cancel}><X size={16} /></button>
      </header>
      <div className={items.body}>
      <section className={items.formGroup}>
        <h4><b>1</b><span><Tags size={18} aria-hidden /> {content.fields.leave_type}</span></h4>
        <div className={items.grid3}>
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><Tags size={14} /></i> {content.fields.leave_type} *</span>
        <select value={input.leave_type} onChange={(event) => { setPreview(null); setInput({ ...input, leave_type: event.target.value }); }}>
          <option value="">{content.choose}</option>
          {options.types.map((row) => (
            <option key={row.id} value={row.id} disabled={!eligible(row)}>
              {row.name_ar}{eligible(row) ? "" : ` — ${content.notEligible}`}
            </option>
          ))}
        </select>
        {kind && !eligible(kind) ? <small className={forms.fieldError}>{kind.eligibility}</small> : null}
        {fieldError("leave_type")}
      </label>
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><Building2 size={14} /></i> {content.fields.organisation_unit} *</span>
        <select value={input.organisation_unit} onChange={(event) => setInput({ ...input, organisation_unit: event.target.value })}>
          <option value="">{content.choose}</option>
          {options.units.map((row) => <option key={row.id} value={row.id}>{row.name}</option>)}
        </select>
        {fieldError("organisation_unit")}
      </label>
        </div>
        {kind?.description ? <p className={items.blockHint}>{kind.description}</p> : null}
      </section>
      <section className={items.formGroup}>
        <h4><b>2</b><span><CalendarRange size={18} aria-hidden /> {content.fields.start_date} / {content.fields.end_date}</span></h4>
        <div className={items.grid3}>
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><CalendarDays size={14} /></i> {content.fields.start_date} *</span>
        <input type="date" value={input.start_date} onChange={(event) => setInput({ ...input, start_date: event.target.value })} />
        {fieldError("start_date")}
      </label>
      {!hourly && input.part === "FULL" ? (
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><CalendarDays size={14} /></i> {content.fields.end_date}</span>
          <input type="date" value={input.end_date} min={input.start_date} onChange={(event) => setInput({ ...input, end_date: event.target.value })} />
          {fieldError("end_date")}
        </label>
      ) : null}
      {kind?.allows_half_day ? (
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><Clock3 size={14} /></i> {content.fields.part}</span>
          <select value={input.part} onChange={(event) => setInput({ ...input, part: event.target.value as Part, end_date: "" })}>
            {(["FULL", "FIRST_HALF", "SECOND_HALF"] as Part[]).map((part) => <option key={part} value={part}>{content.part[part]}</option>)}
          </select>
          {fieldError("part")}
        </label>
      ) : null}
      {hourly ? (
        <label className={items.field}>
          <span><i className={items.labelIcon} aria-hidden><Clock3 size={14} /></i> {content.fields.hours}</span>
          <input type="number" min="0.25" step="0.25" value={input.hours} onChange={(event) => setInput({ ...input, hours: event.target.value })} />
          {fieldError("hours")}
        </label>
      ) : null}
        </div>
      </section>
      <section className={items.formGroup}>
        <h4><b>3</b><span><FileText size={18} aria-hidden /> {content.fields.reason}</span></h4>
      <label className={`${items.field} ${items.wide}`}>
        <span><i className={items.labelIcon} aria-hidden><FileText size={14} /></i> {content.fields.reason}</span>
        <textarea rows={3} value={input.reason} onChange={(event) => setInput({ ...input, reason: event.target.value })} />
      </label>
      <label className={items.field}>
        <span><i className={items.labelIcon} aria-hidden><Paperclip size={14} /></i> {content.fields.files}{kind?.requires_document ? ` — ${content.documentNeeded}: ${kind.document_note}` : ""}</span>
        <input type="file" multiple accept="application/pdf,image/jpeg,image/png" onChange={(event) => setFiles(Array.from(event.target.files ?? []))} />
        {fieldError("files")}
      </label>
      </section>
      {preview ? (
        preview.ok ? (
          <p className={forms.hint} role="status">
            {content.computed}: {amount(preview.amount)} {content.unit[preview.unit]}
            {preview.balance?.configured ? ` · ${content.afterRequest}: ${amount(Number(preview.balance.available) - Number(preview.amount))}` : ""}
          </p>
        ) : (
          <p className={forms.error} role="status">{Object.values(preview.errors).flat().join(" ")}</p>
        )
      ) : null}
      </div>
      {general.length ? <p className={forms.error} role="alert">{general.join(" ")}</p> : null}
      {error && error.kind !== "validation" ? <p className={forms.error} role="alert">{userMessage(error, content)}</p> : null}
      <footer className={items.editorFoot}>
        <button type="button" className={forms.linkButton} onClick={onCancel}><X size={16} aria-hidden /> {content.cancel}</button>
        <button type="submit" className={forms.primaryButton} disabled={busy || !kind || !eligible(kind)}><Send size={16} aria-hidden /> {content.submit}</button>
      </footer>
    </form>
  );
}

// --- متابعة الطلبات (الموارد البشرية والموافقون؛ النطاق من الخادم) ---

function Team({ content, locale }: { content: Content; locale: Locale }) {
  const [filters, setFilters] = useState({ status: "", q: "", from: "", to: "" });
  const [applied, setApplied] = useState(filters);
  const fetcher = useCallback(() => leavesApi.team(Object.fromEntries(Object.entries(applied).filter(([, value]) => value))), [applied]);
  const { load, reload } = useLoad(fetcher, content);

  const quick = (status: string) => { const next = { ...filters, status }; setFilters(next); setApplied(next); };
  const filtered = Object.values(applied).some(Boolean);

  return (
    <section className={shell.panel}>
      <div className={bal.guide}>
        <strong>متابعة الطلبات</strong>
        <p>كل طلبات الإجازة اللي تكدر تشوفها (موظفين وحداتك أو كل الكلية حسب صلاحيتك). منها تعرف منو طالب إجازة، ووين وصل طلبه، وتفتحه حتى توافق أو ترفض إذا الدور عليك.</p>
      </div>
      <div className={bal.chipsRow} role="radiogroup" aria-label={content.filters.status}>
        {[["", "الكل"], ["PENDING", "بانتظار الموافقة"], ["APPROVED", "موافق عليها"], ["REJECTED", "مرفوضة"], ["WITHDRAWN", "مسحوبة"]].map(([key, label]) => (
          <button key={key} type="button" role="radio" aria-checked={applied.status === key} onClick={() => quick(key)}>{label}</button>
        ))}
      </div>
      <form className={bal.filters} onSubmit={(event) => { event.preventDefault(); setApplied(filters); }}>
        <label><span>الموظف</span>
          <input placeholder="الاسم أو الرقم الوظيفي" value={filters.q} onChange={(event) => setFilters({ ...filters, q: event.target.value })} /></label>
        <label className={bal.year} style={{ flexBasis: 170 }}><span>إجازات تبدأ من</span>
          <input type="date" value={filters.from} onChange={(event) => setFilters({ ...filters, from: event.target.value })} /></label>
        <label className={bal.year} style={{ flexBasis: 170 }}><span>إلى</span>
          <input type="date" value={filters.to} onChange={(event) => setFilters({ ...filters, to: event.target.value })} /></label>
        <button type="submit" className={shell.secondaryButton}>بحث</button>
        {filtered ? <button type="button" className={forms.linkButton} onClick={() => { const none = { status: "", q: "", from: "", to: "" }; setFilters(none); setApplied(none); }}>مسح الفلاتر</button> : null}
      </form>
      {load.status === "loading" ? <Loading content={content} /> : load.status === "failed" ? (
        <Failure message={load.message} onRetry={() => void reload()} content={content} />
      ) : load.data.length === 0 ? (
        <p className={forms.empty}>{filtered ? "ما اكو طلبات تطابق البحث." : "ما اكو طلبات إجازة بعد. أول ما يقدّم موظف طلب يطلع هنا."}</p>
      ) : (
        <RequestList rows={load.data} content={content} locale={locale} showRequester />
      )}
    </section>
  );
}
