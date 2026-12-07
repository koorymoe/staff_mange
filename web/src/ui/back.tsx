import { useEffect, useRef } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { PAGES } from '../lib/pages'

// ═══ «→ رجوع» — زر رجوع واحد بكل النظام (دازاي 12-07، نفس BackLink/GlobalBack بالقديم) ═══
// يتحط مرة وحدة بـShell.tsx فوگ كل صفحة عدا الرئيسية — الصفحة ما تحط زر رجوع بإيدها،
// وكلمة «رجوع» ممنوعة على أي زر ثاني (docs/DESIGN-UNIFY.md ٤.١).
//
// وين يرجع:
//   ١. إذا الصفحة فاتحة شاشة فرعية (محرّر، تفاصيل بنفس الصفحة) وسجّلتها بـuseBack ← يسدها.
//   ٢. إذا أكو صفحة قبلها بنفس النظام ← يرجع إلها (مثل زر المتصفح).
//   ٣. إذا الرابط انفتح مباشرة ← يروح للرئيسية على قسم الصفحة (مثلاً «💰 الأموال والرواتب»).

type Fn = () => void
const stack: { current: Fn | null | false | undefined }[] = []

// useBack: الشاشة الفرعية داخل الصفحة تسجّل نفسها — زر الرجوع العام يسدها أول بدل ما يطلع من الصفحة.
//   useBack(open ? () => setOpen(null) : null)
export function useBack(onBack: Fn | null | false | undefined) {
  const ref = useRef(onBack)
  useEffect(() => { ref.current = onBack })
  const on = !!onBack
  useEffect(() => {
    if (!on) return
    stack.push(ref)
    return () => { stack.splice(stack.indexOf(ref), 1) }
  }, [on])
}

// قسم الصفحة بالرئيسية — الرجوع بلا تاريخ يوصل لمجموعتها مو لأول الرئيسية.
export function backHome(path: string): string {
  const p = PAGES.find((x) => x.path === path) ?? PAGES.filter((x) => path.startsWith(x.path + '/')).sort((a, b) => b.path.length - a.path.length)[0]
  if (!p) return '/'
  return '/#' + (p.group ? 'g-' + p.group : 's-' + p.section)
}

export function BackButton() {
  const navigate = useNavigate()
  const loc = useLocation()
  const back = () => {
    const top = stack[stack.length - 1]?.current
    if (top) return top()
    const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0
    if (idx > 0) navigate(-1)
    else navigate(backHome(loc.pathname))
  }
  return (
    <div className="back-row">
      <button type="button" className="back-btn" onClick={back}>→ رجوع</button>
    </div>
  )
}
