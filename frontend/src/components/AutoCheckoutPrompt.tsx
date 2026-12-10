import Modal from '../ui/Modal'
import { useEffect, useState } from 'react'
import { api } from '../api'
import { useSession, isAdminOrOwner } from '../session'
import { swallow } from '../utils/swallow'

// ═══ «شنو صار بعد ما خلص دوامك؟» — قرار (ع) 10-06 ═══
// الي انسكّر انصرافه تلقائياً، أول ما يرجع يفتح النظام ماتركس يسأله:
// خلّصت وطلعت؟ چنت تشتغل لحد ساعة كذا؟ لو رجعت تشتغل هسه؟
// «چنت أشتغل» يتأكد منها ماتركس بالدليل (حجز، فاتورة، تقرير، مهمة)،
// والي بلا دليل يروح للمراقب يقرر.

export default function AutoCheckoutPrompt() {
  const { employee } = useSession()
  const [info, setInfo] = useState<{ id: string; at: string; label: string } | null>(null)
  const [step, setStep] = useState<'ask' | 'worked' | 'done'>('ask')
  const [until, setUntil] = useState('')
  const [note, setNote] = useState('')
  const [msg, setMsg] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const exempt = isAdminOrOwner(employee)
  useEffect(() => { if (!exempt) void api.getAttendanceGate().then((g) => setInfo(g.autoClosed ?? null)).catch(swallow) }, [exempt])
  if (!info) return null

  const answer = async (kind: 'ACK' | 'WORKED' | 'BACK') => {
    setBusy(true); setErr('')
    try {
      let iso: string | undefined
      if (kind === 'WORKED') {
        const [h, m] = until.split(':').map(Number)
        const d = new Date()
        d.setHours(h, m, 0, 0)
        if (d.getTime() > Date.now()) d.setDate(d.getDate() - 1)
        iso = d.toISOString()
      }
      const r = await api.answerAutoCheckout(info.id, kind, iso, note)
      setMsg(r.message); setStep('done')
      window.dispatchEvent(new Event('matrix-refresh'))
    } catch (e) { setErr(e instanceof Error ? e.message : 'تعذر') } finally { setBusy(false) }
  }

  // (دازاي 11-15) قرار لازم يتاخذ — النافذة ما تنسد إلا بجوابه
  return (
    <Modal onClose={() => setInfo(null)} size="md" busy={busy} dismissible={false} layer="z-[85]">
        <div className="text-center text-4xl">🤖</div>
        {step === 'ask' && (
          <>
            <p className="mt-2 text-center text-lg font-extrabold text-[#0f2040]">لم تسجّل انصرافك، فسُجّل تلقائياً الساعة {info.label}</p>
            <p className="mt-1 text-center text-sm text-slate-600">ماذا حدث بعد ذلك؟</p>
            <div className="mt-4 space-y-2">
              <button type="button" disabled={busy} onClick={() => void answer('ACK')} className="w-full rounded-xl border border-slate-300 py-2.5 font-bold">✅ أنهيت عملي وغادرت — الوقت صحيح</button>
              <button type="button" disabled={busy} onClick={() => setStep('worked')} className="w-full rounded-xl border border-amber-300 bg-amber-50 py-2.5 font-bold text-amber-900">🛠️ كنت أعمل بعد ذلك</button>
              <button type="button" disabled={busy} onClick={() => void answer('BACK')} className="w-full rounded-xl bg-[#0f2040] py-2.5 font-bold text-white">🔁 عدت إلى العمل الآن — سجّل عودتي</button>
            </div>
          </>
        )}
        {step === 'worked' && (
          <div className="mt-2 space-y-2">
            <p className="text-center font-extrabold text-[#0f2040]">حتى أي ساعة كنت تعمل؟</p>
            <input type="time" value={until} onChange={(e) => setUntil(e.target.value)} className="w-full rounded-xl border border-slate-300 p-2.5 text-center text-lg" />
            <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={2} placeholder="ماذا كنت تعمل؟ (مثلاً: أكملت الحجز B12 في الموقع)" className="w-full rounded-xl border border-slate-300 p-2 text-sm" />
            <p className="text-[11px] text-slate-500">يتحقق ماتركس من النظام (حجز أنجزته، فاتورة، تقرير، مهمة). إن وجد دليلاً صحّح وقتك تلقائياً، وإن لم يجد أحال الأمر إلى المراقب ليقرر.</p>
            {err && <p className="text-sm text-red-600">{err}</p>}
            <div className="grid grid-cols-2 gap-2">
              <button type="button" onClick={() => setStep('ask')} className="rounded-xl border border-slate-300 py-2.5 font-bold">رجوع</button>
              <button type="button" disabled={busy || !until || note.trim().length < 3} onClick={() => void answer('WORKED')} className="rounded-xl bg-amber-600 py-2.5 font-bold text-white disabled:opacity-50">أرسل</button>
            </div>
          </div>
        )}
        {step === 'done' && (
          <>
            <p className="mt-2 text-center text-sm font-bold text-slate-800">{msg}</p>
            <button type="button" onClick={() => setInfo(null)} className="mt-4 w-full rounded-xl border border-slate-300 py-2.5 font-bold">حسناً</button>
          </>
        )}
        {err && step === 'ask' && <p className="mt-2 text-center text-sm text-red-600">{err}</p>}
    </Modal>
  )
}
