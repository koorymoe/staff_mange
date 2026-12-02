"use client";

import { useUrlChoice, useUrlId } from "@/lib/use-url-state";
import { useSearchParams } from "next/navigation";
import {
  Award, BarChart3, BriefcaseBusiness, CalendarDays, Check, Clock3, Download, FileCheck2, FilePen, FilePlus2, FileText, MapPinned, Network, Printer, Search,
  ShieldCheck, UserRound, UserRoundCog, X, type LucideIcon,
} from "lucide-react";
import ProfilePrint from "@/components/ProfilePrint";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { HR_CODES, documentsApi, formModes, hrApi, type PendingChange, type RecordResponse, type StaffRow } from "@/lib/hr";
import { hasPermission, type Permissions } from "@/lib/permissions";
import forms from "../../../contact-methods/contact-methods.module.css";
import shell from "../../../home.module.css";
import AppShell, { type ShellDictionary } from "../../../home/AppShell";
import styles from "../../administration.module.css";
import ProfilePanel from "../ProfilePanel";
import { PageBanner } from "../../../profile/DocumentsHome";
import RecordForm from "../RecordForm";
import { HR_PATH, hrLinksFor } from "../sections";
import list from "./employees.module.css";
import GeoDistribution from "./GeoDistribution";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "administration"> };

export default function EmployeesView({ locale, dictionary }: Props) {
  const { home, administration } = dictionary;
  const content = home.hr;
  const mapOnly = useSearchParams().get("tab") === "geo";
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => (
        <div className={shell.systemPage}>
          <nav aria-label={administration.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li><Link href="/">{home.nav.home}</Link></li>
              <li><Link href="/administration">{administration.title}</Link></li>
              <li><Link href={HR_PATH}>{content.title}</Link></li>
              {mapOnly ? (
                <>
                  <li><Link href={`${HR_PATH}/personal`}>{content.sections.personal.title}</Link></li>
                  <li aria-current="page">{locale === "ar" ? "الخريطة" : "Map"}</li>
                </>
              ) : <li aria-current="page">{content.sections.personal.title}</li>}
            </ol>
          </nav>
          {mapOnly ? null : <PageBanner title={content.sections.personal.title} subtitle={content.staff.description} icon={UserRoundCog} />}
          {allowed(permissions, user.is_superuser === true)
            ? <Tabs locale={locale} home={home} links={hrLinksFor(permissions, user.is_superuser === true)} />
            : <p className={forms.error} role="alert">{content.staff.denied}</p>}
        </div>
      )}
    </AppShell>
  );
}

function allowed(permissions: Permissions, superuser: boolean) {
  // أي صلاحية موارد بشرية (عامة، قسم، موافقة) تفتح القائمة؛ الخادم يحدد النطاق وما يُعدَّل.
  return superuser || hasPermission(permissions, HR_CODES.view) || hasPermission(permissions, HR_CODES.change)
    || [...(permissions ?? [])].some((code) => code.startsWith("hr."));
}

// --- تبويبان: ملف الموظف، والتوزيع الجغرافي للكادر ---

function Tabs({ locale, home, links }: { locale: Locale; home: ShellDictionary["home"]; links: ReturnType<typeof hrLinksFor> }) {
  const ar = locale === "ar";
  const content = home.hr;
  const [tab, setTab] = useUrlChoice("tab", ["record", "geo"] as const, "record", ["gov", "district"]);
  const tabs = [
    { key: "record", label: content.geo.tabRecord, icon: UserRoundCog },
    { key: "geo", label: content.geo.title, icon: MapPinned },
  ] as const;
  return (
    <div className={list.page}>
      <div className={list.tabs} role="tablist" hidden={tab === "geo"}>
        {tabs.map(({ key, label, icon: Icon }) => (
          <button key={key} type="button" role="tab" id={`tab-${key}`} aria-selected={tab === key} aria-controls={`panel-${key}`} onClick={() => setTab(key)}>
            <Icon size={16} aria-hidden /> {label}
          </button>
        ))}
        {links.changes ? <Link href={`${HR_PATH}/changes`}><FilePen size={16} aria-hidden /> {ar ? "طلبات تعديل الملفات" : "Change requests"}</Link> : null}
        {links.policy ? <Link href={`${HR_PATH}/policy`}><ShieldCheck size={16} aria-hidden /> {ar ? "سياسة الملف الشخصي" : "Profile policy"}</Link> : null}
        <Link href={`${HR_PATH}/education/report`}><BarChart3 size={16} aria-hidden /> {ar ? "تقرير التطوير الأكاديمي" : "Academic development report"}</Link>
      </div>
      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
        {tab === "record" ? <Staff locale={locale} home={home} /> : <GeoDistribution content={content.geo} locale={locale} />}
      </div>
    </div>
  );
}

// --- اختيار الموظف من مربع صغير، ثم ملفه في صفحة واحدة ---

function Staff({ locale, home }: { locale: Locale; home: ShellDictionary["home"] }) {
  const [printing, setPrinting] = useState(false);
  const closePrint = useCallback(() => setPrinting(false), []);
  const content = home.hr;
  const [people, setPeople] = useState<StaffRow[] | "error" | null>(null);
  const [selected, setSelected] = useUrlId("person");

  // --- أول موظف يُختار تلقائياً دون إضافة خطوة رجوع ---
  useEffect(() => {
    if (Array.isArray(people) && people.length && selected === null) setSelected(people[0].id, { replace: true });
  }, [people, selected, setSelected]);
  const [detail, setDetail] = useState<RecordResponse | "error" | null>(null);

  const reload = useCallback(async () => {
    const result = await hrApi.staff({ page_size: 100 });
    setPeople(result.ok ? result.data.results : "error");
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(() => void reload(), 0);
    return () => window.clearTimeout(timer);
  }, [reload]);

  useEffect(() => {
    if (selected === null) return;
    let live = true;
    void hrApi.record(selected).then((result) => live && setDetail(result.ok ? result.data : "error"));
    return () => {
      live = false;
    };
  }, [selected]);

  if (people === null) return <p className={forms.hint}>{home.loading}</p>;
  if (people === "error") return <p className={forms.error}>{content.record.failed}</p>;
  if (!people.length) return <p className={forms.empty}>{content.staff.empty}</p>;
  const current = people.find((row) => row.id === selected);

  const ar = locale === "ar";
  return (
    <div className={list.layout}>
    <div className={list.mainCard}>
      <header className={list.mainHead}>
        <h2><UserRound size={22} aria-hidden /> {ar ? "بيانات الموظف أو التدريسي" : "Staff record"}</h2>
        {detail && detail !== "error" ? (
          <div className={list.headActions}>
            <button type="button" className={list.ghostButton} onClick={() => setPrinting(true)}><Printer size={16} aria-hidden /> {ar ? "طباعة الملف" : "Print"}</button>
            <button type="button" className={list.greenButton} onClick={() => setPrinting(true)}><Download size={16} aria-hidden /> {ar ? "حفظ الملف PDF" : "Save PDF"}</button>
          </div>
        ) : null}
      </header>
      <div className={list.picker}>
        <span className={list.searchIcon} aria-hidden><Search size={18} /></span>
        <label className={list.pickerField}>
          <span className={shell.srOnly}>{content.staff.choose}</span>
          <select value={selected ?? ""} onChange={(event) => { setDetail(null); setSelected(Number(event.target.value)); }}>
            {people.map((row) => (
              <option key={row.id} value={row.id}>
                {row.name} — @{row.username}{row.has_record ? " ✓" : ""}
              </option>
            ))}
          </select>
        </label>
        {current ? (
          <span className={list.state} data-done={current.has_record || undefined}>
            {current.has_record ? <FileCheck2 size={15} aria-hidden /> : <FilePlus2 size={15} aria-hidden />}
            {current.has_record ? content.staff.hasRecord : content.staff.noRecord}
          </span>
        ) : null}
      </div>

      {detail === null ? (
        <p className={forms.hint}>{home.loading}</p>
      ) : detail === "error" ? (
        <p className={forms.error}>{content.record.failed}</p>
      ) : (
        <div key={selected} className={list.detailBody}>
          {printing && selected ? <ProfilePrint userId={selected} collegeName={locale === "ar" ? "كلية الأسباط الجامعة" : "Alasbat University College"}
            onClose={closePrint} /> : null}
          {!detail.can_edit ? <p className={styles.readOnlyNote}>{content.staff.viewOnly}</p> : null}
          {detail.record && detail.can_edit && !detail.pending ? <p className={list.approvalNote}>{content.changes.note}</p> : null}
          {detail.pending ? (
            <PendingPanel change={detail.pending} canApprove={detail.can_approve === true} content={content}
              onReview={async (decision, reason) => {
                const result = await hrApi.review(selected!, detail.pending!.id, decision, reason);
                if (!result.ok) return result.error.kind === "validation" ? Object.values(result.error.fields)[0]?.[0] ?? content.record.failed
                  : result.error.kind === "forbidden" ? result.error.detail ?? content.record.failed : content.record.failed;
                setDetail(result.data);
                void reload();
                return null;
              }} />
          ) : null}
          <RecordForm key={selected} content={content.record} locale={locale} record={detail.record} editable={detail.can_edit} modes={formModes(detail)}
            onSave={async (input) => {
              const result = await hrApi.save(selected!, input);
              if (!result.ok) return result.error;
              setDetail(result.data);
              void reload();
              return null;
            }} />
          <h3 className={list.subTitle}>{content.profile.title}</h3>
          <ProfilePanel key={`profile-${selected}`} userId={selected!} content={content.profile} locale={locale} loading={home.loading} />
        </div>
      )}
    </div>
    {current && detail && detail !== "error" ? (
      <StaffCard key={current.id} person={current} detail={detail} locale={locale} onPrint={() => setPrinting(true)} />
    ) : null}
    </div>
  );
}

// --- بطاقة الموظف الجانبية: صورته واسمه ونوعه وأهم بياناته الوظيفية ---

function StaffCard({ person, detail, locale, onPrint }: { person: StaffRow; detail: RecordResponse; locale: Locale; onPrint: () => void }) {
  const ar = locale === "ar";
  const [photo, setPhoto] = useState<string | null>(null);
  const [unit, setUnit] = useState("");
  useEffect(() => {
    let live = true;
    let url = "";
    void documentsApi.list(person.id).then(async (result) => {
      if (!result.ok) return;
      const photos = result.data.results.filter((doc) => doc.kind === "personal_photo" && doc.has_file);
      const pick = photos.find((doc) => doc.verification_status === "VERIFIED") ?? photos[0];
      if (!pick) return;
      const file = await documentsApi.file(person.id, pick.id);
      if (live && file.ok) { url = URL.createObjectURL(file.data.blob); setPhoto(url); }
    });
    void hrApi.summary(person.id).then((result) => {
      if (live && result.ok) setUnit(result.data.memberships.find((row) => row.primary)?.unit ?? result.data.memberships[0]?.unit ?? "");
    });
    return () => { live = false; if (url) URL.revokeObjectURL(url); };
  }, [person.id]);
  const record = detail.record;
  const date = record?.appointment_date ? new Intl.DateTimeFormat(ar ? "ar-IQ-u-nu-latn" : "en-GB", { year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date(record.appointment_date)) : "—";
  const facts: [LucideIcon, string, string][] = [
    [BriefcaseBusiness, ar ? "العنوان الوظيفي" : "Job title", record?.job_title || "—"],
    [Network, ar ? "الوحدة الإدارية" : "Unit", unit || "—"],
    [CalendarDays, ar ? "تاريخ التعيين" : "Appointed", date],
    [Award, ar ? "الدرجة / المرحلة" : "Grade / step", record?.job_grade ? `${record.job_grade}${record.grade_step ? ` / ${record.grade_step}` : ""}` : "—"],
  ];
  return (
    <aside className={list.staffCard}>
      <div className={list.staffTop}>
        {/* eslint-disable-next-line @next/next/no-img-element -- صورة من blob */}
        <span className={list.staffPhoto}>{photo ? <img src={photo} alt="" /> : <UserRound size={46} strokeWidth={1.4} aria-hidden />}</span>
        <strong>{person.name}</strong>
        <span className={list.typePill}><BriefcaseBusiness size={14} aria-hidden /> {person.user_types.map((type) => type.name).join("، ") || (ar ? "موظف" : "Staff")}</span>
      </div>
      <dl className={list.facts}>
        {facts.map(([Icon, label, value]) => <div key={label}><dt><Icon size={15} aria-hidden /> {label}</dt><dd>{value}</dd></div>)}
        <div><dt><ShieldCheck size={15} aria-hidden /> {ar ? "حالة الحساب" : "Account"}</dt>
          <dd><span className={list.statePill} data-off={!person.is_active || undefined}><Check size={13} aria-hidden /> {person.is_active ? (ar ? "فعّال" : "Active") : (ar ? "معطّل" : "Inactive")}</span></dd></div>
        {detail.completeness ? <div><dt><FileCheck2 size={15} aria-hidden /> {ar ? "اكتمال الملف" : "Completeness"}</dt><dd>{detail.completeness.percent}%</dd></div> : null}
      </dl>
      <div className={list.cardActions}>
        <button type="button" onClick={onPrint} aria-label={ar ? "طباعة" : "Print"} title={ar ? "طباعة" : "Print"}><Printer size={18} /></button>
        <button type="button" onClick={onPrint} aria-label="PDF" title="PDF"><FileText size={18} /></button>
      </div>
    </aside>
  );
}

// --- تعديل معلّق: القديم مقابل الجديد، وموافقة أو رفض بسبب ---

// حقول الملف التفصيلي والعنوان في طلبات التعديل (مفاتيح profile.* و address.*)
const PROFILE_FIELD_LABELS: Record<string, string> = {
  "profile.gender": "الجنس", "profile.marital_status": "الحالة الاجتماعية", "profile.nationality": "الجنسية",
  "address.country": "الدولة", "address.administrative_division": "المحافظة/القضاء", "address.locality": "المنطقة",
  "address.street": "الشارع/المحلة", "address.alley": "الزقاق", "address.house_number": "رقم الدار",
  "address.building_number": "رقم البناية", "address.additional_details": "تفاصيل العنوان",
  "contact.email": "البريد الإلكتروني", "contact.phone": "رقم الهاتف",
};

function shown(value: unknown, content: ShellDictionary["home"]["hr"]) {
  if (value === null || value === "" || value === undefined) return content.record.notFilled;
  if (value === true) return content.record.yes;
  if (value === false) return content.record.no;
  return String(value);
}

export function PendingPanel({ change, canApprove, content, onReview }: {
  change: PendingChange; canApprove: boolean; content: ShellDictionary["home"]["hr"];
  onReview: (decision: "approve" | "reject", reason: string) => Promise<string | null>;
}) {
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const fields: Record<string, string> = { ...PROFILE_FIELD_LABELS, ...(content.record.fields as Record<string, string>) };
  const when = new Intl.DateTimeFormat("ar-IQ-u-nu-latn", { dateStyle: "medium", timeStyle: "short" }).format(new Date(change.created_at));

  async function act(decision: "approve" | "reject") {
    setBusy(true);
    const failure = await onReview(decision, reason);
    setBusy(false);
    if (failure) setError(failure);
  }

  return (
    <section className={list.pending} aria-labelledby="pending-title">
      <header>
        <Clock3 size={18} aria-hidden />
        <div>
          <h3 id="pending-title">{content.changes.title}</h3>
          <p>{content.changes.by.replace("{name}", change.requested_by.name).replace("{date}", when)}</p>
        </div>
      </header>
      <table className={list.diff}>
        <thead><tr><th scope="col">{content.changes.field}</th><th scope="col">{content.changes.old}</th><th scope="col">{content.changes.new}</th></tr></thead>
        <tbody>
          {Object.entries(change.changes).map(([field, value]) => (
            <tr key={field}>
              <th scope="row">{fields[field] ?? field}</th>
              <td><del>{shown(change.previous[field], content)}</del></td>
              <td><ins>{shown(value, content)}</ins></td>
            </tr>
          ))}
        </tbody>
      </table>
      {canApprove ? (
        rejecting ? (
          <div className={list.reviewRow}>
            <input value={reason} autoFocus placeholder={content.changes.reasonHint} onChange={(event) => setReason(event.target.value)} aria-label={content.changes.reason} />
            <button type="button" className={list.rejectButton} disabled={busy || !reason.trim()} onClick={() => void act("reject")}>{content.changes.confirmReject}</button>
            <button type="button" className={forms.linkButton} onClick={() => setRejecting(false)}>{content.changes.cancel}</button>
          </div>
        ) : (
          <div className={list.reviewRow}>
            <button type="button" className={list.approveButton} disabled={busy} onClick={() => void act("approve")}><Check size={15} aria-hidden /> {content.changes.approve}</button>
            <button type="button" className={list.rejectButton} disabled={busy} onClick={() => setRejecting(true)}><X size={15} aria-hidden /> {content.changes.reject}</button>
          </div>
        )
      ) : <p className={list.waitNote}>{content.changes.waiting}</p>}
      {error ? <p className={forms.error} role="alert">{error}</p> : null}
    </section>
  );
}
