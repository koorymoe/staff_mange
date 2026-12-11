import { useState } from 'react'
import { Modal } from '../kit'
import { api, fmtDate, money, pct, useLoad } from '../kitlib'
import { COST_CAT, KIND, STATUS, type Detail } from './types'

// تقرير المشروع بورقة A4: نسخة داخلية (بيها الكلفة والربح) ونسخة للزبون (بلاها).
// كل رقم من الخادم (المؤشرات وجدول المسار الحرج) — الورقة تعرض بس.
// النسخة الداخلية بيها كذلك «الأسابيع الثلاثة القادمة» (المهام والمواعيد) للاجتماع الأسبوعي.

type Look = {
  tasks: { code: string; name: string; plannedEnd: string; progress: number; lateDays: number; startLate: number; blocked: boolean; predCode: string | null }[]
  due: { date: string; label: string; owner: string | null; lateDays: number }[]
}

const HEALTH: Record<string, string> = { green: 'يسير جيداً', amber: 'ينراقب', red: 'خطر', idle: '—' }

export function ProjectReport({ x, onClose }: { x: Detail; onClose: () => void }) {
  const [client, setClient] = useState(false)
  const look = useLoad(() => api<Look>('/pm/projects/' + x.project.id + '/lookahead'), [x.project.id])
  const p = x.project, m = x.metrics
  const cpm = new Map(x.schedule?.cpm.rows.map((r) => [r.id, r]) ?? [])
  const tasks = x.tasks.slice(0, 14)
  const cats = Object.entries(x.costByCategory).sort((a, b) => b[1] - a[1])
  const print = () => { document.body.classList.add('edx-printing'); window.print(); document.body.classList.remove('edx-printing') }
  const kv = (k: string, v: string) => <tr key={k}><td>{k}</td><td className="num">{v}</td></tr>
  return (
    <Modal size="xl" title={'تقرير ' + p.code} onClose={onClose}
      footer={<>
        <button className="btn primary" onClick={print}>🖨 طباعة / PDF</button>
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={client} onChange={(e) => setClient(e.target.checked)} /> نسخة الزبون (بلا كلفة وربح)</label>
        <button className="btn" onClick={onClose}>إغلاق</button>
      </>}>
      <div className="print-area one-page stack cert-sheet">
        <div className="spread">
          <div>
            <h2 style={{ margin: 0 }}>تقرير مشروع — {p.name}</h2>
            <div className="muted">{p.code} · {KIND[p.kind]} · {p.clientName}{p.siteAddress ? ' · ' + p.siteAddress : ''}</div>
          </div>
          <div style={{ textAlign: 'left' }}>
            <b>لغاية {fmtDate(x.today)}</b>
            <div className="muted">{STATUS[p.status]}{client ? '' : ' · ' + HEALTH[m.health]}{p.managerName ? ' · المدير: ' + p.managerName : ''}</div>
          </div>
        </div>
        <div className="grid2">
          <table className="table"><tbody>
            {kv('الإنجاز الفعلي', pct(m.actualPct))}
            {kv('المخطط حتى اليوم', pct(m.plannedPct))}
            {kv('البداية', fmtDate(p.startDate))}
            {kv('النهاية التعاقدية', fmtDate(m.revisedEnd ?? p.endDate))}
            {kv('النهاية المتوقعة', fmtDate(m.forecastEnd) + (m.delayDays > 0 ? ' (متأخر ' + m.delayDays + ' يوم)' : ''))}
            {p.handoverDate && kv('التسليم / نهاية الضمان', fmtDate(p.handoverDate) + ' / ' + fmtDate(p.dlpEnd))}
          </tbody></table>
          <table className="table"><tbody>
            {kv('قيمة العقد بعد التغييرات', money(m.revisedContract))}
            {kv('المفوتر', money(m.billed))}
            {kv('المستلم', money(m.collected))}
            {kv('مفوتر ينتظر الدفع', money(m.receivable))}
            {!client && kv('الكلفة الفعلية حتى الآن', money(m.ac))}
            {!client && kv('الربح المتوقع', money(m.forecastProfit) + (m.forecastMargin != null ? ' (' + pct(m.forecastMargin, 1) + ')' : ''))}
          </tbody></table>
        </div>
        {tasks.length > 0 && (
          <table className="table">
            <thead><tr><th>المرحلة</th><th>الإنجاز</th><th>النهاية المخططة</th><th>النهاية المتوقعة</th></tr></thead>
            <tbody>{tasks.map((t) => {
              const r = cpm.get(t.id)
              return <tr key={t.id}><td>{t.code} {t.name}{r?.critical && !r.done ? ' ◆' : ''}</td><td className="num">{t.progress}%</td><td className="num">{fmtDate(t.plannedEnd)}</td><td className="num">{r ? fmtDate(r.forecastEnd) : '—'}</td></tr>
            })}</tbody>
          </table>
        )}
        {x.tasks.length > tasks.length && <p className="muted">و{x.tasks.length - tasks.length} مرحلة ثانية بالجدول الزمني. ◆ = على المسار الحرج.</p>}
        {!client && cats.length > 0 && <p className="muted">الكلفة حسب النوع: {cats.map(([k, v]) => (COST_CAT[k] ?? k) + ' ' + money(v, false)).join(' · ')}</p>}
        {!client && look.data && (look.data.tasks.length > 0 || look.data.due.length > 0) && (
          <div>
            <b>الأسابيع الثلاثة القادمة</b>
            <ul style={{ margin: '4px 0 0' }}>
              {look.data.tasks.slice(0, 8).map((t) => (
                <li key={t.code}>{t.code} {t.name} — {t.progress}%{t.lateDays > 0 ? ' · متأخرة ' + t.lateDays + ' يوماً' : t.startLate > 0 ? ' · لم تبدأ في موعدها' : t.blocked ? ' · تنتظر ' + t.predCode : ' · تنتهي ' + fmtDate(t.plannedEnd)}</li>
              ))}
              {look.data.due.slice(0, 8).map((d, i) => (
                <li key={'d' + i}>{fmtDate(d.date)}: {d.label}{d.owner ? ' (' + d.owner + ')' : ''}{d.lateDays > 0 ? ' · فات ' + d.lateDays + ' يوماً' : ''}</li>
              ))}
            </ul>
          </div>
        )}
        {!client && m.alerts.length > 0 && (
          <div>
            <b>يحتاج انتباه</b>
            <ul style={{ margin: '4px 0 0' }}>{m.alerts.slice(0, 6).map((a, i) => <li key={i}>{a.text}</li>)}</ul>
          </div>
        )}
        <div className="cert-sign">
          <div><span>مدير المشروع</span><b>{p.managerName ?? ' '}</b></div>
          <div><span>الإدارة</span><b>&nbsp;</b></div>
          <div><span>{client ? 'اطّلع الزبون' : 'ملاحظات'}</span><b>&nbsp;</b></div>
        </div>
      </div>
    </Modal>
  )
}
