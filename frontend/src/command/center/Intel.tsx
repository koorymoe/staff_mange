import { useState } from 'react'
import { ErrorBox, Kpi, Loading, PageHead } from '../kit'
import { api, money, short, useLoad } from '../kitlib'
import { roleLabel } from '../../roleLabels'
import { DayBars, HBars } from './Charts'
import { sumMoney, type Customers, type Money, type Ops } from './types'

// ◆ المعلومات: التشغيل والمال والزبائن — أرقام مجمّعة من نظام الشركة، بلا تفاصيل أفراد.

export function OpsPage() {
  const d = useLoad(() => api<Ops>('/center/ops'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const o = d.data
  const open = o.open.reduce((a, x) => a + x.count, 0)
  return (
    <div className="edx stack">
      <PageHead title="التشغيل" sub="الحجوزات المفتوحة الآن، وتوزيع الكوادر وحضورهم اليوم">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="pm-kpis">
        <Kpi k="حجوزات مفتوحة" v={open} h={'قيمتها المسعّرة ' + short(o.open.reduce((a, x) => a + x.sum, 0))} />
        <Kpi k="الكوادر الفعّالون" v={o.staff.active} h={'بالخدمة ' + o.staff.onDuty} />
        <Kpi k="حضروا اليوم" v={o.staff.present} tone="good" />
        <Kpi k="بإجازة معتمدة اليوم" v={o.staff.leave} tone="warn" />
        <Kpi k="متصلون الآن" v={o.staff.online} h="آخر ١٥ دقيقة" />
      </div>
      <div className="grid2">
        <div className="card stack"><h3 style={{ margin: 0 }}>الحجوزات المفتوحة حسب الحالة</h3><HBars rows={o.open} sum={sumMoney} empty="لا توجد حجوزات مفتوحة." /></div>
        <div className="card stack"><h3 style={{ margin: 0 }}>الكوادر حسب الدور</h3>
          <HBars rows={o.roles.map((r) => ({ ...r, label: roleLabel(r.label) }))} sum={(r) => 'بالخدمة ' + r.sum} /></div>
        <div className="card stack"><h3 style={{ margin: 0 }}>أنواع الحجوزات (٣٠ يوماً)</h3><HBars rows={o.types} sum={sumMoney} /></div>
        <div className="card stack"><h3 style={{ margin: 0 }}>أكثر الخدمات طلباً (٣٠ يوماً)</h3><HBars rows={o.services} sum={sumMoney} /></div>
      </div>
    </div>
  )
}

const thisMonth = () => new Date(Date.now() + 3 * 3600_000).toISOString().slice(0, 7)

export function MoneyPage() {
  const [month, setMonth] = useState(thisMonth())
  const d = useLoad(() => api<Money>('/center/money?month=' + month), [month])
  return (
    <div className="edx stack">
      <PageHead title="الحركة المالية" sub="الوارد والصادر المسجّل بالنظام للشهر — كل سطر باسم مصدره">
        <input className="input" type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} style={{ width: 170 }} />
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <ErrorBox error={d.error} />
      {d.loading && !d.data ? <Loading /> : d.data && (<>
        <div className="pm-kpis">
          <Kpi k="واردات" v={short(d.data.in)} h={money(d.data.in)} tone="good" />
          <Kpi k="مصاريف" v={short(d.data.out)} h={money(d.data.out)} tone="warn" />
          <Kpi k="صافي" v={short(d.data.net)} h={money(d.data.net)} tone={d.data.net < 0 ? 'bad' : 'good'} />
        </div>
        <div className="grid2">
          <div className="card stack">
            <h3 style={{ margin: 0 }}>المصادر</h3>
            {d.data.lines.length === 0 ? <p className="hint">لا توجد حركة مالية مسجّلة لهذا الشهر.</p> : (
              <div className="table-wrap"><table className="table"><tbody>
                {d.data.lines.map((l) => <tr key={l.kind + l.label}><td>{l.kind === 'in' ? '＋' : '－'} {l.label}</td><td className="num">{money(l.amount)}</td></tr>)}
              </tbody></table></div>
            )}
            <p className="hint">الوارد: محصّل الحجوزات المنجزة ومقبوضات دفعات المشاريع. الصادر: مصاريف الموظفين المعتمدة ومصاريف المشاريع.</p>
          </div>
          <div className="card stack">
            <h3 style={{ margin: 0 }}>يوماً بيوم</h3>
            <DayBars days={d.data.days} fmt={(v) => money(v)} series={[
              { key: 'in', label: 'وارد', color: '#22d3ee', values: d.data.days.map((x) => x.in) },
              { key: 'out', label: 'صادر', color: '#e0245e', values: d.data.days.map((x) => x.out) },
            ]} />
          </div>
        </div>
      </>)}
    </div>
  )
}

export function CustomersPage() {
  const d = useLoad(() => api<Customers>('/center/customers'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const c = d.data
  return (
    <div className="edx stack">
      <PageHead title="قاعدة الزبائن" sub="مجمّعة لا تفصيلية">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="pm-kpis">
        <Kpi k="كل الزبائن" v={c.total} />
        <Kpi k="جدد هذا الشهر" v={c.newMonth} tone="good" />
        <Kpi k="زبائن متكررون" v={c.repeat} h="أكثر من حجز غير ملغى" />
        <Kpi k="شكاوى مفتوحة" v={c.complaint} tone={c.complaint > 0 ? 'bad' : ''} />
      </div>
      <div className="grid2">
        <div className="card stack">
          <h3 style={{ margin: 0 }}>آخر ستة أشهر</h3>
          <DayBars days={c.months.map((m) => ({ day: m.label + '-01' }))} series={[
            { key: 'n', label: 'زبائن جدد', color: '#e0245e', values: c.months.map((m) => m.count) },
            { key: 'b', label: 'حجوزات', color: '#22d3ee', values: c.months.map((m) => m.sum) },
          ]} />
          <p className="hint">{c.months.map((m) => m.label).join(' · ')}</p>
        </div>
        <div className="card stack"><h3 style={{ margin: 0 }}>أكثر المناطق</h3><HBars rows={c.places} /></div>
      </div>
    </div>
  )
}
