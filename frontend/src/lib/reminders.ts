// تذكيرات التقويم الشخصية تُحفظ مهامًا شخصية (خاصة وبلا موافقة)؛
// الوقت والنوع ومدة التنبيه تُكتب في سطر أول ثابت داخل الوصف لأن الخادم يحفظ التاريخ فقط.
export type ReminderKind = "personal" | "meeting";
export type Reminder = { kind: ReminderKind; time: string; before: number; notes: string };

const TAG = /^\[(personal|meeting)\|(\d{2}:\d{2})?\|(\d+)\]\n?/;

export function describeReminder({ kind, time, before, notes }: Reminder) {
  return `[${kind}|${time}|${before}]\n${notes.trim()}`.trim();
}

export function readReminder(description: string): Reminder {
  const match = TAG.exec(description ?? "");
  if (!match) return { kind: "personal", time: "", before: 0, notes: (description ?? "").trim() };
  return { kind: match[1] as ReminderKind, time: match[2] ?? "", before: Number(match[3]), notes: description.slice(match[0].length).trim() };
}

export function isoDay(day: Date) {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${day.getFullYear()}-${pad(day.getMonth() + 1)}-${pad(day.getDate())}`;
}

export function monthRange(day: Date) {
  return { due_from: isoDay(new Date(day.getFullYear(), day.getMonth(), 1)), due_to: isoDay(new Date(day.getFullYear(), day.getMonth() + 1, 0)) };
}

export function byDay<T extends { due_date: string | null }>(items: T[]) {
  const groups = new Map<string, T[]>();
  for (const item of items) {
    if (!item.due_date) continue;
    const key = item.due_date.slice(0, 10);
    groups.set(key, [...(groups.get(key) ?? []), item]);
  }
  return groups;
}
