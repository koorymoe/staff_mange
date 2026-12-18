import { useId } from 'react'
import { MxIcon } from '../MatrixArt'

// ═══ 🎨 رسم واجهة كمال (ع 12-18) ═══
// التصميم الثاني (ع 12-18 «خل نستخدم هذا الدزاين لكمال»): كحلي غامق بلمسات ذهبية،
// وشعار كمال وردة ذهبية من حلقات متشابكة بدل كرة «M» مال ماتركس — نفس الترتيب، هوية ثانية.

const EXTRA = {
  play: 'M8 5.5v13l10.5-6.5z',
  pause: 'M8 5.5h3v13H8zM13 5.5h3v13h-3z',
  prev: 'M7 6v12M18 6l-8 6 8 6z',
  next: 'M17 6v12M6 6l8 6-8 6z',
  back15: 'M4 12a8 8 0 1 0 2.4-5.7M4 4v4.5h4.5M10 10v5M13 10h2.5l-1 2a1.5 1.5 0 1 1-1.5 2',
  fwd15: 'M20 12a8 8 0 1 1-2.4-5.7M20 4v4.5h-4.5M9.5 10v5M12.5 10H15l-1 2a1.5 1.5 0 1 1-1.5 2',
  headphones: 'M4 15v-3a8 8 0 0 1 16 0v3M4 15h3v5H5a1 1 0 0 1-1-1zM20 15h-3v5h2a1 1 0 0 0 1-1z',
  megaphone: 'M4 10v4h3l7 4V6l-7 4zM17.5 9a3.5 3.5 0 0 1 0 6M7 14l1.2 5h2.4L9.6 14',
  gavel: 'M13.5 4.5l6 6M11 7l6 6M12.25 5.75l-5 5 6 6 5-5M8.5 12.5 3.5 17.5l3 3 5-5M4 21h9',
  notebook: 'M6 3.5h11.5a1 1 0 0 1 1 1v15a1 1 0 0 1-1 1H6zM6 3.5v17M3.5 7.5H6M3.5 12H6M3.5 16.5H6M10 8h5.5M10 11.5h5.5',
  userTask: 'M9 11a3.8 3.8 0 1 0 0-7.6A3.8 3.8 0 0 0 9 11zM2.5 20.5v-.8A5.7 5.7 0 0 1 8.2 14h1.6M14.5 17.5l2 2 4.5-4.5',
  clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3.5 2',
  wave: 'M3 12h2M7 8v8M11 5v14M15 9v6M19 7v10M21 12h0',
  file: 'M6 3h8.5L19 7.5V21H6zM14 3v5h5M9 13h6M9 16.5h4',
  edit: 'M4 20l1-4.5L15.5 5a2.1 2.1 0 0 1 3 3L8 18.5zM13.5 7l3 3',
  more: 'M5.5 12h.01M12 12h.01M18.5 12h.01',
  done: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM8 12.5l3 3 5-6',
  gear: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 13.5a7.6 7.6 0 0 0 0-3l2-1.5-2-3.4-2.3.9a7.5 7.5 0 0 0-2.6-1.5L14 2.5h-4l-.5 2.5a7.5 7.5 0 0 0-2.6 1.5l-2.3-.9-2 3.4 2 1.5a7.6 7.6 0 0 0 0 3l-2 1.5 2 3.4 2.3-.9a7.5 7.5 0 0 0 2.6 1.5l.5 2.5h4l.5-2.5a7.5 7.5 0 0 0 2.6-1.5l2.3.9 2-3.4z',
  phone: 'M5 4h3.5l1.5 4-2 1.5a11 11 0 0 0 6.5 6.5L16 14l4 1.5V19a1.5 1.5 0 0 1-1.6 1.5A16 16 0 0 1 3.5 5.6 1.5 1.5 0 0 1 5 4z',
  money: 'M3 7h18v10H3zM12 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6 10v4M18 10v4',
  archive: 'M3.5 4.5h17v4h-17zM5 8.5V19a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8.5M10 12.5h4',
  foldR: 'M6 6l6 6-6 6M12 6l6 6-6 6',
  foldL: 'M18 6l-6 6 6 6M12 6l-6 6 6 6',
  arrowL: 'M19 12H5M11 6l-6 6 6 6',
} as const

/** أيقونة خطية — أيقونات السرد هنا، والباقي من مجموعة ماتركس (نفس السُمك) */
export function KmIcon({ n, className = '' }: { n: string; className?: string }) {
  const d = EXTRA[n as keyof typeof EXTRA]
  if (!d) return <MxIcon n={n} className={className} />
  const filled = n === 'play' || n === 'pause' || n === 'prev' || n === 'next'
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={`mxc-ico ${className}`} fill={filled ? 'currentColor' : 'none'} stroke="currentColor"
      strokeWidth={filled ? 1.2 : 1.7} strokeLinecap="round" strokeLinejoin="round">
      <path d={d} />
    </svg>
  )
}

// الشعار (تصميم ع 12-18 الثاني): وردة ذهبية من ثماني حلقات متشابكة حول المركز
const PETALS = Array.from({ length: 8 }, (_, k) => {
  const t = (k * Math.PI) / 4
  return { cx: +(100 + 25 * Math.cos(t)).toFixed(2), cy: +(100 + 25 * Math.sin(t)).toFixed(2) }
})

function KnotDefs({ id }: { id: string }) {
  return (
    <defs>
      <linearGradient id={`${id}g`} x1="0" y1="0" x2="1" y2="1">
        <stop offset="0" stopColor="#fff3cf" />
        <stop offset=".35" stopColor="#f2c66a" />
        <stop offset=".7" stopColor="#c98b2e" />
        <stop offset="1" stopColor="#f7d98f" />
      </linearGradient>
      <filter id={`${id}b`} x="-40%" y="-40%" width="180%" height="180%">
        <feGaussianBlur stdDeviation="4" />
      </filter>
    </defs>
  )
}

function Petals({ id, w, glow = true }: { id: string; w: number; glow?: boolean }) {
  return (
    <>
      {glow && (
        <g opacity=".5" filter={`url(#${id}b)`}>
          {PETALS.map((p, i) => (
            <circle key={i} cx={p.cx} cy={p.cy} r="27" fill="none" stroke={`url(#${id}g)`} strokeWidth={w * 2.2} />
          ))}
        </g>
      )}
      {PETALS.map((p, i) => (
        <circle key={i} cx={p.cx} cy={p.cy} r="27" fill="none" stroke={`url(#${id}g)`} strokeWidth={w} />
      ))}
      <circle cx="100" cy="100" r="7" fill="none" stroke={`url(#${id}g)`} strokeWidth={w * 0.8} />
    </>
  )
}

/** علامة كمال الصغيرة (الترويسة والقائمة) */
export function KamalKnot({ size = 40, busy = false, speaking = false, className = '' }: { size?: number; busy?: boolean; speaking?: boolean; className?: string }) {
  const id = useId().replace(/:/g, '')
  return (
    <svg viewBox="44 44 112 112" width={size} height={size} aria-hidden="true"
      className={`kmc-knot ${busy ? 'is-busy' : ''} ${speaking ? 'is-speaking' : ''} ${className}`}>
      <KnotDefs id={id} />
      <g className="kmc-knot-g">
        <Petals id={id} w={size < 48 ? 5 : 3.6} glow={size >= 36} />
      </g>
    </svg>
  )
}

/** شعار كمال الكبير: الوردة على قرص كحلي بحلقة ذهبية. busy = يفكّر (تدور أسرع) · speaking = يحچي (الحلقات تنبض) */
export function KamalOrb({ size = 150, busy = false, speaking = false, className = '' }: { size?: number; busy?: boolean; speaking?: boolean; className?: string }) {
  const id = useId().replace(/:/g, '')
  return (
    <svg viewBox="0 0 200 200" width={size} height={size} aria-hidden="true"
      className={`kmc-orb ${busy ? 'is-busy' : ''} ${speaking ? 'is-speaking' : ''} ${className}`}>
      <KnotDefs id={id} />
      <defs>
        <radialGradient id={`${id}c`} cx="50%" cy="38%" r="65%">
          <stop offset="0" stopColor="#1b3156" />
          <stop offset=".6" stopColor="#0d1b33" />
          <stop offset="1" stopColor="#081224" />
        </radialGradient>
      </defs>
      <g className="kmc-orb-rings">
        <circle cx="100" cy="100" r="95" fill="none" stroke={`url(#${id}g)`} strokeOpacity=".35" strokeWidth="1.2" strokeDasharray="1.2 5.2" />
        <circle cx="100" cy="100" r="88" fill="none" stroke={`url(#${id}g)`} strokeOpacity=".2" strokeWidth="6" filter={`url(#${id}b)`} />
      </g>
      <circle cx="100" cy="100" r="78" fill={`url(#${id}c)`} stroke="#e0b45e" strokeOpacity=".55" strokeWidth="1.4" />
      <circle cx="100" cy="100" r="78" fill="none" stroke="#e0b45e" strokeOpacity=".16" strokeWidth="9" filter={`url(#${id}b)`} />
      <g className="kmc-orb-knot">
        <Petals id={id} w={3.2} />
      </g>
    </svg>
  )
}

/** أمواج زخرفية ذهبية وزرقاء (زوايا الصفحة) — طبقة لا تستقبل ضغطات */
export function KamalSwoosh({ className = '' }: { className?: string }) {
  const id = useId().replace(/:/g, '')
  return (
    <svg viewBox="0 0 400 240" preserveAspectRatio="none" aria-hidden="true" className={`kmc-swoosh ${className}`}>
      <defs>
        <linearGradient id={`${id}a`} x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#e0b45e" stopOpacity="0" />
          <stop offset=".55" stopColor="#f2c66a" stopOpacity=".75" />
          <stop offset="1" stopColor="#e0b45e" stopOpacity="0" />
        </linearGradient>
        <linearGradient id={`${id}b`} x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor="#3b82f6" stopOpacity="0" />
          <stop offset=".5" stopColor="#60a5fa" stopOpacity=".45" />
          <stop offset="1" stopColor="#3b82f6" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path d="M-10 170 C 90 120, 180 210, 410 60" fill="none" stroke={`url(#${id}a)`} strokeWidth="1.6" />
      <path d="M-10 182 C 100 132, 190 222, 410 74" fill="none" stroke={`url(#${id}a)`} strokeWidth="0.8" strokeOpacity=".6" />
      <path d="M-10 196 C 110 150, 200 230, 410 92" fill="none" stroke={`url(#${id}b)`} strokeWidth="1.2" />
      <path d="M-10 150 C 70 110, 170 190, 410 40" fill="none" stroke={`url(#${id}b)`} strokeWidth="0.7" strokeOpacity=".7" />
    </svg>
  )
}

// أقواس نقاط ذهبية — تنحسب مرة وحدة بتحميل الملف
const ARCS = Array.from({ length: 8 }, (_, k) => {
  const r = 70 + k * 18
  const pts: string[] = []
  for (let a = 200; a <= 340; a += 4) {
    const t = (a * Math.PI) / 180
    pts.push(`${(150 + r * Math.cos(t)).toFixed(1)},${(250 + r * Math.sin(t) * 0.8).toFixed(1)}`)
  }
  return pts.join(' ')
})

/** زينة أسفل القائمة اليمنى — طبقة لا تستقبل ضغطات */
export function KamalArcs({ className = '' }: { className?: string }) {
  return (
    <svg viewBox="0 0 300 220" preserveAspectRatio="none" aria-hidden="true" className={`kmc-waves ${className}`}>
      {ARCS.map((p, i) => (
        <polyline key={i} points={p} fill="none" stroke="#e8b04a" strokeOpacity={0.1 + i * 0.045} strokeWidth="2" strokeLinecap="round" strokeDasharray="0.1 7" />
      ))}
    </svg>
  )
}
