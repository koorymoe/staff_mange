import { isNavVisible } from '../components/navTree'
import { useOrgMemberships } from '../orgDeskAccess'
import { useSession } from '../session'
import { Link } from 'react-router-dom'
import { PC_NAV } from './pc'

// الصفحة الرئيسية لمركز المشاريع: نفس شروط القائمة بالضبط (ماكو رابط لشاشة مو مسموحة).
export default function PcHomeRoute() {
  const { employee, permissions, gpsServiceId } = useSession()
  const { items: orgMemberships } = useOrgMemberships(employee)
  const items = PC_NAV.filter((i) => isNavVisible(i, { employee, permissions, gpsServiceId, orgMemberships }))
  return <PcHome items={items} />
}

const ROAD: { t: string; d: string; on?: boolean }[] = [
  { t: '١ المشاريع والمراحل', d: 'المشاريع ومراحلها ودفعاتها ومنو ماسكها — شغّال', on: true },
  { t: '٢ عروض الأسعار والبروشور', d: 'عروض المشاريع وملف العرض — شغّال', on: true },
  { t: '٣ التصاميم والمخططات', d: 'سيت التصاميم + سيت المخططات + تصميم الكهرباء بالمساعد — شغّال', on: true },
  { t: '٤ جدول الكميات والتسعير (BOQ)', d: 'بنود بكود موحّد، تحليل سعر البند (مواد + عمالة + معدات + ربح)' },
  { t: '٥ العقود والمقاولين الثانويين', d: 'عقد رئيسي وعقود باطن، ضمانات، استقطاع ضمان (Retention)' },
  { t: '٦ المستخلصات والأوامر التغييرية', d: 'نسبة إنجاز البنود ← مستخلص، أوامر تغيير بموافقة، فرق كميات' },
  { t: '٧ الجدولة والقيمة المكتسبة', d: 'مخطط زمني ومسار حرج، مخطط مقابل فعلي (SPI/CPI)' },
  { t: '٨ الموقع: يوميات، جودة، سلامة', d: 'تقرير يومي بالصور، فحص واستلام، عدم مطابقة، قائمة النواقص' },
  { t: '٩ إدارة أملاك الغير', d: 'الملّاك وعقود الإدارة، العقارات والوحدات، حجز المستأجر وفحص الدخول' },
  { t: '١٠ الإيجار والتحصيل وكشف المالك', d: 'عقود إيجار، تحصيل، صيانة، كشف شهري لكل مالك' },
  { t: '١١ بوابة الزبون والمالك', d: 'الزبون يشوف تقدم مشروعه، والمالك يشوف كشفه ووحداته' },
  { t: '١٢ لوحة المدير والذكاء', d: 'مؤشرات الربحية والتأخير والإشغال، والمساعد يقترح وما يقرر' },
]

/** الصفحة الرئيسية لمركز المشاريع — روابط للشاشات المسموحة (القائمة نفسها) وخريطة الطريق. */
function PcHome({ items }: { items: { to: string; label: string }[] }) {
  return (
    <div className="edx">
      <div className="pc-hero">
        <h1>◆ مركز المشاريع</h1>
        <p>إدارة المشاريع والمقاولات وأملاك الغير — منفصل عن نظام الشركة، ونفس الموظفين: كل حجز ومشروع وعرض وتصميم يبين منو أخذه.</p>
      </div>
      <div className="pc-tiles">
        {items.filter((i) => i.to !== '/pc').map((i) => <Link key={i.to} to={i.to} className="pc-tile">{i.label}</Link>)}
      </div>
      <h2 className="pc-h2">خريطة الطريق — النظام المتكامل</h2>
      <div className="pc-road">
        {ROAD.map((r) => <div key={r.t} className={'pc-road-i' + (r.on ? ' on' : '')}><b>{r.on ? '✅' : '⏳'} {r.t}</b><span>{r.d}</span></div>)}
      </div>
    </div>
  )
}
