import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import type { Division, Locality } from '../lib/types'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead } from '../ui/kit'
import { AddButton } from '../ui/buttons'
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
      <div className="filters">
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
          <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={add}>
            <Field label="اسم المنطقة"><input className="input w-lg" placeholder="مثلاً: المنصور" value={name} onChange={(e) => setName(e.target.value)} /></Field>
            <AddButton type="submit" what="منطقة" disabled={name.trim().length < 2} />
          </form>
          {!locs.data ? <Loading /> : (
            <>
              {active.length === 0 ? <Empty bare title="ماكو مناطق فعالة هنا بعد" reason="ضيف الأحياء من فوگ — تنختار بعدين بالعناوين." /> : (
                <ul className="list-rows">{active.map((l) => (
                  <li key={l.id}><span>{l.nameAr}</span><button className="btn del" onClick={() => stop(l)}>⏹ إيقاف</button></li>
                ))}</ul>
              )}
              {stopped.length > 0 && (
                <>
                  <div className="hint">موقوفة ({stopped.length})</div>
                  <ul className="list-rows">{stopped.map((l) => (
                    <li key={l.id} className="inactive"><span>{l.nameAr} <Badge tone="danger" title={l.reason ?? ''}>موقوفة</Badge>{l.reason && <span className="hint"> — {l.reason}</span>}</span><button className="btn soft sm" onClick={() => restore(l)}>▶ إرجاع</button></li>
                  ))}</ul>
                </>
              )}
            </>
          )}
        </div>
      )}
    </>
  )
}
