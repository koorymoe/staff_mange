"use client";

import { Ban, CalendarCheck, CalendarDays, CalendarPlus, CircleCheck, Copy, Eye, Images, LayoutGrid, Network, Plus, RotateCcw, Search, Users, Building2, DoorOpen, FileText, Hash, KeyRound, Languages, NotebookPen, Pencil, Save, Type, UserCog, Workflow, type LucideIcon } from "lucide-react";
import items from "../administration/hr/items.module.css";
import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { HALL_CODES, hallsApi, type Flow, type Hall, type SeatChoice, type Slot, type Unit } from "@/lib/halls";
import { loadBookingTasks } from "@/lib/halls-tasks";
import { hasPermission } from "@/lib/permissions";
import { useUrlChoice } from "@/lib/use-url-state";
import forms from "../contact-methods/contact-methods.module.css";
import shell from "../home.module.css";
import AppShell, { type ShellDictionary } from "../home/AppShell";
import Approvals from "./Approvals";
import HallsCalendar from "./Calendar";
import MyBookings from "./MyBookings";
import HallArt from "./HallArt";
import styles from "./halls.module.css";
import Overview from "./Overview";
import Reports from "./Reports";
import { collegeNow, errorsOf, Field, Group, QualForm, useLoad, Waiting, type Content } from "./parts";
import { Cover, StatusBadge } from "./live";
import { dayOccupancy, daySlots, hallBadge, hallMatches, type Capacity } from "./week";

type Props = { locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "halls"> };
const TABS = ["halls", "calendar", "approvals", "mine", "manage", "reports"] as const;
type Tab = (typeof TABS)[number];

export default function HallsView({ locale, dictionary }: Props) {
  const content = dictionary.halls;
  // التبويب في الرابط (?tab=mine) حتى يرجع إليه زر «عودة» من صفحة الطلب.
  const [asked, setTab] = useUrlChoice<Tab>("tab", TABS, "halls");
  const [booking, setBooking] = useState<Hall | "pick" | null>(null);
  // عدد طلبات الحجز التي تنتظر قراره: التبويب يظهر لمن عنده طلبات فقط.
  const [waiting, setWaiting] = useState(0);
  // ومن اتخذ قرارات سابقة يبقى يرى التبويب ليراجعها.
  const [decided, setDecided] = useState(0);
  const countWaiting = useCallback(async () => {
    const [result, decided] = await Promise.all([loadBookingTasks(), hallsApi.decided()]);
    setWaiting(result.ok ? result.data.length : 0);
    setDecided(decided.ok ? decided.data.length : 0);
  }, []);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- عدد من الخادم بعد التحميل.
    void countWaiting();
  }, [countWaiting]);

  function showWeek() {
    setTab("halls");
    setBooking(null);
    // الجدول يظهر بعد تحميل بيانات التبويب: ننتظره (حتى 3 ثوانٍ) ثم ننزل إليه ونُبرزه لحظة.
    const started = Date.now();
    const find = () => {
      const table = document.getElementById("week");
      if (!table) {
        if (Date.now() - started < 3000) window.setTimeout(find, 100);
        return;
      }
      table.scrollIntoView({ behavior: "smooth", block: "start" });
      table.dataset.flash = "true";
      window.setTimeout(() => delete table.dataset.flash, 1600);
    };
    window.requestAnimationFrame(find);
  }
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {({ user, permissions }) => {
        // من لا يملك إدارة القاعات لا يفتح تبويبها حتى برابط مباشر (?tab=manage).
        const canManage = user.is_superuser === true || hasPermission(permissions, HALL_CODES.manage);
        const canReport = user.is_superuser === true || hasPermission(permissions, HALL_CODES.reports);
        const tab = (asked === "manage" && !canManage) || (asked === "reports" && !canReport) ? "halls" : asked;
        return (
        <div className={shell.systemPage}>
          <nav aria-label={content.breadcrumb}>
            <ol className={shell.breadcrumb}>
              <li>
                <Link href="/">{dictionary.home.nav.home}</Link>
              </li>
              <li aria-current="page">{content.title}</li>
            </ol>
          </nav>
          <section className={styles.hero} aria-labelledby="halls-hero">
            <HallArt />
            <div className={styles.heroText}>
              <h1 id="halls-hero" className={styles.heroTitle}>{(() => {
                // الكلمة الأولى بلون النص والباقي ذهبي («قاعات» و«الكلية»).
                const [first, ...rest] = content.overview.heroTitle.split(" ");
                return <>{first} {rest.length ? <span className={styles.heroGold}>{rest.join(" ")}</span> : null}</>;
              })()}</h1>
              <p className={styles.heroNote}>{content.overview.heroNote}</p>
              <span className={styles.heroRule} aria-hidden />
              <div className={styles.heroActions}>
                <button type="button" className={styles.outline} onClick={showWeek}>
                  <CalendarDays size={18} aria-hidden /> {content.overview.showWeek}
                </button>
                {user.is_superuser === true || hasPermission(permissions, HALL_CODES.book) ? (
                  <button type="button" className={styles.gold} onClick={() => { setTab("halls"); setBooking("pick"); }}>
                    <CalendarPlus size={18} aria-hidden /> {content.overview.bookNew}
                  </button>
                ) : null}
              </div>
            </div>
          </section>
          <div className={styles.tabs} role="tablist">
            {TABS.filter((key) => (key !== "manage" || canManage) && (key !== "reports" || canReport)
              && (key !== "approvals" || waiting > 0 || decided > 0 || tab === "approvals")).map((key) => (
              <button key={key} type="button" role="tab" aria-selected={tab === key} className={styles.tab}
                onClick={() => { setTab(key); setBooking(null); }}>
                {content.tabs[key]}
                {key === "approvals" && waiting > 0 ? <span className={styles.tabCount}>{waiting}</span> : null}
              </button>
            ))}
          </div>
          {tab === "halls" ? <Overview content={content} booking={booking} onBooking={setBooking} /> : null}
          {tab === "calendar" ? <HallsCalendar content={content} locale={locale} /> : null}
          {tab === "approvals" ? <Approvals content={content} locale={locale} onChange={() => void countWaiting()} /> : null}
          {tab === "mine" ? <MyBookings content={content} /> : null}
          {tab === "reports" ? <Reports content={content} /> : null}
          {tab === "manage" ? <ManageHalls content={content} onBook={(hall) => { setTab("halls"); setBooking(hall); }} /> : null}
        </div>
        );
      }}
    </AppShell>
  );
}

/* ---------- إدارة القاعات (لمن يملك halls.manage_hall) ---------- */

type HallForm = { code: string; name_ar: string; name_en: string; number: string; capacity: string; organisation_unit: string; workflow_code: string;
  teaching_workflow_code: string; manager_position: string; notes: string; is_active: boolean };
const EMPTY: HallForm = { code: "", name_ar: "", name_en: "", number: "", capacity: "", organisation_unit: "", workflow_code: "",
  teaching_workflow_code: "", manager_position: "", notes: "", is_active: true };

// كل القاعات (مع غير النشطة) وجدول كل منها لحساب الحالة والإشغال.
async function loadManaged() {
  const all = await hallsApi.managed();
  if (!all.ok) return all;
  // الخادم يرجع ما يديره فقط (?manage=1)؛ التصفية هنا احتياط إن كان الخادم أقدم.
  const managed = all.data.filter((hall) => hall.can_manage);
  const schedules = await Promise.all(managed.map((hall) => hallsApi.schedule(hall.id)));
  return { ok: true as const, data: managed.map((hall, index) => ({ hall, slots: schedules[index].ok ? schedules[index].data : [] })) };
}
type Managed = { hall: Hall; slots: Slot[] }[];
const BANDS = ["0-50", "51-100", "101-200", "201+"] as const;

function ManageHalls({ content, onBook }: { content: Content; onBook: (hall: Hall) => void }) {
  const load = useCallback(() => loadManaged(), []);
  const { data, failure, reload } = useLoad<Managed>(load, content);
  const [{ today, now }] = useState(collegeNow);
  // المسودة تتغير مع الكتابة، والتصفية تُطبق عند «بحث».
  const [draft, setDraft] = useState({ query: "", unit: "", capacity: "" as Capacity });
  const [applied, setApplied] = useState(draft);
  const [copied, setCopied] = useState<number | null>(null);
  const [flows, setFlows] = useState<Flow[]>([]);
  const [units, setUnits] = useState<Unit[]>([]);
  const [seats, setSeats] = useState<SeatChoice[]>([]);
  const [editing, setEditing] = useState<{ id: number | null; form: HallForm } | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const { fields, general } = errorsOf(error, content);

  useEffect(() => {
    void hallsApi.flows().then((result) => result.ok && setFlows(result.data));
    void hallsApi.units(true).then((result) => result.ok && setUnits(result.data));
    void hallsApi.positions().then((result) => result.ok && setSeats(result.data));
  }, []);

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!editing) return;
    setError(null);
    const form = editing.form;
    const values = {
      code: form.code.trim(), name_ar: form.name_ar.trim(), name_en: form.name_en.trim(), number: form.number.trim(),
      capacity: form.capacity ? Number(form.capacity) : null, organisation_unit: Number(form.organisation_unit) || undefined,
      workflow_code: form.workflow_code, teaching_workflow_code: form.teaching_workflow_code,
      manager_position: Number(form.manager_position) || null, notes: form.notes.trim(), is_active: form.is_active,
    };
    const result = editing.id ? await hallsApi.editHall(editing.id, values) : await hallsApi.addHall(values);
    if (!result.ok) return setError(result.error);
    setEditing(null);
    void reload();
  }

  if (!data) return <section className={shell.panel}><Waiting content={content} failure={failure} retry={() => void reload()} /></section>;

  if (editing) {
    const form = editing.form;
    const set = (patch: Partial<HallForm>) => setEditing({ ...editing, form: { ...form, ...patch } });
    const q = content.qual;
    const text = (name: "code" | "name_ar" | "name_en" | "number" | "capacity", icon: LucideIcon, type = "text") => (
      <Field icon={icon} label={content.fields[name]} error={fields[name]}>
        <input type={type} value={form[name]} disabled={name === "code" && editing.id !== null} onChange={(event) => set({ [name]: event.target.value })} />
      </Field>
    );
    return (
      <QualForm title={editing.id ? content.editHall.title : q.newHall} icon={editing.id ? Pencil : Plus} onSubmit={save}
        onCancel={() => { setEditing(null); setError(null); }} cancel={content.cancel} submit={<><Save size={16} aria-hidden /> {content.save}</>} general={general}>
        <Group number={1} icon={DoorOpen} title={q.basic}>
          {text("name_ar", Type)}
          {text("name_en", Languages)}
          {text("number", Hash)}
          {text("code", KeyRound)}
          {text("capacity", Users, "number")}
        </Group>
        <Group number={2} icon={Network} title={q.setup}>
          <Field icon={Building2} label={content.fields.organisation_unit} error={fields.organisation_unit}>
            <select value={form.organisation_unit} onChange={(event) => set({ organisation_unit: event.target.value })}>
              <option value="">{content.choose}</option>
              {units.map((unit) => <option key={unit.id} value={unit.id}>{unit.name_ar}</option>)}
            </select>
          </Field>
          <Field icon={Workflow} label={content.fields.workflow_code} error={fields.workflow_code}>
            <select value={form.workflow_code} onChange={(event) => set({ workflow_code: event.target.value })}>
              <option value="">{content.choose}</option>
              {flows.map((flow) => <option key={flow.code} value={flow.code}>{flow.name_ar || flow.name_en}</option>)}
            </select>
            {flows.length === 0 ? <small className={forms.hint}>{content.noFlows}</small> : null}
          </Field>
          <Field icon={Workflow} label={content.fields.teaching_workflow_code} error={fields.teaching_workflow_code}>
            <select value={form.teaching_workflow_code} onChange={(event) => set({ teaching_workflow_code: event.target.value })}>
              <option value="">{content.choose}</option>
              {flows.map((flow) => <option key={flow.code} value={flow.code}>{flow.name_ar || flow.name_en}</option>)}
            </select>
            <small className={forms.hint}>{content.teachingHint}</small>
          </Field>
          <Field icon={UserCog} label={content.fields.manager_position} error={fields.manager_position}>
            <select value={form.manager_position} onChange={(event) => set({ manager_position: event.target.value })}>
              <option value="">{content.choose}</option>
              {seats.map((seat) => <option key={seat.id} value={seat.id}>{seat.name_ar} — {seat.unit}</option>)}
            </select>
            <small className={forms.hint}>{content.managerHint}</small>
          </Field>
          <label className={items.choice}>
            <input type="checkbox" checked={form.is_active} onChange={(event) => set({ is_active: event.target.checked })} />
            <CircleCheck size={14} aria-hidden /> {content.fields.is_active}
          </label>
        </Group>
        <Group number={3} icon={NotebookPen} title={q.extra}>
          <Field icon={FileText} label={content.fields.notes} wide>
            <textarea rows={2} value={form.notes} onChange={(event) => set({ notes: event.target.value })} />
          </Field>
        </Group>
      </QualForm>
    );
  }

  const text = content.manageView;
  const edit = (hall: Hall) => setEditing({
    id: hall.id,
    form: { code: hall.code, name_ar: hall.name_ar, name_en: hall.name_en, number: hall.number, capacity: hall.capacity ? String(hall.capacity) : "",
      organisation_unit: String(hall.organisation_unit.id), workflow_code: hall.workflow_code,
      teaching_workflow_code: hall.teaching_workflow_code ?? "", manager_position: hall.manager_position ? String(hall.manager_position.id) : "",
      notes: hall.notes, is_active: hall.is_active },
  });
  const halls = data.map((row) => row.hall);
  const filter = { query: applied.query, unit: applied.unit ? Number(applied.unit) : null, capacity: applied.capacity };
  const shown = data.filter((row) => hallMatches(row.hall, filter));
  const cards = [
    { label: text.today, value: data.reduce((sum, row) => sum + daySlots(row.slots, today).length, 0), icon: CalendarCheck, tone: "gold" },
    { label: text.total, value: halls.length, icon: LayoutGrid, tone: "green" },
    { label: text.active, value: halls.filter((hall) => hall.is_active).length, icon: CircleCheck, tone: "green" },
    { label: text.unavailable, value: halls.filter((hall) => !hall.is_active || hall.closed_today).length, icon: Ban, tone: "red" },
  ];
  // الوحدات من القائمة الكاملة، أو من القاعات نفسها إن لم تصل.
  const unitList = units.length ? units : [...new Map(halls.map((hall) => [hall.organisation_unit.id, hall.organisation_unit])).values()];
  function copy(hall: Hall) {
    void navigator.clipboard?.writeText(hall.code).then(() => { setCopied(hall.id); setTimeout(() => setCopied(null), 1500); });
  }

  return (
    <section className={`${shell.panel} ${styles.manage}`} aria-labelledby="manage-title">
      <header className={styles.manageHead}>
        <div>
          <h2 id="manage-title" className={styles.mineTitle}><LayoutGrid size={24} aria-hidden /> {text.title}</h2>
          <p className={styles.hint}>{text.subtitle}</p>
        </div>
        <div className={styles.manageStats}>
          {cards.map((card) => (
            <article key={card.label} className={styles.manageStat} data-tone={card.tone}>
              <span className={styles.manageStatIcon} aria-hidden><card.icon size={20} /></span>
              <span><strong>{card.value}</strong><small>{card.label}</small></span>
            </article>
          ))}
        </div>
      </header>

      <form className={styles.toolbar} role="search" onSubmit={(event) => { event.preventDefault(); setApplied(draft); }}>
        <button type="button" className={styles.gold} onClick={() => setEditing({ id: null, form: EMPTY })}>
          <Plus size={18} aria-hidden /> {content.addHall}
        </button>
        <select aria-label={text.capacity} value={draft.capacity} onChange={(event) => setDraft({ ...draft, capacity: event.target.value as Capacity })}>
          <option value="">{text.allCapacities}</option>
          {BANDS.map((band) => <option key={band} value={band}>{text.bands[band]}</option>)}
        </select>
        <select aria-label={text.unit} value={draft.unit} onChange={(event) => setDraft({ ...draft, unit: event.target.value })}>
          <option value="">{text.allUnits}</option>
          {unitList.map((unit) => <option key={unit.id} value={unit.id}>{unit.name_ar}</option>)}
        </select>
        <label className={styles.toolbarSearch}>
          <Search size={16} aria-hidden />
          <input type="search" placeholder={text.search} aria-label={text.search} value={draft.query} onChange={(event) => setDraft({ ...draft, query: event.target.value })} />
        </label>
        <button type="submit" className={styles.toolbarFind}>{text.find}</button>
        <button type="button" className={styles.toolbarReset} onClick={() => { const empty = { query: "", unit: "", capacity: "" as Capacity }; setDraft(empty); setApplied(empty); }}>
          <RotateCcw size={16} aria-hidden /> {text.reset}
        </button>
      </form>

      {shown.length === 0 ? <p className={styles.empty}>{text.empty}</p> : (
        <ul className={styles.hallGrid}>
          {shown.map(({ hall, slots }) => {
            const badge = hallBadge(hall, slots, today, now);
            const occupancy = hall.is_active ? dayOccupancy(slots, today) : 0;
            return (
              <li key={hall.id} className={styles.hallCard}>
                <div className={styles.hallPhoto}>
                  <Cover hall={hall} />
                  <StatusBadge badge={badge} content={content} />
                </div>
                <div className={styles.hallBody}>
                  <h3 className={styles.hallName}>
                    {hall.can_manage ? <button type="button" onClick={() => edit(hall)}>{hall.name_ar}</button> : hall.name_ar}
                  </h3>
                  <p className={styles.hallCode}>
                    <bdi dir="ltr">{hall.number || hall.code}</bdi>
                    <button type="button" aria-label={text.copy} title={copied === hall.id ? text.copied : text.copy} onClick={() => copy(hall)}>
                      <Copy size={14} aria-hidden />
                    </button>
                    {copied === hall.id ? <small role="status">{text.copied}</small> : null}
                  </p>
                  <dl className={styles.hallFacts}>
                    <div><dt><Images size={15} aria-hidden /> {text.photos}</dt><dd>{hall.photos?.length ? content.live.photoCount.replace("{n}", String(hall.photos.length)) : "—"}</dd></div>
                    <div><dt><Network size={15} aria-hidden /> {text.unit}</dt><dd><span className={styles.unitPill}>{hall.organisation_unit.name_ar}</span></dd></div>
                    <div><dt><Users size={15} aria-hidden /> {text.capacity}</dt><dd>{hall.capacity ? text.people.replace("{n}", String(hall.capacity)) : "—"}</dd></div>
                  </dl>
                  <div className={styles.occupancy}>
                    <span>{text.occupancy}</span>
                    <bdi>{occupancy}%</bdi>
                    <div className={styles.occupancyBar} role="progressbar" aria-valuenow={occupancy} aria-valuemin={0} aria-valuemax={100} aria-label={text.occupancy}>
                      <i style={{ inlineSize: `${occupancy}%` }} />
                    </div>
                  </div>
                  <div className={styles.hallActions}>
                    <button type="button" className={styles.gold} disabled={!hall.can_book || !hall.is_active || hall.closed_today} onClick={() => onBook(hall)}>
                      <CalendarPlus size={16} aria-hidden /> {text.book}
                    </button>
                    <Link href={`/halls/${hall.id}`} className={styles.hallDetails}><Eye size={16} aria-hidden /> {text.details}</Link>
                  </div>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
