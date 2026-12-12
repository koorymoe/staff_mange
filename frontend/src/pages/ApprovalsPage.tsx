import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { askInput } from '../ui/dialogs'
import { notify } from '../ui/notify'
import { useSession, isAdminOrOwner } from '../session'
import { matches } from '../utils/search'
import {
  approvalsApi, APPROVAL_EVENT_LABELS, APPROVAL_STATUS_LABELS,
  type ApprovalDecision, type ApprovalRequest, type ApprovalStatus,
} from '../approvals'

// ═══ ✅ موافقاتي — محرّك الموافقات العام (المرحلة ٧ب — 12-12، على طريقة workflow في البناء الجديد) ═══
// كل طلب يمشي بسلسلة الهيكل: رئيس الوحدة ← مدير الإدارة ← الإدارة الأعلى ← المالك.
// صاحب الكرسي يوافق أو يرفض بسبب أو يرفع للأعلى، وصاحب الطلب يسحبه ما دام مفتوحاً.
// لا يُربط بالمحرّك أي طلب موجود حتى يقرر المالك (قرار 12-12).

type Tab = 'tasks' | 'mine' | 'all'

const inp = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500'
const statusTone: Record<ApprovalStatus, string> = {
  pending: 'bg-amber-100 text-amber-800',
  approved: 'bg-emerald-100 text-emerald-800',
  rejected: 'bg-red-100 text-red-800',
  withdrawn: 'bg-slate-100 text-slate-700',
}
const fmtAt = (s: string) => new Date(s).toLocaleString('ar-IQ', { dateStyle: 'medium', timeStyle: 'short' })
const fmtAmount = (r: ApprovalRequest) => r.amount == null ? null : `${r.amount.toLocaleString('en-US')} ${r.amountLabel || ''}`.trim()

function RequestCard({ r, mode, busy, onDecide, onWithdraw }: {
  r: ApprovalRequest
  mode: Tab
  busy: boolean
  onDecide: (r: ApprovalRequest, d: ApprovalDecision) => void
  onWithdraw: (r: ApprovalRequest) => void
}) {
  const [open, setOpen] = useState(false)
  const amount = fmtAmount(r)
  return (
    <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${statusTone[r.status]}`}>{APPROVAL_STATUS_LABELS[r.status]}</span>
            <span className="rounded-full bg-sky-50 px-2 py-0.5 text-xs text-sky-800">{r.flowLabel}</span>
          </div>
          <h3 className="mt-1 font-bold text-slate-900">
            {r.link ? <Link to={r.link} className="hover:underline">{r.title}</Link> : r.title}
          </h3>
          <p className="text-xs text-slate-500">
            {mode !== 'mine' && <>من {r.requester} · </>}{fmtAt(r.createdAt)}
            {amount && <> · المبلغ {amount}</>}
            {r.status === 'pending' && <> · الآن عند <b className="text-slate-700">{r.chair}</b></>}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {mode === 'tasks' && r.status === 'pending' && (
            <>
              <button disabled={busy} className="rounded-lg bg-emerald-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50" onClick={() => onDecide(r, 'approve')}>✅ موافقة</button>
              <button disabled={busy} className="rounded-lg bg-red-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50" onClick={() => onDecide(r, 'reject')}>❌ رفض</button>
              {r.chair !== 'المالك' && (
                <button disabled={busy} className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-bold text-slate-700 disabled:opacity-50" onClick={() => onDecide(r, 'raise')}>⬆️ رفع للأعلى</button>
              )}
            </>
          )}
          {mode === 'mine' && r.status === 'pending' && (
            <button disabled={busy} className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-bold text-slate-700 disabled:opacity-50" onClick={() => onWithdraw(r)}>↩️ سحب الطلب</button>
          )}
          <button className="rounded-lg px-2 py-1.5 text-sm text-brand-700 hover:underline" onClick={() => setOpen((v) => !v)}>
            {open ? 'إخفاء المسار' : `المسار (${r.steps.length})`}
          </button>
        </div>
      </div>
      {open && (
        <ol className="mt-3 space-y-1 border-r-2 border-slate-200 pr-3 text-sm">
          {r.steps.map((s, i) => (
            <li key={i} className="text-slate-700">
              <span className="font-bold">{APPROVAL_EVENT_LABELS[s.event]}</span>
              {s.event !== 'opened' && <> {s.event === 'assigned' || s.event === 'skipped' ? '' : 'عند '}{s.chair}</>}
              {s.actor && <> — {s.actor}</>}
              {s.note && <span className="text-slate-500"> («{s.note}»)</span>}
              <span className="mr-2 text-xs text-slate-400">{fmtAt(s.at)}</span>
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}

export default function ApprovalsPage() {
  const { employee } = useSession()
  const boss = isAdminOrOwner(employee)
  const [tab, setTab] = useState<Tab>('tasks')
  const [statusFilter, setStatusFilter] = useState<'' | ApprovalStatus>('pending')
  const [rows, setRows] = useState<ApprovalRequest[]>([])
  const [counts, setCounts] = useState<{ tasks: number; mine: number }>({ tasks: 0, mine: 0 })
  const [flows, setFlows] = useState<{ code: string; label: string }[] | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const [busy, setBusy] = useState(false)
  const [q, setQ] = useState('')

  useEffect(() => {
    let alive = true
    const load = tab === 'tasks' ? approvalsApi.tasks() : tab === 'mine' ? approvalsApi.mine() : approvalsApi.all(statusFilter)
    Promise.all([load, approvalsApi.tasks(), approvalsApi.mine(), approvalsApi.flows()])
      .then(([r, t, m, f]) => {
        if (!alive) return
        setRows(r)
        setCounts({ tasks: t.length, mine: m.filter((x) => x.status === 'pending').length })
        setFlows(f)
        setError(null)
      })
      .catch((e) => { if (alive) setError(e instanceof Error ? e.message : 'تعذر جلب الطلبات') })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [tab, statusFilter, reload])

  const refresh = () => { setLoading(true); setReload((n) => n + 1) }
  const switchTab = (t: Tab) => { if (t !== tab) { setLoading(true); setTab(t) } }

  const decide = async (r: ApprovalRequest, d: ApprovalDecision) => {
    let note = ''
    if (d === 'reject') {
      const v = await askInput(`سبب رفض «${r.title}» (يصل إلى صاحب الطلب)`, '', { multiline: true })
      if (v === null) return
      if (v.trim().length < 3) return notify('اكتب سبب الرفض', 'error')
      note = v.trim()
    } else if (d === 'raise') {
      const v = await askInput('ملاحظة للمستوى الأعلى (اختيارية)', '', { multiline: true })
      if (v === null) return
      note = v.trim()
    }
    setBusy(true)
    try {
      await approvalsApi.decide(r.id, d, note)
      notify(d === 'approve' ? 'تمت الموافقة' : d === 'reject' ? 'رُفض الطلب' : 'رُفع الطلب للمستوى الأعلى', 'success')
      refresh()
    } catch (e) { notify(e instanceof Error ? e.message : 'تعذر حفظ القرار', 'error') } finally { setBusy(false) }
  }
  const withdraw = async (r: ApprovalRequest) => {
    const v = await askInput(`سحب «${r.title}» — اكتب السبب (اختياري)`, '', { multiline: true })
    if (v === null) return
    setBusy(true)
    try { await approvalsApi.withdraw(r.id, v.trim()); notify('سُحب الطلب', 'success'); refresh() } catch (e) { notify(e instanceof Error ? e.message : 'تعذر السحب', 'error') } finally { setBusy(false) }
  }

  const shown = rows.filter((r) => !q.trim() || matches([r.title, r.requester, r.flowLabel], q))
  const tabBtn = (t: Tab, label: string) => (
    <button key={t} onClick={() => switchTab(t)}
      className={`rounded-lg px-4 py-2 text-sm font-bold ${tab === t ? 'bg-brand-600 text-white' : 'bg-white text-slate-700 border border-slate-200'}`}>{label}</button>
  )

  return (
    <div className="space-y-4" dir="rtl">
      <div>
        <h1 className="text-2xl font-extrabold text-slate-900">✅ موافقاتي</h1>
        <p className="text-sm text-slate-500">
          كل طلب يمرّ بسلسلة الهيكل: رئيس الوحدة ثم مدير الإدارة ثم الإدارة الأعلى ثم المالك. الكرسي الشاغر يُعبَر ويُسجَّل السبب، ولا يقرر أحد على طلبه.
        </p>
      </div>

      {flows && flows.length === 0 && (
        <p className="rounded-xl border border-sky-200 bg-sky-50 px-4 py-3 text-sm text-sky-900">
          المحرّك جاهز، ولم يُربط به أي نوع من الطلبات بعد. ستظهر الطلبات هنا حين يقرر المالك أول نوع يمرّ عبره.
        </p>
      )}

      <div className="flex flex-wrap gap-2">
        {tabBtn('tasks', `بانتظار قراري${counts.tasks ? ` (${counts.tasks})` : ''}`)}
        {tabBtn('mine', `طلباتي${counts.mine ? ` (${counts.mine} مفتوح)` : ''}`)}
        {boss && tabBtn('all', 'كل الطلبات')}
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <input className={`${inp} max-w-xs`} placeholder="ابحث بالعنوان أو صاحب الطلب…" value={q} onChange={(e) => setQ(e.target.value)} />
        {tab === 'all' && (
          <select className={`${inp} max-w-[12rem]`} value={statusFilter} onChange={(e) => { setLoading(true); setStatusFilter(e.target.value as '' | ApprovalStatus) }}>
            <option value="">كل الحالات</option>
            {(Object.keys(APPROVAL_STATUS_LABELS) as ApprovalStatus[]).map((s) => <option key={s} value={s}>{APPROVAL_STATUS_LABELS[s]}</option>)}
          </select>
        )}
      </div>

      {error && <p className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{error}</p>}
      {loading && <p className="text-sm text-slate-500">جارٍ التحميل…</p>}

      {!loading && !error && (shown.length === 0 ? (
        <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">
          {tab === 'tasks' ? 'لا طلبات بانتظار قرارك.' : tab === 'mine' ? 'لم تفتح أي طلب موافقة بعد.' : 'لا طلبات.'}
        </p>
      ) : (
        <div className="space-y-3">
          {shown.map((r) => <RequestCard key={r.id} r={r} mode={tab} busy={busy} onDecide={decide} onWithdraw={withdraw} />)}
        </div>
      ))}
    </div>
  )
}
