import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { useSession } from '../session'
import { pollVisible } from '../utils/poll'
import { SITE_ALERTS_PERM, siteAlertsApi, type SiteAlert } from '../siteAlerts'
import { announceSiteAlert, isSiteSoundMuted, setSiteSoundMuted } from '../utils/siteAlertSound'
import SiteAlertCard from './SiteAlertCard'

// ═══ 📸 التنبيه البارز والصوتي لتنبيهات الميدان (ع 12-16) ═══
// «لازم ماتركس يدز اشعارات صوتيه واشعارات بارزة بلنظام»: لصاحب صلاحية «تنبيهات الميدان» بس.
// كل نص دقيقة يسأل الخادم عن الي ما انعالج اليوم؛ الجديد يطلع ببطاقة فوگ الشاشة ويا نغمة
// وجملة ماتركس بالصوت. «طلبت الصور» يشيله عند كل أصحاب الصلاحية، و«لاحقاً» يخفيه عنده بس
// (يبقى بشاشة «📸 الكادر بالموقع»).
//
// ⚠️ المتصفح يمنع الصوت قبل أول ضغطة بالصفحة — فالتنبيه الي يوصل قبلها يطلع بطاقة بلا صوت.

const SEEN_KEY = 'siteAlertsAnnounced'
const LATER_KEY = 'siteAlertsLater'

const readSet = (k: string): Set<string> => {
  try { return new Set(JSON.parse(localStorage.getItem(k) || '[]') as string[]) } catch { return new Set() }
}
// نحتفظ بآخر ٢٠٠ بس — الأرقام القديمة ما تفيد
const writeSet = (k: string, s: Set<string>) => localStorage.setItem(k, JSON.stringify([...s].slice(-200)))

export default function SiteAlertsPopup() {
  const { permissions } = useSession()
  const enabled = permissions.includes(SITE_ALERTS_PERM)
  const [alerts, setAlerts] = useState<SiteAlert[]>([])
  const [later, setLater] = useState<Set<string>>(() => readSet(LATER_KEY))
  const [muted, setMuted] = useState(isSiteSoundMuted())
  const [reload, setReload] = useState(0)
  const interacted = useRef(false)
  // تنبيه وصل قبل أول ضغطة: صوته ينتظر أول ضغطة بدل ما يضيع
  const pendingSound = useRef<{ kind: 'ON_SITE' | 'BIG_CLIENT'; service?: string } | null>(null)

  useEffect(() => {
    const mark = () => {
      interacted.current = true
      if (pendingSound.current) { void announceSiteAlert(pendingSound.current.kind, pendingSound.current.service); pendingSound.current = null }
    }
    window.addEventListener('pointerdown', mark, { once: true })
    window.addEventListener('keydown', mark, { once: true })
    return () => {
      window.removeEventListener('pointerdown', mark)
      window.removeEventListener('keydown', mark)
    }
  }, [])

  useEffect(() => {
    if (!enabled) return
    let alive = true
    const check = async () => {
      try {
        const list = await siteAlertsApi.live()
        if (!alive) return
        setAlerts(list)
        const seen = readSet(SEEN_KEY)
        const fresh = list.filter((a) => !seen.has(a.id))
        if (fresh.length === 0) return
        fresh.forEach((a) => seen.add(a.id))
        writeSet(SEEN_KEY, seen)
        const onSite = fresh.filter((a) => a.kind === 'ON_SITE')
        const kind = onSite.length > 0 ? 'ON_SITE' : 'BIG_CLIENT'
        // الخدمة تنحچى إذا كادر واحد وصل — أكثر من واحد البطاقات تبيّن كل وحدة
        const service = onSite.length === 1 ? onSite[0].service : undefined
        if (interacted.current) void announceSiteAlert(kind, service)
        else pendingSound.current = { kind, service }
      } catch { /* الشبكة تقطع — نجرّب بالدورة الجاية */ }
    }
    const t = window.setTimeout(check, 2500)
    const stop = pollVisible(check, 30_000)
    return () => { alive = false; window.clearTimeout(t); stop() }
  }, [enabled, reload])

  if (!enabled) return null
  const visible = alerts.filter((a) => !later.has(a.id))
  if (visible.length === 0) return null
  const top = visible[0]

  const snooze = () => {
    const s = new Set(later)
    s.add(top.id)
    writeSet(LATER_KEY, s)
    setLater(s)
  }
  const toggleMute = () => { setSiteSoundMuted(!muted); setMuted(!muted) }

  return (
    <div dir="rtl" role="alert" aria-live="assertive"
      className="fixed inset-x-2 top-16 z-[60] mx-auto max-w-xl sm:inset-x-4">
      <div className="rounded-3xl bg-gradient-to-l from-amber-400 via-orange-500 to-rose-500 p-1 shadow-2xl ring-4 ring-amber-200/60 motion-safe:animate-[pulse_2s_ease-in-out_3]">
        <div className="rounded-[1.3rem] bg-white p-3">
          <div className="mb-2 flex items-center gap-2">
            <span className="text-lg font-black text-slate-800">🤖 ماتركس</span>
            <span className="text-sm text-slate-500">
              {top.kind === 'ON_SITE' ? 'كادر في الموقع الآن — اطلب صور العمل' : 'حجز جديد لجهة كبيرة'}
            </span>
            {visible.length > 1 && <span className="rounded-full bg-rose-100 px-2 py-0.5 text-xs font-bold text-rose-700">+{visible.length - 1}</span>}
            <button onClick={toggleMute} className="ms-auto rounded-lg px-2 py-1 text-lg hover:bg-slate-100" title={muted ? 'تشغيل صوت التنبيه' : 'كتم صوت التنبيه'}>
              {muted ? '🔇' : '🔊'}
            </button>
          </div>
          <SiteAlertCard a={top} compact onHandled={() => {
            // يختفي فوراً، والدورة الجاية تجيب الباقي من الخادم
            setAlerts((list) => list.filter((x) => x.id !== top.id))
            setReload((n) => n + 1)
          }} />
          <div className="mt-2 flex items-center justify-between text-sm">
            <button onClick={snooze} className="rounded-lg px-3 py-1 font-bold text-slate-500 hover:bg-slate-100">⏰ لاحقاً</button>
            <Link to="/site-photos" onClick={snooze} className="rounded-lg px-3 py-1 font-bold text-brand-700 hover:bg-brand-50">كل التنبيهات ←</Link>
          </div>
        </div>
      </div>
    </div>
  )
}
