import { Badge, Empty, ErrorBox, Kpi, Loading, PageHead } from '../kit'
import { api, fmtDate, money, short, useLoad } from '../kitlib'

// ═══ 💵 التدفق النقدي (الموجة الثانية ٢٥) — قراءة فقط ═══
// كل الأرقام من السجلات: المستلم والمصروف فعلاً، والمتوقع من دفعات الزبون وأقساط البيع بتواريخها،
// والمستحق لمقاولي الباطن من المستخلصات المعتمدة. لا شيء مفترض.

type Month = { month: string; inActual: number; outActual: number; inExpected: number; outDue: number }
type Item = { projectId: string; projectName: string; date: string | null; dir: 'in' | 'out'; amount: number; source: string; label: string; lateDays: number }
type Totals = { inToDate: number; outToDate: number; net: number; overdueIn: number; payableNow: number; next90In: number; undatedIn: number; laterIn: number; subsRemaining: number }
type Data = { months: Month[]; totals: Totals; upcoming: Item[] }

const MONTHS = ['كانون الثاني', 'شباط', 'آذار', 'نيسان', 'أيار', 'حزيران', 'تموز', 'آب', 'أيلول', 'تشرين الأول', 'تشرين الثاني', 'كانون الأول']
const monthName = (m: string) => MONTHS[Number(m.slice(5, 7)) - 1] + ' ' + m.slice(0, 4)
const SRC: Record<string, string> = { billing: 'دفعة زبون', sale: 'قسط بيع', cert: 'مستخلص باطن', cost: 'مصروف', supplier: 'فاتورة مورد' }
const cell = (v: number) => (v ? money(v, false) : <span className="hint">—</span>)

function View({ d, withProject }: { d: Data; withProject?: boolean }) {
  const t = d.totals
  const thisMonth = d.months[Math.floor(d.months.length / 2)]?.month
  const empty = !t.inToDate && !t.outToDate && !t.next90In && !t.overdueIn && !t.payableNow && !t.undatedIn && !t.laterIn
  if (empty) return <Empty icon="💵" title="لا توجد حركة نقدية بعد" reason="التدفق يُحسب من دفعات الزبون والمصاريف وأقساط البيع ومستخلصات الباطن المسجلة في المشروع." />
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="المستلم حتى الآن" v={short(t.inToDate)} h={'المصروف ' + short(t.outToDate)} />
        <Kpi k="الصافي النقدي" v={<span dir="ltr">{short(t.net)}</span>} tone={t.net < 0 ? 'bad' : 'good'} h="المستلم − المصروف" />
        <Kpi k="متأخر التحصيل" v={short(t.overdueIn)} tone={t.overdueIn ? 'bad' : ''} h="فات تاريخ استحقاقه ولم يُستلم" />
        <Kpi k="متوقع خلال 90 يوماً" v={short(t.next90In)} h={t.undatedIn ? short(t.undatedIn) + ' بلا تاريخ استحقاق' : undefined} />
        <Kpi k="مستحق للباطن والموردين" v={short(t.payableNow)} tone={t.payableNow ? 'warn' : ''} h={'عقود باطن غير مستخلصة ' + short(t.subsRemaining)} />
      </div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>الشهر</th><th>المستلم</th><th>المصروف</th><th>الصافي</th><th>المتوقع استلامه</th><th>المستحق للباطن</th></tr></thead>
          <tbody>{d.months.map((m) => {
            const net = m.inActual - m.outActual
            return (
              <tr key={m.month} style={m.month === thisMonth ? { background: 'rgba(224,36,94,.08)' } : undefined}>
                <td style={{ whiteSpace: 'nowrap' }}>{monthName(m.month)}{m.month === thisMonth && <> <Badge tone="info">الحالي</Badge></>}</td>
                <td>{cell(m.inActual)}</td>
                <td>{cell(m.outActual)}</td>
                <td dir="ltr" style={{ textAlign: 'right', color: net < 0 ? '#e0245e' : undefined }}>{net ? money(net, false) : <span className="hint">—</span>}</td>
                <td>{cell(m.inExpected)}</td>
                <td>{cell(m.outDue)}</td>
              </tr>
            )
          })}</tbody>
        </table>
      </div>
      <p className="hint">
        المتأخر يُحسب ضمن المتوقع للشهر الحالي. دفعات الزبون تُحسب بتاريخ آخر استلام لها، وقسط المرحلة غير المنجزة بنهايتها المخططة في الجدول الزمني.
        {t.laterIn ? ' متوقع بعد هذه الأشهر: ' + money(t.laterIn) + '.' : ''}
      </p>
      <h3 style={{ margin: '8px 0 0' }}>المتأخر والقادم خلال 90 يوماً</h3>
      {d.upcoming.length === 0 ? <p className="hint">لا شيء متأخر أو مستحق خلال 90 يوماً.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>التاريخ</th>{withProject && <th>المشروع</th>}<th>البند</th><th>النوع</th><th>المبلغ</th></tr></thead>
            <tbody>{d.upcoming.map((it, i) => (
              <tr key={i}>
                <td style={{ whiteSpace: 'nowrap' }}>{it.source === 'cert' ? 'مستحق الآن' : fmtDate(it.date)}{it.lateDays > 0 && <div><Badge tone="danger">متأخر {it.lateDays} يوماً</Badge></div>}</td>
                {withProject && <td>{it.projectName}</td>}
                <td>{it.label}</td>
                <td><Badge tone={it.dir === 'in' ? 'ok' : 'warn'}>{it.dir === 'in' ? 'داخل' : 'خارج'}</Badge> <span className="hint">{SRC[it.source]}</span></td>
                <td>{money(it.amount)}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}

/** تبويب «التدفق النقدي» بالمشروع. */
export function CashFlowSheet({ pid }: { pid: string }) {
  const d = useLoad(() => api<Data>('/pm/projects/' + pid + '/cashflow'), [pid])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  return <View d={d.data} />
}

/** صفحة «التدفق النقدي» لكل المشاريع. */
export function CashFlowPage() {
  const d = useLoad(() => api<Data>('/pm/cashflow'), [])
  return (
    <div className="edx stack">
      <PageHead title="التدفق النقدي" sub="كل المشاريع: المستلم والمصروف شهرياً، والمتوقع من دفعات الزبائن وأقساط البيع، والمستحق لمقاولي الباطن" />
      {d.loading && !d.data ? <Loading /> : !d.data ? <ErrorBox error={d.error} /> : <View d={d.data} withProject />}
    </div>
  )
}
