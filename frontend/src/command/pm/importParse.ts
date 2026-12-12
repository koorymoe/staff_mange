// قراءة خلايا Excel الملصوقة لشاشة الاستيراد (الموجة الثانية ٣٩): أرقام وتواريخ وأعمدة.

const AR_DIGITS = '٠١٢٣٤٥٦٧٨٩'
const latin = (s: string) => s.replace(/[٠-٩]/g, (d) => String(AR_DIGITS.indexOf(d)))

/** رقم من خلية Excel: يقبل الفواصل والأرقام العربية والنسبة. فارغ = 0. */
export function num(s: string): number {
  const v = latin(s).replace(/[,،٬\s%]/g, '')
  return v === '' ? 0 : Number(v)
}

/** تاريخ من خلية Excel إلى سنة-شهر-يوم: يقبل 2026-12-01 و01/12/2026 (يوم/شهر) ورقم Excel التسلسلي. */
export function isoDate(raw: string): string {
  const s = latin(raw).trim()
  if (!s) return ''
  let m = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})$/.exec(s)
  if (m) return m[1] + '-' + m[2].padStart(2, '0') + '-' + m[3].padStart(2, '0')
  m = /^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$/.exec(s)
  if (m) return m[3] + '-' + m[2].padStart(2, '0') + '-' + m[1].padStart(2, '0')
  if (/^\d{5}$/.test(s)) {
    const d = new Date(Date.UTC(1899, 11, 30) + Number(s) * 864e5)
    return d.toISOString().slice(0, 10)
  }
  return s // يرجع كما هو والخادم يرفضه بسطره
}

/** الصق من Excel: أعمدة مفصولة بـTab (أو فاصلة إذا ماكو Tab). */
export function parseRows(text: string, header: boolean): string[][] {
  const lines = text.replace(/\r/g, '').split('\n').filter((l) => l.trim() !== '')
  const rows = lines.map((l) => (l.includes('\t') ? l.split('\t') : l.split(',')).map((c) => c.trim().replace(/^"(.*)"$/, '$1')))
  return header ? rows.slice(1) : rows
}
