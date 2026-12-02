import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import type { Division, Locality } from '../lib/types'
import { ErrorBox, Field, Loading, PageHead } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// المناطق (الأحياء) تنضاف تحت قضاء أو ناحية. الإيقاف بسبب، والموقوفة تبقى هنا حتى ترجعها
// (العناوين القديمة تبقى تشير إلها، بس ما تنختار بعنوان جديد).
export default function Localities() {
  const govs = useLoad(() => api<Division[]>('/geo/divisions'), [])
  const [gov, setGov] = useState('')
  const [dist, setDist] = useState('')
  const [sub, setSub] = useState('')
  const dists = useLoad(() => (gov ? api<Division[]>('/geo/divisions?parent=' + gov) : Promise.resolve([])), [gov])
  const subs = useLoad(() => (dist ? api<Division[]>('/geo/divisions?parent=' + dist) : Promise.resolve([])), [dist])
  const div = sub || dist
  const locs = useLoad(() => (div ? api<Locality[]>('/geo/localities/manage?division=' + div) : Promise.resolve([])), [div])
  const [name, setName] = useState('')
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      locs.reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    if (await run(post('/geo/localities', { divisionCode: div, nameAr: name }), 'انضافت المنطقة')) setName('')
  }
  const stop = async (l: Locality) => {
    const reason = await askInput('إيقاف «' + l.nameAr + '»', 'سبب الإيقاف')
    if (reason) run(post('/geo/localities/' + l.id + '/active', { active: false, reason }), 'انوقفت')
  }
  const restore = (l: Locality) => run(post('/geo/localities/' + l.id + '/active', { active: true }), 'رجعت')
  const active = locs.data?.filter((l) => l.active) ?? []
  const stopped = locs.data?.filter((l) => !l.active) ?? []
  return (
    <>
      <PageHead title="المناطق" sub="المحافظات والأقضية والنواحي رسمية (الجهاز المركزي للإحصاء). الأحياء تضيفها الشركة تحت القضاء أو الناحية." />
      <ErrorBox error={govs.error ?? locs.error} />
      <div className="card grid2" style={{ marginBottom: 16 }}>
        <Field label="المحافظة">
          <select className="input" value={gov} onChange={(e) => { setGov(e.target.value); setDist(''); setSub('') }}>
            <option value="">اختار…</option>
            {govs.data?.map((d) => <option key={d.code} value={d.code}>{d.nameAr}</option>)}
          </select>
        </Field>
        <Field label="القضاء">
          <select className="input" value={dist} onChange={(e) => { setDist(e.target.value); setSub('') }} disabled={!gov}>
            <option value="">اختار…</option>
            {dists.data?.map((d) => <option key={d.code} value={d.code}>{d.nameAr}</option>)}
          </select>
        </Field>
        <Field label="الناحية (اختياري)" hint="بلاها = المنطقة تنضاف تحت القضاء نفسه">
          <select className="input" value={sub} onChange={(e) => setSub(e.target.value)} disabled={!dist || !subs.data?.length}>
            <option value="">— مركز القضاء —</option>
            {subs.data?.map((d) => <option key={d.code} value={d.code}>{d.nameAr}</option>)}
          </select>
        </Field>
      </div>
      {div && (
        <div className="card stack">
          <form className="row" onSubmit={add}>
            <input className="input" style={{ maxWidth: 300 }} placeholder="اسم المنطقة (مثلاً: المنصور)" value={name} onChange={(e) => setName(e.target.value)} />
            <button className="btn primary" disabled={name.trim().length < 2}>إضافة</button>
          </form>
          {!locs.data ? <Loading /> : (
            <>
              {active.length === 0 ? <div className="hint">ماكو مناطق فعالة هنا بعد</div> : (
                <div className="row">{active.map((l) => (
                  <span key={l.id} className="badge">{l.nameAr} <button className="btn ghost sm" style={{ padding: '0 4px' }} onClick={() => stop(l)} aria-label={'إيقاف ' + l.nameAr} title="إيقاف">✕</button></span>
                ))}</div>
              )}
              {stopped.length > 0 && (
                <>
                  <div className="hint">موقوفة ({stopped.length})</div>
                  <div className="row">{stopped.map((l) => (
                    <span key={l.id} className="badge danger" title={l.reason ?? ''}>{l.nameAr} <button className="btn ghost sm" style={{ padding: '0 4px' }} onClick={() => restore(l)} aria-label={'إرجاع ' + l.nameAr} title="إرجاع">↺</button></span>
                  ))}</div>
                </>
              )}
            </>
          )}
        </div>
      )}
    </>
  )
}
