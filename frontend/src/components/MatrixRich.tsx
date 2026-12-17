import { Fragment, type ReactNode } from 'react'
import MatrixDrawingCard from './MatrixDrawingCard'

// ═══ 📝 عارض رد ماتركس (ع 12-17) ═══
// ماتركس صار يجاوب بـMarkdown خفيف: **عريض** و`رمز` وعناوين وقوائم وجداول صغيرة.
// عارض صغير بلا مكتبة: ما ينفّذ HTML أبداً (كل شي نص React)، فالرد ما يگدر يحقن شي بالصفحة.

function inline(t: string): ReactNode[] {
  return t.split(/(\*\*[^*]+\*\*|`[^`]+`)/g).map((p, i) => {
    if (p.startsWith('**') && p.endsWith('**') && p.length > 4) return <b key={i}>{p.slice(2, -2)}</b>
    if (p.startsWith('`') && p.endsWith('`') && p.length > 2) return <code key={i}>{p.slice(1, -1)}</code>
    return <Fragment key={i}>{p}</Fragment>
  })
}

const DRAWING_RE = /\[\[drawing:[0-9a-f-]{36}\]\]/
const DRAWING_ALL = /\[\[drawing:([0-9a-f-]{36})\]\]/g

const isRow = (l: string) => /^\s*\|.*\|\s*$/.test(l)
const isSep = (l: string) => /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(l)
const cells = (l: string) => l.trim().replace(/^\|/, '').replace(/\|$/, '').split('|').map((c) => c.trim())

export default function MatrixRich({ text }: { text: string }) {
  const lines = text.split('\n')
  const out: ReactNode[] = []
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i]
    // (ع 12-17) 📐 رمز رسمة ماتركس [[drawing:…]] — بطاقة الرسمة مكانه
    if (DRAWING_RE.test(l)) {
      const rest = l.replace(DRAWING_ALL, '').trim()
      if (rest) out.push(<p key={`${i}t`}>{inline(rest)}</p>)
      for (const m of l.matchAll(DRAWING_ALL)) out.push(<MatrixDrawingCard key={`${i}-${m[1]}`} id={m[1]} />)
      continue
    }
    // جدول: سطر | … | وبعده سطر الفاصل |---|
    if (isRow(l) && i + 1 < lines.length && isSep(lines[i + 1])) {
      const head = cells(l)
      const body: string[][] = []
      let j = i + 2
      while (j < lines.length && isRow(lines[j])) body.push(cells(lines[j++]))
      out.push(
        <div key={i} className="mxc-table">
          <table>
            <thead>
              <tr>{head.map((c, k) => <th key={k}>{inline(c)}</th>)}</tr>
            </thead>
            <tbody>
              {body.map((r, n) => (
                <tr key={n}>{head.map((_, k) => <td key={k}>{inline(r[k] ?? '')}</td>)}</tr>
              ))}
            </tbody>
          </table>
        </div>,
      )
      i = j - 1
      continue
    }
    const h = l.match(/^\s*(#{1,4})\s+(.*)$/)
    if (h) {
      out.push(<p key={i} className={h[1].length <= 2 ? 'mxc-h' : 'mxc-h mxc-h--sm'}>{inline(h[2])}</p>)
      continue
    }
    if (/^\s*(-{3,}|\*{3,}|_{3,})\s*$/.test(l)) {
      out.push(<hr key={i} />)
      continue
    }
    const num = l.match(/^(\s*)(\d+)[.)]\s+(.*)$/)
    if (num) {
      out.push(
        <p key={i} className={`mxc-li ${num[1].length >= 2 ? 'mxc-li--sub' : ''}`}>
          <span className="mxc-li-n">{num[2]}.</span>
          <span>{inline(num[3])}</span>
        </p>,
      )
      continue
    }
    const bullet = l.match(/^(\s*)[-•*]\s+(.*)$/)
    if (bullet) {
      out.push(
        <p key={i} className={`mxc-li ${bullet[1].length >= 2 ? 'mxc-li--sub' : ''}`}>
          <span className="mxc-li-dot" />
          <span>{inline(bullet[2])}</span>
        </p>,
      )
      continue
    }
    const quote = l.match(/^\s*>\s?(.*)$/)
    if (quote) {
      out.push(<p key={i} className="mxc-quote">{inline(quote[1])}</p>)
      continue
    }
    out.push(l.trim() === '' ? <div key={i} className="mxc-gap" /> : <p key={i}>{inline(l)}</p>)
  }
  return <div className="mxc-rich">{out}</div>
}
