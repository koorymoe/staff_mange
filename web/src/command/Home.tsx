import { Link } from 'react-router-dom'
import { api } from '../lib/api'
import { Empty } from '../ui/kit'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { cmdPagesFor } from './pages'

type Count = { label: string; icon: string; to: string; n: number | null; hint: string }

// خريطة الطريق — من docs/COMMAND-PLAN.md (الخطة الكاملة). «on» = مبني هسه.
const ROAD: { t: string; d: string; on?: boolean }[] = [
  { t: '١ المشاريع والمراحل', d: 'الحجز يتحول مشروع، ثمان مراحل، الكادر والدفعات والمتابعة — شغّال', on: true },
  { t: '٢ عروض الأسعار والبروشور', d: 'ثلاث درجات، نسخ مُصدَرة، خصم بموافقة، والقبول يصير حجز — شغّال', on: true },
  { t: '٣ التصاميم والمخططات', d: 'صيت التصاميم + سيت المخططات + تصميم الكهرباء بالمساعد — شغّال', on: true },
  { t: '٤ جدول الكميات والتسعير (BOQ)', d: 'بنود بكود موحّد، تحليل سعر البند (مواد + عمالة + معدات + ربح)' },
  { t: '٥ العقود والمقاولين الثانويين', d: 'عقد رئيسي وعقود باطن، ضمانات، استقطاع ضمان (Retention)' },
  { t: '٦ المستخلصات والأوامر التغييرية', d: 'نسبة إنجاز البنود ← مستخلص شهري، أوامر تغيير بموافقة، فرق كميات' },
  { t: '٧ الجدولة والقيمة المكتسبة', d: 'مخطط زمني ومسار حرج، تقدم مخطط مقابل فعلي (EVM: SPI/CPI)' },
  { t: '٨ الموقع: يوميات، جودة، سلامة', d: 'تقرير يومي بالصور، فحص واستلام، ملاحظات عدم مطابقة، قائمة النواقص' },
  { t: '٩ العقارات: الوحدات والمبيعات', d: 'مخزون الوحدات، الحجز والعربون، أقساط على الخارطة، عمولة الوسطاء' },
  { t: '١٠ الإيجار وإدارة الأملاك', d: 'عقود إيجار، تحصيل، صيانة الوحدات، فترة ضمان العيوب' },
  { t: '١١ بوابة الزبون والمالك', d: 'الزبون يشوف تقدم مشروعه ودفعاته ومخططاته' },
  { t: '١٢ لوحة المدير والذكاء', d: 'مؤشرات الربحية والتأخير، والمساعد يقترح وما يقرر' },
]

export default function CommandHome() {
  const s = useSession()
  const can = s.can
  const d = useLoad(async () => {
    const out: Count[] = []
    const safe = async <T,>(f: () => Promise<T>) => { try { return await f() } catch { return null } }
    if (can('projects.own') || can('projects.all')) {
      const r = await safe(() => api<{ list: unknown[] }>('/projects'))
      out.push({ label: 'مشاريع شغّالة', icon: '🏗️', to: '/command/projects', n: r?.list.length ?? null, hint: 'كل مشروع بصاحبه (موظف)' })
    }
    if (can('quotations.create')) {
      const r = await safe(() => api<{ list: { status: string }[] }>('/quotations'))
      out.push({ label: 'عروض أسعار', icon: '🧾', to: '/command/quotations', n: r?.list.length ?? null, hint: 'ويا البروشور' })
    }
    if (can('plansets.view')) {
      const r = await safe(() => api<{ list: unknown[] }>('/plansets'))
      out.push({ label: 'سيت مخططات', icon: '🗂️', to: '/command/plans', n: r?.list.length ?? null, hint: '10 أقسام + عرض السعر' })
    }
    if (can('elecdesign.work') || can('elecdesign.review')) {
      const r = await safe(() => api<{ list: { status: string }[] }>(can('elecdesign.review') ? '/elec/review' : '/elec/designs'))
      out.push({ label: 'تصاميم كهرباء', icon: '⚡', to: '/command/elec', n: r?.list.length ?? null, hint: `${r?.list.filter((x) => x.status === 'review').length ?? 0} تنتظر الاعتماد` })
    }
    if (can('design.manage')) {
      const r = await safe(() => api<{ list: unknown[] }>('/design/sets'))
      out.push({ label: 'صيت تصاميم', icon: '📐', to: '/command/design', n: r?.list.length ?? null, hint: '15 تخصص' })
    }
    return out
  }, [s.me.id])
  const pages = cmdPagesFor(can)
  return (
    <>
      <div className="cmd-hero">
        <h1>◆ مركز المشاريع</h1>
        <p>إدارة المشاريع والمقاولات والعقارات — منفصل عن نظام الشركة، ونفس الموظفين: كل حجز ومشروع وعرض وتصميم يبين منو أخذه.</p>
      </div>
      {pages.length === 0 && <Empty title="ماكو شاشة بمركز المشاريع على صلاحياتك هسه" reason="شاشات مركز المشاريع تنفتح بالأفعال — يفتحها المالك من الصلاحيات." />}
      <div className="cmd-tiles">
        {(d.data ?? []).map((c) => (
          <Link key={c.to} to={c.to} className="cmd-tile">
            <span className="ic" aria-hidden>{c.icon}</span>
            <b>{c.n ?? '—'}</b>
            <span>{c.label} · {c.hint}</span>
          </Link>
        ))}
        {pages.filter((p) => p.path === '/command/solar').map((p) => (
          <Link key={p.path} to={p.path} className="cmd-tile"><span className="ic" aria-hidden>☀️</span><b>احسب ←</b><span>حاسبة الطاقة الشمسية · كل رقم يدوي</span></Link>
        ))}
      </div>
      <h2 style={{ fontSize: '1.05rem', margin: '6px 0 10px' }}>خريطة الطريق — النظام المتكامل</h2>
      <div className="cmd-road">
        {ROAD.map((r) => (
          <div key={r.t} className={'r' + (r.on ? ' on' : '')}>
            <h4>{r.on ? '✅ ' : '⏳ '}{r.t}</h4>
            <p>{r.d}</p>
          </div>
        ))}
      </div>
    </>
  )
}
