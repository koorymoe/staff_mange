import { useState } from 'react'
import { Badge, ErrorBox, Kpi, Loading, PageHead, Tabs } from '../kit'
import { api, fmtDateTime, useLoad } from '../kitlib'
import { roleLabel } from '../../roleLabels'
import type { Audit, Sessions } from './types'

// ◆ الأمان: من بالنظام الآن وآخر الدخولات، وسجل التدقيق والأحداث الأمنية.

export function SessionsPage() {
  const d = useLoad(() => api<Sessions>('/center/sessions'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const s = d.data
  return (
    <div className="edx stack">
      <PageHead title="من في النظام الآن" sub="المتصلون خلال ١٥ دقيقة، وآخر ١٠٠ محاولة دخول">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="pm-kpis">
        <Kpi k="متصلون الآن" v={s.online.length} tone="good" />
        <Kpi k="دخول فاشل (٢٤ ساعة)" v={s.failed24} tone={s.failed24 > 0 ? 'warn' : ''} />
        <Kpi k="حسابات مقفولة" v={s.locked} tone={s.locked > 0 ? 'bad' : ''} />
        <Kpi k="حسابات موقوفة" v={s.suspended} />
      </div>
      <div className="grid2">
        <div className="card stack">
          <h3 style={{ margin: 0 }}>المتصلون</h3>
          {s.online.length === 0 ? <p className="hint">لا يوجد أحد متصل خلال ١٥ دقيقة.</p> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>الموظف</th><th>الدور</th><th>آخر ظهور</th></tr></thead>
              <tbody>{s.online.map((o, i) => <tr key={i}><td>{o.name}</td><td>{roleLabel(o.role)}</td><td className="num">{fmtDateTime(o.lastSeenAt)}</td></tr>)}</tbody>
            </table></div>
          )}
        </div>
        <div className="card stack">
          <h3 style={{ margin: 0 }}>آخر الدخولات</h3>
          {s.logins.length === 0 ? <p className="hint">لا توجد محاولات دخول مسجّلة.</p> : (
            <div className="table-wrap" style={{ maxHeight: 520, overflowY: 'auto' }}><table className="table">
              <thead><tr><th>الوقت</th><th>المستخدم</th><th>النتيجة</th><th>العنوان</th><th>الجهاز</th></tr></thead>
              <tbody>{s.logins.map((l, i) => (
                <tr key={i}>
                  <td className="num">{fmtDateTime(l.at)}</td>
                  <td>{l.name ?? l.username}</td>
                  <td>{l.success ? <Badge tone="ok">نجح</Badge> : <Badge tone="danger">فشل</Badge>}</td>
                  <td className="num">{l.ip ?? '—'}</td>
                  <td className="hint" style={{ maxWidth: 220, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={l.agent ?? ''}>{l.agent ?? '—'}</td>
                </tr>
              ))}</tbody>
            </table></div>
          )}
        </div>
      </div>
    </div>
  )
}

const OUTCOMES: { key: string; label: string }[] = [
  { key: '', label: 'الكل' }, { key: 'ok', label: 'ناجحة' }, { key: 'denied', label: 'مرفوضة' }, { key: 'failed', label: 'فاشلة' },
]

export function AuditPage() {
  const [outcome, setOutcome] = useState('')
  const [view, setView] = useState<'log' | 'events'>('log')
  const d = useLoad(() => api<Audit>('/center/audit?outcome=' + outcome), [outcome])
  return (
    <div className="edx stack">
      <PageHead title="سجل التدقيق" sub="آخر ٢٠٠ حركة حسّاسة: من أجراها ومتى ونتيجتها">
        {view === 'log' && (
          <select className="input" value={outcome} onChange={(e) => setOutcome(e.target.value)} style={{ width: 150 }}>
            {OUTCOMES.map((o) => <option key={o.key} value={o.key}>{o.label}</option>)}
          </select>
        )}
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <Tabs value={view} onChange={setView} items={[{ key: 'log', label: 'الحركات' }, { key: 'events', label: 'الأحداث الأمنية', count: d.data?.events.length }]} />
      <ErrorBox error={d.error} />
      {d.loading && !d.data ? <Loading /> : d.data && (view === 'log' ? (
        <div className="card">{d.data.rows.length === 0 ? <p className="hint">لا توجد حركات بهذا الفلتر.</p> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>الوقت</th><th>من</th><th>الفعل</th><th>المسار</th><th>النتيجة</th><th>العنوان</th></tr></thead>
            <tbody>{d.data.rows.map((r, i) => (
              <tr key={i}>
                <td className="num">{fmtDateTime(r.at)}</td>
                <td>{r.actor ?? r.actorKind}</td>
                <td>{r.action}</td>
                <td className="num hint">{r.method} {r.pattern}</td>
                <td><Badge tone={r.outcome === 'ok' ? 'ok' : r.outcome === 'denied' ? 'danger' : 'warn'}>{r.outcome} {r.status}</Badge></td>
                <td className="num">{r.ip ?? '—'}</td>
              </tr>
            ))}</tbody>
          </table></div>
        )}</div>
      ) : (
        <div className="card">{d.data.events.length === 0 ? <p className="hint">لا توجد أحداث أمنية مسجّلة.</p> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>الوقت</th><th>الموظف</th><th>النوع</th><th>التفاصيل</th><th>العنوان</th></tr></thead>
            <tbody>{d.data.events.map((e, i) => (
              <tr key={i}><td className="num">{fmtDateTime(e.at)}</td><td>{e.name ?? '—'}</td><td><Badge tone="danger">{e.kind}</Badge></td><td>{e.detail ?? ''}</td><td className="num">{e.ip ?? '—'}</td></tr>
            ))}</tbody>
          </table></div>
        )}</div>
      ))}
    </div>
  )
}
