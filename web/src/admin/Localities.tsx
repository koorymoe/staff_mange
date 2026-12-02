import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import type { Division, Locality } from '../lib/types'
import { ErrorBox, Field, Loading, PageHead } from '../ui/kit'
import { toast } from '../ui/toast'

export default function Localities() {
  const govs = useLoad(() => api<Division[]>('/geo/divisions'), [])
  const [gov, setGov] = useState('')
  const [dist, setDist] = useState('')
  const dists = useLoad(() => (gov ? api<Division[]>('/geo/divisions?parent=' + gov) : Promise.resolve([])), [gov])
  const locs = useLoad(() => (dist ? api<Locality[]>('/geo/localities?division=' + dist) : Promise.resolve([])), [dist])
  const [name, setName] = useState('')
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/geo/localities', { divisionCode: dist, nameAr: name })
      setName('')
      toast('انضافت المنطقة')
      locs.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const off = async (l: Locality) => {
    try {
      await post('/geo/localities/' + l.id + '/active', { active: false })
      locs.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="المناطق" sub="المحافظات والأقضية رسمية (الجهاز المركزي للإحصاء). الأحياء تضيفها الشركة تحت القضاء." />
      <ErrorBox error={govs.error} />
      <div className="card grid2" style={{ marginBottom: 16 }}>
        <Field label="المحافظة">
          <select className="input" value={gov} onChange={(e) => { setGov(e.target.value); setDist('') }}>
            <option value="">اختار…</option>
            {govs.data?.map((d) => <option key={d.code} value={d.code}>{d.nameAr}</option>)}
          </select>
        </Field>
        <Field label="القضاء">
          <select className="input" value={dist} onChange={(e) => setDist(e.target.value)} disabled={!gov}>
            <option value="">اختار…</option>
            {dists.data?.map((d) => <option key={d.code} value={d.code}>{d.nameAr}</option>)}
          </select>
        </Field>
      </div>
      {dist && (
        <div className="card stack">
          <form className="row" onSubmit={add}>
            <input className="input" style={{ maxWidth: 300 }} placeholder="اسم المنطقة (مثلاً: المنصور)" value={name} onChange={(e) => setName(e.target.value)} />
            <button className="btn primary" disabled={name.trim().length < 2}>إضافة</button>
          </form>
          {!locs.data ? <Loading /> : locs.data.length === 0 ? <div className="hint">ماكو مناطق بهذا القضاء بعد</div> : (
            <div className="row">{locs.data.map((l) => (
              <span key={l.id} className="badge">{l.nameAr} <button className="btn ghost sm" style={{ padding: '0 4px' }} onClick={() => off(l)} aria-label="إيقاف">✕</button></span>
            ))}</div>
          )}
        </div>
      )}
    </>
  )
}
