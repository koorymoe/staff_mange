import { useState } from 'react'
import { ErrorBox, Field, Kpi, Loading, PageHead } from '../kit'
import { api, money, short, today, useLoad } from '../kitlib'
import { DayBars } from './Charts'
import { REPORT_FIELDS, bgDaysAgo, type Report, type ReportDay } from './types'

// ◆ التقارير: يومي وشهري ومخصص — نفس المؤشرات، تختلف المدة والحقول. التصدير ملف CSV يفتحه Excel.

type Mode = 'daily' | 'monthly' | 'custom'

const monthEnd = (m: string) => {
  const [y, mo] = m.split('-').map(Number)
  const last = new Date(Date.UTC(y, mo, 0)).toISOString().slice(0, 10)
  return last > today() ? today() : last
}

function csv(r: Report, keys: (keyof ReportDay)[]) {
  const fields = REPORT_FIELDS.filter((f) => keys.includes(f.key))
  const head = ['اليوم', ...fields.map((f) => f.label)]
  const rows = r.days.map((d) => [d.day, ...fields.map((f) => String(d[f.key]))])
  rows.push(['المجموع', ...fields.map((f) => String(r.totals[f.key]))])
  const text = '﻿' + [head, ...rows].map((x) => x.map((c) => '"' + c.replace(/"/g, '""') + '"').join(',')).join('\n')
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([text], { type: 'text/csv;charset=utf-8' }))
  a.download = `report-${r.from}-${r.to}.csv`
  document.body.appendChild(a)
  a.click()
  a.remove()
  window.setTimeout(() => URL.revokeObjectURL(a.href), 2000)
}

export function ReportPage({ mode }: { mode: Mode }) {
  const [day, setDay] = useState(today())
  const [month, setMonth] = useState(today().slice(0, 7))
  const [from, setFrom] = useState(() => bgDaysAgo(29))
  const [to, setTo] = useState(today())
  const [keys, setKeys] = useState<(keyof ReportDay)[]>(['created', 'completed', 'collected', 'expenses'])
  const range = mode === 'daily' ? [day, day] : mode === 'monthly' ? [month + '-01', monthEnd(month)] : [from, to]
  const d = useLoad(() => api<Report>(`/center/report?from=${range[0]}&to=${range[1]}`), [range[0], range[1]])
  const shown = mode === 'custom' ? REPORT_FIELDS.filter((f) => keys.includes(f.key)) : REPORT_FIELDS
  const fmt = (f: (typeof REPORT_FIELDS)[number], v: number) => (f.money ? money(v) : v.toLocaleString('en-US'))
  const title = mode === 'daily' ? 'تقرير اليوم' : mode === 'monthly' ? 'تقرير الشهر' : 'ابنِ تقريرك'
  return (
    <div className="edx stack">
      <PageHead title={title} sub="من سجلات النظام: الحجوزات والمال والزبائن والشكاوى والحضور والمهمات والتوجيهات">
        {mode === 'daily' && <input className="input" type="date" value={day} max={today()} onChange={(e) => e.target.value && setDay(e.target.value)} style={{ width: 170 }} />}
        {mode === 'monthly' && <input className="input" type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} style={{ width: 170 }} />}
        {d.data && <button className="btn soft" onClick={() => csv(d.data!, shown.map((f) => f.key))}>⇩ تصدير Excel</button>}
        <button className="btn" onClick={() => window.print()}>⎙ طباعة</button>
      </PageHead>
      {mode === 'custom' && (
        <div className="card stack">
          <div className="form">
            <Field label="من"><input className="input" type="date" value={from} max={to} onChange={(e) => e.target.value && setFrom(e.target.value)} /></Field>
            <Field label="إلى"><input className="input" type="date" value={to} min={from} max={today()} onChange={(e) => e.target.value && setTo(e.target.value)} /></Field>
          </div>
          <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
            {REPORT_FIELDS.map((f) => (
              <label key={f.key} className={'cc-chip' + (keys.includes(f.key) ? ' on' : '')}>
                <input type="checkbox" checked={keys.includes(f.key)} onChange={(e) => setKeys(e.target.checked ? [...keys, f.key] : keys.filter((k) => k !== f.key))} />
                {f.label}
              </label>
            ))}
          </div>
        </div>
      )}
      <ErrorBox error={d.error} />
      {d.loading && !d.data ? <Loading /> : d.data && (<>
        <div className="pm-kpis">
          {shown.map((f) => <Kpi key={f.key} k={f.label} v={f.money ? short(d.data!.totals[f.key] as number) : d.data!.totals[f.key]} h={f.money ? money(d.data!.totals[f.key] as number) : undefined} />)}
        </div>
        {d.data.days.length > 1 && (
          <div className="card stack">
            <h3 style={{ margin: 0 }}>الحجوزات يوماً بيوم</h3>
            <DayBars days={d.data.days} series={[
              { key: 'c', label: 'جديدة', color: '#e0245e', values: d.data.days.map((x) => x.created) },
              { key: 'd', label: 'منجزة', color: '#22d3ee', values: d.data.days.map((x) => x.completed) },
            ]} />
          </div>
        )}
        {d.data.days.length > 1 && shown.length > 0 && (
          <div className="card"><div className="table-wrap"><table className="table">
            <thead><tr><th>اليوم</th>{shown.map((f) => <th key={f.key}>{f.label}</th>)}</tr></thead>
            <tbody>{d.data.days.map((x) => <tr key={x.day}><td className="num">{x.day}</td>{shown.map((f) => <td key={f.key} className="num">{fmt(f, x[f.key] as number)}</td>)}</tr>)}</tbody>
          </table></div></div>
        )}
      </>)}
    </div>
  )
}
