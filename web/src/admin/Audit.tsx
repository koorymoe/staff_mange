import { useEffect, useRef, useState } from 'react'
import { api, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { toast } from '../ui/toast'

// سجل التدقيق (PLAN ٩أ): منو، شنو، إمتى، على أي سجل — والمرفوض. سطور الرواتب وأفعال المالك للمالك بس.

type Row = {
  id: number; at: string; actorKind: string; actorId: string | null; actor: string | null; action: string; actionAr: string
  targetType: string | null; targetId: string | null; changes: unknown; outcome: 'ok' | 'denied' | 'failed'; reason: string | null; ip: string | null
}
const OUT: Record<Row['outcome'], [string, string]> = { ok: ['تم', 'ok'], denied: ['مرفوض', 'danger'], failed: ['فشل', 'warn'] }
const KIND: Record<string, string> = { system: 'النظام', anonymous: 'بلا دخول', customer: 'زبون', agent: 'وكيل', partner: 'شريك' }

export function Audit() {
  const [f, setF] = useState({ who: '', action: '', target: '', outcome: '', from: '', to: '' })
  const [more, setMore] = useState<Row[]>([])
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)
  const qs = Object.entries(f).filter(([, v]) => v.trim()).map(([k, v]) => k + '=' + encodeURIComponent(v.trim())).join('&')
  const d = useLoad(() => api<{ list: Row[] }>('/audit' + (qs ? '?' + qs : '')), [qs])
  const qsRef = useRef(qs)
  useEffect(() => { qsRef.current = qs }, [qs])
  const set = (k: keyof typeof f, v: string) => { setMore([]); setDone(false); setF({ ...f, [k]: v }) }
  const rows = [...(d.data?.list ?? []), ...more]
  const loadMore = async () => {
    const last = rows[rows.length - 1]
    if (!last) return
    setBusy(true)
    try {
      const forQs = qs
      const r = await api<{ list: Row[] }>('/audit?' + (qs ? qs + '&' : '') + 'before=' + last.id)
      // الفلاتر تغيّرت وقت التحميل؟ لا نخلط سطور فلتر قديم ويا الجديد
      setMore((m) => (forQs === qsRef.current ? [...m, ...r.list] : m))
      if (r.list.length < 200) setDone(true)
      if (r.list.length === 0) toast('ماكو أقدم')
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  return (
    <>
      <PageHead title="🔎 سجل التدقيق" sub="كل كتابة وكل رفض: منو، شنو، إمتى، وعلى أي سجل. السجل يُضاف بس — ما يتعدل ولا ينحذف." />
      <div className="row" style={{ flexWrap: 'wrap', marginBottom: 12 }}>
        <input className="input" style={{ maxWidth: 180 }} placeholder="منو (الاسم)" value={f.who} onChange={(e) => set('who', e.target.value)} />
        <input className="input" style={{ maxWidth: 180 }} dir="ltr" placeholder="الفعل (مثلاً bookings.)" value={f.action} onChange={(e) => set('action', e.target.value)} />
        <input className="input" style={{ maxWidth: 200 }} dir="ltr" placeholder="رقم السجل أو نوعه" value={f.target} onChange={(e) => set('target', e.target.value)} />
        <select className="input" style={{ maxWidth: 140 }} aria-label="النتيجة" value={f.outcome} onChange={(e) => set('outcome', e.target.value)}>
          <option value="">كل النتائج</option>
          {Object.entries(OUT).map(([k, [l]]) => <option key={k} value={k}>{l}</option>)}
        </select>
        <label className="hint" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>من <input className="input" type="date" style={{ maxWidth: 160 }} value={f.from} onChange={(e) => set('from', e.target.value)} /></label>
        <label className="hint" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>لـ <input className="input" type="date" style={{ maxWidth: 160 }} value={f.to} min={f.from || undefined} onChange={(e) => set('to', e.target.value)} /></label>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : rows.length === 0 ? <div className="card empty">ماكو سطور بهالفلاتر</div> : (
        <div className="stack" style={{ gap: 8 }}>
          {rows.map((r) => (
            <details key={r.id} className={'card is-' + (r.outcome === 'denied' ? 'danger' : r.outcome === 'failed' ? 'warn' : 'muted')} style={{ margin: 0 }}>
              <summary className="spread" style={{ cursor: 'pointer', gap: 8, flexWrap: 'wrap' }}>
                <span><b>{r.actor ?? KIND[r.actorKind] ?? r.actorKind}</b> · {r.actionAr || r.action}</span>
                <span className="hint"><span className={'badge ' + OUT[r.outcome][1]}>{OUT[r.outcome][0]}</span> {fmtDateTime(r.at)}</span>
              </summary>
              <div className="hint" dir="ltr" style={{ textAlign: 'start', marginTop: 6 }}>{r.action}{r.targetType && ' · ' + r.targetType + ' ' + r.targetId}{r.ip && ' · ' + r.ip}</div>
              {r.reason && <div className="muted">السبب: {r.reason}</div>}
              {r.changes != null && JSON.stringify(r.changes) !== '{}' && (
                <pre dir="ltr" style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', fontSize: '.8rem', margin: '6px 0 0' }}>{JSON.stringify(r.changes, null, 1)}</pre>
              )}
            </details>
          ))}
          {!done && d.data.list.length === 200 && <div className="actions"><button className="btn" disabled={busy} onClick={loadMore}>أقدم ←</button></div>}
        </div>
      )}
    </>
  )
}
