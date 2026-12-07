import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Loading, Modal, PageHead, Tabs, fmtDate } from '../ui/kit'
import { CancelButton, RejectButton, SaveButton } from '../ui/buttons'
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
      <Tabs label="طلبات الكادر" value={which} onChange={setWhich} items={[{ key: 'pending', label: 'قيد الانتظار' }, { key: 'upcoming', label: 'الموافق عليها الجاية' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="👷" title="ماكو طلبات كادر" reason={which === 'pending' ? 'كل الطلبات انحسمت — صاحب المشروع يطلب الكادر من صفحة المشروع.' : 'ماكو زيارات موافق عليها جاية.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المشروع</th><th>الموعد</th><th>المقترحين / الكادر</th><th>طلبه</th><th /></tr></thead>
          <tbody>{d.data.list.map((v) => (
            <tr key={v.id}>
              <td><code>{v.project}</code> {v.name}{v.notes && <div className="hint">{v.notes}</div>}</td>
              <td>{fmtDate(v.day)} {v.start}<div className="hint">{v.durationMinutes} دقيقة</div></td>
              <td>{(v.crew?.length ? v.crew : v.suggested ?? []).join('، ') || '—'}</td><td>{v.requester}</td>
              <td>{v.status === 'pending' && <div className="row">
                <button className="btn sm primary" onClick={() => setPicking(v)}>👷 تعيين</button>
                <RejectButton sm onClick={async () => {
                  const reason = await askInput('رفض طلب الكادر', 'السبب')
                  if (reason) run(post('/projects/visits/' + v.id + '/decide', { approve: false, reason }), 'انرفض')
                }} />
              </div>}</td>
            </tr>
          ))}</tbody>
        </table></div>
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
              {c.name} {c.busy && <Badge tone="warn">{c.busy}</Badge>} {c.onLeave && <Badge>إجازة</Badge>}
            </label>
          ))}
          <div className="actions"><SaveButton disabled={sel.length === 0}>✓ موافقة وتعيين</SaveButton><CancelButton onClick={onClose} /></div>
        </form>
      )}
    </Modal>
  )
}
