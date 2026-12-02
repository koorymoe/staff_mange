// مهام حجز القاعات من صندوق المهام العام: الخادم يرجع نوع الموضوع ورقمه مع كل مهمة، فنأخذ الحجوزات فقط.
import { tasksApi, type TaskRow } from "./tasks.ts";

export const HALL_BOOKING_SUBJECT = "halls.hallbooking";
const MAX_PAGES = 10;

type TaskLike = Pick<TaskRow, "id" | "opened_at"> & { run: Pick<TaskRow["run"], "subject_type" | "subject_id"> };

/** مهام الحجز فقط، مع رقم الحجز، الأقدم أولاً (الأطول انتظاراً). */
export function bookingTasks<T extends TaskLike>(rows: T[]): { task: T; booking: number }[] {
  return rows
    .filter((row) => row.run.subject_type === HALL_BOOKING_SUBJECT)
    .sort((a, b) => a.opened_at.localeCompare(b.opened_at))
    .map((task) => ({ task, booking: task.run.subject_id }));
}

/** كل صفحات الصندوق (بحد أقصى)، ثم مهام الحجز منها. */
export async function loadBookingTasks() {
  const rows: TaskRow[] = [];
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    // الخادم يصفّي بنوع الموضوع؛ bookingTasks يبقى ضماناً إن تجاهل الفلتر.
    const result = await tasksApi.inbox(page, HALL_BOOKING_SUBJECT);
    if (!result.ok) return result;
    rows.push(...result.data.results);
    if (!result.data.next) break;
  }
  return { ok: true as const, data: bookingTasks(rows) };
}
