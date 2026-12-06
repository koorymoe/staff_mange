// مراجعة الهجوم C33: الرقم بأي كتابة — أرقام عربية (٠-٩) وفارسية (۰-۹)، والكسر بنقطة أو «٫» — وإلا null (مو صفر ولا رقم ثاني).
// فارزة الآلاف (, ٬ مسافة _) بس بين مجاميع ٣ أرقام (15,000,000): «1,5» أو «1 5» = null، مو 15 بالسكوت.
const GROUPED = /^[-+]?\d{1,3}(?:([,٬\s_])\d{3})(?:\1\d{3})*(?:\.\d*)?$/
const PLAIN = /^[-+]?(?:\d+\.?\d*|\.\d+)$/

export function parseNum(s: string | null | undefined): number | null {
  if (s == null) return null
  let t = s.trim()
    .replace(/[٠-٩]/g, (d) => String(d.charCodeAt(0) - 0x0660))
    .replace(/[۰-۹]/g, (d) => String(d.charCodeAt(0) - 0x06f0))
    .replace(/٫/g, '.')
    .replace(/^[−–]/, '-')
  if (GROUPED.test(t)) t = t.replace(/[,٬\s_]/g, '')
  else if (!PLAIN.test(t)) return null
  const n = Number(t)
  return Number.isFinite(n) ? n : null
}
