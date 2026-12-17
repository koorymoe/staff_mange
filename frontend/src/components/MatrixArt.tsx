import { useId } from 'react'

// ═══ 🎨 رسم واجهة ماتركس (ع 12-17) ═══
// أيقونات خطية بنفس السُمك، وكرة «M» المضيئة، وموجة النقاط بأسفل القائمة —
// كلها SVG داخل الصفحة (بلا صور ولا خطوط خارجية)، فتبقى حادّة بكل شاشة وخفيفة.

const PATHS = {
  home: 'M3.5 10.5 12 3.5l8.5 7V20a1 1 0 0 1-1 1H15v-6H9v6H4.5a1 1 0 0 1-1-1z',
  layers: 'm12 3 9 4.6-9 4.6-9-4.6zM3 12.2l9 4.6 9-4.6M3 16.6l9 4.6 9-4.6',
  tasks: 'M9 3.5h6v3H9zM9 5H6.5a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h11a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1H15M9 13.5l2 2 4-4',
  users: 'M9 11a3.8 3.8 0 1 0 0-7.6A3.8 3.8 0 0 0 9 11zM2.5 20.5v-.8A5.7 5.7 0 0 1 8.2 14h1.6a5.7 5.7 0 0 1 5.7 5.7v.8M16 3.6a3.8 3.8 0 0 1 0 7.3M21.5 20.5v-.8a5.7 5.7 0 0 0-3.6-5.3',
  calendar: 'M4 5.5h16v15H4zM4 10h16M8.5 3v4M15.5 3v4M8 14h2M14 14h2M8 17h2',
  shield: 'M12 3 4.5 6v5.6c0 4.4 3.2 8.2 7.5 9.4 4.3-1.2 7.5-5 7.5-9.4V6zM12 8.3l1.2 2.4 2.6.4-1.9 1.8.5 2.6-2.4-1.3-2.4 1.3.5-2.6-1.9-1.8 2.6-.4z',
  chart: 'M5 20v-7M10 20V5M15 20v-10M20 20V8M3 20.5h18',
  list: 'M9 6.5h11M9 12h11M9 17.5h11M4.5 6.5h.01M4.5 12h.01M4.5 17.5h.01',
  pie: 'M11 4a8 8 0 1 0 9 9h-9zM14 3.2V10h6.8A7 7 0 0 0 14 3.2z',
  headset: 'M4 14v-2a8 8 0 0 1 16 0v2M4 14h3.5v6H5a1 1 0 0 1-1-1zM20 14h-3.5v6H19a1 1 0 0 0 1-1z',
  sparkle: 'M11 3.5l1.8 5.2 5.2 1.8-5.2 1.8L11 17.5l-1.8-5.2L4 10.5l5.2-1.8zM18.5 15l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z',
  doc: 'M6 3h8.5L19 7.5V21H6zM14 3v5h5M9 12.5h6.5M9 16.5h6.5',
  route: 'M6 20.5a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM18 7.5a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM8 18.5h7.5a3.25 3.25 0 0 0 0-6.5h-7a3.25 3.25 0 0 1 0-6.5H16',
  send: 'M20.5 3.5 10 14M20.5 3.5 14 21l-4-7-6.5-3.5z',
  pin: 'M12 21s-7-6.2-7-11.2a7 7 0 0 1 14 0C19 14.8 12 21 12 21zM12 12.3a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z',
  box: 'M3.5 7.5 12 3.2l8.5 4.3v9L12 20.8l-8.5-4.3zM3.5 7.5l8.5 4.3 8.5-4.3M12 11.8v9',
  compass: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM15.5 8.5l-2 5-5 2 2-5z',
  trend: 'M3 17l6-6 4 4 8-8M15 7h6v6',
  alert: 'M12 3.5 2.5 20h19zM12 10v4.5M12 17.2h.01',
  bell: 'M6 16.5V11a6 6 0 0 1 12 0v5.5l1.8 1.8H4.2zM10 21h4',
  expand: 'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5',
  shrink: 'M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5',
  plus: 'M12 5v14M5 12h14',
  image: 'M4 5h16v14H4zM4 16l5-5 4 4 3-3 4 4M15.5 9.5h.01',
  mic: 'M12 3a3 3 0 0 0-3 3v6a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3zM5.5 11a6.5 6.5 0 0 0 13 0M12 17.5V21',
  speaker: 'M4 9h4l5-4v14l-5-4H4zM16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12',
  speakerOff: 'M4 9h4l5-4v14l-5-4H4zM17 9.5l5 5M22 9.5l-5 5',
  stop: 'M7.5 7.5h9v9h-9z',
  search: 'M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4',
  chat: 'M5.5 4h13v16h-13zM8.5 9h7M8.5 13h7',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  menu: 'M4 6.5h16M4 12h16M4 17.5h16',
  close: 'M6 6l12 12M18 6 6 18',
  bulb: 'M9 18h6M10 21h4M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3z',
  back: 'M5 12h14M13 6l6 6-6 6',
  copy: 'M8.5 8.5h11v11h-11zM15.5 8.5V4.5h-11v11h4',
  check: 'M5 12.5l4.5 4.5L19 7',
  history: 'M3.5 12a8.5 8.5 0 1 0 2.8-6.3M3.5 4v4.5H8M12 7.5V12l3 2',
  pen: 'M4 20l1-4.5L15.5 5a2.1 2.1 0 0 1 3 3L8 18.5zM13.5 7l3 3M4 20h6',
  refresh: 'M19.5 10A8 8 0 0 0 5.4 7.2L4 8.8M4 4.5v4.3h4.3M4.5 14a8 8 0 0 0 14.1 2.8l1.4-1.6M20 19.5v-4.3h-4.3',
  chev: 'M14.5 6l-6 6 6 6',
} as const

export type MxIconName = keyof typeof PATHS

/** أيقونة خطية — اسم مو معروف يرجع «نجمة» بدل ما يختفي المكان */
export function MxIcon({ n, className = '' }: { n: string; className?: string }) {
  const d = PATHS[n as MxIconName] ?? PATHS.sparkle
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={`mxc-ico ${className}`} fill="none" stroke="currentColor" strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round">
      <path d={d} />
    </svg>
  )
}

/** كرة ماتركس المضيئة. busy = يفكّر (الحلقة تسرع وتنبض) */
export function MatrixOrb({ size = 150, busy = false, className = '' }: { size?: number; busy?: boolean; className?: string }) {
  const id = useId().replace(/:/g, '')
  return (
    <svg viewBox="0 0 200 170" width={size} height={(size * 170) / 200} aria-hidden="true" className={`mxc-orb ${busy ? 'is-busy' : ''} ${className}`}>
      <defs>
        <radialGradient id={`${id}c`} cx="50%" cy="38%" r="62%">
          <stop offset="0" stopColor="#173a7a" />
          <stop offset=".55" stopColor="#0a1c45" />
          <stop offset="1" stopColor="#040b20" />
        </radialGradient>
        <linearGradient id={`${id}r`} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#67e8f9" />
          <stop offset=".45" stopColor="#3b82f6" />
          <stop offset=".8" stopColor="#8b5cf6" />
          <stop offset="1" stopColor="#22d3ee" />
        </linearGradient>
        <linearGradient id={`${id}m`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#ecfeff" />
          <stop offset=".45" stopColor="#7dd3fc" />
          <stop offset="1" stopColor="#2563eb" />
        </linearGradient>
        <filter id={`${id}g`} x="-30%" y="-30%" width="160%" height="160%">
          <feGaussianBlur stdDeviation="5" />
        </filter>
      </defs>
      <g className="mxc-orb-ring">
        <ellipse cx="100" cy="88" rx="88" ry="62" fill="none" stroke={`url(#${id}r)`} strokeWidth="7" opacity=".55" filter={`url(#${id}g)`} transform="rotate(-14 100 88)" />
        <ellipse cx="100" cy="88" rx="88" ry="62" fill="none" stroke={`url(#${id}r)`} strokeWidth="2.2" transform="rotate(-14 100 88)" />
      </g>
      <circle cx="100" cy="86" r="60" fill={`url(#${id}c)`} stroke="#38bdf8" strokeOpacity=".55" strokeWidth="1.5" />
      <circle cx="100" cy="86" r="60" fill="none" stroke="#38bdf8" strokeOpacity=".25" strokeWidth="9" filter={`url(#${id}g)`} />
      <path d="M66 114 76 60 100 94 124 60 134 114" fill="none" stroke="#38bdf8" strokeOpacity=".55" strokeWidth="20" strokeLinecap="round" strokeLinejoin="round" filter={`url(#${id}g)`} transform="skewX(-9) translate(14 0)" />
      <path d="M66 114 76 60 100 94 124 60 134 114" fill="none" stroke={`url(#${id}m)`} strokeWidth="14" strokeLinecap="round" strokeLinejoin="round" transform="skewX(-9) translate(14 0)" />
    </svg>
  )
}

// موجة نقاط — تنحسب مرة وحدة بتحميل الملف
const WAVES = Array.from({ length: 9 }, (_, k) => {
  const pts: string[] = []
  for (let x = 0; x <= 300; x += 6) {
    const y = 110 + k * 9 + 26 * Math.sin(x / 46 + k * 0.42) + 10 * Math.sin(x / 19 + k)
    pts.push(`${x},${y.toFixed(1)}`)
  }
  return pts.join(' ')
})

/** زينة أسفل القائمة اليمنى (مثل التصميم) — طبقة لا تستقبل ضغطات */
export function MatrixWaves({ className = '' }: { className?: string }) {
  return (
    <svg viewBox="0 0 300 220" preserveAspectRatio="none" aria-hidden="true" className={`mxc-waves ${className}`}>
      {WAVES.map((p, i) => (
        <polyline key={i} points={p} fill="none" stroke="#38bdf8" strokeOpacity={0.12 + i * 0.05} strokeWidth="2" strokeLinecap="round" strokeDasharray="0.1 7" />
      ))}
    </svg>
  )
}
