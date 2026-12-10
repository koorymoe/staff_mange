import { useEffect, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Link, useLocation } from 'react-router-dom'
import { api } from '../lib/api'
import { useSession } from '../lib/session'

// ═══ عين ماتركس — «عين المراقبة» (من القديم: MatrixEye + MatrixEyeGraphic، دازاي 12-09) ═══
//
// نفس فكرة القديم: العين تعكس شغلك بأرقام السيرفر — ما تعاقب ولا تخترع. كل جملة برقم حقيقي.
// المصدر الوحيد: «شغلي اليوم» (/me/today) — نفس البطاقات اللي بالرئيسية، بصلاحية صاحبها بس.
// - المالك: العين دايماً ظاهرة، بقزحية الشارنغان (قرار (ع) 10-13 بالقديم).
// - الموظف: تطلع لما يكون بشاشة شغله أو يضغط زر بيها، وتحچي «باقي N»، وتختفي بعد ١٢ ثانية.
// - شي متأخر (urgent) = حمرة وغاضبة، وتبقى ظاهرة بكل شاشة، والشاشة تتوهج بحافتها.
// ماكو ذكاء خارجي ولا أسماء تطلع برّا السيرفر.

type Card = { key: string; label: string; icon: string; path: string; count: number; urgent: boolean }
type Mood = 'CALM' | 'PLEASED' | 'ALERT' | 'ANGRY'
type Group = 'ADMINS' | 'MONITORS' | 'COORDINATORS' | 'FINANCE' | 'LEADERS' | 'TECHS' | 'DESIGN' | 'QUALITY' | 'IT' | 'PROJECTS' | 'GPS' | 'STAFF'

// ألوان المجموعات والمزاج — نفسها بالقديم (matrixEyeColors.ts)
const GROUP_COLOR: Record<Group, string> = {
  ADMINS: '#f5b301', MONITORS: '#a855f7', COORDINATORS: '#22d3ee', FINANCE: '#10b981', LEADERS: '#fb923c', TECHS: '#e879f9',
  DESIGN: '#f472b6', QUALITY: '#38bdf8', IT: '#3b82f6', PROJECTS: '#84cc16', GPS: '#14b8a6', STAFF: '#818cf8',
}
const MOOD_COLOR: Record<Exclude<Mood, 'CALM'>, string> = { PLEASED: '#4ade80', ALERT: '#facc15', ANGRY: '#ef4444' }
const eyeColor = (g: Group, m: Mood) => (m === 'CALM' ? GROUP_COLOR[g] : MOOD_COLOR[m])

// المجموعة من منصب الموظف (اسم المنصب أو وحدته) — لون العين وتوقيع حلقتها بس
const GROUP_WORDS: [Group, RegExp][] = [
  ['LEADERS', /ليدر|قائد/], ['TECHS', /فني|كادر/], ['FINANCE', /محاسب|حسابات|مالي/], ['COORDINATORS', /منسق|تنسيق|حجوزات/],
  ['QUALITY', /جودة|شكاو/], ['MONITORS', /مراقب|تدقيق|رقابة|مدقق/], ['DESIGN', /تصميم|مصمم/], ['IT', /تقنية|IT/],
  ['PROJECTS', /مشاريع|هندس/], ['GPS', /GPS|جي بي اس/],
]
type Pos = { positionName: string; unitName: string }
function groupOf(positions: Pos[]): Group {
  for (const p of positions) {
    if (/مدير|رئيس/.test(p.positionName)) return 'ADMINS'
    for (const [g, re] of GROUP_WORDS) if (re.test(p.positionName) || re.test(p.unitName)) return g
  }
  return 'STAFF'
}

const VISIBLE_MS = 12000
const SPEAK_MS = 7000
const onRoute = (path: string, route: string) => path === route || path.startsWith(route + '/')

function speech(list: Card[], path: string): string | null {
  const urgent = list.filter((c) => c.urgent)
  if (urgent.length) return `عندك شي متأخر: ${urgent[0].label}. خلّصه قبل غيره.`
  const here = list.find((c) => onRoute(path, c.path))
  if (here) return here.count > 0 ? `باقي ${here.count} من «${here.label}». ماتركس يتابع.` : `خلّصت «${here.label}». مسجّل.`
  const left = list.reduce((n, c) => n + c.count, 0)
  return left ? `عندك ${left} شغلة مفتوحة اليوم.` : null
}

export function MatrixEye() {
  const s = useSession()
  const { pathname } = useLocation()
  const can = s.can('profile.today')
  const [list, setList] = useState<Card[] | null>(null)
  const [group, setGroup] = useState<Group>(s.me.isOwner ? 'ADMINS' : 'STAFF')
  const [visible, setVisible] = useState(false)
  const [flash, setFlash] = useState(false)
  const [open, setOpen] = useState(false)
  const [say, setSay] = useState<string | null>(null)
  const hideT = useRef(0)
  const sayT = useRef(0)
  const box = useRef<HTMLDivElement>(null)

  // كل تنقّل يحدّث الأرقام (نفس جرس الإشعارات)
  useEffect(() => {
    if (!can) return
    let alive = true
    api<{ list: Card[] }>('/me/today').then((d) => alive && setList((d.list ?? []).filter((c) => c.key !== 'announcements')), () => {})
    return () => { alive = false }
  }, [can, pathname])
  const canPos = !s.me.isOwner && s.can('org.my_positions')
  useEffect(() => {
    if (!canPos) return
    api<Pos[]>('/me/positions').then((p) => setGroup(groupOf(p ?? [])), () => {})
  }, [canPos])

  const cards = list ?? []
  const urgent = cards.some((c) => c.urgent)
  const open$ = cards.reduce((n, c) => n + c.count, 0)
  const mood: Mood = urgent ? 'ANGRY' : open$ > 0 ? 'ALERT' : list ? 'PLEASED' : 'CALM'
  const boss = s.me.isOwner
  const color = boss ? '#b91c1c' : eyeColor(group, mood)
  const angry = mood === 'ANGRY'
  const shown = can && (visible || angry || open || boss)

  // الموظف بشاشة شغله: العين تطلع وتحچي برقمها
  const speak = (text: string | null) => {
    window.clearTimeout(sayT.current)
    setSay(text)
    if (text) sayT.current = window.setTimeout(() => setSay(null), SPEAK_MS)
  }
  const reveal = (text: string | null) => {
    setVisible(true)
    setFlash(true)
    window.setTimeout(() => setFlash(false), 1300)
    speak(text)
    window.clearTimeout(hideT.current)
    hideT.current = window.setTimeout(() => setVisible(false), VISIBLE_MS)
  }
  const reveal$ = useRef(reveal)
  useEffect(() => { reveal$.current = reveal })
  useEffect(() => {
    if (!list) return
    if (list.some((c) => onRoute(pathname, c.path)) || list.some((c) => c.urgent)) reveal$.current(speech(list, pathname))
  }, [list, pathname])
  useEffect(() => () => { window.clearTimeout(hideT.current); window.clearTimeout(sayT.current) }, [])

  // الإغلاق: Escape أو ضغطة برّا اللوحة
  useEffect(() => {
    if (!open) return
    const key = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    const out = (e: MouseEvent) => { if (box.current && !box.current.contains(e.target as Node)) setOpen(false) }
    window.addEventListener('keydown', key)
    document.addEventListener('mousedown', out)
    return () => { window.removeEventListener('keydown', key); document.removeEventListener('mousedown', out) }
  }, [open])

  if (!can) return null
  const title = angry ? 'عين ماتركس — عندك شي متأخر' : open$ ? `عين ماتركس — ${open$} شغلة مفتوحة` : 'عين ماتركس'
  return (
    <div ref={box} className={'mx-slot' + (shown ? ' is-shown' : '')}>
      {angry && createPortal(<div aria-hidden className="mx-frame is-red" style={{ ['--eye' as string]: color }} />, document.body)}
      <button type="button" className={'mx-eye' + (angry ? ' is-red' : '') + (flash ? ' is-flash' : '')} style={{ ['--eye' as string]: color }}
        onClick={() => { setOpen((o) => !o); setSay(null) }} aria-expanded={open} aria-label={title} title={title} tabIndex={shown ? 0 : -1}>
        <EyeGraphic group={group} mood={mood} sharingan={boss} flash={flash} />
        {open$ > 0 && <span className="mx-count" style={{ background: angry ? '#ef4444' : '#ca8a04' }}>{open$ > 99 ? '99+' : open$}</span>}
      </button>
      {say && !open && <div className="mx-say" role="status" style={{ ['--eye' as string]: color }}>{say}</div>}
      {open && (
        <div className="mx-panel" role="dialog" aria-label="عين ماتركس">
          <p className="mx-head" style={{ color: mood === 'PLEASED' ? 'var(--ok-ink)' : angry ? 'var(--danger-ink)' : undefined }}>
            👁️ {angry ? 'عندك شي متأخر — خلّصه أول' : open$ ? `عندك ${open$} شغلة مفتوحة اليوم` : 'ماكو عليك شي مفتوح. عافية عليك ✓'}
          </p>
          {cards.length > 0 && (
            <>
              <p className="mx-sub">شغلك اليوم</p>
              <ul className="mx-list">
                {cards.map((c) => (
                  <li key={c.key}>
                    <Link to={c.path} onClick={() => setOpen(false)}>{c.label} ←</Link>
                    <b className={c.urgent ? 'is-bad' : c.count > 0 ? 'is-warn' : 'is-ok'}>{c.urgent ? '⏰ متأخر' : c.count > 0 ? `باقي ${c.count}` : 'خالص ✓'}</b>
                  </li>
                ))}
              </ul>
            </>
          )}
          <p className="mx-foot">ماتركس يعكس أرقام النظام بس — ما يعاقب ولا يخترع.</p>
        </div>
      )}
    </div>
  )
}

// ═══ رسم العين — منقول من MatrixEyeGraphic بالقديم (الحلقة حسب المجموعة، المزاج باللون، الشارنغان للمالك) ═══
function GroupMark({ group, color }: { group: Group; color: string }) {
  const ticks = (n: number, r1: number, r2: number, w = 1) =>
    Array.from({ length: n }, (_, i) => {
      const a = (i / n) * Math.PI * 2
      return <line key={i} x1={Math.cos(a) * r1} y1={Math.sin(a) * r1} x2={Math.cos(a) * r2} y2={Math.sin(a) * r2} stroke={color} strokeWidth={w} />
    })
  switch (group) {
    case 'ADMINS': return <g opacity="0.85"><circle r="15.5" fill="none" stroke={color} strokeWidth="0.7" /><circle r="17.5" fill="none" stroke={color} strokeWidth="0.5" strokeDasharray="1 2" /></g>
    case 'MONITORS': return <g opacity="0.8">{ticks(24, 14.5, 17, 0.8)}</g>
    case 'COORDINATORS': return <g opacity="0.85">{Array.from({ length: 12 }, (_, i) => { const a = (i / 12) * Math.PI * 2; return <circle key={i} cx={Math.cos(a) * 16} cy={Math.sin(a) * 16} r="0.9" fill={color} /> })}</g>
    case 'FINANCE': return <g opacity="0.8"><circle r="16" fill="none" stroke={color} strokeWidth="0.6" />{ticks(36, 16, 17.6, 0.5)}</g>
    case 'TECHS': return <g opacity="0.85">{ticks(8, 14.8, 17.4, 1.4)}<circle r="16" fill="none" stroke={color} strokeWidth="0.4" /></g>
    case 'DESIGN': return <g opacity="0.85" fill="none" stroke={color} strokeWidth="0.7"><path d="M-16 6 Q-10 -18 0 -16 Q10 -18 16 6" /><path d="M-14 10 Q0 18 14 10" strokeDasharray="2 2" /></g>
    case 'LEADERS': return <g opacity="0.85">{Array.from({ length: 6 }, (_, i) => { const a = (i / 6) * Math.PI * 2; const x = Math.cos(a) * 16.5, y = Math.sin(a) * 16.5; return <path key={i} d={`M${x} ${y - 1.4} L${x + 1.3} ${y + 1} L${x - 1.3} ${y + 1}Z`} fill={color} /> })}</g>
    case 'QUALITY': return <g opacity="0.85" stroke={color} strokeWidth="0.7"><line x1="-18" y1="0" x2="-13" y2="0" /><line x1="13" y1="0" x2="18" y2="0" /><line x1="0" y1="-18" x2="0" y2="-13" /><line x1="0" y1="13" x2="0" y2="18" /><circle r="16" fill="none" strokeDasharray="4 3" /></g>
    case 'IT': return <g opacity="0.85" stroke={color} strokeWidth="0.6" fill="none"><path d="M-17 -4 h4 v-3 M17 4 h-4 v3 M-4 17 v-4 h-3 M4 -17 v4 h3" /><circle cx="-17" cy="-4" r="0.9" fill={color} /><circle cx="17" cy="4" r="0.9" fill={color} /></g>
    case 'PROJECTS': return <g opacity="0.85" fill="none" stroke={color} strokeWidth="0.7">{Array.from({ length: 6 }, (_, i) => { const a = (i / 6) * Math.PI * 2; return <rect key={i} x={Math.cos(a) * 16.5 - 1.2} y={Math.sin(a) * 16.5 - 1.2} width="2.4" height="2.4" /> })}</g>
    case 'GPS': return <g opacity="0.85" fill="none" stroke={color} strokeWidth="0.7"><path d="M-12 -12 A17 17 0 0 1 12 -12" /><path d="M-9 -15 A20 20 0 0 1 9 -15" strokeDasharray="2 1.5" /><path d="M-12 12 A17 17 0 0 0 12 12" /><circle cx="0" cy="-17" r="1" fill={color} /></g>
    default: return <circle r="16" fill="none" stroke={color} strokeWidth="0.5" strokeDasharray="2 3" opacity="0.7" />
  }
}

export function EyeGraphic({ group, mood, sharingan = false, flash = false, width = 76 }: { group: Group; mood: Mood; sharingan?: boolean; flash?: boolean; width?: number }) {
  const uid = useId().replace(/:/g, '')
  const color = sharingan ? '#b91c1c' : eyeColor(group, mood)
  const angry = mood === 'ANGRY'
  const h = 17 * 0.9 * (sharingan ? 1.4 : 1)
  const eyePath = `M-30 0 Q0 ${-h} 30 0 Q0 ${h} -30 0Z`
  const pupilW = angry ? 1.4 : flash ? 2.6 : mood === 'PLEASED' ? 4.6 : 3.8
  return (
    <svg viewBox="-34 -20 68 40" width={width} height={(width * 40) / 68} className={'mx-svg' + (angry ? ' is-angry' : '')} style={{ overflow: 'visible' }} aria-hidden>
      <defs>
        <radialGradient id={`ir${uid}`} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor="#fff" stopOpacity="0.95" /><stop offset="28%" stopColor={color} /><stop offset="70%" stopColor={color} stopOpacity="0.55" /><stop offset="100%" stopColor="#020617" />
        </radialGradient>
        <radialGradient id={`sc${uid}`} cx="50%" cy="50%" r="50%">
          <stop offset="60%" stopColor="#0b1220" /><stop offset="100%" stopColor={angry ? '#3b0a0a' : '#111827'} />
        </radialGradient>
        <clipPath id={`cl${uid}`}><path d={eyePath} /></clipPath>
        <filter id={`gl${uid}`} x="-50%" y="-50%" width="200%" height="200%">
          <feGaussianBlur stdDeviation={flash ? 2.4 : 1.2} result="b" /><feMerge><feMergeNode in="b" /><feMergeNode in="SourceGraphic" /></feMerge>
        </filter>
      </defs>
      <g className="mx-orbit" filter={`url(#gl${uid})`}><GroupMark group={group} color={color} /></g>
      <path d={eyePath} fill={`url(#sc${uid})`} stroke={color} strokeWidth="1.4" filter={`url(#gl${uid})`} />
      <g clipPath={`url(#cl${uid})`}>
        {angry && (
          <g stroke="#b91c1c" strokeWidth="0.45" fill="none" opacity="0.9" className="mx-veins">
            <path d="M-29 1 q6 -2 9 1 t7 0" /><path d="M29 -1 q-6 2 -9 -1 t-7 0" /><path d="M-26 -3 q4 1 6 -1" /><path d="M26 3 q-4 -1 -6 1" />
          </g>
        )}
        {sharingan ? <Sharingan uid={uid} /> : (
          <g>
            <circle r="10.5" fill={`url(#ir${uid})`} />
            <g className="mx-iris" stroke={color} strokeOpacity="0.55" strokeWidth="0.35">
              {Array.from({ length: 28 }, (_, i) => { const a = (i / 28) * Math.PI * 2; return <line key={i} x1={Math.cos(a) * 4.5} y1={Math.sin(a) * 4.5} x2={Math.cos(a) * 10} y2={Math.sin(a) * 10} /> })}
            </g>
            <circle r="10.5" fill="none" stroke={color} strokeWidth="0.8" className="mx-ring" strokeDasharray="6 2 1 2" />
            <circle r="7" fill="none" stroke="#fff" strokeOpacity="0.18" strokeWidth="0.4" className="mx-ring-rev" strokeDasharray="1 3" />
            <ellipse rx={pupilW} ry={angry ? 6.5 : 5.2} fill="#000" />
            {angry && <ellipse rx={pupilW + 0.6} ry="6.9" fill="none" stroke="#ef4444" strokeWidth="0.5" />}
            <circle cx="-3.4" cy="-3.6" r="1.7" fill="#fff" opacity="0.9" />
            <circle cx="3" cy="2.8" r="0.7" fill="#fff" opacity="0.5" />
          </g>
        )}
        {!sharingan && <rect x="-30" y="-0.6" width="60" height="1.2" fill={color} opacity="0.35" className="mx-scan" />}
      </g>
      {angry && <path d="M-27 -16 L-6 -9 M27 -16 L6 -9" stroke="#ef4444" strokeWidth="2.6" strokeLinecap="round" filter={`url(#gl${uid})`} />}
    </svg>
  )
}

const TOMOE = 'M-6.3 -29 C -7.5 -38 -1 -45 8.5 -43.5 C 2.5 -41 -0.8 -36.5 0.2 -30.5 Z'
function Sharingan({ uid }: { uid: string }) {
  return (
    <g transform="scale(0.2234)">
      <defs>
        <radialGradient id={`sg${uid}`} cx="50%" cy="50%" r="50%">
          <stop offset="0" stopColor="#ff3b30" /><stop offset=".45" stopColor="#e0101c" /><stop offset=".82" stopColor="#9c0610" /><stop offset="1" stopColor="#3d0006" />
        </radialGradient>
      </defs>
      <circle r="47" fill={`url(#sg${uid})`} />
      <g stroke="#ff8a7a" strokeOpacity="0.28" strokeWidth="0.6">
        {Array.from({ length: 48 }, (_, i) => { const a = (i / 48) * Math.PI * 2; return <line key={i} x1={Math.cos(a) * 14} y1={Math.sin(a) * 14} x2={Math.cos(a) * 44} y2={Math.sin(a) * 44} /> })}
      </g>
      <circle r="31" fill="none" stroke="#5a0009" strokeWidth="1.4" opacity="0.7" />
      <g className="mx-spin-slow">
        {[0, 120, 240].map((a) => <g key={a} transform={`rotate(${a})`} fill="#0a0a0a"><circle cx="0" cy="-30" r="6.4" /><path d={TOMOE} /></g>)}
      </g>
      <circle r="10.5" fill="#050505" />
      <circle r="47" fill="none" stroke="#1a0002" strokeWidth="4" />
      <ellipse cx="-15" cy="-22" rx="11" ry="6" fill="#fff" opacity=".55" transform="rotate(-25)" />
      <circle cx="17" cy="-15" r="2.6" fill="#fff" opacity=".7" />
    </g>
  )
}
