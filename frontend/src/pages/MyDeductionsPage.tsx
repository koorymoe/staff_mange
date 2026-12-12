import { useEffect, useState } from 'react'
import { askInput } from '../ui/dialogs'
import { notify } from '../ui/notify'
import { deductionsApi, fmtIQD, DEDUCTION_STATUS_LABELS, type Deduction } from '../deductions'
import { EvidenceList } from './DeductionsPage'

// ═══ خصوماتي (دازاي 12-12) ═══
// الموظف يرى كل خصم عليه بسببه ودليله بعد موافقة الموافق، ويعترض خلال المدة (لائحة العمل م٦/ف٤).

const fmtDate = (s: string) => new Date(s).toLocaleDateString('ar-IQ', { dateStyle: 'medium' })

export default function MyDeductionsPage() {
  const [rows, setRows] = useState<Deduction[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let alive = true
    deductionsApi.mine()
      .then((r) => { if (alive) { setRows(r); setError(null) } })
      .catch((e) => { if (alive) setError(e instanceof Error ? e.message : 'تعذر جلب خصوماتك') })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [reload])

  const object = async (d: Deduction) => {
    const t = await askInput('اكتب سبب اعتراضك بوضوح — يصل إلى المالك ليحسمه', '', { multiline: true })
    if (t === null) return
    setBusy(true)
    try { await deductionsApi.object(d.id, t); notify('وصل اعتراضك', 'success'); setLoading(true); setReload((n) => n + 1) } catch (e) { notify(e instanceof Error ? e.message : 'تعذر الإرسال', 'error') } finally { setBusy(false) }
  }

  return (
    <div className="space-y-4" dir="rtl">
      <div>
        <h1 className="text-2xl font-extrabold text-slate-900">📏 خصوماتي</h1>
        <p className="text-sm text-slate-500">كل خصم هنا له قاعدة مكتوبة وسبب ودليل ووافق عليه مسؤول. يحق لك الاعتراض خلال المدة المكتوبة تحت كل خصم.</p>
      </div>
      {error && <p className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{error}</p>}
      {loading ? <p className="text-sm text-slate-500">جارٍ التحميل…</p> : rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">لا خصومات عليك.</p>
      ) : rows.map((d) => {
        const open = d.status === 'notified' && d.objectionUntil && new Date(d.objectionUntil) > new Date()
        return (
          <div key={d.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="min-w-0">
                <span className="rounded-full bg-slate-100 px-2 py-0.5 text-xs font-bold text-slate-700">{DEDUCTION_STATUS_LABELS[d.status]}</span>
                <h3 className="mt-1 font-bold text-slate-900">{fmtIQD(d.amount)} — {d.ruleTitle}</h3>
                <p className="text-sm text-slate-700">{d.reason}</p>
                <EvidenceList items={d.evidence} />
                <p className="mt-1 text-xs text-slate-500">
                  {d.decidedAt && <>وافق عليه {d.decidedBy ?? '—'} في {fmtDate(d.decidedAt)}</>}
                  {open && d.objectionUntil && <> · يمكنك الاعتراض حتى {fmtDate(d.objectionUntil)}</>}
                </p>
                {d.objectionText && <p className="mt-1 rounded-lg bg-violet-50 p-2 text-xs text-violet-900">اعتراضك: {d.objectionText}{d.objectionNote ? ` — الحسم: ${d.objectionNote}` : ' — بانتظار الحسم'}</p>}
              </div>
              {open && <button disabled={busy} onClick={() => object(d)} className="rounded-lg bg-violet-600 px-3 py-1.5 text-sm font-bold text-white disabled:opacity-50">✋ اعتراض</button>}
            </div>
          </div>
        )
      })}
    </div>
  )
}
