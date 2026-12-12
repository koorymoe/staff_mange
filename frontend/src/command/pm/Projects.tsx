import { useState } from 'react'
import { Bar, Empty, ErrorBox, Health, Loading, PageHead } from '../kit'
import { api, pct, short, useLoad } from '../kitlib'
import Portfolio from './Portfolio'
import ProjectForm from './ProjectForm'
import { KIND, STATUS, type Options, type Portfolio as P } from './types'
import Workspace from './Workspace'

// ◆ المشاريع داخل مركز القيادة: اللوحة أو القائمة، ومساحة المشروع إذا انفتح واحد.
export default function PmApp({ view, openId, onOpen, startTab }: { view: 'dash' | 'list'; openId: string | null; onOpen: (id: string | null) => void; startTab?: 'sales' | 'tender' | 'permits' | 'handover' | 'materials' | 'safety' | 'tests' | 'ready' | 'crews' | 'payables' }) {
  const o = useLoad(() => api<Options>('/pm/options'), [])
  const [creating, setCreating] = useState(false)
  if (o.loading && !o.data) return <Loading />
  if (o.error && !o.data) return <ErrorBox error={o.error} />
  const opts = o.data!
  return (
    <>
      {openId ? <Workspace key={openId} id={openId} opts={opts} startTab={startTab} onBack={() => onOpen(null)} />
        : view === 'dash' ? <Portfolio onOpen={onOpen} onNew={() => setCreating(true)} />
          : <List onOpen={onOpen} onNew={() => setCreating(true)} />}
      {creating && <ProjectForm opts={opts} onClose={() => setCreating(false)} onSaved={(id) => { setCreating(false); onOpen(id) }} />}
    </>
  )
}

function List({ onOpen, onNew }: { onOpen: (id: string) => void; onNew: () => void }) {
  const d = useLoad(() => api<P>('/pm/portfolio'), [])
  const [q, setQ] = useState('')
  const [st, setSt] = useState('')
  if (d.loading && !d.data) return <Loading />
  if (d.error) return <ErrorBox error={d.error} />
  const all = d.data!.projects
  const ql = q.trim().toLowerCase()
  const rows = all.filter((x) => (!st || x.status === st) && (!ql || (x.name + ' ' + x.code + ' ' + x.clientName + ' ' + (x.managerName ?? '')).toLowerCase().includes(ql)))
  return (
    <div className="edx stack">
      <PageHead title="كل المشاريع" sub={all.length + ' مشروع غير مؤرشف'}>
        <input className="input" style={{ width: 220 }} placeholder="بحث بالاسم، الكود، الزبون، المدير" value={q} onChange={(e) => setQ(e.target.value)} />
        <select className="input" style={{ width: 160 }} value={st} onChange={(e) => setSt(e.target.value)}>
          <option value="">كل الحالات</option>{Object.entries(STATUS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select>
        <button className="btn primary" onClick={onNew}>＋ مشروع جديد</button>
      </PageHead>
      {rows.length === 0 ? <Empty title={all.length ? 'لا توجد نتائج' : 'لا توجد مشاريع بعد'} reason={all.length ? 'غيّر البحث أو الحالة' : 'اضغط «مشروع جديد»'} /> : (
        <div className="pm-cards">
          {rows.map((x) => (
            <button key={x.id} className="pm-card" onClick={() => onOpen(x.id)}>
              <div className="top"><h4>{x.name}</h4><Health h={x.metrics.health} /></div>
              <div className="meta">{x.code} · {KIND[x.kind]} · {STATUS[x.status]}</div>
              <div className="meta">{x.clientName}{x.managerName ? ' · ' + x.managerName : ''}</div>
              <Bar actual={x.metrics.actualPct} planned={x.metrics.plannedPct || null} />
              <div className="nums">
                <span>الإنجاز<b>{pct(x.metrics.actualPct)}</b></span>
                <span>العقد<b>{short(x.metrics.revisedContract)}</b></span>
                <span>الربح المتوقع<b style={{ color: x.metrics.forecastProfit < 0 ? '#fda4af' : undefined }}>{short(x.metrics.forecastProfit)}</b></span>
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
