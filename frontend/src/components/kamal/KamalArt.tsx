import { useId } from 'react'
import { MxIcon } from '../MatrixArt'

// ═══ 🎨 رسم واجهة كمال (ع 12-18) ═══
// «نفس التصميم مال ماتركس… بس اللون لازم يختلف»: ماتركس كحلي وسماوي بكرة «M»،
// وكمال ذهبي على فحمي دافئ بختم نجمة ثمانية وحرف «ك» — نفس الترتيب، هوية ثانية.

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

// نجمة ثمانية = مربعين، واحد مدوّر ٤٥°
const square = (r: number) => `${100 - r},${100 - r} ${100 + r},${100 - r} ${100 + r},${100 + r} ${100 - r},${100 + r}`

/** ختم كمال الذهبي. busy = يفكّر (النجمة تدور وتتوهّج) · speaking = يحچي (الحلقات تنبض) */
export function KamalOrb({ size = 150, busy = false, speaking = false, className = '' }: { size?: number; busy?: boolean; speaking?: boolean; className?: string }) {
  const id = useId().replace(/:/g, '')
  return (
    <svg viewBox="0 0 200 200" width={size} height={size} aria-hidden="true"
      className={`kmc-orb ${busy ? 'is-busy' : ''} ${speaking ? 'is-speaking' : ''} ${className}`}>
      <defs>
        <radialGradient id={`${id}c`} cx="50%" cy="38%" r="65%">
          <stop offset="0" stopColor="#4a3514" />
          <stop offset=".55" stopColor="#24190b" />
          <stop offset="1" stopColor="#110c06" />
        </radialGradient>
        <linearGradient id={`${id}g`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#fff1c9" />
          <stop offset=".4" stopColor="#f0c060" />
          <stop offset=".75" stopColor="#c8872a" />
          <stop offset="1" stopColor="#f6d58c" />
        </linearGradient>
        <linearGradient id={`${id}k`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#fff6dc" />
          <stop offset=".5" stopColor="#f3c869" />
          <stop offset="1" stopColor="#b97a22" />
        </linearGradient>
        <filter id={`${id}b`} x="-30%" y="-30%" width="160%" height="160%">
          <feGaussianBlur stdDeviation="4.5" />
        </filter>
      </defs>
      <g className="kmc-orb-rings">
        <circle cx="100" cy="100" r="94" fill="none" stroke={`url(#${id}g)`} strokeOpacity=".35" strokeWidth="1.2" strokeDasharray="1.2 5.2" />
        <circle cx="100" cy="100" r="86" fill="none" stroke={`url(#${id}g)`} strokeOpacity=".22" strokeWidth="6" filter={`url(#${id}b)`} />
      </g>
      <g className="kmc-orb-star">
        <polygon points={square(58)} fill="none" stroke={`url(#${id}g)`} strokeWidth="7" opacity=".45" filter={`url(#${id}b)`} />
        <polygon points={square(58)} fill="none" stroke={`url(#${id}g)`} strokeWidth="2" strokeLinejoin="round" />
        <polygon points={square(58)} fill="none" stroke={`url(#${id}g)`} strokeWidth="2" strokeLinejoin="round" transform="rotate(45 100 100)" />
      </g>
      <circle cx="100" cy="100" r="54" fill={`url(#${id}c)`} stroke="#e8b04a" strokeOpacity=".7" strokeWidth="1.6" />
      <circle cx="100" cy="100" r="54" fill="none" stroke="#e8b04a" strokeOpacity=".22" strokeWidth="9" filter={`url(#${id}b)`} />
      <text x="100" y="104" textAnchor="middle" dominantBaseline="middle" fontSize="66" fontWeight="800"
        fontFamily="'Noto Kufi Arabic','Noto Naskh Arabic','Segoe UI','Tahoma',sans-serif" fill="#e8b04a" opacity=".55" filter={`url(#${id}b)`}>ك</text>
      <text x="100" y="104" textAnchor="middle" dominantBaseline="middle" fontSize="66" fontWeight="800"
        fontFamily="'Noto Kufi Arabic','Noto Naskh Arabic','Segoe UI','Tahoma',sans-serif" fill={`url(#${id}k)`}>ك</text>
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
