import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDate } from '../ui/kit'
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
      <div className="row" role="tablist" style={{ marginBottom: 8 }}>
        <button className={'btn sm' + (stalled ? ' primary' : '')} onClick={() => setStalled(true)}>الواكفة</button>
        <button className={'btn sm' + (!stalled ? ' primary' : '')} onClick={() => setStalled(false)}>كل المفتوحة</button>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو مشاريع واكفة 👌</div> : (
        <table className="table">
          <thead><tr><th>المشروع</th><th>المرحلة</th><th>صاحبه</th><th>بلا حركة</th><th>المتابعة</th><th /></tr></thead>
          <tbody>{d.data.list.map((r) => (
            <tr key={r.id}>
              <td>{r.nameAr}<div className="hint"><code>{r.code}</code> · {r.customer} · {money(r.value)}</div></td>
              <td>{r.stageAr} {r.status === 'hold' && <span className="badge warn">بانتظار الزبون</span>}</td><td>{r.owner}</td>
              <td>{r.idleDays} يوم {r.stalled && <span className="badge danger">واكف</span>}</td>
              <td>{r.deadline && <span className="badge warn">⏰ {fmtDate(r.deadline)}</span>} {r.escalations > 0 && <span className="badge">📌 {r.escalations}</span>} {r.watched && <span className="badge">👁️</span>}</td>
              <td><div className="row">
                <button className="btn sm" onClick={() => setOpen(r.id)}>فتح</button>
                {!r.deadline && <button className="btn sm" onClick={() => deadline(r)}>⏰ مهلة</button>}
                <button className="btn sm" onClick={async () => {
                  const reason = await askInput('📌 تصعيد ' + r.code + ' (لمدير الهندسية والمالك)', 'السبب')
                  if (reason) run(post('/projects/' + r.id + '/escalate', { reason }), 'انصعّد')
                }}>📌 تصعيد</button>
                <button className="btn sm ghost" onClick={() => run(post('/projects/' + r.id + '/watch', { on: !r.watched }), r.watched ? 'وقفت المتابعة' : '👁️ متابع')}>{r.watched ? 'إيقاف المتابعة' : '👁️ متابع'}</button>
              </div></td>
            </tr>
          ))}</tbody>
        </table>
      )}
      {open && <ProjectDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}
