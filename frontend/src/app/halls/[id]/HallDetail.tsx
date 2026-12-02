"use client";

import {
  ArrowLeft, Building2, Pencil, CalendarCheck, CalendarDays, ChevronLeft, ShieldAlert, ChevronRight, CircleCheck, Hash, Info, Landmark, MapPin, Users, DoorOpen, FileText, Languages, NotebookPen, Save, Type, type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useCallback, useState, type FormEvent } from "react";
import type { Dictionary, Locale } from "@/i18n/dictionaries";
import type { ApiError } from "@/lib/api";
import { hallsApi, type Booking, type Hall, type Slot } from "@/lib/halls";
import shell from "../../home.module.css";
import AppShell, { type ShellDictionary } from "../../home/AppShell";
import styles from "../halls.module.css";
import { collegeNow, errorsOf, Field, Group, NewBooking, QualForm, useLoad, Waiting, type Content } from "../parts";
import { Gallery, StatusBadge, StatusForm } from "../live";
import { addDays, weekLabel, daySlots, hallBadge, upcoming, weekDays, weekStart } from "../week";

type Props = { id: number; locale: Locale; dictionary: ShellDictionary & Pick<Dictionary, "halls"> };
type Data = { hall: Hall | null; slots: Slot[] };

// القاعة من الخادم مباشرة؛ قاعة لا يراها المستخدم ترجع 404 فتظهر «غير موجودة».
async function loadHall(id: number) {
  const found = await hallsApi.hall(id);
  if (!found.ok) return found.error.kind === "not_found" ? { ok: true as const, data: { hall: null, slots: [] } } : found;
  const schedule = await hallsApi.schedule(id);
  return { ok: true as const, data: { hall: found.data, slots: schedule.ok ? schedule.data : [] } };
}

export default function HallDetail({ id, locale, dictionary }: Props) {
  const content = dictionary.halls;
  return (
    <AppShell locale={locale} dictionary={dictionary}>
      {() => (
        <div className={shell.systemPage}>
          <div className={styles.detailTop}>
            <nav aria-label={content.breadcrumb}>
              <ol className={shell.breadcrumb}>
                <li><Link href="/">{dictionary.home.nav.home}</Link></li>
                <li><Link href="/halls">{content.title}</Link></li>
                <li aria-current="page">{content.detail.crumb}</li>
              </ol>
            </nav>
            <Link href="/halls" className={styles.backPill}>
              {content.detail.back} <ArrowLeft size={16} aria-hidden />
            </Link>
          </div>
          <Detail id={id} content={content} />
        </div>
      )}
    </AppShell>
  );
}

function Detail({ id, content }: { id: number; content: Content }) {
  const text = content.detail;
  const load = useCallback(() => loadHall(id), [id]);
  const { data, failure, reload } = useLoad<Data>(load, content);
  const [{ today, now }] = useState(collegeNow);
  const current = weekStart(today);
  const [start, setStart] = useState(current);
  const [booking, setBooking] = useState(false);
  const [editing, setEditing] = useState(false);
  const [saved, setSaved] = useState(false);
  const [statusing, setStatusing] = useState(false);
  const [affected, setAffected] = useState<Booking[] | null>(null);
  const [changed, setChanged] = useState<Hall | null>(null);

  if (!data) return <section className={shell.panel}><Waiting content={content} failure={failure} retry={() => void reload()} /></section>;
  const { slots } = data;
  const hall = changed && changed.id === data.hall?.id ? changed : data.hall;
  if (!hall) return <section className={shell.panel}><p className={styles.empty}>{text.notFound}</p></section>;

  if (booking) {
    return (
      <section className={shell.panel}>
        <NewBooking hall={hall} halls={[hall]} content={content} onDone={() => { setBooking(false); void reload(); }} onCancel={() => setBooking(false)} />
      </section>
    );
  }

  if (editing) {
    return (
      <section className={shell.panel}>
        <EditHall hall={hall} content={content} onDone={() => { setEditing(false); setSaved(true); setChanged(null); setAffected(null); void reload(); }} onCancel={() => setEditing(false)} />
      </section>
    );
  }

  if (statusing) {
    return (
      <section className={shell.panel}>
        <StatusForm hall={hall} content={content} onCancel={() => setStatusing(false)}
          onDone={(next, rows) => { setStatusing(false); setChanged(next); setAffected(rows); setSaved(false); }} />
      </section>
    );
  }

  const badge = hallBadge(hall, slots, today, now);
  const live = content.live;
  const closed = hall.status && hall.status !== "ACTIVE";
  const days = weekDays(start);
  const next = upcoming(slots, today, now, 5);
  const dash = "—";

  return (
    <>
      <div className={styles.detailHead}>
        <Gallery hall={hall} content={content} onChange={setChanged} />

        <section className={`${shell.panel} ${styles.summary}`} aria-labelledby="hall-name">
          <header className={styles.summaryHead}>
            <div>
              <h1 id="hall-name" className={styles.hallName}><Landmark size={26} aria-hidden /> {hall.name_ar}</h1>
              <bdi className={styles.hallCode}>{hall.code}</bdi>
            </div>
            <div className={styles.summaryActions}>
              <StatusBadge badge={badge} content={content} />
              {/* التعديل لمسؤول القاعات فقط؛ الخادم يتحقق مرة أخرى عند الحفظ */}
              {hall.can_manage ? (
                <button type="button" className={styles.editLink} onClick={() => { setSaved(false); setEditing(true); }}>
                  <Pencil size={14} aria-hidden /> {content.edit}
                </button>
              ) : null}
              {hall.can_manage ? (
                <button type="button" className={styles.editLink} onClick={() => { setAffected(null); setStatusing(true); }}>
                  <ShieldAlert size={14} aria-hidden /> {live.changeStatus}
                </button>
              ) : null}
            </div>
          </header>
          {saved ? <p className={styles.savedNote} role="status">{content.editHall.saved}</p> : null}
          {affected ? <p className={styles.savedNote} role="status">{live.statusSaved}</p> : null}
          {closed ? (
            <p className={styles.closedNote}>
              {live.closedNote.replace("{status}", live.statuses[hall.status!]).replace("{reason}", hall.status_reason || "—")}
              {hall.status_from || hall.status_until ? <> · <bdi>{live.period.replace("{from}", hall.status_from ?? "…").replace("{until}", hall.status_until ?? live.open)}</bdi></> : null}
            </p>
          ) : null}
          {affected && affected.length > 0 ? (
            <div className={styles.affected}>
              <p>{live.affected}</p>
              <ul>
                {affected.map((row) => (
                  <li key={row.id}><Link href={`/halls/bookings/${row.id}`}>#{row.id} · {row.purpose} · <bdi>{row.date} {row.start_time}</bdi> · {row.requester}</Link></li>
                ))}
              </ul>
            </div>
          ) : null}
          <dl className={styles.facts}>
            <div><MapPin size={22} aria-hidden /><dd>{hall.location || <bdi>{hall.number || dash}</bdi>}</dd><dt>{hall.location ? live.location : text.number}</dt></div>
            <div><Building2 size={22} aria-hidden /><dd>{hall.organisation_unit.name_ar}</dd><dt>{text.unit}</dt></div>
            <div><Users size={22} aria-hidden /><dd>{hall.capacity ?? dash}</dd><dt>{text.capacity}</dt></div>
          </dl>
          {hall.can_book ? (
            <button type="button" className={styles.bookWide} onClick={() => setBooking(true)}>
              <CalendarCheck size={20} aria-hidden /> {text.bookThis} <ArrowLeft size={18} aria-hidden />
            </button>
          ) : !hall.workflow_code ? <p className={styles.hint}>{content.noRoute}</p> : null}
        </section>
      </div>

      <div className={styles.detailBody}>
        <section className={`${shell.panel} ${styles.week}`} aria-labelledby="avail-title">
          <header className={styles.weekHead}>
            <h2 id="avail-title" className={styles.title}><CalendarDays size={20} aria-hidden /> {text.availability}</h2>
            <div className={styles.weekNav}>
              <button type="button" className={styles.round} aria-label={content.overview.previous} disabled={start <= current} onClick={() => setStart(addDays(start, -7))}>
                <ChevronRight size={18} aria-hidden />
              </button>
              <button type="button" className={styles.pill} aria-pressed={start === current} onClick={() => setStart(current)}>{content.overview.thisWeek}</button>
                <bdi className={styles.weekRange} dir="ltr">{weekLabel(start)}</bdi>
              <button type="button" className={styles.round} aria-label={content.overview.next} onClick={() => setStart(addDays(start, 7))}>
                <ChevronLeft size={18} aria-hidden />
              </button>
            </div>
          </header>
          <div className={styles.scroll}>
            <div className={styles.days}>
              {days.map((day, index) => (
                <div key={day} className={styles.dayCol} data-today={day === today || undefined}>
                  <span className={styles.dayHead}>
                    <span className={styles.dayName}>{content.overview.days[index]}</span>
                    <bdi className={styles.dayDate}>{day.slice(5, 7)}/{day.slice(8)}</bdi>
                  </span>
                  {daySlots(slots, day).map((slot) => (
                    <Link href={`/halls/bookings/${slot.booking}`} key={`${slot.booking}-${slot.starts_at}`} className={styles.chip} data-status={slot.status}
                      title={`${slot.purpose} · ${slot.requester} · ${content.status[slot.status]}`}>
                      <bdi>{slot.from} – {slot.to}</bdi>
                    </Link>
                  ))}
                </div>
              ))}
            </div>
          </div>
          <p className={styles.legend}>
            <span data-status="FREE">{content.overview.free}</span>
            <span data-status="PENDING">{content.status.PENDING}</span>
            <span data-status="APPROVED">{content.status.APPROVED}</span>
          </p>
        </section>

        <section className={`${shell.panel} ${styles.side}`} aria-labelledby="next-title">
          <h2 id="next-title" className={styles.title}><CalendarDays size={20} aria-hidden /> {text.upcoming}</h2>
          {next.length === 0 ? <p className={styles.empty}>{text.noUpcoming}</p> : (
            <ul className={styles.nextList}>
              {next.map((slot) => (
                <li key={`${slot.booking}-${slot.starts_at}`}>
                  <Users size={18} aria-hidden />
                  <span className={styles.cardText}>
                    <Link href={`/halls/bookings/${slot.booking}`} className={styles.nextLink}><strong>{slot.purpose}</strong></Link>
                    <span className={styles.meta}><bdi>{slot.day.slice(5, 7)}/{slot.day.slice(8)} · {slot.from} – {slot.to}</bdi></span>
                  </span>
                  <span className={styles.badge} data-state={slot.status === "APPROVED" ? "free" : "soon"}>{content.status[slot.status]}</span>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <section className={shell.panel} aria-labelledby="more-title">
        <h2 id="more-title" className={styles.title}><Info size={20} aria-hidden /> {text.more}</h2>
        {/* حقول تُملأ لاحقاً: ما لا يرسله الخادم بعد يظهر «—» */}
        <dl className={styles.moreGrid}>
          <div><dt><MapPin size={16} aria-hidden /> {text.location}</dt><dd>{hall.location || dash}</dd></div>
          <div><dt><CircleCheck size={16} aria-hidden /> {text.hallStatus}</dt><dd>{!hall.is_active ? content.inactive : live.statuses[hall.status ?? "ACTIVE"]}</dd></div>
          <div><dt><Hash size={16} aria-hidden /> {text.number}</dt><dd><bdi>{hall.number || dash}</bdi></dd></div>
          <div><dt><Hash size={16} aria-hidden /> {text.code}</dt><dd><bdi>{hall.code}</bdi></dd></div>
          <div><dt><Building2 size={16} aria-hidden /> {text.unit}</dt><dd>{hall.organisation_unit.name_ar}</dd></div>
          <div className={styles.moreWide}><dt><Info size={16} aria-hidden /> {text.notes}</dt><dd>{hall.notes || dash}</dd></div>
        </dl>
      </section>
    </>
  );
}

// تعديل بيانات القاعة (الصور من المعرض، والحالة من «تغيير الحالة»).
type EditForm = { name_ar: string; name_en: string; number: string; capacity: string; location: string; notes: string };

function EditHall({ hall, content, onDone, onCancel }: { hall: Hall; content: Content; onDone: () => void; onCancel: () => void }) {
  const [form, setForm] = useState<EditForm>({
    name_ar: hall.name_ar, name_en: hall.name_en, number: hall.number, capacity: hall.capacity ? String(hall.capacity) : "", location: hall.location ?? "", notes: hall.notes,
  });
  const [error, setError] = useState<ApiError | null>(null);
  const [sending, setSending] = useState(false);
  const { fields, general } = errorsOf(error, content);

  async function save(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setSending(true);
    const result = await hallsApi.editHall(hall.id, {
      name_ar: form.name_ar.trim(), name_en: form.name_en.trim(), number: form.number.trim(),
      capacity: form.capacity ? Number(form.capacity) : null, location: form.location.trim(), notes: form.notes.trim(),
    });
    setSending(false);
    if (result.ok) onDone();
    else setError(result.error);
  }

  const ICON: Record<Exclude<keyof EditForm, "notes">, LucideIcon> = { name_ar: Type, name_en: Languages, number: Hash, capacity: Users, location: MapPin };
  const input = (name: Exclude<keyof EditForm, "notes">, type = "text") => (
    <Field icon={ICON[name]} label={name === "location" ? content.live.location : content.fields[name]} error={fields[name]}>
      <input type={type} value={form[name]} onChange={(event) => setForm({ ...form, [name]: event.target.value })} aria-invalid={!!fields[name] || undefined} />
    </Field>
  );

  return (
    <QualForm title={content.editHall.title} icon={Pencil} onSubmit={save} onCancel={onCancel} cancel={content.cancel}
      submit={<><Save size={16} aria-hidden /> {content.save}</>} disabled={sending} general={general}>
      <Group number={1} icon={DoorOpen} title={content.qual.basic}>
        {input("name_ar")}
        {input("name_en")}
        {input("number")}
        {input("capacity", "number")}
        {input("location")}
      </Group>
      <Group number={2} icon={NotebookPen} title={content.qual.extra}>
        <Field icon={FileText} label={content.fields.notes} error={fields.notes} wide>
          <textarea rows={3} value={form.notes} onChange={(event) => setForm({ ...form, notes: event.target.value })} />
        </Field>
      </Group>
    </QualForm>
  );
}
