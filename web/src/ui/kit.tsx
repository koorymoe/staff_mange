import type { ReactNode } from 'react'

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

export function Modal({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  return (
    <div className="overlay" onClick={onClose}>
      <div className="modal" role="dialog" aria-modal onClick={(e) => e.stopPropagation()}>
        <div className="spread">
          <h2>{title}</h2>
          <button className="btn ghost sm" onClick={onClose} aria-label="إغلاق">✕</button>
        </div>
        {children}
      </div>
    </div>
  )
}

export const fmtDate = (s: string | null | undefined) => (s ? new Date(s).toLocaleDateString('ar-IQ-u-nu-latn') : '—')
// بلا ثواني — الثواني ما تهم القارئ وتطوّل السطر بالموبايل
export const fmtDateTime = (s: string | null | undefined) => (s ? new Date(s).toLocaleString('ar-IQ-u-nu-latn', { year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: '2-digit' }) : '—')
export const today = () => {
  const d = new Date()
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10)
}
