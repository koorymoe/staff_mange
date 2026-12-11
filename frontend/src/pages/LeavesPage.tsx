import { useEffect, useState } from 'react'
import Modal from '../ui/Modal'
import { api, LEAVE_KINDS, type LeaveKind, type LeaveRequest, type LeaveStatus } from '../api'
import { askConfirm } from '../ui/dialogs'

import { notify } from '../ui/notify'
import { fmtDate } from '../utils/date'
/**
 * الإجازات.
 *
 * تبويبان: «طلباتي» لأي موظف، و«الموافقات» للي عنده صلاحية البت.
 * التوجيه يتحدد من شفت الموظف نفسه — طلبات الصباحي تروح لإداري الشفت
 * الصباحي، والمسائي لإداري المسائي. مدير النظام والمالك يوافقون على الكل.
 */

const STATUS_STYLE: Record<LeaveStatus, string> = {
  PENDING: 'bg-amber-100 text-amber-800',
  PRELIMINARY: 'bg-sky-100 text-sky-800',
  APPROVED: 'bg-emerald-100 text-emerald-800',
  REJECTED: 'bg-red-100 text-red-800',
  CANCELLED: 'bg-slate-200 text-slate-600',
}

// (دازاي 11-15) التاريخ من utils/date.ts (عربي، توقيت بغداد)
const fmt = (d: string) => fmtDate(d)
const iso = (d: Date) => d.toISOString().slice(0, 10)

// (دازاي 12-01) embedded: داخل «ملفي ← دوامي» — بلا رأس الصفحة، والطلب والمتابعة نفسهن
export default function LeavesPage({ embedded = false }: { embedded?: boolean } = {}) {
  const [tab, setTab] = useState<'mine' | 'inbox'>('mine')
  const [mine, setMine] = useState<LeaveRequest[]>([])
  const [inbox, setInbox] = useState<LeaveRequest[]>([])
  const [canApprove, setCanApprove] = useState(false)
  const [loading, setLoading] = useState(true)

  const [open, setOpen] = useState(false)
  const [start, setStart] = useState('')
  const [end, setEnd] = useState('')
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState('')
  const [noteFor, setNoteFor] = useState<string | null>(null)

  // نسأل pending-count أول — يرجع 200 للكل ويقول هل هذا الشخص مخوّل.
  // بهذا الشكل الموظف العادي ما يشوف 403 بالكونسول أصلاً.
  const load = () => {
    api.getMyLeaves().then(setMine).catch(() => setMine([]))
    api.getLeavePendingCount()
      .then(({ canApprove: ok }) => {
        setCanApprove(ok)
        if (!ok) { setInbox([]); return }
        return api.getLeaveInbox().then(setInbox)
      })
      .catch(() => setCanApprove(false))
      .finally(() => setLoading(false))
  }
  useEffect(load, [])

  // أقرب تاريخ مسموح: بعد يومين — نفس القيد الي يفرضه السيرفر.
  // يُحسب مرة وحدة عند أول رندر (مو بكل رندر) حتى ما يتغير تحت إيد المستخدم.
  const [minDate] = useState(() => iso(new Date(Date.now() + 2 * 24 * 60 * 60 * 1000)))
  // الطارئة والمرضية بلا مهلة (نفس السيرفر) — تبدي من اليوم
  const [today] = useState(() => iso(new Date()))
  const [kind, setKind] = useState<LeaveKind>('REGULAR')
  const noNotice = kind !== 'REGULAR'
  const meta = LEAVE_KINDS.find((k) => k.value === kind)

  const submit = async () => {
    if (!start) { notify('اختر تاريخ الإجازة'); return }
    setBusy(true)
    try {
      await api.createLeave({ startDate: start, endDate: end || undefined, reason: reason || null, kind })
      setOpen(false); setStart(''); setEnd(''); setReason(''); setKind('REGULAR')
      load()
      notify('رُفع طلب الإجازة — سيصلك إشعار بالقرار', 'success')
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر تقديم الطلب')
    } finally { setBusy(false) }
  }

  // الموافقة الأولية: الملاحظة اختيارية، والطلب يبقى بالصندوق بعدها
  const preliminary = async (l: LeaveRequest) => {
    if (noteFor !== l.id) { setNoteFor(l.id); setNote(''); return }
    setBusy(true)
    try {
      await api.preliminaryLeave(l.id, note || undefined)
      setNoteFor(null); setNote('')
      load()
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر إعطاء الموافقة الأولية')
    } finally { setBusy(false) }
  }

  const decide = async (l: LeaveRequest, approve: boolean) => {
    // خانة الملاحظة تنفتح بالموافقة والرفض — المدير يكتب ملاحظته
    // بالحالتين، مو بالرفض بس.
    if (noteFor !== l.id) { setNoteFor(l.id); setNote(''); return }
    setBusy(true)
    try {
      await api.decideLeave(l.id, approve, note || undefined)
      setNoteFor(null); setNote('')
      load()
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر تنفيذ القرار')
    } finally { setBusy(false) }
  }

  const cancel = async (l: LeaveRequest) => {
    if (!(await askConfirm('تسحب طلب الإجازة؟'))) return
    try { await api.cancelLeave(l.id); load() }
    catch (e) { notify(e instanceof Error ? e.message : 'خطأ') }
  }

  const ini = (n: string) => n.split(/\s+/).slice(0, 2).map((w) => w[0]).join(' ')
  const step = (title: string, name?: string | null, note?: string | null, rejected?: boolean) => (
    <div className="rounded-xl border border-slate-100 bg-slate-50/60 p-3">
      <p className="text-[11px] text-slate-500">{title}</p>
      {name ? <>
        <p className="mt-0.5 text-sm font-bold text-[#0f2040]">{name}</p>
        <span className={`mt-1 inline-block rounded-lg px-2 py-0.5 text-[11px] font-bold ${rejected ? 'bg-red-50 text-red-700' : 'bg-emerald-50 text-emerald-700'}`}>{rejected ? '✕ تم الرفض' : '✓ تمت الموافقة'}</span>
        {note && <p className="mt-1 text-[11px] text-slate-500">{note}</p>}
      </> : <p className="mt-1 text-xs text-slate-400">بالانتظار</p>}
    </div>
  )
  const card = (l: LeaveRequest, forApprover: boolean) => (
    <div key={l.id} className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
      <div className="grid gap-3 md:grid-cols-[1.2fr_1fr_1.2fr_1fr_1fr_auto] md:items-start">
        <div className="flex items-center gap-3">
          <span className="grid h-11 w-11 shrink-0 place-items-center rounded-full bg-sky-50 text-sm font-bold text-[#2c5aad]">{ini(l.employeeName)}</span>
          <div><p className="font-extrabold text-[#0f2040]">{l.employeeName}</p><p className="text-xs text-slate-500">{l.jobTitle || l.routeLabel}</p></div>
        </div>
        <div><p className="text-[11px] text-slate-500">📅 مدة الإجازة</p><p className="font-bold text-[#0f2040]">{l.days} يوم</p><p className="text-[11px] text-slate-500">{fmt(l.startDate)}{l.endDate !== l.startDate && <> ← {fmt(l.endDate)}</>}</p></div>
        <div><p className="text-[11px] text-slate-500">📝 سبب الإجازة</p><p className="text-sm text-slate-700">{l.reason || '—'}</p></div>
        {step('الموافقة الأولى', l.preliminaryByName, l.preliminaryNote)}
        {step('الموافقة الثانية', l.decidedByName, l.decisionNote, l.status === 'REJECTED')}
        <div className="flex flex-col items-end gap-1">
          <span className={`rounded-full px-3 py-1 text-xs font-bold ${STATUS_STYLE[l.status]}`}>{l.statusLabel}</span>
        </div>
      </div>
      {forApprover && (l.status === 'PENDING' || l.status === 'PRELIMINARY') && (
        <div className="mt-3">
          {l.status === 'PRELIMINARY' && (
            <p className="mb-2 rounded-lg bg-sky-50 px-3 py-2 text-xs font-medium text-sky-800">
              ⏳ حصل هذا الطلب على موافقة أولية، وهو بانتظار قرارك النهائي، وسيبقى
              ظاهراً هنا حتى تبتّ فيه.
            </p>
          )}
          {noteFor === l.id && (
            <input
              value={note} onChange={(e) => setNote(e.target.value)} placeholder="ملاحظة (اختيارية) — تروح للموظف مع القرار"
              className="mb-2 w-full rounded-lg border border-gray-300 px-3 py-2 text-right text-sm outline-none focus:border-brand-500"
            />
          )}
          <div className="flex flex-wrap gap-2">
            {l.status === 'PENDING' && (
              <button disabled={busy} onClick={() => preliminary(l)}
                className="rounded-lg bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-700 disabled:opacity-50">
                {noteFor === l.id ? 'تأكيد الموافقة الأولية' : '🔎 موافقة أولية'}
              </button>
            )}
            <button disabled={busy} onClick={() => decide(l, true)}
              className="rounded-lg bg-emerald-700 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-800 disabled:opacity-50">
              {noteFor === l.id ? 'تأكيد الموافقة النهائية' : '✔ موافقة نهائية'}
            </button>
            <button disabled={busy} onClick={() => decide(l, false)}
              className="rounded-lg bg-red-600 px-4 py-2 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-50">
              {noteFor === l.id ? 'تأكيد الرفض' : '✕ رفض'}
            </button>
            {noteFor === l.id && (
              <button disabled={busy} onClick={() => { setNoteFor(null); setNote('') }}
                className="rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-600">إلغاء</button>
            )}
          </div>
        </div>
      )}
      {!forApprover && l.status === 'PENDING' && (
        <button onClick={() => cancel(l)}
          className="mt-3 rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-50">
          سحب الطلب
        </button>
      )}
    </div>
  )

  if (loading) return <div dir="rtl" className="p-8 text-center text-slate-500">جاري التحميل…</div>

  // المفتوح = جديد + موافقة أولية. الموافقة الأولية تبقى بالعد حتى
  // ما ينتسى الطلب بنص الطريق.
  const pending = inbox.filter((l) => l.status === 'PENDING' || l.status === 'PRELIMINARY')
  const list = tab === 'mine' ? mine : inbox

  return (
    <div dir="rtl" className="space-y-6">
      {!embedded && <div className="flex items-center justify-between overflow-hidden rounded-2xl border border-sky-100 bg-gradient-to-l from-sky-50 to-white p-6 shadow-sm">
        <div>
          <h1 className="text-2xl font-black text-[#0f2040]">🏖️ الإجازات</h1>
          <p className="mt-1 text-sm text-slate-500">يُقدَّم طلب الإجازة قبل يومين على الأقل، ويذهب إلى إداري مناوبتك — ويصلك إشعار بالقرار.</p>
        </div>
        <span className="hidden text-6xl sm:block">🌴</span>
      </div>}
      {(() => {
        const all = canApprove ? [...new Map([...inbox, ...mine].map((l) => [l.id, l])).values()] : mine
        const c = (f: (l: LeaveRequest) => boolean) => all.filter(f).length
        const items = [
          { t: 'إجمالي الطلبات', v: all.length, i: '📄', tone: 'border-sky-100 bg-sky-50/50 text-sky-800' },
          { t: 'المقبولة', v: c((l) => l.status === 'APPROVED'), i: '✅', tone: 'border-emerald-100 bg-emerald-50/50 text-emerald-700' },
          { t: 'بانتظار الموافقة', v: c((l) => l.status === 'PENDING' || l.status === 'PRELIMINARY'), i: '⏳', tone: 'border-amber-100 bg-amber-50/50 text-amber-700' },
          { t: 'المرفوضة', v: c((l) => l.status === 'REJECTED'), i: '⛔', tone: 'border-rose-100 bg-rose-50/50 text-rose-700' },
        ]
        return (
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            {items.map((x) => (
              <div key={x.t} className={`flex items-center justify-between rounded-2xl border p-4 shadow-sm ${x.tone}`}>
                <div><p className="text-sm font-extrabold">{x.t}</p><p className="mt-1 text-2xl font-black text-[#0f2040] tabular-nums">{x.v}</p><p className="text-[11px] text-slate-500">طلب</p></div>
                <span className="grid h-12 w-12 place-items-center rounded-2xl bg-white/80 text-2xl shadow-sm">{x.i}</span>
              </div>
            ))}
          </div>
        )
      })()}

      <div className="flex flex-wrap items-center gap-2">
        <button onClick={() => setTab('mine')}
          className={`rounded-xl px-5 py-2.5 text-sm font-bold ${tab === 'mine' ? 'text-white' : 'bg-white text-slate-600'}`}
          style={tab === 'mine' ? { backgroundColor: '#1a3a5c' } : undefined}>طلباتي ({mine.length})</button>
        {canApprove && (
          <button onClick={() => setTab('inbox')}
            className={`rounded-xl px-5 py-2.5 text-sm font-bold ${tab === 'inbox' ? 'text-white' : 'bg-white text-slate-600'}`}
            style={tab === 'inbox' ? { backgroundColor: '#1a3a5c' } : undefined}>
            الموافقات {pending.length > 0 && <span className="mr-1 rounded-full bg-red-600 px-2 py-0.5 text-xs text-white">{pending.length}</span>}
          </button>
        )}
        <button onClick={() => { setOpen(true); setStart(minDate) }}
          className="mr-auto rounded-xl bg-emerald-700 px-5 py-2.5 text-sm font-bold text-white hover:bg-emerald-800">
          ➕ طلب إجازة
        </button>
      </div>

      <div className="space-y-3">
        {list.map((l) => card(l, tab === 'inbox'))}
        {list.length === 0 && (
          <p className="rounded-2xl bg-white p-8 text-center text-slate-400 shadow-sm">
            {tab === 'mine' ? 'لم تقدّم أي طلب إجازة' : 'لا توجد طلبات تنتظر قرارك'}
          </p>
        )}
      </div>

      {open && (
        <Modal title="طلب إجازة" onClose={() => setOpen(false)} size="md" bodyClassName="p-6">
            <label className="mb-1 block text-sm font-medium text-slate-600">نوع الإجازة</label>
            <select value={kind} onChange={(e) => {
              const k = e.target.value as LeaveKind
              setKind(k)
              if (k === 'REGULAR' && start && start < minDate) setStart(minDate)
              if (k !== 'REGULAR' && start === minDate) setStart(today)
            }} className="w-full rounded-lg border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500">
              {LEAVE_KINDS.map((k) => <option key={k.value} value={k.value}>{k.label}</option>)}
            </select>
            <p className="mt-2 rounded-lg bg-slate-50 p-3 text-xs text-slate-600">
              {meta?.note ?? 'الإجازة تُطلب قبل يومين على الأقل من تاريخها.'}
            </p>

            <label className="mt-4 mb-1 block text-sm font-medium text-slate-600">من تاريخ *</label>
            <input type="date" min={noNotice ? today : minDate} value={start} onChange={(e) => setStart(e.target.value)}
              className="w-full rounded-lg border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500" />

            <label className="mt-3 mb-1 block text-sm font-medium text-slate-600">إلى تاريخ (اتركه فارغاً إذا كانت يوماً واحداً)</label>
            <input type="date" min={start || (noNotice ? today : minDate)} value={end} onChange={(e) => setEnd(e.target.value)}
              className="w-full rounded-lg border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500" />

            <label className="mt-3 mb-1 block text-sm font-medium text-slate-600">السبب</label>
            <textarea value={reason} onChange={(e) => setReason(e.target.value)} rows={3}
              className="w-full rounded-lg border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500" />

            <div className="mt-4 flex gap-3">
              <button disabled={busy} onClick={submit}
                className="flex-1 rounded-lg px-4 py-3 font-medium text-white disabled:opacity-50" style={{ backgroundColor: '#1a3a5c' }}>
                {busy ? 'جاري الإرسال...' : 'قدّم الطلب'}
              </button>
              <button onClick={() => setOpen(false)} className="rounded-lg border border-slate-300 px-4 py-3 font-medium text-slate-700">إلغاء</button>
            </div>
</Modal>
      )}
    </div>
  )
}
