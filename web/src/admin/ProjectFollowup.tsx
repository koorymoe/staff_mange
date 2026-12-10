import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Loading, PageHead, Tabs, fmtDate } from '../ui/kit'
import { DetailsButton, WarnButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { ProjectDetail, money, type Project } from './Projects'

type Row = Project & { idleDays: number; stalled: boolean; deadline: string | null; watched: boolean; escalations: number }

// «متابعة المشاريع» (قواعد المشاريع ٦): الواكف (بلا حركة)، ⏰ مهلة، 📌 تصعيد، 👁️ متابع — بلا نقاط ولا غرامات.
export default function ProjectFollowup() {
  const [stalled, setStalled] = useState(true)
  const d = useLoad(() => api<{ list: Row[] }>('/projects/followup' + (stalled ? '?stalled=1' : '')), [stalled])
  const [open, setOpen] = useState<string | null>(null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const deadline = async (r: Row) => {
    const due = await askInput('⏰ مهلة لـ' + r.code, 'لحد يوم (YYYY-MM-DD)', 10)
    if (!due) return
    const note = await askInput('⏰ مهلة لـ' + r.code, 'شنو المطلوب؟')
    if (note) run(post('/projects/' + r.id + '/deadline', { due, note }), 'انحطت المهلة وتبلّغ صاحبه')
  }
  return (
    <>
      <PageHead title="متابعة المشاريع" sub="«بانتظار الزبون» ما ينحسب واكف. أي حركة (مرحلة، صورة، تقرير، دفعة، زيارة) تصفّر العداد." />
      <Tabs label="المشاريع" value={stalled ? 'stalled' : 'all'} onChange={(k) => setStalled(k === 'stalled')} items={[{ key: 'stalled', label: 'الواكفة والمتأخرة' }, { key: 'all', label: 'كل المفتوحة' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="👌" title={stalled ? 'ماكو مشاريع واكفة أو متأخرة' : 'ماكو مشاريع مفتوحة'} reason={stalled ? 'كل المشاريع بيها حركة — الواكف يطلع هنا لحاله.' : 'المشروع يطلع هنا من ينفتح.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المشروع</th><th>المرحلة</th><th>صاحبه</th><th>بالمرحلة</th><th>بلا حركة</th><th>المتابعة</th><th /></tr></thead>
          <tbody>{d.data.list.map((r) => (
            <tr key={r.id}>
              <td>{r.nameAr}<div className="hint"><code>{r.code}</code> · {r.customer} · {money(r.value)}</div></td>
              <td>{r.stageAr} {r.status === 'hold' && <Badge tone="warn">بانتظار الزبون</Badge>}</td><td>{r.owner}</td>
              <td>{r.status === 'active' ? <>{r.stageDays} / {r.stageLimit} يوم {r.overLimit && <Badge tone="danger">⏱️ متجاوز</Badge>}</> : '—'}
                {r.overLimit && <div className="hint">{r.delayReason ? 'السبب: ' + r.delayReason : '⚠️ بلا سبب مكتوب'}</div>}</td>
              <td>{r.idleDays} يوم {r.stalled && <Badge tone="danger">واكف</Badge>}</td>
              <td>{r.deadline && <Badge tone="warn">⏰ {fmtDate(r.deadline)}</Badge>} {r.escalations > 0 && <Badge>📌 {r.escalations}</Badge>} {r.watched && <Badge>👁️ متابع</Badge>}</td>
              <td><div className="row">
                <DetailsButton onClick={() => setOpen(r.id)} />
                {!r.deadline && <button className="btn soft sm" onClick={() => deadline(r)}>⏰ مهلة</button>}
                <WarnButton sm onClick={async () => {
                  const reason = await askInput('📌 تصعيد ' + r.code + ' (لمدير الهندسية والمالك)', 'السبب')
                  if (reason) run(post('/projects/' + r.id + '/escalate', { reason }), 'انصعّد')
                }}>📌 تصعيد</WarnButton>
                <button className="btn soft sm" onClick={() => run(post('/projects/' + r.id + '/watch', { on: !r.watched }), r.watched ? 'وقفت المتابعة' : '👁️ متابع')}>{r.watched ? 'إيقاف المتابعة' : '👁️ متابع'}</button>
              </div></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <ProjectDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}
