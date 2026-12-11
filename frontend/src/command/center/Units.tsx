import { ErrorBox, Kpi, Loading, PageHead } from '../kit'
import { api, fmtDate, money, short, useLoad } from '../kitlib'
import { HBars } from './Charts'
import type { Field, Support } from './types'

// ◆ الأقسام: الميدان (الخدمات والإدارات) والإسناد (المخزن، الأسطول، الحسابات).

export function FieldPage() {
  const d = useLoad(() => api<Field>('/center/field'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const f = d.data
  return (
    <div className="edx stack">
      <PageHead title="الميدان" sub="كل خدمة: المفتوح والمجدول اليوم والمنجز هذا الشهر ومحصّله، ثم إدارات الهيكل">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="card">
        {f.services.length === 0 ? <p className="hint">لا توجد حجوزات مفتوحة ولا حديثة.</p> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>الخدمة</th><th>مفتوحة</th><th>اليوم</th><th>منجزة هذا الشهر</th><th>محصّلها</th></tr></thead>
            <tbody>{f.services.map((s) => (
              <tr key={s.label}><td><b>{s.label}</b></td><td className="num">{s.open}</td><td className="num">{s.today}</td><td className="num">{s.month}</td><td className="num">{money(s.collected)}</td></tr>
            ))}</tbody>
          </table></div>
        )}
      </div>
      <div className="pm-cards">
        {f.divisions.map((v) => (
          <div key={v.id} className="pm-card" style={{ cursor: 'default' }}>
            <div className="top"><h4>{v.name}</h4><span className="hint">{v.units} وحدة</span></div>
            <div className="meta">{v.head ? 'المدير: ' + v.head : 'بلا مدير مسجّل'}</div>
            <div className="nums"><span>الكادر<b>{v.staff}</b></span><span>حضر اليوم<b>{v.present}</b></span><span>الحضور<b>{v.staff ? Math.round((v.present / v.staff) * 100) + '%' : '—'}</b></span></div>
          </div>
        ))}
      </div>
    </div>
  )
}

export function SupportPage() {
  const d = useLoad(() => api<Support>('/center/support'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const s = d.data
  return (
    <div className="edx stack">
      <PageHead title="الإسناد" sub="المخزن والأسطول والحسابات">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="grid3">
        <div className="card stack">
          <h3 style={{ margin: 0 }}>المخزن والكميات</h3>
          <div className="pm-kpis" style={{ marginBottom: 0 }}>
            <Kpi k="مواد مسجّلة" v={s.stock.items} h={s.stock.tracked + ' تُتابَع كميتها'} />
            <Kpi k="نفدت" v={s.stock.out} tone={s.stock.out > 0 ? 'bad' : ''} />
            <Kpi k="قيمة الموجود (جملة)" v={short(s.stock.value)} h={money(s.stock.value)} />
          </div>
          <p className="hint">آخر جرد: {s.stock.countedAt ? fmtDate(s.stock.countedAt) : 'لم يُسجّل'}</p>
          <HBars rows={s.low} empty="لا توجد مادة نافدة." />
        </div>
        <div className="card stack">
          <h3 style={{ margin: 0 }}>الأسطول</h3>
          <div className="pm-kpis" style={{ marginBottom: 0 }}>
            <Kpi k="مركبات فعّالة" v={s.fleet.vehicles} />
            <Kpi k="بمهمة الآن" v={s.fleet.running} tone="good" />
            <Kpi k="كم هذا الشهر" v={s.fleet.kmMonth.toLocaleString('en-US')} />
            <Kpi k="حوادث (٣٠ يوماً)" v={s.fleet.incident} tone={s.fleet.incident > 0 ? 'bad' : ''} />
          </div>
          {s.running.length === 0 ? <p className="hint">لا توجد مركبة بمهمة الآن.</p> : s.running.map((r) => (
            <div key={r.label} className="pm-alert"><span>▸</span><span>{r.label}</span><span className="hint num" style={{ marginInlineStart: 'auto' }}>{r.count} د</span></div>
          ))}
        </div>
        <div className="card stack">
          <h3 style={{ margin: 0 }}>الحسابات</h3>
          <div className="pm-kpis" style={{ marginBottom: 0 }}>
            <Kpi k="مصاريف بانتظار القرار" v={s.accounts.pendingCount} h={money(s.accounts.pendingSum)} tone={s.accounts.pendingCount > 0 ? 'warn' : ''} />
            <Kpi k="مصاريف معتمدة هذا الشهر" v={short(s.accounts.approved)} h={money(s.accounts.approved)} />
            <Kpi k="محصّل هذا الشهر" v={short(s.accounts.collected)} h={money(s.accounts.collected)} tone="good" />
            <Kpi k="مبالغ لم تُدقَّق" v={s.accounts.unverified} h="حجوزات منجزة بمبلغ غير مؤكد" tone={s.accounts.unverified > 0 ? 'warn' : ''} />
          </div>
        </div>
      </div>
    </div>
  )
}
