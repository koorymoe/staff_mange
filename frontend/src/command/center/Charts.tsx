import { useEffect, useRef } from 'react'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { Kpi } from '../kit'
import { fmtDateTime } from '../kitlib'
import { STAGE_AR, type Count, type Ping, type Tile } from './types'

// ◆ مكونات الرسم لشاشات مركز القيادة — قرمزي وسماوي على أسود، بلا مكتبة رسوم.

const TONE: Record<Tile['tone'], 'good' | 'bad' | 'warn' | ''> = { ok: 'good', danger: 'bad', warn: 'warn', info: '' }

/** بطاقات الأرقام. الرقم العشري يُقرّب لمنزلة واحدة. */
export function Tiles({ tiles, unit }: { tiles: Tile[]; unit?: Record<string, string> }) {
  return (
    <div className="pm-kpis">
      {tiles.map((t) => (
        <Kpi key={t.key} k={t.label} tone={TONE[t.tone]} h={t.hint}
          v={(Number.isInteger(t.value) ? t.value : t.value.toFixed(1)) + (unit?.[t.key] ?? '')} />
      ))}
    </div>
  )
}

/** أعمدة يومية لسلسلتين أو أقل (قرمزي ثم سماوي). */
export function DayBars({ days, series, fmt = (v: number) => String(v) }: {
  days: { day: string }[]
  series: { key: string; label: string; color: string; values: number[] }[]
  fmt?: (v: number) => string
}) {
  const max = Math.max(1, ...series.flatMap((s) => s.values))
  const n = days.length
  if (n === 0) return <p className="hint">لا توجد أيام بالمدة.</p>
  return (
    <div className="cc-bars">
      <div className="cc-legend">{series.map((s) => <span key={s.key}><i style={{ background: s.color }} />{s.label}</span>)}</div>
      <div className="cc-plot" style={{ gridTemplateColumns: `repeat(${n}, minmax(0, 1fr))` }}>
        {days.map((d, i) => (
          <div key={d.day} className="cc-col" title={d.day + ' · ' + series.map((s) => s.label + ': ' + fmt(s.values[i])).join(' · ')}>
            <div className="cc-stack">
              {series.map((s) => <i key={s.key} style={{ height: (s.values[i] / max) * 100 + '%', background: s.color }} />)}
            </div>
            <span>{n <= 16 || i % Math.ceil(n / 12) === 0 ? d.day.slice(8, 10) : ''}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

/** قائمة أشرطة أفقية: التسمية والعدد، والشريط بنسبة الأكبر. */
export function HBars({ rows, sum, empty = 'لا توجد بيانات.' }: { rows: Count[]; sum?: (r: Count) => string; empty?: string }) {
  if (rows.length === 0) return <p className="hint">{empty}</p>
  const max = Math.max(1, ...rows.map((r) => r.count))
  return (
    <div className="cc-hbars">
      {rows.map((r) => (
        <div key={r.label} className="cc-hbar">
          <span className="lbl">{r.label}</span>
          <div className="track"><i style={{ width: (r.count / max) * 100 + '%' }} /></div>
          <b className="num">{r.count}</b>
          {sum && <em className="num">{sum(r)}</em>}
        </div>
      ))}
    </div>
  )
}

/** خريطة الحركة: آخر موقع لكل كادر خلال ساعتين. الخريطة معتمة بالمرشح حتى لا تظهر بيضاء. */
export function MovementMap({ pings }: { pings: Ping[] }) {
  const el = useRef<HTMLDivElement>(null)
  const map = useRef<L.Map | null>(null)
  const layer = useRef<L.LayerGroup | null>(null)
  useEffect(() => {
    if (!el.current || map.current) return
    const m = L.map(el.current, { center: [33.31, 44.36], zoom: 11, attributionControl: false })
    L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, className: 'cc-tiles' }).addTo(m)
    layer.current = L.layerGroup().addTo(m)
    map.current = m
    return () => { m.remove(); map.current = null }
  }, [])
  useEffect(() => {
    const m = map.current, g = layer.current
    if (!m || !g) return
    g.clearLayers()
    const pts: [number, number][] = []
    for (const p of pings) {
      const moving = p.stage === 'EN_ROUTE'
      const at = new Date(p.at).getTime()
      const fresh = Date.now() - at < 20 * 60_000
      L.circleMarker([p.lat, p.lng], {
        radius: 8, weight: 2, color: moving ? '#22d3ee' : '#e0245e',
        fillColor: moving ? '#22d3ee' : '#e0245e', fillOpacity: fresh ? 0.75 : 0.3,
      }).bindTooltip(`<div dir="rtl"><b>${esc(p.name)}</b><br/>${p.booking ? 'الحجز ' + esc(p.booking) + '<br/>' : ''}${p.stage ? esc(STAGE_AR[p.stage] ?? p.stage) + '<br/>' : ''}${fmtDateTime(p.at)}</div>`).addTo(g)
      pts.push([p.lat, p.lng])
    }
    if (pts.length === 1) m.setView(pts[0], 14)
    else if (pts.length > 1) m.fitBounds(pts, { padding: [30, 30], maxZoom: 15 })
  }, [pings])
  return <div ref={el} className="cc-map" />
}

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)
