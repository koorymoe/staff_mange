import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, PageHead, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Holiday = { id: string; day: string; nameAr: string; active: boolean; reason?: string | null }
type Network = { id: string; cidr: string; label: string; active: boolean; reason?: string | null }

// العطل الرسمية (يحددها المالك — ١.٥) وشبكة الشركة (الحضور بالمكتب منها — ٢.١).
export default function AttendanceCalendar() {
  const [year, setYear] = useState(Number(today().slice(0, 4)))
  const hol = useLoad(() => api<Holiday[]>('/attendance/holidays?year=' + year), [year])
  const nets = useLoad(() => api<Network[]>('/attendance/networks'), [])
  const [h, setH] = useState({ day: '', nameAr: '' })
  const [n, setN] = useState({ cidr: '', label: '' })
  const run = async (p: Promise<unknown>, ok: string, reload: () => void) => {
    try {
      await p
      toast(ok)
      reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  const stop = async (kind: 'holidays' | 'networks', id: string, reload: () => void) => {
    const reason = await askInput('إيقاف', 'السبب')
    if (reason) run(post('/attendance/' + kind + '/' + id + '/stop', { reason }), 'انوقف', reload)
  }
  return (
    <>
      <PageHead title="العطل وشبكة الشركة" sub="العطلة الرسمية: ماحد ينحسب غايب، واللي يداوم عادي. شبكة الشركة: أول اتصال منها باليوم = الحضور." />
      <div className="card stack">
        <div className="spread">
          <strong>العطل الرسمية</strong>
          <div className="row">
            <button className="btn sm" onClick={() => setYear(year - 1)}>→</button><b>{year}</b><button className="btn sm" onClick={() => setYear(year + 1)}>←</button>
          </div>
        </div>
        <form className="row" onSubmit={async (e) => { e.preventDefault(); if (await run(post('/attendance/holidays', h), 'انضافت', hol.reload)) setH({ day: '', nameAr: '' }) }}>
          <input className="input" type="date" value={h.day} onChange={(e) => setH({ ...h, day: e.target.value })} />
          <input className="input" style={{ maxWidth: 260 }} placeholder="المناسبة (مثلاً: عيد الفطر)" value={h.nameAr} onChange={(e) => setH({ ...h, nameAr: e.target.value })} />
          <button className="btn primary" disabled={!h.day || h.nameAr.trim().length < 2}>+ عطلة</button>
        </form>
        <ErrorBox error={hol.error} />
        {!hol.data ? <Loading /> : hol.data.length === 0 ? <div className="hint">ماكو عطل بهالسنة</div> : (
          <div className="row" style={{ flexWrap: 'wrap' }}>{hol.data.map((x) => (
            <span key={x.id} className={'badge' + (x.active ? '' : ' danger')} title={x.reason ?? ''}>
              {x.day} — {x.nameAr}{x.active && <button className="btn ghost sm" style={{ padding: '0 4px' }} onClick={() => stop('holidays', x.id, hol.reload)} aria-label="إيقاف">✕</button>}
            </span>
          ))}</div>
        )}
      </div>
      <div className="card stack">
        <strong>شبكة الشركة</strong>
        <form className="row" onSubmit={async (e) => { e.preventDefault(); if (await run(post('/attendance/networks', n), 'انضافت', nets.reload)) setN({ cidr: '', label: '' }) }}>
          <Field label="عنوان الإنترنت العام للمكتب" hint="مثلاً 203.0.113.7 أو 203.0.113.0/24"><input className="input" dir="ltr" value={n.cidr} onChange={(e) => setN({ ...n, cidr: e.target.value })} /></Field>
          <Field label="الوصف"><input className="input" value={n.label} onChange={(e) => setN({ ...n, label: e.target.value })} placeholder="إنترنت المكتب الرئيسي" /></Field>
          <button className="btn primary" disabled={!n.cidr || n.label.trim().length < 2}>+ شبكة</button>
        </form>
        <ErrorBox error={nets.error} />
        {!nets.data ? <Loading /> : nets.data.length === 0 ? <div className="hint">ماكو شبكة — الحضور بالمكتب ما يتسجل لحد ما تنضاف</div> : (
          <div className="stack">{nets.data.map((x) => (
            <div key={x.id} className={'row' + (x.active ? '' : ' inactive')}>
              <code dir="ltr">{x.cidr}</code> <span>{x.label}</span>
              {x.active ? <button className="btn sm danger" onClick={() => stop('networks', x.id, nets.reload)}>إيقاف</button> : <span className="badge danger" title={x.reason ?? ''}>موقوفة</span>}
            </div>
          ))}</div>
        )}
      </div>
    </>
  )
}
