import { useEffect, useState } from 'react'
import { apiRequest } from '../api'
import { useSession } from '../session'
import { notify } from '../ui/notify'
import { todayBaghdad } from '../utils/format'

// ═══ ⏳ وقت الموظفين بالشركة — دازاي 11-29 ═══
// «الموظف اجه للشركة ب 8 وورا ساعتين طلع حجز — نريد نشوف هاي الساعتين شنو سوّى بيهن».
// الوصول = أول اتصال بشبكة الشركة (أو تسجيل الحضور)، وأول شغل = طلع لحجز أو بدأ شغل داخل الشركة.

type Row = { employeeId: string; name: string; role: string; arrived: string | null; lastSeen: string | null; onNetwork: boolean; firstWork: string | null; firstWorkWhat: string | null; inHouseJobs: number; fieldJobs: number; idleMinutes: number | null }
type Net = { ips: string[]; myIp: string; onCompany: boolean }
const hm = (s: string | null) => (s ? new Date(s.endsWith('Z') || s.includes('+') ? s : s + 'Z').toLocaleTimeString('ar-IQ', { hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Baghdad' }) : '—')
const dur = (m: number) => (m >= 60 ? `${Math.floor(m / 60)} ساعة${m % 60 ? ` و${m % 60} د` : ''}` : `${m} د`)

function NetworkSetup() {
  const [n, setN] = useState<Net | null>(null)
  const [text, setText] = useState('')
  useEffect(() => { apiRequest<Net>('/company-network').then((x) => { setN(x); setText(x.ips.join('\n')) }).catch(() => {}) }, [])
  if (!n) return null
  const save = async (ips: string[]) => {
    try { const x = await apiRequest<Net>('/company-network', { method: 'PUT', body: JSON.stringify({ ips }) }); setN(x); setText(x.ips.join('\n')); notify('حُفظت شبكة الشركة ✅', 'success') }
    catch (e) { notify(e instanceof Error ? e.message : 'تعذر') }
  }
  return (
    <section className="space-y-2 rounded-2xl bg-white p-4 shadow-sm" data-testid="company-network">
      <h2 className="font-extrabold text-[#0f2040]">🏢 شبكة الشركة</h2>
      <p className="text-xs text-slate-500">الموظف الذي يفتح النظام من شبكة الشركة يُحسب «موجوداً في الشركة»، وعندما يسجّل حضوره منها يكون وقت حضوره = أول اتصال له بالشبكة اليوم.</p>
      <p className="text-sm">عنوانك الآن: <b dir="ltr">{n.myIp}</b> {n.onCompany ? <span className="rounded-full bg-emerald-100 px-2 text-xs font-bold text-emerald-800">شبكة الشركة ✅</span> : <span className="rounded-full bg-slate-100 px-2 text-xs text-slate-600">ليست شبكة الشركة</span>}</p>
      {!n.onCompany && <button type="button" onClick={() => void save([...n.ips, n.myIp])} className="rounded-lg bg-emerald-600 px-3 py-1.5 text-sm font-bold text-white">➕ هذه شبكة الشركة — أضفها (يجب أن تكون الآن في الشركة)</button>}
      <textarea value={text} onChange={(e) => setText(e.target.value)} rows={2} dir="ltr" placeholder="عنوان بكل سطر" className="w-full rounded-lg border border-slate-300 p-2 text-sm" />
      <button type="button" onClick={() => void save(text.split(/\s+/).filter(Boolean))} className="rounded-lg bg-[#0f2040] px-3 py-1.5 text-sm font-bold text-white">احفظ العناوين</button>
    </section>
  )
}

export default function CompanyTimePage() {
  const { employee } = useSession()
  const [day, setDay] = useState(todayBaghdad())
  const [d, setD] = useState<{ rows: Row[]; networkSet: boolean } | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => { apiRequest<{ rows: Row[]; networkSet: boolean }>(`/attendance/idle?date=${day}`).then(setD).catch((e: Error) => setErr(e.message)) }, [day])
  return (
    <div className="mx-auto max-w-6xl space-y-4" data-testid="company-time">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div><h1 className="text-2xl font-extrabold text-[#0f2040]">⏳ وقت الموظفين بالشركة</h1>
          <p className="text-sm text-slate-500">لكل موظف: متى وصل، ومتى بدأ أول عمل (خرج لحجز أو عمل داخل الشركة)، وكم الوقت بينهما.</p></div>
        <input type="date" value={day} onChange={(e) => e.target.value && setDay(e.target.value)} className="rounded-lg border border-slate-300 p-1.5 text-sm" dir="ltr" />
      </header>
      {employee?.actualRole === 'OWNER' && <NetworkSetup />}
      {err && <p role="alert" className="text-rose-700">{err}</p>}
      {d && !d.networkSet && <p className="rounded-xl bg-amber-50 p-3 text-sm font-bold text-amber-900">⚠️ لم تُحدَّد شبكة الشركة بعد — يُحسب الوصول الآن من تسجيل الحضور فقط. ويضيفها المالك من الأعلى وهو في الشركة.</p>}
      {d && (
        <section className="overflow-x-auto rounded-2xl bg-white p-4 shadow-sm">
          {d.rows.length === 0 ? <p className="text-sm text-slate-500">لم يصل أحد في هذا اليوم.</p> : (
            <table className="w-full min-w-[860px] text-sm">
              <thead className="bg-slate-50 text-xs text-slate-600"><tr>{['الموظف', 'وصل', 'أول شغل', 'الوقت قبل أول شغل', 'شغل داخل الشركة', 'حجوزات برّا', 'آخر مرة بالشركة'].map((h) => <th key={h} className="p-2 text-center">{h}</th>)}</tr></thead>
              <tbody className="divide-y">
                {d.rows.map((r) => {
                  const m = r.idleMinutes
                  const bad = m != null && m >= 120, warn = m != null && m >= 60
                  return (
                    <tr key={r.employeeId} className="text-center">
                      <td className="p-2 text-start font-bold">{r.name}{r.onNetwork && <small className="ms-1 text-xs font-normal text-emerald-700">📶</small>}</td>
                      <td dir="ltr">{hm(r.arrived)}</td>
                      <td>{r.firstWork ? <>{hm(r.firstWork)}<small className="block text-xs text-slate-500">{r.firstWorkWhat}</small></> : <span className="text-rose-700">لا يوجد عمل مسجّل</span>}</td>
                      <td className={bad ? 'font-extrabold text-rose-700' : warn ? 'font-bold text-amber-700' : 'text-slate-600'}>{m == null ? '—' : dur(m)}{!r.firstWork && m != null && <small className="block text-xs">(كل قعدته بلا شغل)</small>}</td>
                      <td>{r.inHouseJobs || '—'}</td><td>{r.fieldJobs || '—'}</td>
                      <td dir="ltr">{hm(r.lastSeen)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          )}
          <p className="mt-2 text-xs text-slate-400">📶 = اتصل بشبكة الشركة. أحمر = ساعتان أو أكثر قبل أول عمل، برتقالي = ساعة أو أكثر. والعمل داخل الشركة يُحسب عملاً.</p>
        </section>
      )}
    </div>
  )
}
