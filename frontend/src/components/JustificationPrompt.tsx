import Modal from '../ui/Modal'
import { useEffect, useState } from 'react'
import { api, isStealthSession, loginSessionKey, type Justification } from '../api'
import { useSession } from '../session'
import { pollVisible } from '../utils/poll'
import { swallow } from '../utils/swallow'

// ═══ «المراقب يطلب تبرير» — (ع) 10-13 ═══
// يطلع للموظف نفسه أول ما يفتح النظام: يقرا شنو المطلوب ويكتب عذره، والرد
// يرجع للمراقب. وبعد ما يحكم، النتيجة توصله كإشعار.
export default function JustificationPrompt() {
  const { employee } = useSession()
  const [pending, setPending] = useState<Justification[]>([])
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  // (ع) 10-23: «بعدين» تخفي كل الطلبات لحد تسجيل الدخول الجاي — چانت تأجّل
  // طلب واحد، فالي عنده ٥ يسد الأول ويطلعله الثاني بنفس اللحظة.
  const laterKey = 'justificationLater'
  const [later, setLater] = useState(() => {
    try { return localStorage.getItem(laterKey) === loginSessionKey() && loginSessionKey() !== '' } catch { return false }
  })
  const postpone = () => {
    try { localStorage.setItem(laterKey, loginSessionKey()) } catch { /* بلا تخزين: تنخفي لحد التحديث بس */ }
    setLater(true)
  }
  const [err, setErr] = useState('')

  useEffect(() => {
    // 🕶️ المالك بالدخول المتخفي ما تطلعله تبريرات الموظف
    if (!employee || isStealthSession()) return
    let alive = true
    const load = () => api.getMyJustifications().then((r) => { if (alive) setPending(r.filter((j) => !j.answeredAt)) }).catch(swallow)
    load()
    const stop = pollVisible(load, 60_000)
    return () => { alive = false; stop() }
  }, [employee])

  const cur = later || isStealthSession() ? undefined : pending[0]
  if (!cur) return null
  const send = async () => {
    setBusy(true); setErr('')
    try { await api.answerJustification(cur.id, text); setText(''); setPending((p) => p.filter((j) => j.id !== cur.id)) }
    catch (e) { setErr(e instanceof Error ? e.message : 'تعذّر الإرسال') }
    finally { setBusy(false) }
  }
  return (
    <Modal title="📝 المراقب يطلب تبرير" onClose={postpone} size="md" busy={busy} closeOnBackdrop={false} layer="z-[70]">
        <p className="mt-1 text-[11px] text-slate-500">من {cur.monitorName || 'المراقب'} · {new Date(cur.createdAt).toLocaleString('ar-IQ', { timeZone: 'Asia/Baghdad' })}{pending.length > 1 ? ` · لديك ${pending.length} طلبات` : ''}</p>
        <p className="mt-3 rounded-xl bg-amber-50 px-3 py-2 text-sm text-amber-900">{cur.question}</p>
        <textarea value={text} onChange={(e) => setText(e.target.value)} rows={4} placeholder="اكتب عذرك أو ما حدث بالتحديد…"
          className="mt-3 w-full rounded-xl border border-slate-300 p-3 text-sm outline-none focus:border-brand-500" />
        {err && <p className="mt-1 text-xs text-red-600">{err}</p>}
        <div className="mt-3 flex gap-2">
          <button disabled={busy || text.trim().length < 3} onClick={() => void send()} className="flex-1 rounded-xl bg-[#0f2040] py-2.5 text-sm font-bold text-white disabled:opacity-40">إرسال التبرير للمراقب</button>
          <button onClick={postpone} className="rounded-xl border border-slate-300 px-4 text-sm text-slate-600">لاحقاً</button>
        </div>
        <p className="mt-2 text-[10px] text-slate-400">هذا توثيق ومتابعة — لا توجد غرامة.</p>
    </Modal>
  )
}
