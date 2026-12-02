"use client";

import {
  BarChart3, CalendarDays, CircleCheck, CircleX, Clock3, Download, Eye, FileImage, FileText, GraduationCap, Hourglass, House, IdCard,
  Archive, History, Layers, Pencil, Plus, Search, Upload, UserRound, X, type LucideIcon,
} from "lucide-react";
import Image from "next/image";
import { Fragment, useEffect, useState } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import { documentsApi, type Checklist, type DocumentKind, type PersonalDocument } from "@/lib/hr";
import AddDocument from "./AddDocument";
import BannerArt from "./BannerArt";
import { GROUPS, kindGroup } from "../administration/hr/documents/DocumentsPanel";
import DocumentDialog from "../administration/hr/documents/DocumentDialog";
import ProfileTimeline from "./ProfileTimeline";
import folderIcon from "../../../public/profile/docs-folder.webp";
import summaryArt from "../../../public/profile/docs-folder-clear.webp";
import styles from "./documents-home.module.css";

// --- صفحة الوثائق بالملف الشخصي: ملخص، المطلوب، وآخر المضاف. «عرض الكل» يعرض كل الوثائق مع التعديل والأرشفة والنسخ والسجل ---

const ITEM_ICONS: Record<string, LucideIcon> = { residence_card: House, national_id: IdCard, nationality_certificate: UserRound, graduation: GraduationCap };

/** بانر صفحات الملف (الوثائق، الملف الوظيفي، التعليم، ذمتي): نفس الشكل، والعنوان والأيقونة تتغير. */
export function PageBanner({ title, subtitle, icon: Icon, media }: { title: string; subtitle: string; icon?: LucideIcon; media?: React.ReactNode }) {
  return (
    <section className={styles.banner}>
      <BannerArt />
      <span className={styles.ghostDocs} aria-hidden><FileText size={90} strokeWidth={1} /><FileText size={64} strokeWidth={1} /></span>
      <svg className={styles.pattern} viewBox="0 0 100 100" aria-hidden>
        <g fill="none" stroke="#dcbf75" strokeOpacity="0.35" strokeWidth="1">
          <path d="M50 5L95 50L50 95L5 50Z" /><path d="M50 20L80 50L50 80L20 50Z" /><path d="M5 5L95 95M95 5L5 95" />
        </g>
      </svg>
      <span className={styles.iconTile} aria-hidden={media ? undefined : true}>
        {media ? media : Icon ? <Icon className={styles.tileGlyph} size={58} strokeWidth={1.5} /> : <Image src={folderIcon} alt="" fill sizes="140px" className={styles.contain} />}
      </span>
      <div className={styles.bannerText}>
        <h1>{title} <i className={styles.goldLine} aria-hidden /></h1>
        <p>{subtitle}</p>
        <span className={styles.divider} aria-hidden><i /><b /><i /></span>
      </div>
    </section>
  );
}

export default function DocumentsHome({ locale, content, loading }: { locale: Locale; content: Dictionary["home"]["hr"]["docs"]; loading: string }) {
  const ar = locale === "ar";
  const [data, setData] = useState<{ docs: PersonalDocument[]; checklist?: Checklist; canEdit: boolean } | "error" | null>(null);
  const [all, setAll] = useState(false);
  const [adding, setAdding] = useState<false | { kinds?: readonly DocumentKind[]; title?: string }>(false);
  const [version, setVersion] = useState(0);
  const [editing, setEditing] = useState<PersonalDocument | null>(null);
  const [viewing, setViewing] = useState<PersonalDocument | null>(null);
  const [archiving, setArchiving] = useState<{ id: number; reason: string; error: string } | null>(null);
  const [query, setQuery] = useState("");
  const [group, setGroup] = useState<string>("all");
  const [bottom, setBottom] = useState<"docs" | "history">("docs");
  const date = new Intl.DateTimeFormat(ar ? "ar-IQ-u-nu-latn" : "en-GB", { year: "numeric", month: "2-digit", day: "2-digit" });
  const time = new Intl.DateTimeFormat(ar ? "ar-IQ-u-nu-latn" : "en-GB", { hour: "numeric", minute: "2-digit" });

  useEffect(() => {
    let live = true;
    void documentsApi.list("me").then((result) => {
      if (live) setData(result.ok ? { docs: result.data.results, checklist: result.data.checklist, canEdit: result.data.can_edit } : "error");
    });
    return () => { live = false; };
  }, [version]);

  if (data === null) return <p className={styles.muted}>{loading}</p>;
  if (data === "error") return <p className={styles.muted} role="alert">{content.failed}</p>;

  const count = (status: string) => data.docs.filter((doc) => doc.verification_status === status).length;
  const stats: { key: string; icon: LucideIcon; label: string; value: number; tone: string }[] = [
    { key: "total", icon: Layers, label: ar ? "إجمالي الوثائق" : "Total", value: data.docs.length, tone: "plain" },
    { key: "verified", icon: CircleCheck, label: ar ? "معتمدة" : "Approved", value: count("VERIFIED"), tone: "green" },
    { key: "pending", icon: Hourglass, label: ar ? "قيد المراجعة" : "In review", value: count("PENDING"), tone: "gold" },
    { key: "rejected", icon: CircleX, label: ar ? "مرفوضة" : "Rejected", value: count("REJECTED"), tone: "red" },
  ];
  const required = (data.checklist?.items ?? []).filter((item) => item.required).slice(0, 5);
  const sorted = [...data.docs].sort((a, b) => b.updated_at.localeCompare(a.updated_at));
  const needle = query.trim().toLowerCase();
  const recent = all
    ? sorted.filter((doc) => (group === "all" || kindGroup(doc.kind) === group)
      && (!needle || [doc.title, doc.kind_label, doc.number, doc.original_name].some((value) => value?.toLowerCase().includes(needle))))
    : sorted.slice(0, 3);
  const refresh = () => setVersion((value) => value + 1);

  async function archive(id: number, reason: string) {
    const result = await documentsApi.archive("me", id, reason.trim());
    if (!result.ok) {
      const message = result.error.kind === "validation" ? Object.values(result.error.fields).flat().join(" ") : (ar ? "تعذّر الحذف." : "Could not remove.");
      return setArchiving({ id, reason, error: message });
    }
    setArchiving(null);
    refresh();
  }
  const stateLabel = (state: string) => state === "MISSING" || state === "NO_FILE" ? (ar ? "غير مرفوعة" : "Not uploaded")
    : state === "VERIFIED" || state === "COVERED" ? (ar ? "معتمدة" : "Approved") : state === "REJECTED" ? (ar ? "مرفوضة" : "Rejected") : (ar ? "قيد المراجعة" : "In review");

  async function openFile(doc: PersonalDocument, save: boolean) {
    const file = await documentsApi.file("me", doc.id);
    if (!file.ok) return;
    const url = URL.createObjectURL(file.data.blob);
    if (save) {
      const link = document.createElement("a");
      link.href = url;
      link.download = doc.original_name || "document";
      link.click();
    } else window.open(url, "_blank", "noopener");
    window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  }

  return (
    <div className={styles.page}>
      {adding ? <AddDocument locale={locale} content={content} kinds={adding.kinds} title={adding.title} onClose={() => setAdding(false)} onSaved={() => { setAdding(false); refresh(); }} /> : null}
      {editing ? <AddDocument key={editing.id} locale={locale} content={content} doc={editing} onClose={() => setEditing(null)} onSaved={() => { setEditing(null); refresh(); }} /> : null}
      {viewing ? <DocumentDialog doc={viewing} userId="me" locale={locale} title={viewing.title || viewing.kind_label} canEdit={data.canEdit}
        onClose={() => setViewing(null)} onEdit={(doc) => { setViewing(null); setEditing(doc); }} /> : null}
      <section className={styles.card}>
        <header className={styles.head}>
          <div>
            <h2><BarChart3 size={26} aria-hidden /> {ar ? "ملخص الوثائق" : "Documents summary"}</h2>
            <p>{ar ? "نظرة سريعة على حالة وثائقك الحالية" : "A quick look at your documents"}</p>
          </div>
          {data.canEdit ? (
            <div className={styles.actions}>
              <label className={styles.search}><Search size={16} aria-hidden />
                <input value={query} aria-label={ar ? "بحث" : "Search"} placeholder={ar ? "ابحث بالاسم أو الرقم …" : "Search…"}
                  onChange={(event) => { setQuery(event.target.value); if (event.target.value.trim()) { setAll(true); setBottom("docs"); } }} /></label>
              <button type="button" className={styles.primary} onClick={() => setAdding({})}><Plus size={18} aria-hidden /> {ar ? "إضافة وثيقة" : "Add document"}</button>
            </div>
          ) : null}
        </header>

        <div className={styles.statsRow}>
          <span className={styles.summaryArt} aria-hidden><Image src={summaryArt} alt="" fill sizes="160px" className={styles.contain} /></span>
          {stats.map(({ key, icon: Icon, label, value, tone }) => (
            <div key={key} className={styles.stat} data-tone={tone}>
              <span className={styles.statIcon} aria-hidden><Icon size={26} /></span>
              <div><strong>{value}</strong><span>{label}</span></div>
            </div>
          ))}
        </div>

        {required.length ? (
          <div className={styles.required}>
            {required.map((item) => {
              const Icon = ITEM_ICONS[item.key] ?? FileText;
              const missing = item.state === "MISSING" || item.state === "NO_FILE";
              const canUpload = data.canEdit && (missing || item.state === "REJECTED");
              return (
                <button key={item.key} type="button" className={styles.req} data-open={canUpload || undefined} disabled={!canUpload}
                  title={canUpload ? (ar ? "ارفع هذه الوثيقة" : "Upload this document") : undefined}
                  onClick={() => setAdding({ kinds: item.kinds, title: item.kinds.length === 1 ? content.kinds[item.kinds[0]] : "" })}>
                  <span className={styles.reqIcon} aria-hidden><Icon size={24} /></span>
                  <div>
                    <strong>{item.label}</strong>
                    <span>{missing ? (ar ? "لم تُرفع بعد" : "Not uploaded yet") : stateLabel(item.state)}</span>
                    <em data-state={item.state}>{canUpload ? <Upload size={13} aria-hidden /> : <CircleCheck size={13} aria-hidden />} {canUpload ? (ar ? "ارفع الآن" : "Upload now") : stateLabel(item.state)}</em>
                  </div>
                </button>
              );
            })}
          </div>
        ) : null}
      </section>

      <section className={styles.card}>
        <header className={styles.head}>
          <div className={styles.switch} role="tablist">
            <button type="button" role="tab" aria-selected={bottom === "docs"} onClick={() => setBottom("docs")}>
              {all ? <Layers size={18} aria-hidden /> : <Clock3 size={18} aria-hidden />} {all ? (ar ? "كل الوثائق" : "All documents") : (ar ? "آخر الوثائق المضافة" : "Recently added")}</button>
            <button type="button" role="tab" aria-selected={bottom === "history"} onClick={() => setBottom("history")}>
              <History size={18} aria-hidden /> {ar ? "السجل الزمني" : "Timeline"}</button>
          </div>
          {bottom === "docs" ? <div className={styles.actions}>
          <button type="button" className={styles.primary} onClick={() => { setAll(!all); setArchiving(null); }}>{all ? (ar ? "عرض الأحدث فقط" : "Latest only") : (ar ? "عرض الكل" : "Show all")} ‹</button>
          </div> : null}
        </header>
        {bottom === "history" ? <ProfileTimeline locale={locale} refresh={version} /> : <>
        {all ? (
          <div className={styles.filters}>
            <div className={styles.pills} role="group" aria-label={ar ? "تصنيف" : "Group"}>
              <button type="button" aria-pressed={group === "all"} onClick={() => setGroup("all")}>{ar ? "الكل" : "All"} ({data.docs.length})</button>
              {GROUPS.map(({ key, icon: Icon }) => {
                const n = data.docs.filter((doc) => kindGroup(doc.kind) === key).length;
                return n ? <button key={key} type="button" aria-pressed={group === key} onClick={() => setGroup(key)}><Icon size={15} aria-hidden /> {content.groups[key]} ({n})</button> : null;
              })}
            </div>
          </div>
        ) : null}
        {recent.length ? (
          <div className={styles.tableWrap}>
            <table className={styles.table}>
              <thead>
                <tr>
                  <th>{ar ? "اسم الوثيقة" : "Document"}</th><th>{ar ? "النوع" : "Type"}</th><th>{ar ? "الحالة" : "Status"}</th>
                  <th>{ar ? "تاريخ الإضافة" : "Added"}</th><th>{ar ? "بواسطة" : "By"}</th><th aria-label={ar ? "إجراءات" : "Actions"} />
                </tr>
              </thead>
              <tbody>
                {recent.map((doc) => {
                  const image = doc.content_type.startsWith("image/");
                  const at = new Date(doc.updated_at);
                  return (
                    <Fragment key={doc.id}><tr>
                      <td className={styles.name}>{image ? <FileImage size={22} aria-hidden /> : <FileText size={22} data-pdf aria-hidden />} {doc.title || doc.kind_label}</td>
                      <td><span className={styles.chip}>{image ? <FileImage size={15} aria-hidden /> : <FileText size={15} aria-hidden />} {doc.kind_label}</span></td>
                      <td><span className={styles.status} data-state={doc.verification_status}>
                        {doc.verification_status === "VERIFIED" ? <CircleCheck size={15} aria-hidden /> : doc.verification_status === "REJECTED" ? <CircleX size={15} aria-hidden /> : <Hourglass size={15} aria-hidden />}
                        {doc.verification_label}</span></td>
                      <td className={styles.when}><CalendarDays size={15} aria-hidden /> {date.format(at)} <span>{time.format(at)}</span></td>
                      <td className={styles.by}><UserRound size={15} aria-hidden /> {doc.updated_by?.name ?? doc.verified_by?.name ?? "—"}</td>
                      <td className={styles.rowActions}>
                        <button type="button" aria-label={ar ? "التفاصيل والنسخ" : "Details & versions"} title={ar ? "التفاصيل والنسخ السابقة" : "Details & versions"} onClick={() => setViewing(doc)}><Eye size={16} /></button>
                        {doc.has_file ? (
                          <button type="button" aria-label={ar ? "تنزيل" : "Download"} title={ar ? "تنزيل" : "Download"} onClick={() => void openFile(doc, true)}><Download size={16} /></button>
                        ) : null}
                        {data.canEdit ? (
                          <>
                            <button type="button" aria-label={ar ? "تعديل" : "Edit"} title={ar ? "تعديل" : "Edit"} onClick={() => setEditing(doc)}><Pencil size={16} /></button>
                            <button type="button" data-danger aria-label={ar ? "حذف" : "Remove"} title={ar ? "حذف" : "Remove"} onClick={() => setArchiving({ id: doc.id, reason: "", error: "" })}><Archive size={16} /></button>
                          </>
                        ) : null}
                      </td>
                    </tr>
                    {archiving?.id === doc.id ? (
                      <tr className={styles.confirmRow}><td colSpan={6}>
                        <div className={styles.confirm}>
                          <span>{ar ? "تُحذف الوثيقة من ملفك وتبقى محفوظة بالأرشيف مع نسخها." : "The document leaves your file and is kept in the archive."}</span>
                          <input value={archiving.reason} autoFocus placeholder={ar ? "السبب (اختياري)" : "Reason (optional)"} onChange={(event) => setArchiving({ ...archiving, reason: event.target.value })} />
                          <button type="button" data-danger onClick={() => void archive(doc.id, archiving.reason)}><Archive size={15} aria-hidden /> {ar ? "تأكيد الحذف" : "Confirm"}</button>
                          <button type="button" onClick={() => setArchiving(null)}><X size={15} aria-hidden /> {content.cancel}</button>
                          {archiving.error ? <small role="alert">{archiving.error}</small> : null}
                        </div>
                      </td></tr>
                    ) : null}</Fragment>
                  );
                })}
              </tbody>
            </table>
          </div>
        ) : <p className={styles.muted}>{content.empty}</p>}
        </>}
      </section>
    </div>
  );
}
