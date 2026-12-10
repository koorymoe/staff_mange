import { useEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { ASK_EVT, TOAST_EVT, type AskReq, type Tone } from './kitlib'

// ═══ مكونات مركز القيادة — كلها بثيم المركز (أسود + قرمزي + سماوي)، ماكو أبيض ولا أزرق ═══

export function PageHead({ title, sub, children }: { title: ReactNode; sub?: ReactNode; children?: ReactNode }) {
  return (
    <div className="edx-head">
      <div><h1>{title}</h1>{sub && <p>{sub}</p>}</div>
      {children && <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>{children}</div>}
    </div>
  )
}

export function Badge({ tone, children }: { tone?: Tone | ''; children: ReactNode }) {
  return <span className={'edx-badge ' + (tone || '')}>{children}</span>
}

export function Empty({ icon = '◇', title, reason }: { icon?: ReactNode; title: string; reason?: ReactNode }) {
  return <div className="card edx-empty"><span aria-hidden>{icon}</span><b>{title}</b>{reason && <p className="hint">{reason}</p>}</div>
}

export function ErrorBox({ error }: { error?: string | null }) {
  return error ? <div className="ed-chk danger" role="alert">⛔ {error}</div> : null
}

export function Loading() {
  return <p className="hint">دا يحمّل…</p>
}

export function Field({ label, hint, children, wide }: { label: ReactNode; hint?: ReactNode; children: ReactNode; wide?: boolean }) {
  return <label className={'field' + (wide ? ' wide' : '')}><span>{label}</span>{children}{hint && <small className="hint">{hint}</small>}</label>
}

export function Tabs<K extends string>({ value, onChange, items }: { value: K; onChange: (k: K) => void; items: { key: K; label: string; count?: number | null }[] }) {
  return (
    <div className="edx-tabs" role="tablist" style={{ flexWrap: 'wrap' }}>
      {items.map((t) => (
        <button key={t.key} role="tab" aria-selected={value === t.key} className={value === t.key ? 'on' : ''} onClick={() => onChange(t.key)}>
          {t.label}{t.count ? <i>{t.count}</i> : null}
        </button>
      ))}
    </div>
  )
}

/** نافذة بثيم المركز. Esc يسكّرها. */
export function Modal({ title, onClose, footer, size = 'md', children }: { title: ReactNode; onClose: () => void; footer?: ReactNode; size?: 'md' | 'xl'; children: ReactNode }) {
  useEffect(() => {
    const f = (e: KeyboardEvent) => { if (e.key === 'Escape') { e.stopPropagation(); onClose() } }
    window.addEventListener('keydown', f, true)
    return () => window.removeEventListener('keydown', f, true)
  }, [onClose])
  // النافذة تنفتح على جذر مركز القيادة، مو داخل اللوح الزجاجي: الـblur مال اللوح يحبس أي fixed
  // داخله، فالنافذة الطويلة چانت تنقص من فوگ. الجذر بيه متغيرات الألوان، فالشكل نفسه.
  const host = typeof document !== 'undefined' ? document.querySelector('.cmd-root') : null
  const node = (
    <div className="cmd-overlay" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <div className={'cmd-modal' + (size === 'xl' ? ' xl' : '')} role="dialog" aria-modal="true">
        <header><h3>{title}</h3><button type="button" aria-label="إغلاق" onClick={onClose}>×</button></header>
        <div className="body edx">{children}</div>
        {footer && <footer className="edx">{footer}</footer>}
      </div>
    </div>
  )
  return host ? createPortal(node, host) : node
}

/** مضيف الإشعارات والأسئلة — ينحط مرة وحدة داخل .cmd-root */
export function CmdHosts() {
  const [toasts, setToasts] = useState<{ id: number; m: string; bad: boolean }[]>([])
  const [ask, setAsk] = useState<AskReq | null>(null)
  const [val, setVal] = useState('')
  const seq = useRef(0)
  useEffect(() => {
    const onToast = (e: Event) => {
      const { m, bad } = (e as CustomEvent<{ m: string; bad: boolean }>).detail
      const id = ++seq.current
      setToasts((t) => [...t, { id, m, bad }])
      window.setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), bad ? 6000 : 3200)
    }
    const onAsk = (e: Event) => { const r = (e as CustomEvent<AskReq>).detail; setVal(r.initial); setAsk(r) }
    window.addEventListener(TOAST_EVT, onToast)
    window.addEventListener(ASK_EVT, onAsk)
    return () => { window.removeEventListener(TOAST_EVT, onToast); window.removeEventListener(ASK_EVT, onAsk) }
  }, [])
  const close = (v: string | null) => { ask?.resolve(v); setAsk(null) }
  return (
    <>
      <div className="cmd-toasts" aria-live="polite">{toasts.map((t) => <div key={t.id} className={'cmd-toast' + (t.bad ? ' bad' : '')}>{t.m}</div>)}</div>
      {ask && (
        <Modal title={ask.message} onClose={() => close(null)}
          footer={<><button className="btn primary" onClick={() => close(val.trim())} disabled={!val.trim()}>تمام</button><button className="btn" onClick={() => close(null)}>إلغاء</button></>}>
          {ask.multiline
            ? <textarea className="input" autoFocus value={val} onChange={(e) => setVal(e.target.value)} />
            : <input className="input" autoFocus value={val} onChange={(e) => setVal(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter' && val.trim()) close(val.trim()) }} />}
        </Modal>
      )}
    </>
  )
}

/** الفعلي (تعبئة قرمزية) مقابل المخطط (خط سماوي). */
export function Bar({ actual, planned }: { actual: number; planned?: number | null }) {
  const a = Math.max(0, Math.min(1, actual || 0))
  return (
    <div className="pm-bar" title={'منجز ' + Math.round(a * 100) + '%' + (planned != null ? ' · المفروض ' + Math.round(planned * 100) + '%' : '')}>
      <i style={{ width: a * 100 + '%' }} />
      {planned != null && <b style={{ insetInlineStart: Math.max(0, Math.min(1, planned)) * 100 + '%' }} />}
    </div>
  )
}

const HEALTH: Record<string, string> = { green: 'يسير جيداً', amber: 'تحت المراقبة', red: 'خطر', idle: 'متوقف' }
export function Health({ h }: { h: string }) {
  return <span className={'pm-health ' + h}>{HEALTH[h] ?? h}</span>
}

export function Kpi({ k, v, h, tone }: { k: string; v: ReactNode; h?: ReactNode; tone?: 'good' | 'bad' | 'warn' | '' }) {
  return <div className={'pm-kpi ' + (tone || '')}><div className="k">{k}</div><div className="v">{v}</div>{h && <div className="h">{h}</div>}</div>
}
