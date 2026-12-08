import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { CSTATUS, EVENTS, OBJ, StatusBadge, type Complaint, type Objection } from '../ui/complaints'

type Opt = { id: string; label: string }
type Settings = { unitId: string | null; unitName: string | null; contactHours: number; resolveDays: number; vipHours: number; followupHours: number }

// الشكاوى — وحدة الجودة (قواعد الزبائن ٥–٦).
export default function Complaints() {
  const s = useSession()
  const [params, setParams] = useSearchParams()
  // من ملف الزبون (CUSTOMERS ٢.٤): ?customer=<id> — كل شكاواه (ويا المكررات المدموجة بيه)
  const [f, setF] = useState(() => ({ status: params.get('customer') ? '' : 'open', vip: false, overdue: false, mine: false, q: '', category: '', employee: '', from: '', to: '', customer: params.get('customer') ?? '' }))
  const qs = '?status=' + f.status + (f.vip ? '&vip=1' : '') + (f.overdue ? '&overdue=1' : '') + (f.mine ? '&mine=1' : '') + (f.q ? '&q=' + encodeURIComponent(f.q) : '')
    + (f.customer ? '&customer=' + encodeURIComponent(f.customer) : '') + (f.category ? '&category=' + f.category : '') + (f.employee ? '&employee=' + f.employee : '') + (f.from ? '&from=' + f.from : '') + (f.to ? '&to=' + f.to : '')
  const opts = useLoad(() => api<{ categories: { id: string; label: string }[]; employees: { id: string; label: string }[] }>('/complaints-filters'), [])
  const list = useLoad(() => api<Complaint[]>('/complaints' + qs), [qs])
  const [settings, setSettings] = useState(false)
  const open = params.get('open')
  const check = (k: 'vip' | 'overdue' | 'mine', label: string) => (
    <label className="check"><input type="checkbox" checked={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.checked })} /><span>{label}</span></label>
  )
  return (
    <>
      <PageHead title="الشكاوى" sub="التكليف تلقائي لأقل واحد حمل. المكلّف بس يعالج، ورئيس الجودة يبدّل.">
        {s.can('quality.manage_settings') && <button className="btn sm" onClick={() => setSettings(true)}>الإعدادات والمهل</button>}
      </PageHead>
      <div className="row" style={{ marginBottom: 12, flexWrap: 'wrap' }}>
        <select className="input" style={{ maxWidth: 180 }} value={f.status} onChange={(e) => setF({ ...f, status: e.target.value })}>
          <option value="open">المفتوحة</option><option value="">الكل</option>
          {Object.entries(CSTATUS).map(([k, [l]]) => <option key={k} value={k}>{l}</option>)}
        </select>
        {check('mine', 'المكلّف بيها آني')}{check('overdue', 'المتأخرة')}{check('vip', '👑 VIP')}
        <input className="input" style={{ maxWidth: 220 }} placeholder="رقم، زبون، هاتف…" value={f.q} onChange={(e) => setF({ ...f, q: e.target.value })} />
        {f.customer && <button className="btn sm" onClick={() => { setF({ ...f, customer: '' }); params.delete('customer'); setParams(params) }}>👤 زبون واحد ✕</button>}
        <select className="input" style={{ maxWidth: 180 }} aria-label="نوع المشكلة" value={f.category} onChange={(e) => setF({ ...f, category: e.target.value })}>
          <option value="">كل الأنواع</option>
          {opts.data?.categories.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
        </select>
        <select className="input" style={{ maxWidth: 180 }} aria-label="الموظف المسبّب" value={f.employee} onChange={(e) => setF({ ...f, employee: e.target.value })}>
          <option value="">كل الموظفين</option>
          {opts.data?.employees.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
        </select>
        <label className="hint" style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'nowrap' }}>من <input className="input" type="date" style={{ maxWidth: 160 }} value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} /></label>
        <label className="hint" style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'nowrap' }}>لـ <input className="input" type="date" style={{ maxWidth: 160 }} value={f.to} min={f.from || undefined} onChange={(e) => setF({ ...f, to: e.target.value })} /></label>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <Empty icon="✅" title="ماكو شكاوى" reason="ماكو شكوى تطابق الفلاتر اللي فوگ — غيّرها أو شيلها حتى تشوف الكل." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الرقم</th><th>الزبون</th><th>النوع</th><th>الحالة</th><th>المكلّف</th><th>المهلة</th><th /></tr></thead>
            <tbody>{list.data.map((c) => (
              <tr key={c.id}>
                <td><code>{c.code}</code></td><td>{c.customerName}</td><td className="hint">{c.category ?? '—'}</td>
                <td><StatusBadge c={c} /></td><td>{c.assignee ?? <span className="badge danger">بلا مكلّف</span>}</td>
                <td className="hint">{c.status === 'closed' ? '—' : fmtDateTime(c.resolveDue)}</td>
                <td><button className="btn sm" onClick={() => setParams({ open: c.id })}>فتح</button></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <Detail id={open} onClose={() => setParams({})} onChanged={list.reload} />}
      {settings && <SettingsModal onClose={() => setSettings(false)} />}
    </>
  )
}

function Detail({ id, onClose, onChanged }: { id: string; onClose: () => void; onChanged: () => void }) {
  const s = useSession()
  const d = useLoad(() => api<Complaint>('/complaints/' + id), [id])
  // L46: المسبّب من كل الموظفين، والتبديل بس للي ينقبلون (بالوحدة ويشوفون ويعالجون) — كل قائمة براوتها
  const staff = useLoad(() => (s.can('quality.handle') ? api<Opt[]>('/quality/staff') : Promise.resolve([] as Opt[])), [])
  const assignees = useLoad(() => (s.can('quality.reassign') ? api<Opt[]>('/quality/assignees') : Promise.resolve([] as Opt[])), [])
  const [emp, setEmp] = useState('')
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      onChanged()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const step = async (st: string, title: string) => {
    const note = await askInput(title, 'شنو صار (ملاحظة المعالجة)')
    if (note) run(post('/complaints/' + id + '/act', { step: st, note }), 'انسجلت')
  }
  const link = async (confirmed: boolean) => {
    const note = await askInput(confirmed ? 'تأكيد إنها بسبب الموظف' : 'ربط الموظف (دليل)', 'الدليل')
    if (note) run(post('/complaints/' + id + '/employee', { employeeId: emp || d.data?.employeeId || '', confirmed, note }), 'انربط — دليل للتقييم بس، ما يخصم شي')
  }
  const linkBooking = async () => {
    const code = await askInput('حجز المعالجة', 'رقم الحجز (لنفس الزبون) — الشكوى تصير «قيد المعالجة»', 3)
    if (code) run(post('/complaints/' + id + '/booking', { bookingCode: code }), 'انربط الحجز')
  }
  const reassign = async (to: string) => {
    const reason = await askInput('تبديل المكلّف', 'السبب')
    if (reason) run(post('/complaints/' + id + '/assign', { to, reason }), 'تبدّل')
  }
  const decide = async (o: Objection, accept: boolean) => {
    const note = await askInput((accept ? 'قبول' : 'رفض') + ' اعتراض ' + o.name, accept ? 'ليش انقبل؟ (ينشال الربط كدليل)' : 'ليش انرفض؟', 3)
    if (note) run(post('/complaints/' + id + '/objections/' + o.id, { accept, note }), accept ? 'انقبل — انشال الربط' : 'انرفض')
  }
  const c = d.data
  const mine = c && c.assigneeId === s.me.id && c.status !== 'closed'
  return (
    <Modal title={c ? c.code + ' — ' + c.customerName : 'الشكوى'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!c ? !d.error && <Loading /> : (
        <div className="stack">
          <div className="row"><StatusBadge c={c} />{c.category && <span className="badge">{c.category}</span>}{c.bookingRef && <span className="hint">حجز {c.bookingRef}</span>}{c.fixBooking && <span className="badge primary">🔧 حجز المعالجة {c.fixBooking}</span>}</div>
          <div className="card" style={{ margin: 0 }}>{c.description}</div>
          <div className="grid2 hint">
            <div>الزبون: {c.customerCode} — {c.customerName}</div>
            <div>المكلّف: {c.assignee ?? '—'}</div>
            <div>الاتصال قبل: {fmtDateTime(c.contactDue)}{c.overdueContact && ' ⏰'}</div>
            <div>الحل قبل: {fmtDateTime(c.resolveDue)}{c.overdueResolve && ' ⏰'}</div>
            <div>سجّلها: {c.createdBy} · {fmtDateTime(c.createdAt)}</div>
            <div>الموظف: {c.employee ? c.employee + (c.objections?.some((o) => o.accountId === c.employeeId && o.status === 'accepted') ? ' (انشال بالاعتراض)' : c.employeeConfirmed ? ' (مؤكّد)' : ' (غير مؤكّد)') : '—'}</div>
          </div>
          {mine && (
            <div className="row" style={{ flexWrap: 'wrap' }}>
              {c.status === 'new' && <button className="btn sm primary" onClick={() => step('contact', 'اتصلت بالزبون')}>اتصلت بالزبون</button>}
              {c.status === 'in_progress' && <button className="btn sm primary" onClick={() => step('handled', 'تمت المعالجة')}>تمت المعالجة</button>}
              {c.status === 'handled' && <button className="btn sm primary" onClick={() => step('close', 'الزبون راضي — إغلاق')}>الزبون راضي — إغلاق</button>}
              {c.status === 'handled' && <button className="btn sm" onClick={() => step('reopen', 'الزبون مو راضي')}>الزبون مو راضي</button>}
              <button className="btn sm" onClick={() => step('note', 'ملاحظة')}>ملاحظة</button>
              {!c.fixBooking && <button className="btn sm" onClick={linkBooking}>🔧 ربط حجز معالجة</button>}
              <button className="btn sm warn-soft" onClick={() => step('no_answer', 'سدّها — الزبون ما يرد')}>سدّها — ما يرد</button>
            </div>
          )}
          {mine && staff.data && (
            <div className="row">
              <select className="input" style={{ maxWidth: 220 }} value={emp || c.employeeId || ''} onChange={(e) => setEmp(e.target.value)}>
                <option value="">— الموظف المسبّب —</option>
                {staff.data.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
              </select>
              <button className="btn sm" onClick={() => link(false)}>ربط كدليل</button>
              <button className="btn sm" onClick={() => link(true)}>تأكيد إنها بسببه</button>
            </div>
          )}
          {s.can('quality.reassign') && c.status !== 'closed' && assignees.data && (
            <div className="row">
              <span className="hint">تبديل المكلّف:</span>
              <select className="input" style={{ maxWidth: 220 }} value="" onChange={(e) => e.target.value && reassign(e.target.value)}>
                <option value="">— اختار —</option>
                {assignees.data.filter((o) => o.id !== c.assigneeId).map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
              </select>
            </div>
          )}
          {c.objections?.map((o) => (
            <div key={o.id} className={'card is-' + OBJ[o.status][1]} style={{ margin: 0 }}>
              <div className="spread"><b>اعتراض {o.name}</b><span className={'badge ' + OBJ[o.status][1]}>{OBJ[o.status][0]}</span></div>
              <div style={{ whiteSpace: 'pre-wrap' }}>{o.reason}</div>
              <div className="hint">{fmtDateTime(o.createdAt)}{o.decidedBy && ' · ' + o.decidedBy + ': ' + o.note}</div>
              {o.status === 'pending' && s.can('quality.reassign') && o.accountId !== s.me.id && (
                <div className="actions"><button className="btn sm success" onClick={() => decide(o, true)}>✓ قبول (يشيل الربط)</button><button className="btn sm danger-soft" onClick={() => decide(o, false)}>✕ رفض</button></div>
              )}
            </div>
          ))}
          <strong>السجل</strong>
          <ol className="hint" style={{ margin: 0, paddingInlineStart: 18 }}>
            {c.events?.map((ev, i) => <li key={i}>{EVENTS[ev.event] ?? ev.event}{ev.actor && ' — ' + ev.actor}{ev.note && ': ' + ev.note} · {fmtDateTime(ev.at)}</li>)}
          </ol>
        </div>
      )}
    </Modal>
  )
}

function SettingsModal({ onClose }: { onClose: () => void }) {
  const st = useLoad(() => api<Settings>('/quality/settings'), [])
  const units = useLoad(() => api<Opt[]>('/quality/units'), [])
  const [f, setF] = useState<Settings | null>(null)
  const [err, setErr] = useState('')
  const v = f ?? st.data
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await put('/quality/settings', v)
      toast('انحفظت')
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  const num = (k: keyof Settings, label: string, hint?: string) => (
    <Field label={label} hint={hint}><input className="input" type="number" step="0.5" min={0.5} value={(v?.[k] as number) ?? 0} onChange={(e) => v && setF({ ...v, [k]: Number(e.target.value) })} /></Field>
  )
  return (
    <Modal title="إعدادات الجودة" onClose={onClose}>
      {!v ? <Loading /> : (
        <form className="stack" onSubmit={save}>
          <Field label="وحدة الجودة" hint="منها التكليف التلقائي — الماسكين كرسي بيها اليوم وعندهم صلاحية الشوف والمعالجة"><select className="input" value={v.unitId ?? ''} onChange={(e) => setF({ ...v, unitId: e.target.value || null })}>
            <option value="">— ما محددة —</option>
            {units.data?.map((u) => <option key={u.id} value={u.id}>{u.label}</option>)}
          </select></Field>
          <div className="grid2">
            {num('contactHours', 'الاتصال بالزبون (ساعات)')}
            {num('resolveDays', 'حل الشكوى (أيام)')}
            {num('vipHours', 'شكوى VIP (ساعات)')}
            {num('followupHours', 'متابعة ما بعد الحجز (ساعات)', 'تشتغل ويا الحجوزات')}
          </div>
          <ErrorBox error={err} />
          <div className="actions"><button className="btn primary">حفظ</button></div>
        </form>
      )}
    </Modal>
  )
}
