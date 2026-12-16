import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { notify } from '../ui/notify'
import { bookingStatusLabel } from '../bookingStatus'
import BookingCodeChip from '../components/BookingCodeChip'
import SiteAlertCard from '../components/SiteAlertCard'
import { pollVisible } from '../utils/poll'
import { announceSiteAlert, isSiteSoundMuted, setSiteSoundMuted } from '../utils/siteAlertSound'
import { resetBigClientKeywords, siteAlertsApi, type BigBooking, type SiteAlert } from '../siteAlerts'

// ═══ 📸 الكادر بالموقع (ع 12-16) ═══
// «اريد صلاحيه انطيها لموظف… يبلغ الموظف المعني انو هذا الكادر حاليا طالع يشتغل… الان هوه
// بالموقع اطلب منهم صور». و«ماتركس يقيم الحجوزات… كلية او جامعه او مؤسسه او شركة او سوق…
// لازم يفرزهن النظام». لصاحب صلاحية «تنبيهات الميدان» (والمالك والمدير).
//
// ثلاث تبويبات: تنبيهات اليوم (أو أي يوم) · الحجوزات الكبيرة مفروزة · كلمات الفرز.

type Tab = 'today' | 'big' | 'words'

const todayBaghdad = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' })
const errMsg = (e: unknown, f: string) => (e instanceof Error ? e.message : f)

export default function SitePhotosPage() {
  const [params] = useSearchParams()
  const p = params.get('tab')
  const [tab, setTab] = useState<Tab>(p === 'big' || p === 'words' ? p : 'today')
  const [muted, setMuted] = useState(isSiteSoundMuted())
  return (
    <div dir="rtl" className="mx-auto max-w-5xl p-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-2xl font-black text-slate-800">📸 الكادر بالموقع</h1>
        <p className="text-sm text-slate-500">
          ينبّهك ماتركس فور وصول الكادر إلى موقع الحجز — تواصل معهم واطلب صور العمل. وتُفرز حجوزات الجهات الكبيرة تلقائياً.
        </p>
        <div className="ms-auto flex gap-2">
          <button onClick={() => void announceSiteAlert('ON_SITE')} disabled={muted}
            className="rounded-xl border border-slate-200 px-3 py-1.5 text-sm font-bold text-slate-600 hover:bg-slate-50 disabled:opacity-40"
            title="استمع إلى صوت التنبيه (ويُفعّل الصوت في المتصفح)">🔊 جرّب الصوت</button>
          <button onClick={() => { setSiteSoundMuted(!muted); setMuted(!muted) }}
            className="rounded-xl border border-slate-200 px-3 py-1.5 text-sm font-bold text-slate-600 hover:bg-slate-50">
            {muted ? '🔇 الصوت مكتوم' : '🔔 الصوت مفعّل'}
          </button>
        </div>
      </div>

      <div className="mt-4 flex gap-1 border-b border-slate-200">
        {([['today', '📍 التنبيهات'], ['big', '🏢 الحجوزات الكبيرة'], ['words', '⚙️ كلمات الفرز']] as [Tab, string][]).map(([k, l]) => (
          <button key={k} onClick={() => setTab(k)}
            className={`-mb-px rounded-t-xl border px-4 py-2 text-sm font-bold ${tab === k ? 'border-slate-200 border-b-white bg-white text-brand-700' : 'border-transparent text-slate-500 hover:text-slate-700'}`}>
            {l}
          </button>
        ))}
      </div>

      <div className="mt-4">
        {tab === 'today' && <AlertsTab />}
        {tab === 'big' && <BigTab />}
        {tab === 'words' && <WordsTab />}
      </div>
    </div>
  )
}

function AlertsTab() {
  const [day, setDay] = useState(todayBaghdad())
  const [rows, setRows] = useState<SiteAlert[] | null>(null)
  const [err, setErr] = useState('')
  const [reload, setReload] = useState(0)

  useEffect(() => {
    let alive = true
    const load = () => siteAlertsApi.list(day)
      .then((r) => { if (alive) { setRows(r); setErr('') } })
      .catch((e) => { if (alive) setErr(errMsg(e, 'تعذر جلب التنبيهات')) })
    void load()
    // اليوم يتحدّث لحاله كل دقيقة؛ الأيام الفايتة ثابتة
    const stop = day === todayBaghdad() ? pollVisible(load, 60_000) : () => {}
    return () => { alive = false; stop() }
  }, [day, reload])

  const onSite = rows?.filter((a) => a.kind === 'ON_SITE') ?? []
  const big = rows?.filter((a) => a.kind === 'BIG_CLIENT') ?? []
  const waiting = onSite.filter((a) => !a.handledAt).length

  return (
    <div>
      <div className="flex flex-wrap items-center gap-3">
        <label className="text-sm text-slate-600">اليوم:
          <input type="date" value={day} max={todayBaghdad()} onChange={(e) => e.target.value && setDay(e.target.value)}
            className="ms-2 rounded-lg border border-slate-200 px-2 py-1" />
        </label>
        {rows && (
          <span className="text-sm text-slate-500">
            📍 {onSite.length} طلعة{waiting > 0 && <> · <b className="text-amber-700">{waiting} تنتظر طلب الصور</b></>} · 🏢 {big.length} حجز كبير جديد
          </span>
        )}
      </div>
      {err && <p className="mt-4 rounded-lg bg-red-50 p-3 text-red-600">{err}</p>}
      {!rows && !err && <p className="mt-4 text-slate-400">جاري التحميل…</p>}

      {rows && (
        <>
          <h2 className="mt-5 text-lg font-black text-slate-700">📍 الكادر وصل للموقع</h2>
          {onSite.length === 0
            ? <p className="mt-2 rounded-xl bg-slate-50 p-4 text-slate-500">لم يصل أي كادر إلى موقع حجز {day === todayBaghdad() ? 'حتى الآن اليوم' : 'في هذا اليوم'}.</p>
            : <div className="mt-2 grid gap-3 md:grid-cols-2">{onSite.map((a) => <SiteAlertCard key={a.id} a={a} onHandled={() => setReload((n) => n + 1)} />)}</div>}

          <h2 className="mt-6 text-lg font-black text-slate-700">🏢 حجوزات جديدة لجهات كبيرة</h2>
          {big.length === 0
            ? <p className="mt-2 rounded-xl bg-slate-50 p-4 text-slate-500">لا يوجد حجز جديد لجهة كبيرة {day === todayBaghdad() ? 'اليوم' : 'في هذا اليوم'}.</p>
            : <div className="mt-2 grid gap-3 md:grid-cols-2">{big.map((a) => <SiteAlertCard key={a.id} a={a} onHandled={() => setReload((n) => n + 1)} />)}</div>}
        </>
      )}
    </div>
  )
}

function BigTab() {
  const [scope, setScope] = useState<'active' | 'recent'>('active')
  // الجواب محفوظ ويا نطاقه: تبديل النطاق يبين «جاري التحميل» بلا ما يمسح بالـeffect
  const [loaded, setLoaded] = useState<{ scope: string; bookings: BigBooking[]; keywords: string[] } | null>(null)
  const [err, setErr] = useState('')
  const [q, setQ] = useState('')

  useEffect(() => {
    let alive = true
    siteAlertsApi.bigBookings(scope)
      .then((r) => { if (alive) { setLoaded({ scope, ...r }); setErr('') } })
      .catch((e) => { if (alive) setErr(errMsg(e, 'تعذر جلب الحجوزات')) })
    return () => { alive = false }
  }, [scope])
  const data = loaded?.scope === scope ? loaded : null

  const list = (data?.bookings ?? []).filter((b) => !q.trim() || b.customer.includes(q.trim()) || b.code.includes(q.trim()))
  const byWord = new Map<string, number>()
  for (const b of data?.bookings ?? []) byWord.set(b.keyword, (byWord.get(b.keyword) ?? 0) + 1)

  return (
    <div>
      <div className="flex flex-wrap items-center gap-2">
        {([['active', 'الجارية الآن'], ['recent', 'آخر ٩٠ يوم']] as ['active' | 'recent', string][]).map(([k, l]) => (
          <button key={k} onClick={() => setScope(k)}
            className={`rounded-xl px-3 py-1.5 text-sm font-bold ${scope === k ? 'bg-brand-600 text-white' : 'bg-slate-100 text-slate-600 hover:bg-slate-200'}`}>{l}</button>
        ))}
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="بحث بالاسم أو رقم الحجز"
          className="ms-auto w-56 rounded-xl border border-slate-200 px-3 py-1.5 text-sm" />
      </div>
      {data && (
        <div className="mt-3 flex flex-wrap gap-2 text-sm">
          {[...byWord.entries()].map(([w, n]) => (
            <span key={w} className="rounded-full bg-violet-50 px-3 py-1 font-bold text-violet-800 ring-1 ring-violet-200">🏢 {w}: {n}</span>
          ))}
          {byWord.size === 0 && <span className="text-slate-500">لا يوجد حجز كبير في هذا النطاق.</span>}
        </div>
      )}
      {err && <p className="mt-4 rounded-lg bg-red-50 p-3 text-red-600">{err}</p>}
      {!data && !err && <p className="mt-4 text-slate-400">جاري التحميل…</p>}
      {data && list.length > 0 && (
        <div className="mt-4 overflow-x-auto rounded-xl border border-slate-200 bg-white">
          <table className="w-full text-right text-sm">
            <thead className="bg-slate-50 text-slate-600">
              <tr>
                <th className="px-3 py-2">الحجز</th>
                <th className="px-3 py-2">الجهة</th>
                <th className="px-3 py-2">فُرز بكلمة</th>
                <th className="px-3 py-2">الحالة</th>
                <th className="px-3 py-2">الموعد</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {list.map((b) => (
                <tr key={b.id} className={b.onSiteToday ? 'bg-amber-50' : ''}>
                  <td className="px-3 py-2"><BookingCodeChip code={b.code} /></td>
                  <td className="px-3 py-2 font-bold text-slate-800">
                    {b.customer}
                    {b.onSiteToday && <span className="ms-2 rounded-full bg-amber-100 px-2 py-0.5 text-xs font-bold text-amber-800">📍 الكادر بالموقع اليوم</span>}
                    {b.address && <div className="text-xs font-normal text-slate-500">{b.address}</div>}
                  </td>
                  <td className="px-3 py-2"><span className="rounded-full bg-violet-100 px-2 py-0.5 text-xs font-bold text-violet-800">{b.keyword}</span></td>
                  <td className="px-3 py-2 text-slate-600">{bookingStatusLabel(b.status)}</td>
                  <td className="px-3 py-2 text-slate-500">
                    {b.scheduledAt ? new Date(b.scheduledAt).toLocaleString('ar-IQ', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Asia/Baghdad' }) : '—'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function WordsTab() {
  const [words, setWords] = useState<string[] | null>(null)
  const [saved, setSaved] = useState<string[]>([])
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  useEffect(() => {
    let alive = true
    siteAlertsApi.keywords()
      .then((r) => { if (alive) { setWords(r.keywords); setSaved(r.keywords) } })
      .catch((e) => { if (alive) setErr(errMsg(e, 'تعذر جلب الكلمات')) })
    return () => { alive = false }
  }, [])

  const add = () => {
    const w = input.trim().replace(/\s+/g, ' ')
    if (!w || !words) return
    if (!words.includes(w)) setWords([...words, w])
    setInput('')
  }
  const changed = !!words && JSON.stringify(words) !== JSON.stringify(saved)
  const save = async () => {
    if (!words) return
    setBusy(true)
    try {
      const r = await siteAlertsApi.setKeywords(words)
      setWords(r.keywords); setSaved(r.keywords)
      resetBigClientKeywords()
      notify('✅ حُفظت كلمات الفرز', 'success')
    } catch (e) { notify(errMsg(e, 'تعذر الحفظ')) } finally { setBusy(false) }
  }

  return (
    <div className="max-w-2xl">
      <p className="text-sm text-slate-600">
        الحجز الذي <b>يبدأ</b> اسم زبونه بإحدى هذه الكلمات يُعدّ جهة كبيرة (لا منزلاً ولا زبوناً عادياً): يُفرز في «🏢 الحجوزات الكبيرة»
        ويُنبَّه أصحاب الصلاحية فور تسجيله. طريقة الكتابة لا تؤثر: «جامعه» = «جامعة»، و«الجامعة» = «جامعة».
      </p>
      {err && <p className="mt-3 rounded-lg bg-red-50 p-3 text-red-600">{err}</p>}
      {words && (
        <>
          <div className="mt-4 flex flex-wrap gap-2">
            {words.map((w) => (
              <span key={w} className="inline-flex items-center gap-1 rounded-full bg-violet-100 px-3 py-1 text-sm font-bold text-violet-800">
                🏢 {w}
                <button onClick={() => setWords(words.filter((x) => x !== w))} className="rounded-full px-1 text-violet-500 hover:bg-violet-200 hover:text-violet-900" title={`إزالة «${w}»`}>×</button>
              </span>
            ))}
            {words.length === 0 && <span className="text-sm text-amber-700">⚠️ لا توجد كلمات — لن يُفرز أي حجز.</span>}
          </div>
          <div className="mt-4 flex gap-2">
            <input value={input} onChange={(e) => setInput(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') add() }}
              placeholder="كلمة جديدة (مثلاً: مستشفى، معمل، وزارة)" maxLength={40}
              className="flex-1 rounded-xl border border-slate-200 px-3 py-2" />
            <button onClick={add} className="rounded-xl bg-slate-100 px-4 py-2 font-bold text-slate-700 hover:bg-slate-200">＋ أضف</button>
          </div>
          <div className="mt-4 flex items-center gap-3">
            <button onClick={() => void save()} disabled={!changed || busy}
              className="rounded-xl bg-brand-600 px-5 py-2 font-black text-white hover:bg-brand-700 disabled:opacity-40">
              {busy ? '…' : '💾 احفظ'}
            </button>
            {changed && <span className="text-sm text-amber-700">لديك تغيير غير محفوظ</span>}
            <span className="ms-auto text-xs text-slate-400">يُطبَّق التغيير على الفرز والحجوزات الجديدة فوراً</span>
          </div>
        </>
      )}
    </div>
  )
}
