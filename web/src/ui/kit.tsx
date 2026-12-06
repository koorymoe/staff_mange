import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { TZ } from '../lib/time'

export function PageHead({ title, sub, children }: { title: string; sub?: string; children?: ReactNode }) {
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        {sub && <p>{sub}</p>}
      </div>
      {children && <div className="row">{children}</div>}
    </div>
  )
}

export function Loading() {
  return <div className="empty">جاري التحميل…</div>
}

export function ErrorBox({ error }: { error?: string }) {
  return error ? <div className="alert">{error}</div> : null
}

export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: string }) {
  return (
    <label className="field">
      <span>{label}</span>
      {children}
      {hint && <small className="hint">{hint}</small>}
    </label>
  )
}

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]):not([type=hidden]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
const focusables = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLElement>(FOCUSABLE)).filter((x) => x.getClientRects().length > 0)

// مراجعة الهجوم L51: الحوار ياخذ التركيز، Escape يسده، الـTab يدور داخله (ما يطلع للخلفية)، والتركيز يرجع لمكانه بعد السد.
export function useDialogKeys(ref: RefObject<HTMLElement | null>, onClose: () => void) {
  const close = useRef(onClose)
  useEffect(() => { close.current = onClose })
  const [prev] = useState(() => document.activeElement as HTMLElement | null)
  useEffect(() => {
    const el = ref.current
    if (el && !el.contains(document.activeElement)) (focusables(el)[0] ?? el).focus()
    return () => { if (prev?.isConnected) prev.focus() }
  }, [ref, prev])
  return (e: KeyboardEvent) => {
    const el = ref.current
    if (!el) return
    if (e.key === 'Escape') {
      e.stopPropagation()
      close.current()
    } else if (e.key === 'Tab') {
      e.stopPropagation() // الحوار الداخلي يقرر — مو اللي وراه
      const list = focusables(el)
      if (list.length === 0) return e.preventDefault()
      const first = list[0], last = list[list.length - 1]
      if (e.shiftKey ? document.activeElement === first || !el.contains(document.activeElement) : document.activeElement === last) {
        const to = e.shiftKey ? last : first
        e.preventDefault()
        to.focus()
      }
    }
  }
}

export function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  const onKey = useDialogKeys(ref, onClose)
  return (
    <div className="overlay" onClick={onClose}>
      <div ref={ref} className="modal" role="dialog" aria-modal aria-label={title} tabIndex={-1} onKeyDown={onKey} onClick={(e) => e.stopPropagation()}>
        <div className="spread">
          <h2>{title}</h2>
          <button className="btn ghost sm" onClick={onClose} aria-label="إغلاق">✕</button>
        </div>
        {children}
      </div>
    </div>
  )
}

// مراجعة الهجوم L58: الوقت بتوقيت بغداد دائماً (مثل التبليغات والأيام والمواعيد) — مو توقيت الجهاز. الحساب بـlib/time.
export { TZ, today, nowLocal, thisMonth, shiftMonth, atBaghdad } from '../lib/time'
export const fmtDate = (s: string | null | undefined) => (s ? new Date(s).toLocaleDateString('ar-IQ-u-nu-latn', { timeZone: TZ }) : '—')
// بلا ثواني — الثواني ما تهم القارئ وتطوّل السطر بالموبايل
export const fmtDateTime = (s: string | null | undefined) => (s ? new Date(s).toLocaleString('ar-IQ-u-nu-latn', { timeZone: TZ, year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: '2-digit' }) : '—')

// مراجعة الهجوم C33: قراءة الرقم بـlib/num (فارزة الآلاف بس بين مجاميع ٣ أرقام).
export { parseNum } from '../lib/num'
