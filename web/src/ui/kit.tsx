import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { PAGES } from '../lib/pages'
import { TZ } from '../lib/time'

// ═══ مكوّنات الواجهة الموحّدة — بلغة النظام القديم (دازاي 12-07، docs/DESIGN-UNIFY.md) ═══
// زر الرجوع بـui/back (الـShell يحطه — مو الصفحة)، وأزرار الأدوار والحذف بـui/buttons.

const EMOJI_START = /^\p{Extended_Pictographic}/u

// ترويسة الصفحة: [أيقونة] العنوان + سطر الشرح يمين، والأزرار يسار (الرئيسي آخرها).
// الأيقونة تنجاب لحالها من lib/pages.ts (أيقونة الصفحة بالقائمة) إذا ما انطت ولا العنوان يبدي بأيقونة.
// الأزرار: actions أو children (الاثنين نفس الشي).
// variant (12-09 «نفس القديم»): banner = رأس كحلي وذهبي مثل عروض الأسعار بالقديم · stage = عنوان مرحلة ووصفها مثل الحجوزات
export function PageHead({ title, sub, icon, actions, children, variant }: { title: string; sub?: string; icon?: string | false; actions?: ReactNode; children?: ReactNode; variant?: 'banner' | 'stage' }) {
  const loc = useLocation()
  const auto = icon === undefined && !EMOJI_START.test(title) ? PAGES.find((p) => p.path === loc.pathname)?.icon : undefined
  const ic = icon || auto
  const btns = actions ?? children
  return (
    <div className={'page-head' + (variant ? ' ph-' + variant : '')}>
      <div className="ph-title">
        {ic && <span className="ph-icon" aria-hidden>{ic}</span>}
        <div>
          <h1>{title}</h1>
          {sub && <p>{sub}</p>}
        </div>
      </div>
      {btns && <div className="ph-actions">{btns}</div>}
    </div>
  )
}

export function Loading() {
  return <div className="empty loading">جاري التحميل…</div>
}

export function ErrorBox({ error }: { error?: string }) {
  return error ? <div className="alert">{error}</div> : null
}

// الفراغ — مثل EmptyState بالقديم: أهم شي بيه السبب (ليش فارغة، مو شنو الفارغ).
//   <Empty title="ماكو حجوزات" reason="بهالتاريخ ماكو شي — غيّر اليوم من فوگ" />
// bare = بلا بطاقة (جوّا بطاقة أو نافذة).
export function Empty({ title, reason, icon = '📭', action, bare }: { title: string; reason?: ReactNode; icon?: ReactNode; action?: ReactNode; bare?: boolean }) {
  return (
    <div className={(bare ? '' : 'card ') + 'empty has-icon'}>
      <span className="empty-icon" aria-hidden>{icon}</span>
      <span>{title}</span>
      {reason && <p className="empty-reason">{reason}</p>}
      {action && <div className="empty-action">{action}</div>}
    </div>
  )
}

// الشارة: الحالة كلمة + لون دائماً.
export type Tone = 'ok' | 'danger' | 'warn' | 'info' | 'primary' | 'violet'
export function Badge({ tone, children, title }: { tone?: Tone | ''; children: ReactNode; title?: string }) {
  return <span className={'badge' + (tone ? ' ' + tone : '')} title={title}>{children}</span>
}

// بطاقة الرقم — مثل StatCard بالقديم: سطح ملوّن خفيف، العنوان بحبر اللون، الرقم كحلي، وأيقونة بمربع.
// to = رابط (تنضغط وترتفع)، onClick = زر. توضع جوّا <div className="stats">.
export type StatTone = 'slate' | 'blue' | 'green' | 'amber' | 'red' | 'violet'
export function Stat({ label, value, tone = 'slate', icon, hint, to, onClick }: { label: ReactNode; value: ReactNode; tone?: StatTone; icon?: ReactNode; hint?: ReactNode; to?: string; onClick?: () => void }) {
  const cls = 'stat' + (tone === 'slate' ? '' : ' ' + tone)
  const body = (
    <>
      <span className="stat-label">{label}</span>
      <b>{value}</b>
      {hint && <small className="stat-hint">{hint}</small>}
      {icon && <i className="stat-icon" aria-hidden>{icon}</i>}
    </>
  )
  if (to) return <Link to={to} className={cls}>{body}</Link>
  if (onClick) return <button type="button" className={cls} onClick={onClick}>{body}</button>
  return <div className={cls}>{body}</div>
}

// التبويبات — نوع واحد بكل النظام: أقراص، المختار كحلي. بالموبايل صف واحد يسحب بالعرض داخله.
//   <Tabs value={tab} onChange={setTab} items={[{ key: 'open', label: 'المفتوحة', count: 3 }, …]} />
export type TabItem<K extends string> = { key: K; label: ReactNode; count?: number | null }
export function Tabs<K extends string>({ value, onChange, items, label }: { value: K; onChange: (k: K) => void; items: TabItem<K>[]; label?: string }) {
  const move = (e: KeyboardEvent<HTMLDivElement>) => {
    // RTL: السهم اليسار = التبويب اللي بعده
    const d = e.key === 'ArrowLeft' ? 1 : e.key === 'ArrowRight' ? -1 : 0
    if (!d) return
    const i = items.findIndex((t) => t.key === value)
    const n = items[(i + d + items.length) % items.length]
    if (!n) return
    e.preventDefault()
    onChange(n.key)
    const btn = e.currentTarget.querySelector<HTMLButtonElement>('[data-k="' + n.key + '"]')
    btn?.focus()
  }
  return (
    <div className="tabs" role="tablist" aria-label={label} onKeyDown={move}>
      {items.map((t) => (
        <button key={t.key} type="button" role="tab" data-k={t.key} aria-selected={t.key === value} tabIndex={t.key === value ? 0 : -1} onClick={() => onChange(t.key)}>
          {t.label}{t.count != null && <span className="count">{t.count}</span>}
        </button>
      ))}
    </div>
  )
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

// النافذة — مثل Modal بالقديم: الرأس = العنوان + «×» (الطريقة الوحيدة للسد بالرأس)، المتن يسحب لحاله،
// والذيل (footer) بالأزرار: الحفظ ← إلغاء، والحذف (إذا أكو) بالجهة الثانية بصنف «end».
// size: sm 384 · md 560 (افتراضي) · lg 672 · xl 896. بالموبايل تطلع من تحت بعرض الشاشة.
export function Modal({ title, onClose, children, footer, size = 'md' }: { title: string; onClose: () => void; children: ReactNode; footer?: ReactNode; size?: 'sm' | 'md' | 'lg' | 'xl' }) {
  const ref = useRef<HTMLDivElement>(null)
  const onKey = useDialogKeys(ref, onClose)
  return (
    <div className="overlay" onClick={onClose}>
      <div ref={ref} className={'modal framed' + (size === 'md' ? '' : ' ' + size)} role="dialog" aria-modal aria-label={title} tabIndex={-1} onKeyDown={onKey} onClick={(e) => e.stopPropagation()}>
        <div className="modal-head">
          <h2>{title}</h2>
          <button type="button" className="modal-x" onClick={onClose} aria-label="سد">×</button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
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
