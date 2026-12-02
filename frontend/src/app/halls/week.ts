// حساب جدول القاعات الأسبوعي من مواعيد الخادم. التواريخ نصوص YYYY-MM-DD بتوقيت الكلية (كما يرسلها الخادم).
import type { Slot } from "@/lib/halls";

type SlotLike = Pick<Slot, "booking" | "day" | "from" | "to" | "status">;

const parse = (iso: string) => new Date(`${iso}T00:00:00Z`);
const format = (date: Date) => date.toISOString().slice(0, 10);

export function addDays(iso: string, days: number): string {
  const date = parse(iso);
  date.setUTCDate(date.getUTCDate() + days);
  return format(date);
}

/** أول الأسبوع: السبت الذي يسبق التاريخ أو يساويه (أسبوع الدوام العراقي). */
export function weekStart(iso: string): string {
  const back = (parse(iso).getUTCDay() + 1) % 7; // السبت=0 … الجمعة=6
  return addDays(iso, -back);
}

export const weekDays = (start: string) => Array.from({ length: 7 }, (_, index) => addDays(start, index));

export const daySlots = <T extends SlotLike>(slots: T[], day: string) =>
  slots.filter((slot) => slot.day === day).sort((a, b) => a.from.localeCompare(b.from));

/** حالة القاعة الآن: مشغولة، أو محجوزة لاحقًا اليوم، أو متاحة. */
export function hallState(slots: SlotLike[], today: string, now: string): "busy" | "soon" | "free" {
  const todays = daySlots(slots, today);
  if (todays.some((slot) => slot.from <= now && now < slot.to)) return "busy";
  return todays.some((slot) => slot.from > now) ? "soon" : "free";
}

/** أرقام البطاقات من البيانات الفعلية فقط. */
export function summary(halls: { is_active: boolean }[], slots: SlotLike[], today: string) {
  return {
    total: halls.length,
    active: halls.filter((hall) => hall.is_active).length,
    today: slots.filter((slot) => slot.day === today).length,
    pending: new Set(slots.filter((slot) => slot.status === "PENDING").map((slot) => slot.booking)).size,
  };
}

/** الحجوزات القادمة: ما لم ينتهِ بعد (والجاري الآن يبقى)، بالترتيب الزمني، وبحد أقصى. */
export function upcoming<T extends SlotLike>(slots: T[], today: string, now: string, limit: number): T[] {
  return slots
    .filter((slot) => slot.day > today || (slot.day === today && slot.to > now))
    .sort((a, b) => a.day.localeCompare(b.day) || a.from.localeCompare(b.from))
    .slice(0, limit);
}

type TrackKey = "submitted" | "waiting" | "approved" | "rejected" | "cancelled";
type TrackState = "done" | "current" | "todo" | "failed";

/** تسلسل الطلب من حالته فقط: تقديم، ثم انتظار، ثم النتيجة. تفاصيل كل موافقة تأتي من سجل المعاملة حين يرسله الخادم. */
export function requestTrack(status: Slot["status"]): { key: TrackKey; state: TrackState }[] {
  if (status === "REJECTED") return [{ key: "submitted", state: "done" }, { key: "rejected", state: "failed" }];
  if (status === "CANCELLED") return [{ key: "submitted", state: "done" }, { key: "cancelled", state: "failed" }];
  const approved = status === "APPROVED";
  return [
    { key: "submitted", state: "done" },
    { key: "waiting", state: approved ? "done" : "current" },
    { key: "approved", state: approved ? "done" : "todo" },
  ];
}

/** مواعيد كل القاعات في فترة، مع قاعتها، مفلترة بالقاعة والحالة (null = الكل)، بالترتيب الزمني. */
export function calendarEvents<H extends { id: number }, T extends SlotLike>(
  halls: H[], slots: Record<number, T[]>, hall: number | null, status: Slot["status"] | null, from: string, to: string,
): (T & { hall: H })[] {
  return halls
    .filter((row) => hall === null || row.id === hall)
    .flatMap((row) => (slots[row.id] ?? []).map((slot) => ({ ...slot, hall: row })))
    .filter((slot) => slot.day >= from && slot.day <= to && (status === null || slot.status === status))
    .sort((a, b) => a.day.localeCompare(b.day) || a.from.localeCompare(b.from));
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** مدى الأسبوع مختصراً: اسم الشهر الإنگليزي المختصر وآخر رقمين من السنة، ولا يتكرر ما تشترك فيه البداية والنهاية. */
export function weekLabel(start: string): string {
  const end = addDays(start, 6);
  const part = (iso: string) => ({ day: Number(iso.slice(8)), month: MONTHS[Number(iso.slice(5, 7)) - 1], year: iso.slice(2, 4) });
  const a = part(start);
  const b = part(end);
  if (a.year !== b.year) return `${a.day} ${a.month} ${a.year} – ${b.day} ${b.month} ${b.year}`;
  if (a.month !== b.month) return `${a.day} ${a.month} – ${b.day} ${b.month} ${b.year}`;
  return `${a.day} – ${b.day} ${b.month} ${b.year}`;
}

/** عدد حجوزاتي بكل حالة، والإجمالي يشمل الكل. */
export function bookingCounts(rows: { status: Slot["status"] }[]) {
  const counts = { total: rows.length, APPROVED: 0, PENDING: 0, CANCELLED: 0, REJECTED: 0 };
  for (const row of rows) counts[row.status] += 1;
  return counts;
}

/** حجوزاتي حسب الفلتر: «الكل» كلها، وغيره حالته فقط بالضبط؛ الأحدث موعداً أولاً. */
export function bookingsBy<T extends { id: number; status: Slot["status"]; date: string }>(rows: T[], filter: "ALL" | Slot["status"]): T[] {
  return rows
    .filter((row) => filter === "ALL" || row.status === filter)
    .sort((a, b) => b.date.localeCompare(a.date) || b.id - a.id);
}

const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));
const DAY_FROM = 8 * 60;
const DAY_TO = 16 * 60;

/** نسبة إشغال القاعة في يوم: مجموع وقت حجوزاتها داخل الدوام (8:00–16:00) من طوله، بحد أقصى 100. */
export function dayOccupancy(slots: SlotLike[], day: string): number {
  const used = daySlots(slots, day).reduce((sum, slot) => {
    const from = Math.max(minutes(slot.from), DAY_FROM);
    const to = Math.min(minutes(slot.to), DAY_TO);
    return sum + Math.max(0, to - from);
  }, 0);
  return Math.min(100, Math.round((used / (DAY_TO - DAY_FROM)) * 100));
}

export type Capacity = "" | "0-50" | "51-100" | "101-200" | "201+";
const BANDS: Record<Exclude<Capacity, "">, [number, number]> = { "0-50": [0, 50], "51-100": [51, 100], "101-200": [101, 200], "201+": [201, Infinity] };

/** تصفية قاعات الإدارة: البحث بالاسم أو الرقم أو الرمز، والوحدة، وفئة السعة. */
export function hallMatches(
  hall: { name_ar: string; number: string; code: string; capacity: number | null; organisation_unit: { id: number } },
  filter: { query: string; unit: number | null; capacity: Capacity },
): boolean {
  const query = filter.query.trim().toLowerCase();
  if (query && ![hall.name_ar, hall.number, hall.code].some((value) => value.toLowerCase().includes(query))) return false;
  if (filter.unit !== null && hall.organisation_unit.id !== filter.unit) return false;
  if (filter.capacity) {
    if (hall.capacity === null) return false;
    const [low, high] = BANDS[filter.capacity];
    if (hall.capacity < low || hall.capacity > high) return false;
  }
  return true;
}

export type Badge = "busy" | "soon" | "free" | "inactive" | "UNAVAILABLE" | "PAUSED" | "MAINTENANCE";

/** شارة القاعة: إن كانت مغلقة اليوم فحالتها (صيانة، موقوفة…)، وغير النشطة «غير متاحة»، وإلا حالتها الآن. */
export function hallBadge(
  hall: { is_active: boolean; status?: string; closed_today?: boolean },
  slots: SlotLike[], today: string, now: string,
): Badge {
  if (!hall.is_active) return "inactive";
  if (hall.closed_today && hall.status && hall.status !== "ACTIVE") return hall.status as Badge;
  return hallState(slots, today, now);
}

type TrailEvent = {
  id: number; event_type: string; action: string | null; comment: string; created_at: string;
  from_step: { name_ar: string | null; name_en: string } | null; actor: { display_name: string } | null;
};

/** تسلسل القرارات من سجل المعاملة: الإجراءات التي اتخذها أشخاص فقط، الأقدم أولاً. */
export function decisionTrail(events: TrailEvent[]) {
  return events
    .filter((event) => event.event_type === "ACTION_TAKEN" && event.action)
    .sort((a, b) => a.created_at.localeCompare(b.created_at) || a.id - b.id)
    .map((event) => ({
      id: event.id, action: event.action as string, comment: event.comment, at: event.created_at,
      step: event.from_step ? event.from_step.name_ar || event.from_step.name_en : "",
      actor: event.actor?.display_name ?? "",
    }));
}
