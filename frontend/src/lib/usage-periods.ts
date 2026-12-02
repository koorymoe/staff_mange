// --- فترات متابعة الرصيد: نفس حساب الخادم (apps/leaves/usage.py shift) لعرض الشرح الحي في النموذج ---

export type PeriodUnit = "DAY" | "WEEK" | "MONTH" | "YEAR";
export const UNIT_LABEL: Record<PeriodUnit, string> = { DAY: "يوم", WEEK: "أسبوع", MONTH: "شهر", YEAR: "سنة" };
export const UNIT_PLURAL: Record<PeriodUnit, string> = { DAY: "أيام", WEEK: "أسابيع", MONTH: "أشهر", YEAR: "سنوات" };

const daysIn = (year: number, month: number) => new Date(Date.UTC(year, month + 1, 0)).getUTCDate();

// التواريخ بلا ساعة (UTC) حتى لا يحرّكها التوقيت الصيفي. الشهر الأقصر يُقصّ اليوم إلى آخره (31/1 + شهر = 28 أو 29/2) كما يفعل الخادم.
export function addPeriod(day: Date, unit: PeriodUnit, n: number): Date {
  if (unit === "DAY" || unit === "WEEK") return new Date(day.getTime() + (unit === "WEEK" ? 7 : 1) * n * 86_400_000);
  const months = day.getUTCMonth() + n * (unit === "YEAR" ? 12 : 1);
  const year = day.getUTCFullYear() + Math.floor(months / 12);
  const month = ((months % 12) + 12) % 12;
  return new Date(Date.UTC(year, month, Math.min(day.getUTCDate(), daysIn(year, month))));
}

export const parseDay = (text: string) => new Date(`${text}T00:00:00Z`);
export const formatDay = (day: Date) => `${day.getUTCFullYear()}/${day.getUTCMonth() + 1}/${day.getUTCDate()}`;

// أول عدد من الفترات: البداية، وآخر يوم فيها، ويوم فحصها (اليوم التالي لنهايتها)
export function firstPeriods(start: string, unit: PeriodUnit, count: number, how = 2) {
  const origin = parseDay(start);
  return Array.from({ length: how }, (_, k) => {
    const from = addPeriod(origin, unit, count * k);
    const check = addPeriod(origin, unit, count * (k + 1));
    return { from, last: new Date(check.getTime() - 86_400_000), check };
  });
}

export const spanText = (count: number, unit: PeriodUnit) => (count === 1 ? UNIT_LABEL[unit] : `${count} ${UNIT_PLURAL[unit]}`);
