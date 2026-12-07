import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, Modal, PageHead, fmtDate } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import type { Visit } from './Projects'

type CrewOption = { id: string; name: string; busy: string | null; onLeave: boolean }

// «كادر المشاريع» (قواعد المشاريع ٥.١): إدارة الكوادر توافق وتعيّن الفنيين — نفس فحص تعارض الحجوزات والإجازات والزيارات.
export default function ProjectVisits() {
  const [which, setWhich] = useState('pending')
  const d = useLoad(() => api<{ list: Visit[] }>('/projects/visits?which=' + which), [which])
  const [picking, setPicking] = useState<Visit | null>(null)
  const run = async (p: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await p
      toast(ok)
      d.reload()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="كادر المشاريع" sub="الفني ما ينحجز مرتين: الموافقة تفحص حجوزاته وإجازاته وزياراته الثانية بنفس الوقت." />
      <div className="row" role="tablist" style={{ marginBottom: 8 }}>
        <button className={'btn sm' + (which === 'pending' ? ' primary' : '')} onClick={() => setWhich('pending')}>قيد الانتظار</button>
        <button className={'btn sm' + (which === 'upcoming' ? ' primary' : '')} onClick={() => setWhich('upcoming')}>الموافق عليها الجاية</button>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو طلبات</div> : (
        <table className="table">
          <thead><tr><th>المشروع</th><th>الموعد</th><th>المقترحين / الكادر</th><th>طلبه</th><th /></tr></thead>
          <tbody>{d.data.list.map((v) => (
            <tr key={v.id}>
              <td><code>{v.project}</code> {v.name}{v.notes && <div className="hint">{v.notes}</div>}</td>
              <td>{fmtDate(v.day)} {v.start}<div className="hint">{v.durationMinutes} دقيقة</div></td>
              <td>{(v.crew?.length ? v.crew : v.suggested ?? []).join('، ') || '—'}</td><td>{v.requester}</td>
              <td>{v.status === 'pending' && <div className="row">
                <button className="btn sm primary" onClick={() => setPicking(v)}>تعيين</button>
                <button className="btn sm danger-soft" onClick={async () => {
                  const reason = await askInput('رفض طلب الكادر', 'السبب')
                  if (reason) run(post('/projects/visits/' + v.id + '/decide', { approve: false, reason }), 'انرفض')
                }}>✕ رفض</button>
              </div>}</td>
            </tr>
          ))}</tbody>
        </table>
      )}
      {picking && <Pick v={picking} onClose={() => setPicking(null)} onSave={(crew) => run(post('/projects/visits/' + picking.id + '/decide', { approve: true, crew }), 'انوافق وتبلّغ الكادر', () => setPicking(null))} />}
    </>
  )
}

function Pick({ v, onClose, onSave }: { v: Visit; onClose: () => void; onSave: (crew: string[]) => void }) {
  const o = useLoad(() => api<{ list: CrewOption[] }>('/projects/visits/' + v.id + '/crew-options'), [v.id])
  const [sel, setSel] = useState<string[]>([])
  return (
    <Modal title={'كادر ' + v.project + ' — ' + fmtDate(v.day) + ' ' + v.start} onClose={onClose}>
      <ErrorBox error={o.error} />
      {!o.data ? <Loading /> : (
        <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave(sel) }}>
          {v.suggested?.length ? <div className="hint">المقترحين: {v.suggested.join('، ')}</div> : null}
          {o.data.list.map((c) => (
            <label key={c.id} className="row">
              <input type="checkbox" checked={sel.includes(c.id)} disabled={!!c.busy || c.onLeave} onChange={(e) => setSel(e.target.checked ? [...sel, c.id] : sel.filter((x) => x !== c.id))} />
              {c.name} {c.busy && <span className="badge warn">{c.busy}</span>} {c.onLeave && <span className="badge">إجازة</span>}
            </label>
          ))}
          <div className="actions"><button className="btn primary" disabled={sel.length === 0}>موافقة وتعيين</button></div>
        </form>
      )}
    </Modal>
  )
}
