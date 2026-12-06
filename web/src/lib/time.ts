// مراجعة الهجوم L58: الوقت بتوقيت بغداد دائماً — مو توقيت الجهاز (نفس السيرفر: platform/clock).
// بغداد +03:00 طول السنة (بلا توقيت صيفي من 2008).
export const TZ = 'Asia/Baghdad'

const fmt = new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
const parts = () => Object.fromEntries(fmt.formatToParts(new Date()).map((p) => [p.type, p.value]))

// اليوم ببغداد (YYYY-MM-DD)
export const today = () => {
  const p = parts()
  return p.year + '-' + p.month + '-' + p.day
}

// هسه ببغداد لحقل datetime-local (YYYY-MM-DDTHH:MM)
export const nowLocal = () => {
  const p = parts()
  return p.year + '-' + p.month + '-' + p.day + 'T' + p.hour + ':' + p.minute
}

// الشهر ببغداد (YYYY-MM)
export const thisMonth = () => today().slice(0, 7)

// الشهر قبل/بعد — حساب نصي، بلا توقيت
export const shiftMonth = (m: string, d: number) => {
  const [y, mo] = m.split('-').map(Number)
  const t = new Date(Date.UTC(y, mo - 1 + d, 1))
  return t.getUTCFullYear() + '-' + String(t.getUTCMonth() + 1).padStart(2, '0')
}

// قيمة datetime-local (وقت بغداد) ← RFC3339 بتوقيت بغداد. new Date(v) يقراها بتوقيت الجهاز — ممنوع.
export const atBaghdad = (v: string) => (v.length === 16 ? v + ':00' : v) + '+03:00'
