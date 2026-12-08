import { bidiParts } from '../lib/bidi'

// <Bidi text> يعرض نص عربي بيه تواريخ/أوقات بلا ما تنقلب (كل تاريخ معزول LTR).
export function Bidi({ text }: { text: string }) {
  return <>{bidiParts(text).map((p, i) => (p.ltr ? <bdi key={i} dir="ltr">{p.text}</bdi> : <span key={i}>{p.text}</span>))}</>
}
