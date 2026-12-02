import { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'

// بديل confirm/prompt (محجوبات على بعض الأجهزة، وقاعدة دازاي تمنعهن).

function mount<T>(render: (done: (v: T) => void) => React.ReactNode): Promise<T> {
  return new Promise((resolve) => {
    const host = document.createElement('div')
    document.body.appendChild(host)
    const root = createRoot(host)
    const done = (v: T) => {
      root.unmount()
      host.remove()
      resolve(v)
    }
    root.render(render(done))
  })
}

export function askConfirm(message: string, opts: { danger?: boolean; ok?: string } = {}): Promise<boolean> {
  return mount<boolean>((done) => (
    <div className="overlay" onClick={() => done(false)}>
      <div className="modal" role="dialog" aria-modal onClick={(e) => e.stopPropagation()}>
        <p style={{ margin: 0 }}>{message}</p>
        <div className="actions">
          <button className={'btn ' + (opts.danger ? 'danger' : 'primary')} autoFocus onClick={() => done(true)}>{opts.ok ?? 'تأكيد'}</button>
          <button className="btn" onClick={() => done(false)}>إلغاء</button>
        </div>
      </div>
    </div>
  ))
}

function InputDialog({ title, label, min, done }: { title: string; label: string; min: number; done: (v: string | null) => void }) {
  const [v, setV] = useState('')
  const ref = useRef<HTMLTextAreaElement>(null)
  useEffect(() => ref.current?.focus(), [])
  const ok = v.trim().length >= min
  return (
    <div className="overlay" onClick={() => done(null)}>
      <form className="modal" role="dialog" aria-modal onClick={(e) => e.stopPropagation()}
        onSubmit={(e) => { e.preventDefault(); if (ok) done(v.trim()) }}>
        <h2>{title}</h2>
        <label className="field"><span>{label}</span>
          <textarea ref={ref} className="input" value={v} onChange={(e) => setV(e.target.value)} />
        </label>
        {min > 0 && !ok && <p className="hint">{min} أحرف على الأقل</p>}
        <div className="actions">
          <button className="btn primary" disabled={!ok}>حفظ</button>
          <button type="button" className="btn" onClick={() => done(null)}>إلغاء</button>
        </div>
      </form>
    </div>
  )
}

// askInput يرجع النص أو null لو انلغى. min = أقل طول (للأسباب: 3).
export function askInput(title: string, label: string, min = 3): Promise<string | null> {
  return mount<string | null>((done) => <InputDialog title={title} label={label} min={min} done={done} />)
}
