import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, today } from '../ui/kit'
import { AddButton } from '../ui/buttons'
import { askConfirm, askInput } from '../ui/dialogs'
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
        <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={async (e) => {
          e.preventDefault()
          // قبول 12-08: عطلة بيوم فات تغيّر غياب الأيام اللي فاتت — نسأل قبل
          if (h.day && h.day < today() && !(await askConfirm('«' + h.day + '» يوم فات — العطلة تشيل الغياب عن هاليوم لكل الموظفين وتتغير أرقام الدوام والتقييم اللي فاتت. تضيفها؟', { ok: 'إضافة' }))) return
          if (await run(post('/attendance/holidays', h), 'انضافت', hol.reload)) setH({ day: '', nameAr: '' })
        }}>
          <Field label="اليوم"><input className="input" type="date" value={h.day} onChange={(e) => setH({ ...h, day: e.target.value })} /></Field>
          <Field label="المناسبة"><input className="input w-lg" placeholder="مثلاً: عيد الفطر" value={h.nameAr} onChange={(e) => setH({ ...h, nameAr: e.target.value })} /></Field>
          <AddButton type="submit" what="عطلة" disabled={!h.day || h.nameAr.trim().length < 2} />
        </form>
        <ErrorBox error={hol.error} />
        {!hol.data ? <Loading /> : hol.data.length === 0 ? <Empty bare title={'ماكو عطل بسنة ' + year} reason="ضيف العطلة الرسمية من فوگ — بيها ماحد ينحسب غايب." /> : (
          <ul className="list-rows">{hol.data.map((x) => (
            <li key={x.id} className={x.active ? '' : 'inactive'}>
              <span><b dir="ltr">{x.day}</b> — {x.nameAr}</span>
              {x.active ? <button className="btn del" onClick={() => stop('holidays', x.id, hol.reload)}>⏹ إيقاف</button> : <Badge tone="danger" title={x.reason ?? ''}>موقوفة</Badge>}
            </li>
          ))}</ul>
        )}
      </div>
      <div className="card stack">
        <strong>شبكة الشركة</strong>
        <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={async (e) => { e.preventDefault(); if (await run(post('/attendance/networks', n), 'انضافت', nets.reload)) setN({ cidr: '', label: '' }) }}>
          <Field label="عنوان الإنترنت العام للمكتب" hint="مثلاً 203.0.113.7 أو 203.0.113.0/24"><input className="input" dir="ltr" value={n.cidr} onChange={(e) => setN({ ...n, cidr: e.target.value })} /></Field>
          <Field label="الوصف"><input className="input" value={n.label} onChange={(e) => setN({ ...n, label: e.target.value })} placeholder="إنترنت المكتب الرئيسي" /></Field>
          <AddButton type="submit" what="شبكة" disabled={!n.cidr || n.label.trim().length < 2} />
        </form>
        <ErrorBox error={nets.error} />
        {!nets.data ? <Loading /> : nets.data.length === 0 ? <Empty bare title="ماكو شبكة" reason="الحضور بالمكتب ما يتسجل لحد ما تنضاف شبكة المكتب من فوگ." /> : (
          <div className="stack">{nets.data.map((x) => (
            <div key={x.id} className={'row' + (x.active ? '' : ' inactive')}>
              <code dir="ltr">{x.cidr}</code> <span>{x.label}</span>
              {x.active ? <button className="btn del" onClick={() => stop('networks', x.id, nets.reload)}>⏹ إيقاف</button> : <Badge tone="danger" title={x.reason ?? ''}>موقوفة</Badge>}
            </div>
          ))}</div>
        )}
      </div>
    </>
  )
}
