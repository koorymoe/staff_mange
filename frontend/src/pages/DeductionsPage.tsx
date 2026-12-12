import { useEffect, useMemo, useState } from 'react'
import Modal from '../ui/Modal'
import { askConfirm, askInput } from '../ui/dialogs'
import { notify } from '../ui/notify'
import { useSession, isAdminOrOwner } from '../session'
import { matches } from '../utils/search'
import {
  deductionsApi, fmtIQD, DEDUCTION_APPROVER_LABELS, DEDUCTION_STATUS_LABELS,
  type Deduction, type DeductionEvidence, type DeductionRule, type DeductionRuleInput,
  type DeductionSettings, type DeductionSheetRow, type DeductionStatus, type TriggerInfo,
} from '../deductions'

// ═══ 📏 قواعد الخصم المرتّب (دازاي 12-12: «ابنيها، والقواعد مطفية لحد ما أفعّلها») ═══
// المالك يكتب القواعد ويفعّلها، والنظام يكشف من بياناته ويرفق الدليل، والموافق يقرر،
// والموظف يتبلّغ ويعترض خلال المدة، والمالك يحسم. لا شيء يُحذف.

type Tab = 'list' | 'rules' | 'sheet' | 'settings'
const inp = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500'
const thisMonth = () => {
  const d = new Date(new Date().toLocaleString('en-US', { timeZone: 'Asia/Baghdad' }))
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}
const fmtDate = (s: string) => new Date(s).toLocaleDateString('ar-IQ', { dateStyle: 'medium' })
const tone: Record<DeductionStatus, string> = {
  pending: 'bg-amber-100 text-amber-800', notified: 'bg-sky-100 text-sky-800', objected: 'bg-violet-100 text-violet-800',
  final: 'bg-red-100 text-red-800', rejected: 'bg-slate-100 text-slate-700', cancelled: 'bg-slate-100 text-slate-700',
}
const errMsg = (e: unknown, f: string) => (e instanceof Error ? e.message : f)

export function EvidenceList({ items }: { items: DeductionEvidence[] }) {
  if (!items?.length) return null
  return (
    <ul className="mt-2 space-y-0.5 rounded-lg bg-slate-50 p-2 text-xs text-slate-700">
      {items.map((e, i) => (
        <li key={i}>• <b>{e.label}</b>{e.value && <> — {e.value}</>}{e.at && <span className="text-slate-400"> ({e.at})</span>}</li>
      ))}
    </ul>
  )
}

function ruleSummary(r: DeductionRule, triggers: TriggerInfo[]) {
  const t = triggers.find((x) => x.code === r.trigger)
  const amount = r.amountKind === 'fixed' ? fmtIQD(r.amount) : `${r.amount}٪ من الراتب`
  const th = r.threshold != null && t?.threshold ? ` · ${t.threshold}: ${r.threshold}` : ''
  return `${t?.label ?? r.trigger}${th} · ${amount} · الموافق: ${DEDUCTION_APPROVER_LABELS[r.approver]}`
}

function RuleForm({ rule, triggers, onClose, onSaved }: {
  rule: DeductionRule | null; triggers: TriggerInfo[]; onClose: () => void; onSaved: () => void
}) {
  const [f, setF] = useState<DeductionRuleInput>(() => rule
    ? { title: rule.title, trigger: rule.trigger, threshold: rule.threshold, amountKind: rule.amountKind, amount: rule.amount, approver: rule.approver, note: rule.note ?? '' }
    : { title: '', trigger: 'kpi_points', threshold: 3, amountKind: 'fixed', amount: 10000, approver: 'monitor', note: '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const t = triggers.find((x) => x.code === f.trigger)
  const set = <K extends keyof DeductionRuleInput>(k: K, v: DeductionRuleInput[K]) => setF((p) => ({ ...p, [k]: v }))
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      const body = { ...f, threshold: t?.threshold ? f.threshold : null }
      if (rule) await deductionsApi.updateRule(rule.id, body)
      else await deductionsApi.createRule(body)
      notify(rule ? 'حُفظت القاعدة' : 'أُضيفت القاعدة — وهي مطفأة حتى تفعّلها', 'success')
      onSaved()
    } catch (e) { setErr(errMsg(e, 'تعذر الحفظ')) } finally { setBusy(false) }
  }
  return (
    <Modal title={rule ? 'تعديل قاعدة خصم' : 'قاعدة خصم جديدة'} onClose={onClose} busy={busy}
      footer={<button disabled={busy} onClick={save} className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-bold text-white disabled:opacity-50">حفظ</button>}>
      <div className="space-y-3 text-sm" dir="rtl">
        <label className="block">اسم القاعدة<input className={inp} value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="مثال: تأخير متكرر بلا عذر" /></label>
        <label className="block">السبب (من بيانات النظام)
          <select className={inp} value={f.trigger} onChange={(e) => set('trigger', e.target.value as DeductionRuleInput['trigger'])}>
            {triggers.map((x) => <option key={x.code} value={x.code}>{x.label}</option>)}
          </select>
        </label>
        {t && <p className="rounded-lg bg-sky-50 p-2 text-xs text-sky-900">{t.help}</p>}
        {t?.threshold && (
          <label className="block">{t.threshold}<input type="number" min={1} className={inp} value={f.threshold ?? ''} onChange={(e) => set('threshold', e.target.value === '' ? null : Number(e.target.value))} /></label>
        )}
        <div className="grid grid-cols-2 gap-2">
          <label className="block">المقدار
            <select className={inp} value={f.amountKind} onChange={(e) => set('amountKind', e.target.value as 'fixed' | 'salary_pct')}>
              <option value="fixed">مبلغ ثابت (دينار)</option>
              <option value="salary_pct">نسبة من الراتب (٪)</option>
            </select>
          </label>
          <label className="block">{f.amountKind === 'fixed' ? 'المبلغ' : 'النسبة ٪'}<input type="number" min={0} className={inp} value={f.amount} onChange={(e) => set('amount', Number(e.target.value))} /></label>
        </div>
        <label className="block">الموافق
          <select className={inp} value={f.approver} onChange={(e) => set('approver', e.target.value as DeductionRuleInput['approver'])}>
            {(Object.keys(DEDUCTION_APPROVER_LABELS) as DeductionRuleInput['approver'][]).map((k) => <option key={k} value={k}>{DEDUCTION_APPROVER_LABELS[k]}</option>)}
          </select>
        </label>
        <label className="block">ملاحظة (اختيارية)<textarea className={inp} rows={2} value={f.note} onChange={(e) => set('note', e.target.value)} /></label>
        {err && <p className="rounded-lg bg-red-50 px-3 py-2 text-red-700">{err}</p>}
      </div>
    </Modal>
  )
}

function ManualForm({ rules, onClose, onSaved }: { rules: DeductionRule[]; onClose: () => void; onSaved: () => void }) {
  const [people, setPeople] = useState<{ id: string; name: string }[]>([])
  const [q, setQ] = useState('')
  const [ruleId, setRuleId] = useState(rules[0]?.id ?? '')
  const [employeeId, setEmployeeId] = useState('')
  const [reason, setReason] = useState('')
  const [ev, setEv] = useState<DeductionEvidence[]>([{ label: '', value: '' }])
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    deductionsApi.people().then((r) => { if (alive) setPeople(r) }).catch(() => {})
    return () => { alive = false }
  }, [])
  const shown = useMemo(() => people.filter((p) => !q.trim() || matches([p.name], q)).slice(0, 50), [people, q])
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await deductionsApi.createManual({ ruleId, employeeId, reason, evidence: ev.filter((x) => x.label.trim()) })
      notify('سُجّل الخصم وينتظر الموافقة', 'success'); onSaved()
    } catch (e) { setErr(errMsg(e, 'تعذر التسجيل')) } finally { setBusy(false) }
  }
  return (
    <Modal title="خصم يدوي بدليل" onClose={onClose} busy={busy}
      footer={<button disabled={busy || !employeeId || !ruleId} onClick={save} className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-bold text-white disabled:opacity-50">تسجيل</button>}>
      <div className="space-y-3 text-sm" dir="rtl">
        <label className="block">القاعدة
          <select className={inp} value={ruleId} onChange={(e) => setRuleId(e.target.value)}>
            {rules.map((r) => <option key={r.id} value={r.id}>{r.title} — {r.amountKind === 'fixed' ? fmtIQD(r.amount) : `${r.amount}٪`}</option>)}
          </select>
        </label>
        <div>
          <input className={inp} placeholder="ابحث عن الموظف…" value={q} onChange={(e) => setQ(e.target.value)} />
          <select className={`${inp} mt-1`} size={5} value={employeeId} onChange={(e) => setEmployeeId(e.target.value)}>
            {shown.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </div>
        <label className="block">السبب<textarea className={inp} rows={2} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="ماذا حدث بالضبط؟" /></label>
        <div className="space-y-1">
          <p className="font-bold">الدليل (سطر واحد على الأقل)</p>
          {ev.map((x, i) => (
            <div key={i} className="grid grid-cols-2 gap-1">
              <input className={inp} placeholder="مثال: رقم الحجز" value={x.label} onChange={(e) => setEv((p) => p.map((y, j) => (j === i ? { ...y, label: e.target.value } : y)))} />
              <input className={inp} placeholder="القيمة" value={x.value ?? ''} onChange={(e) => setEv((p) => p.map((y, j) => (j === i ? { ...y, value: e.target.value } : y)))} />
            </div>
          ))}
          <button className="text-xs text-brand-700" onClick={() => setEv((p) => [...p, { label: '', value: '' }])}>➕ سطر دليل</button>
        </div>
        {err && <p className="rounded-lg bg-red-50 px-3 py-2 text-red-700">{err}</p>}
      </div>
    </Modal>
  )
}

export default function DeductionsPage() {
  const { employee, permissions } = useSession()
  const isOwner = employee?.actualRole === 'OWNER'
  const boss = isAdminOrOwner(employee)
  const watcher = boss || employee?.role === 'MONITOR' || permissions.includes('monitoring')

  const [tab, setTab] = useState<Tab>('list')
  const [status, setStatus] = useState<'' | DeductionStatus>('pending')
  const [month, setMonth] = useState(thisMonth())
  const [rows, setRows] = useState<Deduction[]>([])
  const [rules, setRules] = useState<DeductionRule[]>([])
  const [triggers, setTriggers] = useState<TriggerInfo[]>([])
  const [settings, setSettings] = useState<DeductionSettings | null>(null)
  const [sheet, setSheet] = useState<DeductionSheetRow[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const [busy, setBusy] = useState(false)
  const [q, setQ] = useState('')
  const [editing, setEditing] = useState<DeductionRule | null | 'new'>(null)
  const [manual, setManual] = useState(false)

  useEffect(() => {
    let alive = true
    const jobs: Promise<unknown>[] = [deductionsApi.list(status, status === 'pending' ? '' : month).then((r) => { if (alive) setRows(r) })]
    if (watcher) {
      jobs.push(deductionsApi.rules().then((r) => { if (alive) setRules(r) }))
      jobs.push(deductionsApi.triggers().then((r) => { if (alive) setTriggers(r) }))
      jobs.push(deductionsApi.settings().then((r) => { if (alive) setSettings(r) }))
    }
    if (boss && tab === 'sheet') jobs.push(deductionsApi.sheet(month).then((r) => { if (alive) setSheet(r) }))
    Promise.all(jobs)
      .then(() => { if (alive) setError(null) })
      .catch((e) => { if (alive) setError(errMsg(e, 'تعذر جلب البيانات')) })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [status, month, tab, reload, watcher, boss])

  const refresh = () => { setLoading(true); setReload((n) => n + 1) }
  const go = (t: Tab) => { if (t !== tab) { setLoading(true); setTab(t) } }
  const activeManual = rules.filter((r) => r.active && r.trigger === 'manual')
  const activeCount = rules.filter((r) => r.active).length

  const act = async (fn: () => Promise<unknown>, ok: string) => {
    setBusy(true)
    try { await fn(); notify(ok, 'success'); refresh() } catch (e) { notify(errMsg(e, 'تعذر الحفظ'), 'error') } finally { setBusy(false) }
  }
  const approve = (d: Deduction) => act(() => deductionsApi.decide(d.id, true), 'تمت الموافقة وأُبلغ الموظف')
  const reject = async (d: Deduction) => {
    const n = await askInput(`سبب رفض خصم ${d.employee}`, '', { multiline: true })
    if (n === null) return
    await act(() => deductionsApi.decide(d.id, false, n), 'رُفض الخصم')
  }
  const objection = async (d: Deduction, accept: boolean) => {
    const n = await askInput(accept ? 'سبب قبول الاعتراض (يُلغى الخصم ويصل للموظف)' : 'سبب رفض الاعتراض (يصير الخصم نهائياً ويصل للموظف)', '', { multiline: true })
    if (n === null) return
    await act(() => deductionsApi.decideObjection(d.id, accept, n), accept ? 'قُبل الاعتراض وأُلغي الخصم' : 'رُفض الاعتراض')
  }
  const cancel = async (d: Deduction) => {
    const n = await askInput(`سبب إلغاء خصم ${d.employee}`, '', { multiline: true })
    if (n === null) return
    await act(() => deductionsApi.cancel(d.id, n), 'أُلغي الخصم')
  }
  const toggleRule = async (r: DeductionRule) => {
    if (!r.active) {
      const ok = await askConfirm(`تفعيل «${r.title}»؟\nيبدأ الحساب من هذه اللحظة فقط — ما قبلها لا يُحسب. وكل خصم يمر بالموافقة والاعتراض قبل أن يصير نهائياً.`, { okLabel: 'تفعيل', danger: true })
      if (!ok) return
    }
    await act(() => deductionsApi.setRuleActive(r.id, !r.active), r.active ? 'أُطفئت القاعدة' : 'فُعّلت القاعدة')
  }
  const runNow = async () => {
    setBusy(true)
    try {
      const r = await deductionsApi.run()
      notify(r.created ? `سُجّل ${r.created} خصم جديد بانتظار الموافقة` : 'لا خصومات جديدة', r.created ? 'success' : 'info')
      refresh()
    } catch (e) { notify(errMsg(e, 'تعذر الكشف'), 'error') } finally { setBusy(false) }
  }
  const saveSettings = async (s: DeductionSettings) => act(() => deductionsApi.saveSettings(s), 'حُفظت الإعدادات')

  const shown = rows.filter((d) => !q.trim() || matches([d.employee, d.reason, d.ruleTitle], q))
  const tabBtn = (t: Tab, label: string) => (
    <button key={t} onClick={() => go(t)} className={`rounded-lg px-4 py-2 text-sm font-bold ${tab === t ? 'bg-brand-600 text-white' : 'border border-slate-200 bg-white text-slate-700'}`}>{label}</button>
  )

  return (
    <div className="space-y-4" dir="rtl">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-extrabold text-slate-900">📏 قواعد الخصم</h1>
          <p className="text-sm text-slate-500">لا خصم إلا بقاعدة مكتوبة مفعّلة، وبسبب ودليل، وبموافقة، وبعد مدة اعتراض للموظف. القاعدة لا تحسب ما قبل تفعيلها.</p>
        </div>
        {watcher && (
          <div className="flex flex-wrap gap-2">
            {activeManual.length > 0 && <button disabled={busy} onClick={() => setManual(true)} className="rounded-xl border border-slate-300 bg-white px-4 py-2 text-sm font-bold text-slate-700">➕ خصم يدوي</button>}
            {activeCount > 0 && <button disabled={busy} onClick={runNow} className="rounded-xl bg-brand-600 px-4 py-2 text-sm font-bold text-white disabled:opacity-50">🔎 افحص الآن</button>}
          </div>
        )}
      </div>

      {watcher && activeCount === 0 && !loading && (
        <p className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
          كل القواعد مطفأة — النظام لا يخصم من أحد. {isOwner ? 'أضف قاعدة من تبويب «القواعد» وفعّلها حين تكون جاهزاً.' : 'يفعّلها المالك حين يقرر.'}
        </p>
      )}

      <div className="flex flex-wrap gap-2">
        {tabBtn('list', 'الخصومات')}
        {watcher && tabBtn('rules', `القواعد (${activeCount} مفعّلة من ${rules.length})`)}
        {boss && tabBtn('sheet', 'كشف الشهر')}
        {watcher && tabBtn('settings', 'السقف والاعتراض')}
      </div>

      {error && <p className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{error}</p>}
      {loading && <p className="text-sm text-slate-500">جارٍ التحميل…</p>}

      {!loading && tab === 'list' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <select className={`${inp} max-w-[14rem]`} value={status} onChange={(e) => { setLoading(true); setStatus(e.target.value as '' | DeductionStatus) }}>
              <option value="">كل الحالات</option>
              {(Object.keys(DEDUCTION_STATUS_LABELS) as DeductionStatus[]).map((s) => <option key={s} value={s}>{DEDUCTION_STATUS_LABELS[s]}</option>)}
            </select>
            {status !== 'pending' && <input type="month" className={`${inp} max-w-[11rem]`} value={month} onChange={(e) => { if (e.target.value) { setLoading(true); setMonth(e.target.value) } }} />}
            <input className={`${inp} max-w-xs`} placeholder="ابحث بالموظف أو السبب…" value={q} onChange={(e) => setQ(e.target.value)} />
          </div>
          {shown.length === 0 ? (
            <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">{status === 'pending' ? 'لا خصومات بانتظار الموافقة.' : 'لا خصومات.'}</p>
          ) : shown.map((d) => (
            <div key={d.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${tone[d.status]}`}>{DEDUCTION_STATUS_LABELS[d.status]}</span>
                    <span className="text-xs text-slate-500">{d.ruleTitle} · الموافق: {DEDUCTION_APPROVER_LABELS[d.approver]}</span>
                  </div>
                  <h3 className="mt-1 font-bold text-slate-900">{d.employee} — {fmtIQD(d.amount)}</h3>
                  <p className="text-sm text-slate-700">{d.reason}</p>
                  <EvidenceList items={d.evidence} />
                  <p className="mt-1 text-xs text-slate-500">
                    سُجّل {fmtDate(d.createdAt)}{d.createdBy ? ` بيد ${d.createdBy}` : ' من النظام'}
                    {d.decidedBy && <> · قرار {d.decidedBy}{d.decisionNote ? ` («${d.decisionNote}»)` : ''}</>}
                    {d.status === 'notified' && d.objectionUntil && <> · الاعتراض حتى {fmtDate(d.objectionUntil)}</>}
                  </p>
                  {d.objectionText && <p className="mt-1 rounded-lg bg-violet-50 p-2 text-xs text-violet-900">✋ اعتراض الموظف: {d.objectionText}{d.objectionNote ? ` — الحسم: ${d.objectionNote}` : ''}</p>}
                </div>
                <div className="flex flex-wrap gap-2">
                  {d.canDecide && <>
                    <button disabled={busy} onClick={() => approve(d)} className="rounded-lg bg-emerald-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50">✅ موافقة</button>
                    <button disabled={busy} onClick={() => reject(d)} className="rounded-lg bg-slate-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50">❌ رفض</button>
                  </>}
                  {d.canDecideObjection && <>
                    <button disabled={busy} onClick={() => objection(d, true)} className="rounded-lg bg-emerald-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50">قبول الاعتراض</button>
                    <button disabled={busy} onClick={() => objection(d, false)} className="rounded-lg bg-red-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50">رفض الاعتراض</button>
                  </>}
                  {isOwner && ['pending', 'notified', 'objected'].includes(d.status) && d.employeeId !== employee?.id && (
                    <button disabled={busy} onClick={() => cancel(d)} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm text-slate-700">إلغاء</button>
                  )}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {!loading && tab === 'rules' && watcher && (
        <div className="space-y-3">
          {isOwner && <button onClick={() => setEditing('new')} className="rounded-xl bg-brand-600 px-4 py-2 text-sm font-bold text-white">➕ قاعدة جديدة</button>}
          {rules.length === 0 ? (
            <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">لا قواعد بعد.</p>
          ) : rules.map((r) => (
            <div key={r.id} className={`rounded-xl border p-4 ${r.active ? 'border-red-200 bg-red-50/40' : 'border-slate-200 bg-white'}`}>
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 className="font-bold text-slate-900">{r.active ? '🟢' : '⚪'} {r.title}</h3>
                  <p className="text-sm text-slate-600">{ruleSummary(r, triggers)}</p>
                  <p className="text-xs text-slate-500">{r.active && r.activatedAt ? `مفعّلة منذ ${fmtDate(r.activatedAt)}` : 'مطفأة'} · {r.count} خصم مسجّل{r.note ? ` · ${r.note}` : ''}</p>
                </div>
                {isOwner && (
                  <div className="flex gap-2">
                    <button onClick={() => setEditing(r)} className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm">تعديل</button>
                    <button disabled={busy} onClick={() => toggleRule(r)} className={`rounded-lg px-3 py-1.5 text-sm font-bold text-white ${r.active ? 'bg-slate-600' : 'bg-red-600'}`}>{r.active ? 'إطفاء' : 'تفعيل'}</button>
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      {!loading && tab === 'sheet' && boss && (
        <div className="space-y-2">
          <input type="month" className={`${inp} max-w-[11rem]`} value={month} onChange={(e) => { if (e.target.value) { setLoading(true); setMonth(e.target.value) } }} />
          {sheet.length === 0 ? <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">لا خصومات هذا الشهر.</p> : (
            <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50 text-slate-600"><tr>
                  <th className="px-3 py-2 text-right">الموظف</th><th className="px-3 py-2 text-center">نهائي</th><th className="px-3 py-2 text-center">بالطريق (لم يُحسم)</th><th className="px-3 py-2 text-center">العدد</th>
                </tr></thead>
                <tbody>{sheet.map((r) => (
                  <tr key={r.employeeId} className="border-t border-slate-100">
                    <td className="px-3 py-2">{r.employee}</td><td className="px-3 py-2 text-center font-bold">{fmtIQD(r.final)}</td>
                    <td className="px-3 py-2 text-center text-slate-500">{fmtIQD(r.open)}</td><td className="px-3 py-2 text-center">{r.count}</td>
                  </tr>
                ))}</tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {!loading && tab === 'settings' && settings && (
        <SettingsForm initial={settings} editable={isOwner} busy={busy} onSave={saveSettings} />
      )}

      {editing && <RuleForm rule={editing === 'new' ? null : editing} triggers={triggers} onClose={() => setEditing(null)} onSaved={() => { setEditing(null); refresh() }} />}
      {manual && <ManualForm rules={activeManual} onClose={() => setManual(false)} onSaved={() => { setManual(false); refresh() }} />}
    </div>
  )
}

function SettingsForm({ initial, editable, busy, onSave }: { initial: DeductionSettings; editable: boolean; busy: boolean; onSave: (s: DeductionSettings) => void }) {
  const [s, setS] = useState(initial)
  return (
    <div className="max-w-md space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-sm">
      <label className="block">السقف الشهري لكل موظف (٪ من راتبه)<input type="number" disabled={!editable} className={inp} value={s.monthlyCapPct} onChange={(e) => setS({ ...s, monthlyCapPct: Number(e.target.value) })} /></label>
      <label className="block">السقف لمن ليس له راتب مسجّل (دينار)<input type="number" disabled={!editable} className={inp} value={s.monthlyCapIQD} onChange={(e) => setS({ ...s, monthlyCapIQD: Number(e.target.value) })} /></label>
      <label className="block">مدة الاعتراض (أيام — اللائحة: ٧)<input type="number" disabled={!editable} className={inp} value={s.objectionDays} onChange={(e) => setS({ ...s, objectionDays: Number(e.target.value) })} /></label>
      <p className="text-xs text-slate-500">الخصم الذي يتجاوز السقف يُنقَص إليه، وما بعد بلوغ السقف لا يُسجَّل.</p>
      {editable && <button disabled={busy} onClick={() => onSave(s)} className="rounded-lg bg-brand-600 px-4 py-2 font-bold text-white disabled:opacity-50">حفظ</button>}
    </div>
  )
}
