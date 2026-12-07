import { useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { parseNum, useDialogKeys } from './kit'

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

function ConfirmDialog({ message, danger, ok, done }: { message: string; danger?: boolean; ok?: string; done: (v: boolean) => void }) {
  const ref = useRef<HTMLDivElement>(null)
  const onKey = useDialogKeys(ref, () => done(false))
  // مراجعة الهجوم L51: الخطر يبدي التركيز على «إلغاء» — Enter بالغلط ما يأكد
  return (
    <div className="overlay" onClick={() => done(false)}>
      <div ref={ref} className="modal framed sm" role="alertdialog" aria-modal aria-label={message} tabIndex={-1} onKeyDown={onKey} onClick={(e) => e.stopPropagation()}>
        <div className="modal-body"><p className="mt-0 mb-0">{message}</p></div>
        <div className="modal-foot">
          {/* الخطر: زر التأكيد أحمر صلب (BTN_DANGER بالقديم) — و«إلغاء» ثانوي بعده */}
          <button type="button" className={'btn ' + (danger ? 'danger-solid' : 'primary')} autoFocus={!danger} onClick={() => done(true)}>{ok ?? 'تأكيد'}</button>
          <button type="button" className="btn" autoFocus={danger} onClick={() => done(false)}>إلغاء</button>
        </div>
      </div>
    </div>
  )
}

export function askConfirm(message: string, opts: { danger?: boolean; ok?: string } = {}): Promise<boolean> {
  return mount<boolean>((done) => <ConfirmDialog message={message} danger={opts.danger} ok={opts.ok} done={done} />)
}

function InputDialog({ title, label, min, check, done }: { title: string; label: string; min: number; check?: (v: string) => string | null; done: (v: string | null) => void }) {
  const [v, setV] = useState('')
  const ref = useRef<HTMLFormElement>(null)
  const onKey = useDialogKeys(ref, () => done(null))
  const bad = check && v.trim() !== '' ? check(v) : null
  const ok = v.trim().length >= min && !bad
  return (
    <div className="overlay" onClick={() => done(null)}>
      <form ref={ref} className="modal framed sm" role="dialog" aria-modal aria-label={title} tabIndex={-1} onKeyDown={onKey} onClick={(e) => e.stopPropagation()}
        onSubmit={(e) => { e.preventDefault(); if (ok) done(v.trim()) }}>
        <div className="modal-head"><h2>{title}</h2><button type="button" className="modal-x" onClick={() => done(null)} aria-label="سد">×</button></div>
        <div className="modal-body">
          <label className="field"><span>{label}</span>
            {check ? <input className="input" inputMode="decimal" dir="ltr" autoFocus value={v} onChange={(e) => setV(e.target.value)} />
              : <textarea className="input" autoFocus value={v} onChange={(e) => setV(e.target.value)} />}
          </label>
          {bad ? <p className="hint" role="alert">{bad}</p> : min > 0 && v.trim().length < min && <p className="hint">{check ? 'اكتب رقم' : min + ' أحرف على الأقل'}</p>}
        </div>
        <div className="modal-foot">
          <button className="btn primary" disabled={!ok}>حفظ</button>
          <button type="button" className="btn" onClick={() => done(null)}>إلغاء</button>
        </div>
      </form>
    </div>
  )
}

// askInput يرجع النص أو null لو انلغى. min = أقل طول (للأسباب: 3، والملاحظة الاختيارية: 0).
export function askInput(title: string, label: string, min = 3): Promise<string | null> {
  return mount<string | null>((done) => <InputDialog title={title} label={label} min={min} done={done} />)
}

// numCheck رسالة الغلط أو null — integer افتراضياً.
export function numCheck(o: { min?: number; max?: number; integer?: boolean; nonZero?: boolean }) {
  return (v: string) => {
    const n = parseNum(v)
    if (n == null) return /[,٬]/.test(v) ? 'الفارزة للآلاف بس (15,000,000) — الكسر بنقطة: 1.5' : 'رقم بس (مثلاً 15000000 أو 15,000,000)'
    if (o.integer !== false && !Number.isInteger(n)) return 'رقم صحيح بلا كسور'
    if (o.nonZero && n === 0) return 'ما يكون صفر'
    if (o.min != null && n < o.min) return 'أقل شي ' + o.min.toLocaleString('en-US')
    if (o.max != null && n > o.max) return 'أكثر شي ' + o.max.toLocaleString('en-US')
    return null
  }
}

// askNumber مراجعة الهجوم C33: رقم بأي كتابة (٠-٩، فوارز) يتحقق قبل الحفظ — يرجع الرقم أو null لو انلغى (ما يوصل NaN ولا صفر بالغلط).
export function askNumber(title: string, label: string, o: { min?: number; max?: number; integer?: boolean; nonZero?: boolean } = {}): Promise<number | null> {
  return mount<string | null>((done) => <InputDialog title={title} label={label} min={1} check={numCheck(o)} done={done} />).then((v) => (v == null ? null : parseNum(v)))
}

// askOptionalNumber مثل askNumber بس الفاضي مسموح ويرجع '' (مثلاً «فاضي = يرجع للمحسوب»).
export function askOptionalNumber(title: string, label: string, o: { min?: number; max?: number; integer?: boolean } = {}): Promise<number | '' | null> {
  return mount<string | null>((done) => <InputDialog title={title} label={label} min={0} check={numCheck(o)} done={done} />).then((v) => (v == null ? null : v === '' ? '' : parseNum(v)))
}
