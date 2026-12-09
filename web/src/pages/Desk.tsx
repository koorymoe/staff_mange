import { Link } from 'react-router-dom'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { pagesFor } from '../lib/pages'
import { Empty, ErrorBox, Loading, Stat } from '../ui/kit'
import Ai from '../admin/Ai'

// ═══ «مكتب المدير» بالرئيسية — نقل AdminHome القديم (دازاي 12-09) ═══
// «هذن الخيارات المتابعة والإجراءات وماتركس اريدهن هنانه بالرئيسية … ونخلي الناس تشوفهن عن طريق الصلاحيات».
// نفس الأقراص ونفس البطاقات بنفس الترتيب. كل خيار يطلع بس لمن عنده فعله:
//   المتابعة = desk.follow (الشركة كلها) · الإجراءات = profile.today · ماتركس والدردشة واقتراحات الذكاء = agents.view
//   الهيكل التنظيمي = org.view · مكتب الإدارة وقاموس الأذن = المالك (لحد ما تنبني صلاحياتهن).
// كل قسم يجيب بياناته لحاله ويفشل لحاله — «ما وصل» بدل صفر يكذب (نفس قاعدة القديم).

export type DeskTab = { id: string; icon: string; label: string; to?: string }

export function deskTabs(can: (a: string) => boolean, owner: boolean): DeskTab[] {
  const t: DeskTab[] = []
  if (can('desk.follow')) t.push({ id: 'd-follow', icon: '📊', label: 'المتابعة' })
  if (can('profile.today')) t.push({ id: 'd-actions', icon: '⚡', label: 'الإجراءات' })
  if (can('agents.view')) t.push({ id: 'd-matrix', icon: '👁️', label: 'ماتركس' }, { id: 'd-chat', icon: '💬', label: 'دردشة ماتركس' }, { id: 'ai', icon: '🧠', label: 'اقتراحات الذكاء', to: '/admin/ai' })
  if (can('org.view')) t.push({ id: 'org', icon: '🏛️', label: 'الهيكل التنظيمي', to: '/admin/structure' })
  if (owner) t.push({ id: 'd-orgdesk', icon: '🏛️', label: 'مكتب الإدارة' }, { id: 'd-ear', icon: '👂', label: 'قاموس الأذن' })
  // مكتب المدير يطلع بس لمن عنده لوحة من لوحات المدير (مو «الإجراءات» وحدها — هاي شغلي اليوم لكل موظف)
  return t.some((x) => x.id === 'd-follow' || x.id === 'd-matrix') ? [{ id: 'd-desk', icon: '🏛️', label: 'مكتب المدير' }, ...t] : []
}

const CARDS: [string, string, string, string, string][] = [
  ['d-follow', '📊', 'المتابعة', 'الشركة بالأرقام، ومتابعة اليوم، والحسابات، والدوام.', 'linear-gradient(to bottom right, #0ea5e9, #4f46e5)'],
  ['d-actions', '⚡', 'الإجراءات', 'كل شي ينتظر قرارك أو متابعة — بجدول واحد ويودّيك لشاشته.', 'linear-gradient(to bottom right, #f59e0b, #ea580c)'],
  ['d-matrix', '👁️', 'ماتركس', 'وكلاء الذكاء: شنو درجة كل واحد، شنو سوّى، شكد صرف، وشنو ينتظر قرارك.', 'linear-gradient(to bottom right, #8b5cf6, #c026d3)'],
  ['d-chat', '💬', 'دردشة ماتركس', 'سولف ويا ماتركس: يفتش بالنظام بنفسه ويجاوبك مثل أي ذكاء اصطناعي.', 'linear-gradient(to bottom right, #d946ef, #db2777)'],
]

export function DeskBoard({ id, tabs, pick }: { id: string; tabs: DeskTab[]; pick: (id: string) => void }) {
  if (id === 'd-follow') return <FollowBoard />
  if (id === 'd-actions') return <ActionsBoard />
  if (id === 'd-matrix') return <Ai />
  if (id === 'd-chat') return <ChatBoard />
  if (id === 'd-orgdesk') return <NotYet title="🏛️ مكتب الإدارة" what="بالقديم: مكتب لكل مدير قسم (منصبه، موظفينه، طلباتهم، ومؤشرات قسمه)." />
  if (id === 'd-ear') return <NotYet title="👂 قاموس الأذن" what="بالقديم: الكلمات والتصحيحات اللي يتعلمها ماتركس من الرسائل الصوتية (واتساب وكمال)." />
  const has = new Set(tabs.map((t) => t.id))
  return (
    <div className="home-grid desk-grid">
      {CARDS.filter(([k]) => has.has(k)).map(([k, icon, title, desc, grad]) => (
        <button key={k} type="button" className="home-card" onClick={() => pick(k)}>
          <span className="hc-icon" style={{ background: grad }} aria-hidden>{icon}</span>
          <h3>{title}</h3>
          <p>{desc}</p>
          <span className="hc-open">افتح ←</span>
        </button>
      ))}
      {has.has('ai') && (
        <Link to="/admin/ai" className="home-card">
          <span className="hc-icon plain" aria-hidden>🧠</span>
          <h3>اقتراحات الذكاء</h3>
          <p>راجع أفكار الوكلاء، واللي يحتاج برمجة، وسجّل قرارك.</p>
          <span className="hc-open">افتح ←</span>
        </Link>
      )}
    </div>
  )
}

function Section({ title, to, linkLabel = 'التفاصيل ←', children }: { title: string; to?: string; linkLabel?: string; children: React.ReactNode }) {
  return (
    <section className="desk-sec">
      <div className="desk-sec-head"><h3>{title}</h3>{to && <Link to={to}>{linkLabel}</Link>}</div>
      {children}
    </section>
  )
}
const Missing = () => <p className="hint">ما وصل — جرّب تحدّث الصفحة.</p>
const n = (x: number) => x.toLocaleString('en-US')
const money = (x: number) => (Math.round(x / 1000) * 1000).toLocaleString('en-US') + ' د.ع'

type Follow = {
  day: string
  pulse: { todayBookings: number; openBookings: number; newComplaints: number; late: number; paperMissing: number; inField: number; waitingClient: number; newUnconfirmed: number } | null
  money: { from: string; bookings: number; credit: number; projects: number; expenses: number; expensesWait: number } | null
  attendance: { present: number; staff: number } | null
  company: { staff: number; customers: number; bookings: number; gps: number } | null
}

function FollowBoard() {
  const s = useSession()
  const d = useLoad(() => api<Follow>('/desk/follow'), [])
  const mine = new Set(pagesFor(s.can, s.me.isOwner).map((p) => p.path))
  const go = (path: string) => (mine.has(path.split('?')[0]) ? path : undefined)
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const { pulse: p, money: m, attendance: a, company: c } = d.data
  return (
    <div className="desk-follow">
      <Section title="📊 المؤشرات الرئيسية اليوم" to={go('/admin/bookings')} linkLabel="الحجوزات كاملة ←">
        {!p ? <Missing /> : (
          <div className="stats">
            <Stat icon="📅" tone="blue" label="حجوزات اليوم" value={n(p.todayBookings)} hint="موعدها اليوم" to={go('/admin/bookings')} />
            <Stat icon="📄" tone="blue" label="الحجوزات المفتوحة" value={n(p.openBookings)} hint="جديد، بانتظار، مثبّت، بالشغل" to={go('/admin/bookings')} />
            <Stat icon="⚠️" tone={p.newComplaints ? 'red' : 'slate'} label="الشكاوى الجديدة" value={n(p.newComplaints)} to={go('/admin/complaints')} />
            <Stat icon="⏳" tone={p.late ? 'amber' : 'slate'} label="المتأخرات" value={n(p.late)} hint="نفس قائمة «المتأخرات» بالحجوزات" to={go('/admin/bookings')} />
            <Stat icon="🧾" tone={p.paperMissing ? 'amber' : 'slate'} label="ورق ناقص" value={n(p.paperMissing)} hint="منجز وناقصه الفاتورة" to={go('/admin/bookings')} />
            <Stat icon="👷" tone="green" label="الكوادر بالميدان" value={n(p.inField)} hint="حجوزات بالشغل هسه" to={go('/admin/bookings')} />
          </div>
        )}
      </Section>
      <Section title="💰 الحسابات (هذا الشهر)" to={go('/admin/revenue')} linkLabel="الإيراد ←">
        {!m ? <Missing /> : (
          <div className="stats">
            <Stat icon="💳" label="المقبوض من الحجوزات" value={money(m.bookings)} hint="المدقّق والمعتمد بس" to={go('/admin/revenue')} />
            <Stat icon="🪙" label="دفعات الآجل" value={money(m.credit)} to={go('/admin/revenue')} />
            <Stat icon="🏗️" label="المقبوض من المشاريع" value={money(m.projects)} to={go('/admin/project-payments')} />
            <Stat icon="🧾" label="المصاريف المعتمدة" value={money(m.expenses)} hint={n(m.expensesWait) + ' تنتظر تدقيق'} tone={m.expensesWait ? 'amber' : 'slate'} to={go('/admin/expenses')} />
          </div>
        )}
      </Section>
      <Section title="🕒 سجل الدوام اليوم" to={go('/admin/attendance')} linkLabel="سجل الدوام ←">
        {!a ? <Missing /> : (
          <div className="stats">
            <Stat icon="👥" tone="green" label="سجّلوا حضور اليوم" value={n(a.present)} hint={'من ' + n(a.staff) + ' موظف'} to={go('/admin/attendance')} />
            <Stat icon="❌" tone={a.staff - a.present ? 'red' : 'slate'} label="ما سجّلوا حضور" value={n(a.staff - a.present)} hint="يشمل اللي عطلتهم اليوم" to={go('/admin/attendance')} />
          </div>
        )}
      </Section>
      <Section title="🏢 الشركة بالأرقام (عام)">
        {!c ? <Missing /> : (
          <div className="stats">
            <Stat icon="👥" tone="violet" label="الموظفين" value={n(c.staff)} hint="حساب فعّال" to={go('/admin/people')} />
            <Stat icon="🤝" tone="blue" label="الزبائن" value={n(c.customers)} to={go('/admin/customers')} />
            <Stat icon="📦" tone="green" label="الحجوزات" value={n(c.bookings)} hint="حجز بالنظام" to={go('/admin/bookings')} />
            <Stat icon="📡" tone="amber" label="أجهزة الجي بي اس" value={n(c.gps)} to={go('/admin/gps')} />
          </div>
        )}
      </Section>
      {p && (
        <Section title="🕐 تنتظر تنسيق">
          <div className="stats">
            <Stat icon="🕐" label="جديد ينتظر تثبيت" value={n(p.newUnconfirmed)} tone={p.newUnconfirmed ? 'amber' : 'slate'} to={go('/admin/bookings?status=new')} />
            <Stat icon="🤔" label="بانتظار الزبون" value={n(p.waitingClient)} to={go('/admin/bookings?status=waiting')} />
          </div>
        </Section>
      )}
    </div>
  )
}

type Card = { key: string; label: string; icon: string; path: string; count: number; urgent: boolean }

function ActionsBoard() {
  const s = useSession()
  const d = useLoad(() => api<{ list: Card[] }>('/me/today'), [])
  const pages = pagesFor(s.can, s.me.isOwner)
  const quick = ([
    ['/admin/bookings', '📅 حجز جديد'], ['/admin/quotations', '🧾 عرض سعر جديد'], ['/admin/finance-audit', '🧾 تدقيق الحسابات'],
    ['/admin/complaints', '📣 الشكاوى'], ['/admin/people', '👥 إدارة الموظفين'], ['/admin/roles', '🔐 الصلاحيات والوصول'],
  ] as const).filter(([p]) => pages.some((x) => x.path === p))
  return (
    <div className="desk-follow">
      <Section title="⚡ كل شي ينتظر قرارك أو متابعة">
        <ErrorBox error={d.error} />
        {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="✅" title="ماكو شي ينتظرك" reason="كل الطوابير فاضية هسه — أي شي جديد يطلع هنا." /> : (
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>الشغلة</th><th>العدد</th><th>الحالة</th><th /></tr></thead>
              <tbody>{d.data.list.map((c) => (
                <tr key={c.key}>
                  <td>{c.label}</td>
                  <td><b>{n(c.count)}</b></td>
                  <td>{c.urgent ? <span className="badge danger">⏰ بيه متأخر</span> : <span className="badge warn">ينتظر</span>}</td>
                  <td><Link className="btn soft sm" to={c.path}>روح ←</Link></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Section>
      {quick.length > 0 && (
        <Section title="⚡ إجراءات سريعة">
          <div className="desk-quick">{quick.map(([to, label]) => <Link key={to} to={to}>{label}</Link>)}</div>
        </Section>
      )}
    </div>
  )
}

function ChatBoard() {
  return (
    <section className="desk-sec desk-chat">
      <div className="desk-sec-head"><h3>💬 دردشة ماتركس</h3></div>
      <div className="desk-chat-log">
        <div className="desk-chat-msg">هلا. أني ماتركس — أفتش بالنظام وأجاوبك. <b>هسه ما أگدر أجاوب</b>: الذكاء بالنظام الجديد مو مربوط بمزوّد بعد (المرحلة الأولى بلا مزوّد خارجي). من يتربط، تسولف وياي هنا.</div>
      </div>
      <form className="desk-chat-in" onSubmit={(e) => e.preventDefault()}>
        <input disabled placeholder="اكتب سؤالك لماتركس… (يشتغل من يتربط المزوّد)" aria-label="سؤالك لماتركس" />
        <button type="submit" className="btn primary" disabled>إرسال</button>
      </form>
    </section>
  )
}

function NotYet({ title, what }: { title: string; what: string }) {
  return (
    <section className="desk-sec">
      <div className="desk-sec-head"><h3>{title}</h3></div>
      <Empty icon="🚧" title="بعده مو منقول للنظام الجديد" reason={what + ' بالطابور بعد المالية.'} />
    </section>
  )
}
