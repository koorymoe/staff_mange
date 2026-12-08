// نص عربي بيه تواريخ وأوقات: الرقم اللي يجي بعد حرف عربي يتعامل كرقم عربي، فـ«2026-12-21» تطلع «21-12-2026»
// و«08:00 – 10:00» تنقلب. نعزل كل تاريخ (ويا وقته) وكل وقت أو مدى أوقات بجزء LTR — مثل نظام الجامعة.
const ISO = /\d{4}-\d{2}-\d{2}(?:[ T]\d{1,2}:\d{2})?|\d{1,2}:\d{2}(?:\s*[–-]\s*\d{1,2}:\d{2})?/g

export type BidiPart = { text: string; ltr: boolean }

export function bidiParts(s: string): BidiPart[] {
  const out: BidiPart[] = []
  let last = 0
  for (const m of s.matchAll(ISO)) {
    const i = m.index ?? 0
    if (i > last) out.push({ text: s.slice(last, i), ltr: false })
    out.push({ text: m[0], ltr: true })
    last = i + m[0].length
  }
  if (last < s.length) out.push({ text: s.slice(last), ltr: false })
  return out
}
