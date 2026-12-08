import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Followup = {
  id: string; bookingId: string; bookingCode: string; customerId: string; customer: string; phone: string; vip: boolean; services: string
  leader: string | null; doneAt: string; dueAt: string; overdue: boolean; status: 'pending' | 'ok' | 'problem' | 'no_answer'; attempts: number
  assigneeId: string | null; assignee: string | null; note: string | null; complaint: string | null; complaintId: string | null; decidedAt: string | null
}
type Preventive = {
  customerId: string; code: string; name: string; phone: string; vip: boolean; lastDone: string; lastBooking: string; services: string
  months: number; complaints: number; lastComplaint: string | null; kind: 'late' | 'complaints'
}
type Opt = { id: string; label: string }

const RESULT: Record<Followup['status'], [string, string]> = {
  pending: ['بانتظار الاتصال', 'warn'], ok: ['✓ تمام', 'ok'], problem: ['⚠️ بيه مشكلة', 'danger'], no_answer: ['📵 ما رد', ''],
}
const DECIDE: [string, string, string][] = [
  ['booked', '📅 حجز صيانة', 'primary'], ['declined', '✕ ما يريد', ''], ['no_answer', '📵 ما رد', ''], ['postponed', '⏳ أجّل شهر', ''],
]

// متابعة ما بعد الحجز والصيانة الوقائية — وحدة الجودة (قواعد الزبائن ٩ + ٦.٤).
export default function Followups() {
  const [tab, setTab] = useState<'pending' | 'done' | 'preventive'>('pending')
  return (
    <>
      <PageHead title="متابعة الزبائن" sub="بعد كل حجز منجز: اتصال خلال يوم. «بيه مشكلة» تفتح شكوى عليك بنفس اللحظة. والصيانة الوقائية: زبائن فات على شغلهم ٦ أشهر أو عدهم شكاوى متكررة." />
      <div className="row" role="tablist">
        <button role="tab" aria-selected={tab === 'pending'} className={'btn' + (tab === 'pending' ? ' primary' : '')} onClick={() => setTab('pending')}>📞 بانتظار الاتصال</button>
        <button role="tab" aria-selected={tab === 'done'} className={'btn' + (tab === 'done' ? ' primary' : '')} onClick={() => setTab('done')}>المحسومة (٣٠ يوم)</button>
        <button role="tab" aria-selected={tab === 'preventive'} className={'btn' + (tab === 'preventive' ? ' primary' : '')} onClick={() => setTab('preventive')}>🔧 الصيانة الوقائية</button>
      </div>
      {tab === 'preventive' ? <PreventiveList /> : <FollowupList status={tab} />}
    </>
  )
}

function FollowupList({ status }: { status: 'pending' | 'done' }) {
  const s = useSession()
  const [mine, setMine] = useState(false)
  const list = useLoad(() => api<Followup[]>('/quality/followups?status=' + status + (mine ? '&mine=1' : '')), [status, mine])
  // تبديل المكلّف (رئيس الجودة) يحتاج قائمة الموظفين — بس للي عنده الصلاحيتين (حتى ما ينطلب راوت مرفوض)
  const canAssign = s.can('quality.reassign')
  const staff = useLoad(() => (canAssign ? api<Opt[]>('/quality/assignees') : Promise.resolve([] as Opt[])), [canAssign])
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      list.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const act = (f: Followup, result: 'ok' | 'no_answer') => run(post('/quality/followups/' + f.id + '/act', { result }), result === 'ok' ? 'انسجلت — الزبون راضي' : f.attempts + 1 >= 3 ? 'ما رد ٣ مرات — تسكّرت' : 'انسجلت المحاولة')
  const problem = async (f: Followup) => {
    const note = await askInput('الزبون عنده مشكلة — ' + f.customer, 'شنو المشكلة؟ (تصير وصف الشكوى، وتنكلّف بيها إنت)', 5)
    if (note) run(post('/quality/followups/' + f.id + '/act', { result: 'problem', note }), 'انفتحت شكوى عليك')
  }
  const assign = async (f: Followup, to: string) => {
    const reason = await askInput('تبديل المكلّف', 'السبب')
    if (reason) run(post('/quality/followups/' + f.id + '/assign', { to, reason }), 'تبدّل')
  }
  const canAct = (f: Followup) => f.status === 'pending' && s.can('quality.handle') && (!f.assigneeId || f.assigneeId === s.me.id)
  return (
    <>
      {status === 'pending' && <label className="check" style={{ marginBottom: 8 }}><input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} /><span>المكلّف بيها آني</span></label>}
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? (status === 'pending' ? <Empty icon="✅" title="ماكو اتصالات معلّقة" reason="كل حجز ينجز تطلع متابعته هنا — هسه كلها محسومة." /> : <Empty title="ماكو متابعات محسومة" reason="هنا يطلع اللي انحسم بآخر ٣٠ يوم بس." />) : (
        <div className="items">{list.data.map((f) => (
          <div key={f.id} className={'card is-' + (f.status === 'pending' ? (f.overdue ? 'danger' : 'warn') : f.status === 'problem' ? 'danger' : f.status === 'ok' ? 'ok' : 'muted')} style={{ margin: 0 }}>
            <div className="spread">
              <code>{f.bookingCode}</code>
              <span className="row" style={{ gap: 6 }}>{f.overdue && <span className="badge danger">⏰ فاتت المهلة</span>}<span className={'badge ' + RESULT[f.status][1]}>{RESULT[f.status][0]}</span></span>
            </div>
            <h3 style={{ margin: '8px 0 2px' }}>{f.vip && '👑 '}{f.customer}</h3>
            <a href={'tel:' + f.phone} dir="ltr" style={{ display: 'inline-block', fontWeight: 700 }}>📞 {f.phone}</a>
            <dl className="facts" style={{ marginTop: 8 }}>
              {f.services && <><dt>الشغل</dt><dd>{f.services}</dd></>}
              {f.leader && <><dt>الليدر</dt><dd>{f.leader}</dd></>}
              <dt>خلص</dt><dd>{fmtDateTime(f.doneAt)}</dd>
              {f.status === 'pending' && <><dt>اتصل قبل</dt><dd>{fmtDateTime(f.dueAt)}</dd></>}
              <dt>المكلّف</dt><dd>{f.assignee ?? <span className="badge warn">بلا مكلّف — أي واحد ياخذها</span>}</dd>
              {f.attempts > 0 && <><dt>محاولات</dt><dd>{f.attempts} من 3</dd></>}
              {f.note && <><dt>ملاحظة</dt><dd>{f.note}</dd></>}
              {f.complaint && <><dt>الشكوى</dt><dd><Link to={'/admin/complaints?open=' + f.complaintId}>{f.complaint}</Link></dd></>}
            </dl>
            {canAct(f) && (
              <div className="actions">
                <button className="btn primary" onClick={() => act(f, 'ok')}>✓ تمام — راضي</button>
                <button className="btn warn-soft" onClick={() => problem(f)}>⚠️ بيه مشكلة</button>
                <button className="btn" onClick={() => act(f, 'no_answer')}>📵 ما رد ({f.attempts}/3)</button>
              </div>
            )}
            {canAssign && f.status === 'pending' && staff.data && staff.data.length > 0 && (
              <select className="input" style={{ marginTop: 8 }} value="" onChange={(e) => e.target.value && assign(f, e.target.value)} aria-label="تبديل المكلّف">
                <option value="">تبديل المكلّف…</option>
                {staff.data.filter((o) => o.id !== f.assigneeId).map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
              </select>
            )}
          </div>
        ))}</div>
      )}
    </>
  )
}

function PreventiveList() {
  const s = useSession()
  const list = useLoad(() => api<Preventive[]>('/quality/preventive'), [])
  const decide = async (p: Preventive, decision: string, label: string) => {
    try {
      await post('/quality/preventive/' + p.customerId + '/decide', { decision })
      toast(label + ' — ' + p.name)
      list.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <div className="hint" style={{ marginBottom: 10 }}>كل قرار يخفي الزبون: «حجز» و«ما يريد» ٦ أشهر · «ما رد» أسبوع · «أجّل» شهر. اللي عنده حجز مفتوح ما يطلع.</div>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <Empty icon="✅" title="ماكو زبائن يحتاجون اتصال صيانة هسه" reason="الزبون يطلع هنا لما يحين موعد صيانته وما عنده حجز مفتوح." /> : (
        <div className="items">{list.data.map((p) => (
          <div key={p.customerId} className={'card is-' + (p.kind === 'complaints' ? 'danger' : 'info')} style={{ margin: 0 }}>
            <div className="spread"><code>{p.code}</code><span className={'badge ' + (p.kind === 'complaints' ? 'danger' : 'primary')}>{p.kind === 'complaints' ? 'شكاوى متكررة' : 'فات ' + p.months + ' شهر'}</span></div>
            <h3 style={{ margin: '8px 0 2px' }}>{p.vip && '👑 '}{p.name}</h3>
            <a href={'tel:' + p.phone} dir="ltr" style={{ display: 'inline-block', fontWeight: 700 }}>📞 {p.phone}</a>
            <dl className="facts" style={{ marginTop: 8 }}>
              <dt>آخر شغل</dt><dd>{fmtDate(p.lastDone)} · {p.lastBooking}</dd>
              {p.services && <><dt>الخدمة</dt><dd>{p.services}</dd></>}
              {p.complaints > 0 && <><dt>شكاوى بسنة</dt><dd>{p.complaints}{p.lastComplaint && <span className="hint"> · آخرها {fmtDate(p.lastComplaint)}</span>}</dd></>}
            </dl>
            {s.can('quality.handle') && (
              <div className="actions">{DECIDE.map(([k, l, tone]) => <button key={k} className={'btn ' + tone} onClick={() => decide(p, k, l)}>{l}</button>)}</div>
            )}
          </div>
        ))}</div>
      )}
    </>
  )
}
