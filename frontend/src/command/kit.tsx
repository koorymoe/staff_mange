import type { ReactNode } from 'react'
import OldModal from '../ui/Modal'
import type { Tone } from './kitlib'

// ═══ أدوات مركز المشاريع (الأحمر) — صغيرة ومحصورة بـ.edx حتى ما تلمس شاشات الشركة ═══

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

export function Empty({ icon = '📭', title, reason }: { icon?: ReactNode; title: string; reason?: ReactNode }) {
  return <div className="card edx-empty"><span aria-hidden>{icon}</span><b>{title}</b>{reason && <p className="hint">{reason}</p>}</div>
}

export function ErrorBox({ error }: { error?: string | null }) {
  return error ? <div className="ed-chk danger" role="alert">⛔ {error}</div> : null
}

export function Loading() {
  return <p className="hint">دا يحمّل…</p>
}

export function Field({ label, hint, children }: { label: ReactNode; hint?: ReactNode; children: ReactNode }) {
  return <label className="field"><span>{label}</span>{children}{hint && <small className="hint">{hint}</small>}</label>
}

export function Tabs<K extends string>({ value, onChange, items }: { value: K; onChange: (k: K) => void; items: { key: K; label: string; count?: number | null }[] }) {
  return (
    <div className="edx-tabs" role="tablist">
      {items.map((t) => (
        <button key={t.key} role="tab" aria-selected={value === t.key} className={value === t.key ? 'on' : ''} onClick={() => onChange(t.key)}>
          {t.label}{t.count ? <i>{t.count}</i> : null}
        </button>
      ))}
    </div>
  )
}

export function Modal({ title, onClose, footer, size = 'md', children }: { title: ReactNode; onClose: () => void; footer?: ReactNode; size?: 'md' | 'xl'; children: ReactNode }) {
  return (
    <OldModal title={title} onClose={onClose} size={size === 'xl' ? 'xl' : 'md'} footer={footer ? <div className="edx row" style={{ gap: 8, background: 'transparent' }}>{footer}</div> : undefined}>
      <div className="edx edx-modal">{children}</div>
    </OldModal>
  )
}
