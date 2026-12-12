import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { CustomersPage, MoneyPage, OpsPage } from './center/Intel'
import { IssuePage, LivePage, LogPage } from './center/Orders'
import { AlertsPage, NowPage, PulsePage } from './center/Overview'
import { ReportPage } from './center/Reports'
import { AuditPage, SessionsPage } from './center/Security'
import { FieldPage, SupportPage } from './center/Units'
import ElecDesignPage from './ElecDesignPage'
import { CmdHosts } from './kit'
import './kit.css'
import { PartiesPage } from './pm/Contracts'
import { EquipmentPage } from './pm/Equipment'
import { ChecklistsPage } from './pm/Quality'
import { TendersPage } from './pm/Tenders'
import { PermitsPage } from './pm/Permits'
import { MaterialsPage } from './pm/Materials'
import { PurchasesPage } from './pm/Purchases'
import { PayablesPage } from './pm/Payables'
import { SafetyPage } from './pm/Safety'
import { TestsPage } from './pm/Tests'
import { ReadinessPage } from './pm/Readiness'
import { CrewsPage } from './pm/Crews'
import { CashFlowPage } from './pm/CashFlow'
import { AftercarePage } from './pm/Aftercare'
import { LookaheadPage } from './pm/Lookahead'
import { SalesOverviewPage } from './pm/Sales'
import ReApp from './re/ReApp'
import PmApp from './pm/Projects'
import SolarCalcPage from './SolarCalcPage'
import './theme.css'

// ═══ مركز القيادة — الهيكل ═══
//
// طبقة عليا منفصلة عن نظام إدارة الشركة. الفكرة مأخوذة من PPSK
// بالشبكات: **نفس اليوزر**، والباسورد هو الي يحدد أي نظام ينفتح.
//
// (12-11) تبدّل الاتفاق: «من نضره عامه وانت نازل لازم كلهن يشتغلن وي النظام
// الجديد». الأقسام كلها تقرأ من نظام الشركة (قراءة فقط)، والأوامر تصدر
// كتوجيهات الهيكل نفسها فتصل للموظفين بنظامهم الأزرق.
//
// ⚠️ ما يشارك النظام الحالي ولا مكوّن ولا لون. الطبقتين لازم يبقن
// منفصلات بصرياً حتى المستخدم يعرف وين هو — الخلط خطير بطبقة
// شغلها إنها تنطي أوامر.
//

// view: كل تبويب شاشة حقيقية (12-10: المشاريع والعقارات والتصميم · 12-11: الأقسام العامة كلها)
type View = 'pm-dash' | 'pm-list' | 'pm-parties' | 'pm-equipment' | 'pm-qc' | 'pm-tenders' | 'pm-permits' | 'pm-materials' | 'pm-purchases' | 'pm-payables' | 'pm-safety' | 'pm-tests' | 'pm-ready' | 'pm-crews' | 'pm-cash' | 'pm-aftercare' | 'pm-look' | 're' | 're-sales' | 'elec' | 'solar'
  | 'ov-now' | 'ov-pulse' | 'ov-alerts' | 'or-issue' | 'or-live' | 'or-log' | 'in-ops' | 'in-money' | 'in-customers'
  | 'un-field' | 'un-support' | 'rp-daily' | 'rp-monthly' | 'rp-custom' | 'sc-sessions' | 'sc-audit'
type Tab = { key: string; label: string; view: View }
type Section = { key: string; label: string; icon: string; tabs: Tab[] }

const SECTIONS: Section[] = [
  // ═══ ◆ الأقسام العامة (12-11 ع): «من نضره عامه وانت نازل لازم كلهن يشتغلن وي النظام الجديد» ═══
  // كانت هيكلاً فارغاً بانتظار المصدر، وصارت تقرأ من نظام الشركة الحقيقي (center/*).
  {
    key: 'overview',
    label: 'نظرة عامة',
    icon: '◆',
    tabs: [
      { key: 'now', label: 'الوضع الحالي', view: 'ov-now' },
      { key: 'pulse', label: 'النبض', view: 'ov-pulse' },
      { key: 'alerts', label: 'الإنذارات', view: 'ov-alerts' },
    ],
  },
  // ═══ 🏗️ المشاريع والمقاولات (12-10 ع): «نظام ادارة مشاريع ومقاولات متكامل… جديد وقوي» ═══
  {
    key: 'pm',
    label: 'المشاريع',
    icon: '▦',
    tabs: [
      { key: 'dash', label: 'اللوحة', view: 'pm-dash' },
      { key: 'list', label: 'كل المشاريع', view: 'pm-list' },
      { key: 'look', label: 'الأسابيع القادمة', view: 'pm-look' },
      { key: 'tenders', label: 'المناقصات', view: 'pm-tenders' },
      { key: 'crews', label: 'توزيع الفرق', view: 'pm-crews' },
      { key: 'materials', label: 'طلبات المواد', view: 'pm-materials' },
      { key: 'purchases', label: 'أوامر الشراء', view: 'pm-purchases' },
      { key: 'payables', label: 'فواتير الموردين', view: 'pm-payables' },
      { key: 'safety', label: 'السلامة', view: 'pm-safety' },
      { key: 'tests', label: 'الاختبارات', view: 'pm-tests' },
      { key: 'ready', label: 'جاهزية التسليم', view: 'pm-ready' },
      { key: 'permits', label: 'الرخص', view: 'pm-permits' },
      { key: 'cash', label: 'التدفق النقدي', view: 'pm-cash' },
      { key: 'aftercare', label: 'ما بعد التسليم', view: 'pm-aftercare' },
      { key: 'parties', label: 'المقاولين والموردين', view: 'pm-parties' },
      { key: 'equipment', label: 'المعدات والآليات', view: 'pm-equipment' },
      { key: 'qc', label: 'قوائم فحص الجودة', view: 'pm-qc' },
    ],
  },
  // ═══ ⌂ إدارة عقارات الغير (12-10): نأجّر، نحصّل، نصرف، ونسلّم المالك صافيه ═══
  {
    key: 're',
    label: 'العقارات',
    icon: '⌂',
    tabs: [
      { key: 'props', label: 'العقارات المُدارة', view: 're' },
      { key: 'sales', label: 'مبيعات وحداتنا', view: 're-sales' },
    ],
  },
  {
    key: 'design',
    label: 'التصميم',
    icon: 'ϟ',
    tabs: [
      { key: 'elec', label: 'تصميم الكهرباء', view: 'elec' },
      { key: 'solar', label: 'حاسبة الطاقة الشمسية', view: 'solar' },
    ],
  },
  {
    key: 'orders',
    label: 'الأوامر',
    icon: '▶',
    tabs: [
      { key: 'issue', label: 'إصدار أمر', view: 'or-issue' },
      { key: 'live', label: 'قيد التنفيذ', view: 'or-live' },
      { key: 'log', label: 'السجل', view: 'or-log' },
    ],
  },
  {
    key: 'intel',
    label: 'المعلومات',
    icon: '◈',
    tabs: [
      { key: 'ops', label: 'التشغيل', view: 'in-ops' },
      { key: 'money', label: 'المال', view: 'in-money' },
      { key: 'customers', label: 'الزبائن', view: 'in-customers' },
    ],
  },
  {
    key: 'units',
    label: 'الأقسام',
    icon: '⬢',
    tabs: [
      { key: 'field', label: 'الميدان', view: 'un-field' },
      { key: 'support', label: 'الإسناد', view: 'un-support' },
    ],
  },
  {
    key: 'reports',
    label: 'التقارير',
    icon: '▤',
    tabs: [
      { key: 'daily', label: 'يومي', view: 'rp-daily' },
      { key: 'monthly', label: 'شهري', view: 'rp-monthly' },
      { key: 'custom', label: 'مخصص', view: 'rp-custom' },
    ],
  },
  {
    key: 'security',
    label: 'الأمان',
    icon: '⛨',
    tabs: [
      { key: 'sessions', label: 'الجلسات', view: 'sc-sessions' },
      { key: 'audit', label: 'سجل التدقيق', view: 'sc-audit' },
    ],
  },
]

// الأقسام العامة: كل شاشة تقرأ بنفسها، فلا تحتاج حالة من الإطار
const CENTER: Partial<Record<View, ReactNode>> = {
  'ov-now': <NowPage />, 'ov-pulse': <PulsePage />, 'ov-alerts': <AlertsPage />,
  'or-issue': <IssuePage />, 'or-live': <LivePage />, 'or-log': <LogPage />,
  'in-ops': <OpsPage />, 'in-money': <MoneyPage />, 'in-customers': <CustomersPage />,
  'un-field': <FieldPage />, 'un-support': <SupportPage />,
  'rp-daily': <ReportPage mode="daily" />, 'rp-monthly': <ReportPage mode="monthly" />, 'rp-custom': <ReportPage mode="custom" />,
  'sc-sessions': <SessionsPage />, 'sc-audit': <AuditPage />,
}

export default function CommandApp({ onExit }: { onExit: () => void }) {
  const [active, setActive] = useState(SECTIONS[0].key)
  const section = SECTIONS.find((s) => s.key === active) || SECTIONS[0]
  // ⚠️ التبويب المختار **مشتقّ** مو محفوظ بحالة تنعدّل بـeffect:
  // لمن يتبدّل القسم، المفتاح المحفوظ ما يطابق ولا تبويب بالقسم
  // الجديد فينرجع لأول تبويب لحاله. تصفيره بـeffect چان يخلّي رسمة
  // زايدة يظهر بيها القسم الجديد بتبويب القسم القديم للحظة.
  const [pickedTab, setPickedTab] = useState<string | null>(null)
  // المشروع المفتوح (من اللوحة أو القائمة) — يبقى مفتوح لحد ما ترجع أو تبدّل القسم
  const [openProject, setOpenProject] = useState<string | null>(null)

  const railRef = useRef<HTMLDivElement>(null)
  const navRef = useRef<HTMLDivElement>(null)
  const tabsRef = useRef<HTMLDivElement>(null)
  const [indicator, setIndicator] = useState({ y: 0, h: 0, ready: false })
  const [rail, setRail] = useState({ y: 0, h: 0, ready: false })
  const [beam, setBeam] = useState({ x: 0, w: 0, ready: false })

  const current = section.tabs.find((t) => t.key === pickedTab) || section.tabs[0]
  const tab = current.key

  // المؤشرات كلها **تنقاس** من العناصر نفسها مو تنحسب بأرقام ثابتة:
  // الكلمات العربية أطوالها تختلف، وأي رقم ثابت يخلي الشعاع أقصر أو
  // أطول من الكلمة الي تحتها.
  useLayoutEffect(() => {
    const btn = navRef.current?.querySelector<HTMLElement>(`[data-key="${active}"]`)
    if (btn) setIndicator({ y: btn.offsetTop, h: btn.offsetHeight, ready: true })
    const railBtn = railRef.current?.querySelector<HTMLElement>(`[data-key="${active}"]`)
    if (railBtn) setRail({ y: railBtn.offsetTop, h: railBtn.offsetHeight, ready: true })
  }, [active])

  useLayoutEffect(() => {
    const strip = tabsRef.current
    const el = strip?.querySelector<HTMLElement>(`[data-tab="${tab}"]`)
    if (!strip || !el) return
    // RTL: المسافة من الحافة اليمنى. offsetLeft يقيس من اليسار دائماً
    // بأي اتجاه، فنقلبها بأنفسنا — وإلا الشعاع ينقلب للجهة الغلط.
    const right = strip.scrollWidth - (el.offsetLeft + el.offsetWidth)
    setBeam({ x: -right, w: el.offsetWidth, ready: true })
  }, [tab, active])

  // Esc يرجّعك — مخرج واضح دائماً
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // (12-10) صار بيه شغل حقيقي: Esc داخل حقل كتابة ما يطلّعك (لا تضيع البيانات المكتوبة)
      const el = document.activeElement
      if (e.key === 'Escape' && !(el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement)) onExit()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onExit])

  return (
    <div className="cmd-root" dir="rtl">
      <div
        style={{
          position: 'relative', zIndex: 1, display: 'flex', gap: 18,
          padding: 22, height: '100%', boxSizing: 'border-box',
        }}
      >
        {/* ═══ شريط الأيقونات الضيّق ═══ */}
        <aside className="cmd-glass cmd-rail">
          <div className="cmd-dots" style={{ marginBottom: 20, justifyContent: 'center' }}>
            <span className="cmd-dot r" /><span className="cmd-dot y" /><span className="cmd-dot g" />
          </div>
          <div className="cmd-nav flex-1" ref={railRef}>
            <div
              className="cmd-indicator"
              style={{ transform: `translateY(${rail.y}px)`, height: rail.h, opacity: rail.ready ? 1 : 0 }}
            />
            {SECTIONS.map((s) => (
              <button
                key={s.key}
                data-key={s.key}
                title={s.label}
                className={`cmd-navitem cmd-railitem${active === s.key ? ' active' : ''}`}
                onClick={() => { setActive(s.key); setOpenProject(null) }}
              >
                {s.icon}
              </button>
            ))}
          </div>
        </aside>

        {/* ═══ القائمة المفتوحة ═══ */}
        <aside className="cmd-glass" style={{ width: 244, padding: 18, display: 'flex', flexDirection: 'column' }}>
          <p className="cmd-label" style={{ margin: '0 0 4px' }}>شركة الأماني المتحدة</p>
          <p style={{ margin: 0, fontSize: 21, fontWeight: 800, letterSpacing: -0.3 }}>مركز القيادة</p>
          <div className="cmd-divider" />

          <div className="cmd-nav flex-1" ref={navRef}>
            <div
              className="cmd-indicator"
              style={{ transform: `translateY(${indicator.y}px)`, height: indicator.h, opacity: indicator.ready ? 1 : 0 }}
            />
            {SECTIONS.map((s) => (
              <button
                key={s.key}
                data-key={s.key}
                className={`cmd-navitem${active === s.key ? ' active' : ''}`}
                onClick={() => { setActive(s.key); setOpenProject(null) }}
              >
                <span style={{ opacity: 0.85 }}>{s.icon}</span>
                {s.label}
              </button>
            ))}
          </div>

          <button className="cmd-navitem" onClick={onExit} style={{ marginTop: 8 }}>
            <span style={{ opacity: 0.85 }}>⤶</span> رجوع لنظام الشركة
          </button>
        </aside>

        {/* ═══ المحتوى ═══ */}
        <main className="cmd-glass" style={{ flex: 1, padding: '26px 30px', overflowY: 'auto' }}>
          <h1 className="cmd-title" style={{ margin: 0, fontSize: 30 }}>{section.label}</h1>

          {/* شريط التبويبات بالشعاع المنزلق — من صورة «Modern Navbar» */}
          <div className={'cmd-tabs' + (section.tabs.length > 8 ? ' dense' : '')} ref={tabsRef} style={{ marginTop: 16 }}>
            <div
              className="cmd-beam"
              style={{ transform: `translateX(${beam.x}px)`, width: beam.w, opacity: beam.ready ? 1 : 0 }}
            />
            {section.tabs.map((t) => (
              <button
                key={t.key}
                data-tab={t.key}
                className={`cmd-tab${tab === t.key ? ' active' : ''}`}
                onClick={() => { setPickedTab(t.key); setOpenProject(null) }}
              >
                {t.label}
              </button>
            ))}
          </div>

          {/* المفتاح يشمل القسم والتبويب: بدونه React يعيد استعمال نفس
              العقدة عند تبديل التبويب فما تنعاد حركة الدخول. */}
          <div className="cmd-page" key={`${active}/${tab}`}>
            {CENTER[current.view] ?? (
              current.view === 'elec' ? <ElecDesignPage />
                : current.view === 'solar' ? <SolarCalcPage />
                : current.view === 'pm-parties' ? <PartiesPage />
                : current.view === 'pm-equipment' ? <EquipmentPage />
                : current.view === 'pm-qc' ? <ChecklistsPage />
                : current.view === 'pm-tenders' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="tender" /> : <TendersPage onOpen={setOpenProject} />)
                : current.view === 'pm-cash' ? <CashFlowPage />
                : current.view === 'pm-look' ? <LookaheadPage />
                : current.view === 'pm-aftercare' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="handover" /> : <AftercarePage onOpen={setOpenProject} />)
                : current.view === 'pm-materials' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="materials" /> : <MaterialsPage onOpen={setOpenProject} />)
                : current.view === 'pm-payables' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="payables" /> : <PayablesPage />)
                : current.view === 'pm-purchases' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="materials" /> : <PurchasesPage onOpen={setOpenProject} />)
                : current.view === 'pm-safety' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="safety" /> : <SafetyPage onOpen={setOpenProject} />)
                : current.view === 'pm-tests' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="tests" /> : <TestsPage onOpen={setOpenProject} />)
                : current.view === 'pm-ready' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="ready" /> : <ReadinessPage onOpen={setOpenProject} />)
                : current.view === 'pm-crews' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="crews" /> : <CrewsPage onOpen={setOpenProject} />)
                : current.view === 'pm-permits' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="permits" /> : <PermitsPage onOpen={setOpenProject} />)
                : current.view === 're' ? <ReApp openId={openProject} onOpen={setOpenProject} />
                : current.view === 're-sales' ? (openProject ? <PmApp view="list" openId={openProject} onOpen={setOpenProject} startTab="sales" /> : <SalesOverviewPage onOpen={setOpenProject} />)
                  : <PmApp view={current.view === 'pm-dash' ? 'dash' : 'list'} openId={openProject}
                      onOpen={(id) => { setOpenProject(id); if (id && current.view === 'pm-dash') setPickedTab('list') }} />
            )}
          </div>
        </main>
      </div>
      <CmdHosts />
    </div>
  )
}
