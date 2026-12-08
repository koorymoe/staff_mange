import { useEffect, useRef, useState } from 'react'
import { api, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, fmtDateTime, type Tone } from '../ui/kit'
import { toast } from '../ui/toast'
import { useUrlFilters } from '../lib/useUrlFilters'

// سجل التدقيق (PLAN ٩أ): منو، شنو، إمتى، على أي سجل — والمرفوض. سطور الرواتب وأفعال المالك للمالك بس.

type Row = {
  id: number; at: string; actorKind: string; actorId: string | null; actor: string | null; action: string; actionAr: string
  targetType: string | null; targetId: string | null; outcome: 'ok' | 'denied' | 'failed'; reason: string | null; ip: string | null
  reasonAr: string; targetAr: string; targetShort: string; changesAr: { field: string; value: string }[]
}
const OUT: Record<Row['outcome'], [string, Tone]> = { ok: ['تم', 'ok'], denied: ['مرفوض', 'danger'], failed: ['فشل', 'warn'] }
const KIND: Record<string, string> = { system: 'النظام', anonymous: 'بلا دخول', customer: 'زبون', agent: 'وكيل', partner: 'شريك' }

export function Audit() {
  const [f, setF] = useUrlFilters(['who', 'action', 'target', 'outcome', 'from', 'to'] as const)
  const [more, setMore] = useState<Row[]>([])
  const [busy, setBusy] = useState(false)
  const [done, setDone] = useState(false)
  const qs = Object.entries(f).filter(([, v]) => v.trim()).map(([k, v]) => k + '=' + encodeURIComponent(v.trim())).join('&')
  const d = useLoad(() => api<{ list: Row[] }>('/audit' + (qs ? '?' + qs : '')), [qs])
  const qsRef = useRef(qs)
  useEffect(() => { qsRef.current = qs }, [qs])
  const set = (k: keyof typeof f, v: string) => { setMore([]); setDone(false); setF(k, v) }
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
      <div className="filters">
        <Field label="منو"><input className="input" placeholder="الاسم" value={f.who} onChange={(e) => set('who', e.target.value)} /></Field>
        <Field label="الفعل"><input className="input" placeholder="كلمة من اسم الفعل: حجز، زبون…" value={f.action} onChange={(e) => set('action', e.target.value)} /></Field>
        <Field label="السجل"><input className="input" dir="ltr" placeholder="رقم السجل الكامل" value={f.target} onChange={(e) => set('target', e.target.value)} /></Field>
        <Field label="النتيجة">
          <select className="input" value={f.outcome} onChange={(e) => set('outcome', e.target.value)}>
            <option value="">كل النتائج</option>
            {Object.entries(OUT).map(([k, [l]]) => <option key={k} value={k}>{l}</option>)}
          </select>
        </Field>
        <Field label="من"><input className="input" type="date" value={f.from} onChange={(e) => set('from', e.target.value)} /></Field>
        <Field label="لـ"><input className="input" type="date" value={f.to} min={f.from || undefined} onChange={(e) => set('to', e.target.value)} /></Field>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : rows.length === 0 ? <Empty title="ماكو سطور بهالفلاتر" reason="وسّع التاريخ أو امسح بعض الفلاتر من فوگ." /> : (
        <div className="stack gap-2">
          {rows.map((r) => (
            <details key={r.id} className={'card mt-0 is-' + (r.outcome === 'denied' ? 'danger' : r.outcome === 'failed' ? 'warn' : 'muted')}>
              <summary className="spread" style={{ cursor: 'pointer' }}>
                <span><b>{r.actor ?? KIND[r.actorKind] ?? r.actorKind}</b> · {r.actionAr || r.action}</span>
                <span className="hint"><Badge tone={OUT[r.outcome][1]}>{OUT[r.outcome][0]}</Badge> {fmtDateTime(r.at)}</span>
              </summary>
              {r.targetAr && <div className="hint mt-2">السجل: {r.targetAr} <span dir="ltr" title={r.targetId ?? ''}>{r.targetShort}</span>{r.ip && <> · <span dir="ltr">{r.ip}</span></>}</div>}
              {r.reasonAr && <div className="muted">السبب: {r.reasonAr}</div>}
              {r.changesAr.length > 0 && (
                <ul className="mt-2 mb-0">{r.changesAr.map((c, i) => <li key={i}><b>{c.field}:</b> {/^[\x20-\x7e]+$/.test(c.value) ? <span dir="ltr">{c.value}</span> : c.value}</li>)}</ul>
              )}
            </details>
          ))}
          {!done && d.data.list.length === 200 && <div className="actions"><button className="btn" disabled={busy} onClick={loadMore}>أقدم ←</button></div>}
        </div>
      )}
    </>
  )
}
