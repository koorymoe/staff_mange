import { useEffect } from 'react'
import { ErrorBox, Loading, PageHead } from '../kit'
import { api, fmtDateTime, short, useLoad } from '../kitlib'
import { DayBars, MovementMap, Tiles } from './Charts'
import { EVENT as PM_EVENT } from '../pm/types'
import { EVENT_ICON, type Alert, type Overview, type Pulse } from './types'

// ◆ نظرة عامة: الوضع الحالي، والنبض، والإنذارات — من نظام الشركة الحقيقي لحظة الفتح.

/** تحديث تلقائي كل ٣٠ ثانية ما دامت الشاشة مفتوحة. */
function useAuto(reload: () => void, ms = 30_000) {
  useEffect(() => {
    const t = window.setInterval(reload, ms)
    return () => window.clearInterval(t)
  }, [reload, ms])
}

export function NowPage() {
  const d = useLoad(() => api<Overview>('/center/overview'), [])
  useAuto(d.reload)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const o = d.data
  return (
    <div className="edx stack">
      <PageHead title="الوضع الحالي" sub="يتحدّث تلقائياً كل ٣٠ ثانية · من نظام الشركة مباشرة">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <ErrorBox error={d.error} />
      <Tiles tiles={o.tiles} />
      <div className="grid2">
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>خريطة الحركة</h3><span className="hint">آخر موقع لكل كادر خلال ساعتين · {o.pings.length}</span></div>
          <MovementMap pings={o.pings} />
          <div className="row hint" style={{ gap: 14 }}>
            <span><i className="cc-dot" style={{ background: '#e0245e' }} /> بالموقع أو بلا مهمة</span>
            <span><i className="cc-dot" style={{ background: '#22d3ee' }} /> بالطريق</span>
            <span>الباهت: آخر موقع أقدم من ٢٠ دقيقة</span>
          </div>
          {o.pings.length === 0 && <p className="hint">لم يرسل أي كادر موقعه خلال الساعتين الأخيرتين.</p>}
        </div>
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>آخر الأحداث</h3><span className="hint">أحدث ما جرى بالنظام خلال ٧ أيام</span></div>
          <div className="cc-feed">
            {o.events.length === 0 ? <p className="hint">لا توجد أحداث خلال الأيام السبعة الأخيرة.</p> : o.events.map((e, i) => (
              <div key={i} className={'cc-ev ' + e.kind}>
                <span className="ic">{EVENT_ICON[e.kind] ?? '•'}</span>
                <div><b>{e.action ? (PM_EVENT[e.action] ?? e.action) + ' — ' : ''}{e.title}</b>{e.detail && e.detail !== ' · ' && <p>{e.detail}</p>}</div>
                <time className="num">{fmtDateTime(e.at)}</time>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}

export function PulsePage() {
  const d = useLoad(() => api<Pulse>('/center/pulse'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const p = d.data
  return (
    <div className="edx stack">
      <PageHead title="النبض" sub="الإنجاز والتأخير والإنتاجية محسوبة من الحجوزات والحضور">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <Tiles tiles={p.tiles} unit={{ rate: '%' }} />
      <div className="grid2">
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>الاتجاه خلال أسبوعين</h3><span className="hint">حجوزات جديدة مقابل منجزة يومياً</span></div>
          <DayBars days={p.days} series={[
            { key: 'c', label: 'جديدة', color: '#e0245e', values: p.days.map((x) => x.created) },
            { key: 'd', label: 'منجزة', color: '#22d3ee', values: p.days.map((x) => x.completed) },
          ]} />
          <p className="hint">المحصّل خلال الأسبوعين: <b className="num">{short(p.days.reduce((a, x) => a + x.collected, 0))}</b> د.ع</p>
        </div>
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>نقاط الاختناق</h3><span className="hint">أين يتعطّل العمل الآن</span></div>
          {p.stuck.length === 0 ? <p className="hint">لا يوجد شيء عالق — كل الحجوزات والمهمات تتحرك.</p> : p.stuck.map((s) => (
            <div key={s.label} className="pm-alert warn">
              <span>⏳</span><span><b className="num">{s.count}</b> {s.label}</span>
              <span className="hint" style={{ marginInlineStart: 'auto' }}>أقدمها {s.maxDays} يوم</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

function AlertList({ list, empty }: { list: Alert[]; empty: string }) {
  if (list.length === 0) return <p className="hint">{empty}</p>
  return (
    <div className="stack" style={{ gap: 8 }}>
      {list.map((a) => (
        <details key={a.title} className={'pm-alert cc-alert ' + (a.level === 'red' ? 'danger' : 'warn')}>
          <summary><span>{a.level === 'red' ? '⛔' : '⚠'}</span> <b>{a.title}</b> <b className="num cc-count">{a.count}</b></summary>
          <ul>{a.items.map((x, i) => <li key={i}>{x}</li>)}{a.count > a.items.length && <li className="hint">و{a.count - a.items.length} غيرها</li>}</ul>
        </details>
      ))}
    </div>
  )
}

export function AlertsPage() {
  const d = useLoad(() => api<Alert[]>('/center/alerts'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const red = d.data.filter((a) => a.level === 'red')
  const warn = d.data.filter((a) => a.level === 'warn')
  return (
    <div className="edx stack">
      <PageHead title="الإنذارات" sub="من الحجوزات والمهمات والأمان والمصاريف والشكاوى والمشاريع">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="grid2">
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>إنذارات حمراء</h3><span className="hint">تحتاج قراراً الآن</span></div>
          <AlertList list={red} empty="لا توجد إنذارات حمراء." />
        </div>
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>انتباهات</h3><span className="hint">غير مستعجلة لكنها مهمة</span></div>
          <AlertList list={warn} empty="لا توجد انتباهات." />
        </div>
      </div>
    </div>
  )
}
