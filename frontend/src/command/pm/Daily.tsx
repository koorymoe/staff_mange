import { useMemo, useState } from 'react'
import { Badge, ErrorBox, Field } from '../kit'
import { api, askText, errMsg, post, toast, useLoad } from '../kitlib'
import { LOG_CAT, LOG_KIND, type DailyReport, type LogLine, type Party } from './types'

// ═══ 📋 التقرير اليومي الكامل (الموجة الثانية ١٦) ═══
// سطور اليومية: العمالة حسب المهنة، والمعدات وساعات تشغيلها، والتوقفات وأسبابها — ومخطط الموارد للمدة.

const TRADE_COLORS = ['#e0245e', '#22d3ee', '#f472b6', '#67e8f9', '#be123c', '#0e7490', '#fb7185', '#a5f3fc']
const h1 = (v: number) => (Number.isInteger(v) ? String(v) : v.toFixed(1))

type Draft = { kind: LogLine['kind']; category: string; label: string; partyId: string; qty: string; hours: string; note: string }
const blank = (kind: LogLine['kind']): Draft => ({ kind, category: Object.keys(LOG_CAT[kind])[0], label: '', partyId: '', qty: kind === 'stoppage' ? '' : '1', hours: '8', note: '' })

/** سطور يومية واحدة: إضافة وإلغاء بسبب. */
export function DayLines({ logId, date, lines, onChange }: { logId: string | null; date: string; lines: LogLine[]; onChange: () => void }) {
  const [f, setF] = useState<Draft>(blank('crew'))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const parties = useLoad(() => api<Party[]>('/pm/parties'), [])
  const mine = lines.filter((l) => l.logDate === date)
  if (!logId) return <p className="hint">احفظ يومية هذا اليوم أولاً، ثم أضف العمالة والمعدات والتوقفات.</p>
  const needsParty = f.category === 'sub' || f.category === 'rented'
  const add = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/logs/' + logId + '/lines', {
        kind: f.kind, category: f.category, label: f.label, hours: Number(f.hours) || 0,
        qty: f.kind === 'stoppage' ? null : Number(f.qty) || 0, partyId: needsParty && f.partyId ? f.partyId : null, note: f.note.trim() || null,
      })
      toast('أُضيف إلى اليومية'); setF((o) => ({ ...blank(o.kind), category: o.category, partyId: o.partyId })); onChange()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const voidLine = async (l: LogLine) => {
    const r = await askText('سبب إلغاء «' + l.label + '»')
    if (!r) return
    try { await post('/pm/log-lines/' + l.id + '/void', { reason: r }); toast('أُلغي السطر'); onChange() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <div className="row" style={{ gap: 6 }}>
        {(Object.keys(LOG_KIND) as LogLine['kind'][]).map((k) => (
          <button key={k} className={'btn sm' + (f.kind === k ? ' primary' : '')} onClick={() => setF(blank(k))}>{LOG_KIND[k]}</button>
        ))}
      </div>
      <div className="form">
        <Field label="التصنيف">
          <select className="input" value={f.category} onChange={(e) => setF({ ...f, category: e.target.value, partyId: '' })}>
            {Object.entries(LOG_CAT[f.kind]).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
        </Field>
        <Field label={f.kind === 'crew' ? 'المهنة' : f.kind === 'equipment' ? 'المعدة' : 'وصف التوقف'}>
          <input className="input" value={f.label} maxLength={120} onChange={(e) => setF({ ...f, label: e.target.value })}
            placeholder={f.kind === 'crew' ? 'حداد، نجار، لياس…' : f.kind === 'equipment' ? 'حفارة، رافعة، مضخة…' : 'ماذا حدث'} />
        </Field>
        {needsParty && (
          <Field label={f.category === 'sub' ? 'المقاول' : 'المؤجر'}>
            <select className="input" value={f.partyId} onChange={(e) => setF({ ...f, partyId: e.target.value })}>
              <option value="">— بلا تحديد —</option>
              {(parties.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </Field>
        )}
        {f.kind !== 'stoppage' && <Field label="العدد"><input className="input num" value={f.qty} onChange={(e) => setF({ ...f, qty: e.target.value.replace(/\D/g, '') })} /></Field>}
        <Field label={f.kind === 'stoppage' ? 'مدة التوقف (ساعة)' : 'الساعات لكل واحد'}>
          <input className="input num" value={f.hours} onChange={(e) => setF({ ...f, hours: e.target.value.replace(/[^\d.]/g, '') })} />
        </Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
      </div>
      <ErrorBox error={err} />
      <div><button className="btn primary" disabled={busy || f.label.trim().length < 2} onClick={add}>＋ أضف {LOG_KIND[f.kind]}</button></div>
      {mine.length === 0 ? <p className="hint">لا توجد سطور لهذا اليوم بعد.</p> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>النوع</th><th>البند</th><th>العدد</th><th>الساعات</th><th>المجموع</th><th /></tr></thead>
          <tbody>{mine.map((l) => (
            <tr key={l.id}>
              <td><Badge tone={l.kind === 'stoppage' ? 'danger' : l.kind === 'crew' ? 'info' : 'ok'}>{LOG_KIND[l.kind]} · {LOG_CAT[l.kind][l.category]}</Badge></td>
              <td><b>{l.label}</b>{l.partyName && <div className="hint">{l.partyName}</div>}{l.note && <div className="hint">{l.note}</div>}</td>
              <td className="num">{l.qty ?? '—'}</td>
              <td className="num">{h1(l.hours)}</td>
              <td className="num">{l.kind === 'stoppage' ? h1(l.hours) + ' س توقف' : h1((l.qty ?? 0) * l.hours) + (l.kind === 'crew' ? ' رجل·س' : ' معدة·س')}</td>
              <td><button className="btn sm" onClick={() => voidLine(l)}>إلغاء</button></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </div>
  )
}

/** مخطط الموارد: رجل·ساعة لكل يوم مكدّسة حسب المهنة، ومعها ساعات التوقف. */
export function ResourceChart({ r }: { r: DailyReport }) {
  const trades = useMemo(() => r.trades.map((t) => t.label), [r])
  const color = (t: string) => TRADE_COLORS[trades.indexOf(t) % TRADE_COLORS.length]
  const max = Math.max(1, ...r.days.map((d) => d.manHours))
  const t = r.totals
  return (
    <div className="stack">
      <div className="pm-kpis" style={{ marginBottom: 0 }}>
        <div className="pm-kpi"><div className="k">رجل·ساعة</div><div className="v">{h1(t.manHours)}</div><div className="h">{t.logDays} يومية بالمدة</div></div>
        <div className="pm-kpi good"><div className="k">أعلى عمالة بيوم</div><div className="v">{t.peakCrew}</div></div>
        <div className="pm-kpi"><div className="k">معدة·ساعة</div><div className="v">{h1(t.equipHours)}</div></div>
        <div className={'pm-kpi' + (t.stopHours > 0 ? ' bad' : '')}><div className="k">ساعات التوقف</div><div className="v">{h1(t.stopHours)}</div></div>
      </div>
      {t.manHours === 0 ? <p className="hint">لا توجد عمالة مسجّلة بالمدة — أضفها من سطور اليومية ليظهر المخطط.</p> : (
        <div className="cc-bars">
          <div className="cc-legend" style={{ flexWrap: 'wrap' }}>{trades.map((x) => <span key={x}><i style={{ background: color(x) }} />{x}</span>)}</div>
          <div className="cc-plot" style={{ gridTemplateColumns: `repeat(${r.days.length}, minmax(0, 1fr))` }}>
            {r.days.map((d) => (
              <div key={d.date} className="cc-col" title={d.date + ' · ' + h1(d.manHours) + ' رجل·ساعة · ' + d.headcount + ' عامل' + (d.stopHours ? ' · توقف ' + h1(d.stopHours) + ' س' : '')}>
                <div className="cc-stack" style={{ flexDirection: 'column', justifyContent: 'flex-end', alignItems: 'center' }}>
                  {trades.filter((x) => d.byTrade[x]).map((x) => (
                    <i key={x} style={{ flex: 'none', width: '70%', maxWidth: 22, borderRadius: 2, height: (d.byTrade[x] / max) * 100 + '%', background: color(x) }} />
                  ))}
                </div>
                <span style={{ color: d.stopHours ? '#fb7185' : undefined }}>{d.date.slice(8, 10)}{d.stopHours ? '•' : ''}</span>
              </div>
            ))}
          </div>
          <p className="hint">النقطة الحمراء تحت اليوم = فيه توقف مسجّل.</p>
        </div>
      )}
      <div className="grid3">
        {([['المهن', r.trades, 'رجل·س'], ['المعدات', r.equipment, 'معدة·س'], ['أسباب التوقف', r.stoppages, 'س']] as const).map(([title, rows, unit]) => (
          <div key={title}>
            <h4 style={{ margin: '0 0 6px' }}>{title}</h4>
            {rows.length === 0 ? <p className="hint">لا يوجد.</p> : (
              <table className="table"><tbody>{rows.map((x) => (
                <tr key={x.label}><td>{x.label}</td><td className="num" style={{ textAlign: 'end' }}>{h1(x.hours)} {unit}</td></tr>
              ))}</tbody></table>
            )}
          </div>
        ))}
      </div>
    </div>
  )
}
