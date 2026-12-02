"use client";

import {
  Award, BadgeCheck, CalendarDays, CheckCircle2, Clock3, FilePlus2, FileText, Filter, History, Layers, ListFilter, LoaderCircle,
  Pencil, PencilLine, RefreshCw, RotateCcw, Search, Send, ShieldX, Trash2, UserRound, type LucideIcon,
} from "lucide-react";
import { useEffect, useState } from "react";
import type { Locale } from "@/i18n/dictionaries";
import { documentsApi, type HistoryEvent } from "@/lib/hr";
import styles from "./timeline.module.css";

// --- السجل الزمني للملف بالملف الشخصي: تبويبات، وتصفية (بحث، نوع، فترة) ---

type Group = "documents" | "education" | "personal" | "request";
const GROUPS: { key: Group; icon: LucideIcon; ar: string; en: string }[] = [
  { key: "documents", icon: FileText, ar: "الوثائق", en: "Documents" },
  { key: "education", icon: Award, ar: "الشهادات", en: "Qualifications" },
  { key: "personal", icon: UserRound, ar: "البيانات الشخصية", en: "Personal data" },
  { key: "request", icon: PencilLine, ar: "طلبات التعديل", en: "Change requests" },
];
const groupOf = (area: HistoryEvent["area"]): Group => (area === "record" || area === "profile" ? "personal" : area);
const AREA_LABEL: Record<HistoryEvent["area"], [string, string]> = {
  documents: ["الوثائق", "Documents"], education: ["الشهادات", "Qualifications"], record: ["البيانات الشخصية", "Personal data"],
  profile: ["التفصيلي", "Details"], request: ["طلبات التعديل", "Change requests"],
};
const KINDS: Record<HistoryEvent["kind"], [string, string]> = {
  added: ["أُضيفت", "Added"], updated: ["عُدّلت", "Edited"], replaced: ["استُبدل ملفها", "File replaced"], verified: ["وُثّقت", "Verified"],
  rejected: ["رُفضت", "Rejected"], deleted: ["حُذفت", "Deleted"], requested: ["أُرسل للموافقة", "Sent for approval"], approved: ["قُبل", "Approved"],
};
const ICONS: Record<HistoryEvent["kind"], LucideIcon> = {
  added: FilePlus2, updated: Pencil, replaced: RefreshCw, verified: BadgeCheck, rejected: ShieldX, deleted: Trash2, requested: Send, approved: CheckCircle2,
};
const ALL: Group[] = GROUPS.map((group) => group.key);

export default function ProfileTimeline({ locale, refresh }: { locale: Locale; refresh: number }) {
  const ar = locale === "ar";
  const [rows, setRows] = useState<HistoryEvent[] | null>(null);
  const [picked, setPicked] = useState<Group[]>(ALL);
  const [query, setQuery] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [limit, setLimit] = useState(8);
  const date = new Intl.DateTimeFormat(ar ? "ar-IQ-u-nu-latn" : "en-GB", { year: "numeric", month: "2-digit", day: "2-digit" });
  const time = new Intl.DateTimeFormat(ar ? "ar-IQ-u-nu-latn" : "en-GB", { hour: "numeric", minute: "2-digit" });

  useEffect(() => {
    let live = true;
    void documentsApi.history("me").then((result) => { if (live) setRows(result.ok ? result.data : []); });
    return () => { live = false; };
  }, [refresh]);

  const everything = picked.length === ALL.length;
  const needle = query.trim().toLowerCase();
  const shown = (rows ?? []).filter((row) => picked.includes(groupOf(row.area))
    && (!needle || [row.title, row.reason, row.actor?.name].some((value) => value?.toLowerCase().includes(needle)))
    && (!from || row.at.slice(0, 10) >= from) && (!to || row.at.slice(0, 10) <= to));
  const toggle = (key: Group) => setPicked(picked.includes(key) ? picked.filter((item) => item !== key) : [...picked, key]);
  const reset = () => { setPicked(ALL); setQuery(""); setFrom(""); setTo(""); setLimit(8); };

  return (
    <div className={styles.layout}>
      <section className={styles.main}>
        <div className={styles.tabs} role="tablist">
          <button type="button" role="tab" aria-selected={everything} onClick={() => setPicked(ALL)}><Layers size={20} aria-hidden /> {ar ? "الكل" : "All"}</button>
          {GROUPS.map(({ key, icon: Icon, ar: label, en }) => (
            <button key={key} type="button" role="tab" aria-selected={!everything && picked.length === 1 && picked[0] === key} onClick={() => setPicked([key])}>
              <Icon size={20} aria-hidden /> {ar ? label : en}
            </button>
          ))}
        </div>

        <h2 className={styles.title}><History size={26} aria-hidden /> {ar ? "السجل الزمني للملف" : "Record timeline"}</h2>

        {rows === null ? <LoaderCircle size={22} className={styles.spin} aria-hidden /> : shown.length === 0 ? (
          <p className={styles.empty}>{rows.length ? (ar ? "لا نتائج بهذه التصفية." : "No matches.") : (ar ? "لم يحدث شيء على هذا الملف بعد." : "Nothing yet.")}</p>
        ) : (
          <>
            <ol className={styles.line}>
              {shown.slice(0, limit).map((row, index) => {
                const Icon = ICONS[row.kind];
                const at = new Date(row.at);
                return (
                  <li key={row.id} data-kind={row.kind} data-first={index === 0 || undefined}>
                    <span className={styles.dot} aria-hidden />
                    <div className={styles.event}>
                      <span className={styles.icon} aria-hidden><Icon size={24} /></span>
                      <div className={styles.what}>
                        <strong>{row.title} — {KINDS[row.kind][ar ? 0 : 1]}</strong>
                        <span className={styles.area}>{AREA_LABEL[row.area][ar ? 0 : 1]}</span>
                        {row.reason ? <small>{ar ? "السبب:" : "Reason:"} {row.reason}</small> : null}
                      </div>
                      <span className={styles.by}>{row.actor ? `${ar ? "بواسطة" : "by"} ${row.actor.name}` : ""}</span>
                      <span className={styles.self}>{row.self ? <><UserRound size={15} aria-hidden /> {ar ? "بنفسه" : "Self"}</> : null}</span>
                      <span className={styles.when}>
                        <span><CalendarDays size={15} aria-hidden /> {date.format(at)}</span>
                        <span><Clock3 size={15} aria-hidden /> {time.format(at)}</span>
                      </span>
                    </div>
                  </li>
                );
              })}
            </ol>
            {shown.length > limit ? <button type="button" className={styles.more} onClick={() => setLimit(limit + 10)}>{ar ? "عرض المزيد" : "Show more"}</button> : null}
          </>
        )}
      </section>

      <aside className={styles.side}>
        <h3><Filter size={22} aria-hidden /> {ar ? "تصفية السجل" : "Filter"}</h3>
        <label className={styles.search}><Search size={16} aria-hidden />
          <input value={query} placeholder={ar ? "ابحث في السجل …" : "Search…"} onChange={(event) => setQuery(event.target.value)} /></label>
        <h4><ListFilter size={18} aria-hidden /> {ar ? "نوع السجل" : "Type"}</h4>
        <label className={styles.check}><input type="checkbox" checked={everything} onChange={() => setPicked(everything ? [] : ALL)} /> <Layers size={17} aria-hidden /> {ar ? "الكل" : "All"}</label>
        {GROUPS.map(({ key, icon: Icon, ar: label, en }) => (
          <label key={key} className={styles.check}><input type="checkbox" checked={picked.includes(key)} onChange={() => toggle(key)} /> <Icon size={17} aria-hidden /> {ar ? label : en}</label>
        ))}
        <hr />
        <h4><CalendarDays size={18} aria-hidden /> {ar ? "الفترة الزمنية" : "Period"}</h4>
        <label className={styles.date}><span>{ar ? "من تاريخ" : "From"}</span><input type="date" value={from} max={to || undefined} onChange={(event) => setFrom(event.target.value)} /></label>
        <label className={styles.date}><span>{ar ? "إلى تاريخ" : "To"}</span><input type="date" value={to} min={from || undefined} onChange={(event) => setTo(event.target.value)} /></label>
        <button type="button" className={styles.reset} onClick={reset}><RotateCcw size={18} aria-hidden /> {ar ? "إعادة التعيين" : "Reset"}</button>
      </aside>
    </div>
  );
}
