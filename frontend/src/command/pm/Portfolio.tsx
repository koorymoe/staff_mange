import { Bar, Empty, ErrorBox, Health, Kpi, Loading, PageHead } from '../kit'
import { api, money, pct, short, useLoad } from '../kitlib'
import { KIND, STATUS, type Portfolio as P } from './types'

// ◆ نظرة عامة: كل المشاريع بلمحة — الفلوس، الصحة، والإنذارات اللي تحتاج قرار هسه.
export default function Portfolio({ onOpen, onNew }: { onOpen: (id: string) => void; onNew: () => void }) {
  const d = useLoad(() => api<P>('/pm/portfolio'), [])
  if (d.loading && !d.data) return <Loading />
  if (d.error) return <ErrorBox error={d.error} />
  const p = d.data!
  const t = p.totals
  const live = p.projects.filter((x) => ['contracted', 'active', 'on_hold', 'closing'].includes(x.status))
  const pipe = p.projects.filter((x) => x.status === 'lead' || x.status === 'tender')
  const healthTotal = (t.green ?? 0) + (t.amber ?? 0) + (t.red ?? 0)
  return (
    <div className="edx stack">
      <PageHead title="لوحة المشاريع" sub={'اليوم ' + p.today.split('-').reverse().join('/') + ' · الأرقام كلها من المشاريع نفسها — لا يوجد رقم مُدخل يدوياً هنا'}>
        <button className="btn primary" onClick={onNew}>＋ مشروع جديد</button>
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>

      {p.projects.length === 0 ? (
        <Empty icon="◆" title="لا توجد مشاريع بعد" reason="ابدأ بأول مشروع: العقد، والمراحل، وجدول الكميات — وتُحسب كل المؤشرات تلقائياً." />
      ) : (
        <>
          <div className="pm-kpis">
            <Kpi k="مشاريع شغّالة" v={t.live ?? 0} h={(t.pipeline ?? 0) + ' فرصة/عرض بالطريق'} />
            <Kpi k="قيمة العقود (بعد التغييرات)" v={short(t.contract)} h={money(t.contract)} />
            <Kpi k="المستلم" v={short(t.collected)} h={'مفوتر ينتظر: ' + short(t.receivable)} tone="good" />
            <Kpi k="باقي ما تفوتر" v={short(t.unbilled)} />
            <Kpi k="المصروف الفعلي" v={short(t.cost)} />
            <Kpi k="الربح المتوقع" v={short(t.forecastProfit)} tone={(t.forecastProfit ?? 0) < 0 ? 'bad' : 'good'} h="العقد ناقص الكلفة المتوقعة عند الإنجاز" />
            <Kpi k="قيمة الفرص" v={short(t.pipelineValue)} h="عروض ومناقصات" />
          </div>

          <div className="grid2">
            <div className="card stack">
              <div className="spread"><h3 style={{ margin: 0 }}>صحة المشاريع الشغّالة</h3><span className="hint">{healthTotal} مشروع</span></div>
              {healthTotal > 0 && (
                <div className="pm-seg">
                  <i style={{ width: ((t.green ?? 0) / healthTotal) * 100 + '%', background: '#22d3ee' }} />
                  <i style={{ width: ((t.amber ?? 0) / healthTotal) * 100 + '%', background: '#f472b6' }} />
                  <i style={{ width: ((t.red ?? 0) / healthTotal) * 100 + '%', background: '#e0245e' }} />
                </div>
              )}
              <div className="row" style={{ gap: 14 }}>
                <Health h="green" /> <b>{t.green ?? 0}</b>
                <Health h="amber" /> <b>{t.amber ?? 0}</b>
                <Health h="red" /> <b>{t.red ?? 0}</b>
              </div>
            </div>
            <div className="card">
              <div className="spread"><h3 style={{ margin: 0 }}>تحتاج قرار</h3><span className="hint">{p.alerts.length}</span></div>
              <div style={{ marginTop: 10, maxHeight: 260, overflowY: 'auto' }}>
                {p.alerts.length === 0 ? <p className="hint">لا توجد إنذارات — كل المشاريع الجارية تسير حسب الخطة.</p> : p.alerts.slice(0, 30).map((a, i) => (
                  <div key={i} className={'pm-alert ' + a.level}>
                    <span>{a.level === 'danger' ? '⛔' : '⚠'}</span>
                    <span><b>{a.code}</b> {a.name} — {a.text}</span>
                    <button className="btn sm" onClick={() => onOpen(a.projectId)}>افتح</button>
                  </div>
                ))}
              </div>
            </div>
          </div>

          {live.length > 0 && (
            <div className="card">
              <h3 style={{ marginTop: 0 }}>الشغّالة</h3>
              <div className="table-wrap">
                <table className="table">
                  <thead><tr><th>المشروع</th><th>الصحة</th><th>الإنجاز مقابل المخطط</th><th>SPI</th><th>CPI</th><th>العقد</th><th>المستلم</th><th>الربح المتوقع</th><th>النهاية المتوقعة</th></tr></thead>
                  <tbody>
                    {live.map((x) => (
                      <tr key={x.id} className="clickable" onClick={() => onOpen(x.id)}>
                        <td><b>{x.code}</b> {x.name}<div className="hint">{KIND[x.kind]} · {x.clientName}{x.managerName ? ' · ' + x.managerName : ''}</div></td>
                        <td><Health h={x.metrics.health} /></td>
                        <td style={{ minWidth: 150 }}><Bar actual={x.metrics.actualPct} planned={x.metrics.plannedPct} /><div className="hint">{pct(x.metrics.actualPct)} / {pct(x.metrics.plannedPct)}</div></td>
                        <td className="num">{x.metrics.spi?.toFixed(2) ?? '—'}</td>
                        <td className="num">{x.metrics.cpi?.toFixed(2) ?? '—'}</td>
                        <td className="num">{short(x.metrics.revisedContract)}</td>
                        <td className="num">{short(x.metrics.collected)}</td>
                        <td className="num" style={{ color: x.metrics.forecastProfit < 0 ? '#fda4af' : undefined }}>{short(x.metrics.forecastProfit)}</td>
                        <td className="num">{x.metrics.forecastEnd?.split('-').reverse().join('/') ?? '—'}{x.metrics.delayDays > 0 && <div className="hint" style={{ color: '#fda4af' }}>+{x.metrics.delayDays} يوم</div>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {pipe.length > 0 && (
            <div className="card">
              <h3 style={{ marginTop: 0 }}>بالطريق (فرص وعروض)</h3>
              <div className="pm-cards">
                {pipe.map((x) => (
                  <button key={x.id} className="pm-card" onClick={() => onOpen(x.id)}>
                    <div className="top"><h4>{x.name}</h4><span className="edx-badge">{STATUS[x.status]}</span></div>
                    <div className="meta">{x.code} · {KIND[x.kind]} · {x.clientName}</div>
                    <div className="nums"><span>القيمة<b>{short(x.contractValue)}</b></span><span>المدير<b style={{ direction: 'rtl' }}>{x.managerName ?? '—'}</b></span></div>
                  </button>
                ))}
              </div>
            </div>
          )}
        </>
      )}
    </div>
  )
}
