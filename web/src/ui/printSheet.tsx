import type { ReactNode } from 'react'
import { Modal, fmtDateTime } from './kit'

// ورقة رسمية للطباعة (السند، كشف الراتب): ترويسة الشركة، رقم الورقة وتاريخ الطبع، المحتوى، وخطوط التواقيع.
// «🖨️ طباعة» تفتح طباعة المتصفح (وحفظ PDF) — الورقة بس تطلع، بلا القائمة والأزرار.
export function PrintSheet({ title, number, rows, signers, onClose, children }: {
  title: string
  number: string
  rows: [string, ReactNode][]
  signers: { role: string; name?: string | null }[]
  onClose: () => void
  children?: ReactNode
}) {
  return (
    <Modal title={title + ' ' + number} onClose={onClose} footer={<button type="button" className="btn primary" onClick={() => window.print()}>🖨️ طباعة / PDF</button>}>
      <div className="stack print-area">
        <div className="spread" style={{ borderBottom: '2px solid currentColor', paddingBottom: 8 }}>
          <b style={{ fontSize: '1.2rem' }}>شركة الأماني</b>
          <span><b>{title}</b> <span dir="ltr">{number}</span><br /><span className="hint">طُبع {fmtDateTime(new Date().toISOString())}</span></span>
        </div>
        <div className="stack" style={{ gap: 0 }}>{rows.map(([k, v]) => (
          <div key={k} className="spread" style={{ borderBottom: '1px solid var(--border)', padding: '6px 0', gap: 12 }}><span className="hint">{k}</span><span>{v}</span></div>
        ))}</div>
        {children}
        <div className="spread" style={{ marginTop: 40, gap: 16, flexWrap: 'wrap', alignItems: 'flex-start' }}>
          {signers.map((s) => (
            <div key={s.role} style={{ minWidth: 140, textAlign: 'center' }}>
              <div style={{ borderTop: '1px solid currentColor', paddingTop: 4, marginTop: 36 }}>{s.role}</div>
              {s.name && <div className="hint">{s.name}</div>}
            </div>
          ))}
        </div>
      </div>
    </Modal>
  )
}
