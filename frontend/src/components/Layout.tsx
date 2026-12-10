import MatrixChatBubble from './MatrixChatBubble'
import { expandOversight } from '../utils/oversight'
import Modal from '../ui/Modal'
import { GlobalBack } from '../ui/BackLink'
import { GlobalBackContext } from '../ui/backContext'
import { useState, useEffect, useRef } from 'react'
import { useAutoRefresh } from '../useAutoRefresh'
import { useOrgMemberships, orgPositionTitle } from '../orgDeskAccess'
import PrivacyPolicyGate from './PrivacyPolicyGate'
import EmployeeAvatar from './EmployeeAvatar'
import LiveAlerts from './LiveAlerts'
import { beep } from '../ui/beep'
import ThemeToggle from './ThemeToggle'
import MatrixEye from './MatrixEye'
import MatrixCourier from './MatrixCourier'
import RemoteTimerChip from './RemoteTimerChip'
import GlobalSearch from './GlobalSearch'
import ReportProblemButton from './ReportProblemButton'
import IdeaButton from './IdeaButton'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import AttendanceGate from './AttendanceGate'
import { InspectBar } from './InspectBar'
import LastBookingPrompt from './LastBookingPrompt'
import AutoCheckoutPrompt from './AutoCheckoutPrompt'
import JustificationPrompt from './JustificationPrompt'
import WorkGate from './WorkGate'
import MyExamBanner from './MyExamBanner'
import ErrorBoundary from './ErrorBoundary'
import { api, type Employee } from '../api'
import { SessionContext, isAdminOrOwner } from '../session'
import { roleLabel, roleGradient } from '../roleLabels'
import { ensureFileToken, isStealthSession, serverLogout } from '../api'
import Login from '../pages/Login'
import CommandApp from '../command/CommandApp'
import { PC_NAV, setPc, usePcMode } from '../command/pc'
import TrainingBanner from './TrainingBanner'
import SettingsPanel from './SettingsPanel'

// وجهة كل نوع إشعار: ضغطة على الإشعار توديك للشاشة الي تخصه بدل ما
// تدوّر عليها. نوع مو موجود بالخريطة = الإشعار يتأشر مقروء وبس.
const notifTargets: Record<string, string> = {
  handover_invoice: '/handover-invoices',
  AI_WATCH: '/secretary',
  AI_REMINDER: '/secretary',
  leave_request: '/leaves',
  leave_preliminary: '/leaves',
  leave_decision: '/leaves',
  booking_delete_request: '/booking-delete-requests',
  booking_confirmed: '/bookings',
  booking_returned_to_crew: '/bookings',
  audit_issue: '/audit-issues',
  kpi_deduction: '/kpi',
  kpi_leaderboard: '/kpi',
  authz_violation: '/owner-security',
  job_duration_overrun: '/missions',
  // توقعات ماتركس واقتراحاته — صندوق القرارات بي منو وليش
  AI_DECISIONS: '/matrix/decisions',
  AI_SUGGESTION: '/ai-suggestions',
  ORG_DIRECTIVE: '/',
  // ═══ قرارات الطلبات ═══
  // الإشعار بلا وجهة يخلي الموظف يقرا «انوافق على طلبك» ويضغط عليه
  // وما يصير شي — فيضطر يدوّر على الشاشة بنفسه.
  tool_request_decision: '/my-inventory',
  procurement_decision: '/procurement',
  staff_request_decision: '/staff-requests',
  booking_delete_decision: '/bookings',
  employee_letter_decision: '/letters',
  extra_task: '/my-extra-tasks',
  extra_task_done: '/extra-tasks',
  extra_task_cancelled: '/my-extra-tasks',
  // ماتركس — يوصل للمالك ومدير النظام بس
  AI_WEEKLY_REPORT: '/weekly-report',
  // (دازاي 10-26) «يدوس على الإشعار ما يحوله على المشكلة» — كل نوع يرسله الخادم إله وجهة
  INVENTORY: '/inventory',
  inventory: '/inventory',
  AI_AUTOPILOT: '/inventory',
  AI_MISSION: '/matrix-missions',
  AI_WEEKLY_PRAISE: '/weekly-report',
  PRICE_SUGGESTION: '/leader-invoices',
  INVOICE_DELETE_REQUEST: '/leader-invoices',
  PAPERWORK_DONE: '/my-paperwork',
  achievement_review: '/achievements',
  audit_issue_closed: '/audit-issues',
  booking_handover: '/bookings',
  booking_partial: '/bookings',
  booking_tech_crew: '/bookings',
  booking_tech_visit: '/bookings',
  booking_unstarted: '/bookings',
  project_booking_ready: '/bookings',
  stage_reminder: '/my-tasks',
  waiting_callback_reminder: '/bookings',
  invoice_mismatch: '/leader-invoices',
  invoice_monitor: '/monitor-desk',
  invoice_returned: '/leader-invoices',
  monitor_flag: '/monitor-desk',
  monitor_notice: '/monitor-desk',
  review_flag: '/monitor-desk',
  monitor_justify_result: '/monitor-desk',
  monitor_justify: '/monitor-desk',
  it_assets: '/it-assets',
  vehicle_management: '/vehicles',
  employee_letter: '/letters',
  wa_handoff: '/whatsapp-conversations',
}

/** (دازاي 10-26) وجهة الإشعار: كود حجز بالنص يفتح الحجز نفسه، وبعدها النوع، وبعدها
 *  كلمات النص — حتى ماكو إشعار ينضغط وما يسوي شي. */
function notifTarget(n: { type: string; message: string }, canOpen: (path: string) => boolean = () => true): string | null {
  const code = n.message.match(/(?:^|[^A-Za-z0-9])(B\d{2,6})(?![0-9])/)?.[1]
  let byType: string | undefined = notifTargets[n.type]
  // (دازاي 10-31) إشعار المراقب يوصل للموظف نفسه هم (استفسار، تبرير، ملاحظة، حكم فاتورة للمحاسب):
  // الي ما يحقله مكتب المراقب ما ينفتحله «ما عندك صلاحية» — يروح لمكان يخصه.
  if (byType && !canOpen(byType)) {
    if (n.type === 'monitor_justify' || n.type === 'monitor_justify_result') return '/'
    if (n.type === 'invoice_monitor') return '/leader-invoices'
    byType = undefined
    if (!code && !/فاتورة|فاتوره|فواتير/.test(n.message)) return '/'
  }
  if (code && (!byType || byType === '/bookings' || byType === '/my-tasks')) return `/bookings?focus=${code}`
  if (byType) return byType
  const m = n.message
  if (/نقص|جرد|عدّة|العدة|أداة|اداة/.test(m)) return '/inventory'
  if (/فاتورة|فاتوره|فواتير/.test(m)) return '/leader-invoices'
  if (/إجازة|اجازة|إجازات/.test(m)) return '/leaves'
  if (/شكوى|شكاوى/.test(m)) return '/quality-desk'
  if (/مهمة|مهام/.test(m)) return '/my-extra-tasks'
  if (/حجز/.test(m)) return '/bookings'
  return null
}
import AnnouncementTicker from './AnnouncementTicker'
import { navItems, isNavVisible, isExtraForMonitor, isPathAllowed, organizeOrgNavigation, orgNavigationGroupForPath, orgGroupUnit, orgUnitLabel, type DisplayNavItem, type NavItem } from './navTree'
import { organizeV2Navigation, v2GroupForPath } from './navV2'
import { InstallAppButton, InstallBanner } from './InstallApp'
import { pollVisible } from '../utils/poll'
import { startAgentRebrand } from '../utils/agentBrand'
import { swallow } from '../utils/swallow'
import PushToggle from './PushToggle'


const loadStoredEmployee = (): Employee | null => {
  const raw = localStorage.getItem('currentEmployee')
  if (!raw) return null
  try { return JSON.parse(raw) as Employee } catch { return null }
}

function hasActiveChild(item: NavItem, pathname: string): boolean {
  if (!item.children) return pathname === item.to || pathname.startsWith(item.to + '/')
  return item.children.some(c => hasActiveChild(c, pathname))
}


// (المرحلة ٣ — 12-10) اختيار شكل القائمة: v2 (افتراضي) أو السابقة
const NAV_LAYOUT_KEY = 'alamani:nav-layout'

// ═══ منو يشوف شنو — مصدر وحيد ═══
//
// نقية بلا حالة، حتى نقدر نسألها «شنو راح يشوفه فلان؟» بدون ما نسجّل
// دخوله. شاشة «شوف بعين الموظف» تناديها بنفسها، فما تنحرف عن الواقع
// أبداً — نفس الدالة الي ترسم القائمة الحقيقية.
export default function Layout() {
  const [employee, setEmployeeState] = useState<Employee | null>(loadStoredEmployee)
  const { items: orgMemberships } = useOrgMemberships(employee)
  // (دازاي 11-01) العنوان تحت الاسم = منصبه بالهيكل («مدير تطوير الأعمال») بدل الدور القديم
  const orgTitle = orgPositionTitle(orgMemberships)
  const [employeePermissions, setEmployeePermissions] = useState<string[]>([])
  const [gpsServiceId, setGpsServiceId] = useState<string | null>(null)
  // وجهة الإشعار لازم تكون شاشة يحقله يفتحها (نفس حارس المسار تحت)
  const canOpenPath = (path: string) =>
    employee?.actualRole === 'OWNER' || isPathAllowed(path, { employee, permissions: employeePermissions, gpsServiceId, orgMemberships }) !== false
  // هل عند الموظف المتدرب مواد فعلاً؟ null = لسّه ما فحصنا.
  // بدونها ينحبس بشاشة تدريب فارغة ما بيها شي يدرسه.
  const [traineeHasMaterials, setTraineeHasMaterials] = useState<boolean | null>(null)
  const [expandedGroups, setExpandedGroups] = useState<Record<string, boolean>>({})
  // (المرحلة ٣ — 12-10) القائمة بترتيب v2 افتراضياً، والقائمة السابقة متاحة بزر بالأسفل
  // أثناء الانتقال. عرض فقط: الظهور نفسه ما يتغيّر.
  const [navLayout, setNavLayout] = useState<'v2' | 'classic'>(() => (localStorage.getItem(NAV_LAYOUT_KEY) === 'classic' ? 'classic' : 'v2'))
  const [collapsed, setCollapsed] = useState(false)
  const [mobileOpen, setMobileOpen] = useState(false)
  const [notifications, setNotifications] = useState<import('../api').Notification[]>([])
  const [unreadCount, setUnreadCount] = useState(0)
  const [notifOpen, setNotifOpen] = useState(false)
  // إشعار بلا وجهة: ينفتح نصه كامل
  const [notifFull, setNotifFull] = useState<string | null>(null)
  const notifPanelRef = useRef<HTMLDivElement>(null)
  const notifBtnRef = useRef<HTMLButtonElement>(null)
  const [settingsOpen, setSettingsOpen] = useState(false)
  // أرقام رسول ماتركس على البنود — عدد الي توجّهله وما فتحه بعد (من الخادم)
  const [courierBadges, setCourierBadges] = useState<Record<string, number>>({})
  const seenKeyRef = useRef('')
  useEffect(() => {
    // (دازاي 11-15) «يوصلهم إشعار صوتي»: من يزيد مجموع الأرقام الحمراء (شي جديد توجّهله) يطلع صوت.
    let last = -1
    const on = (e: Event) => {
      const d = (e as CustomEvent<Record<string, number>>).detail || {}
      const total = Object.values(d).reduce((a, n) => a + (n || 0), 0)
      if (last >= 0 && total > last) beep()
      last = total
      setCourierBadges(d)
    }
    window.addEventListener('matrix-courier-badges', on)
    return () => window.removeEventListener('matrix-courier-badges', on)
  }, [])
  const location = useLocation()
  const navigate = useNavigate()
  // (12-10) ◆ مركز المشاريع — نفس الجلسة، قائمة ثانية وشكل أحمر (command/pc.tsx)
  const pc = usePcMode()
  useEffect(() => {
    if (pc && employee && location.pathname === '/') navigate('/pc', { replace: true })
  }, [pc, employee, location.pathname, navigate])

  // Closing the mobile nav on route change is a one-line UI reset tied to router
  // navigation, not data fetching; safe to keep as a synchronous effect.
  useEffect(() => { startAgentRebrand() }, [])
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => { setMobileOpen(false) }, [location.pathname])
  // فتح البند = شاف الشغل الموجّه → رقمه يتصفّر بالخادم
  useEffect(() => {
    const link = location.pathname
    // (ك 11-23) بعض الأرقام حيّة (مثل «ينتظر تقرير اتصال») وما تنمسح بالفتح — فنطلب «شاف» مرة
    // لكل رقم جديد بس، وإلا الرقم يبقى ويصير طلب ورا طلب بلا توقف.
    const key = `${link}:${courierBadges[link] ?? 0}`
    if (!courierBadges[link] || seenKeyRef.current === key) return
    seenKeyRef.current = key
    api.courierSeen(link).then(() => window.dispatchEvent(new Event('matrix-courier-refresh'))).catch(swallow)
  }, [location.pathname, courierBadges])

  // وسم عرض الملفات: ينجاب مرة عند الدخول ويتجدد كل 10 دقائق. بدونه
  // الصور المخزّنة برّا القاعدة ترجع 401 لأن <img> ما يرسل ترويسة
  // Authorization.
  // (ل) 11-11 دازاي «ليش ما تطلع الصور؟»: الشاشة چانت ترسم الصور قبل ما يوصل الوسم، فالرابط
  // يطلع بلا ?ft ويرجع 401 (صورة مكسورة) لحد ما تنعاد الصفحة. هسه أول ما يوصل الوسم
  // نعيد رسم الشاشة الحالية مرة وحدة، فكل <img> ياخذ الرابط الصحيح — بكل الشاشات.
  const [, setFileTokenReady] = useState(false)
  useEffect(() => {
    if (!employee) return
    void ensureFileToken().then(() => setFileTokenReady(true))
    const timer = setInterval(() => { void ensureFileToken() }, 10 * 60 * 1000)
    return () => clearInterval(timer)
  }, [employee])

  // نفحص إذا اكو مواد تدريبية منشورة لهذا المتدرب. ما اكو مواد = ما
  // اكو تدريب، فيدخل النظام عادي بدل ما ينحبس بشاشة فارغة.
  useEffect(() => {
    // Resetting the flag when the trainee state changes is derived-state sync, not a fetch.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (!employee?.isTrainee) { setTraineeHasMaterials(null); return }
    let alive = true
    api.getMyTraining(employee.id)
      .then((res) => { if (alive) setTraineeHasMaterials((res?.materials?.length ?? 0) > 0) })
      // فشل الطلب ما يصير يحبس الموظف — نخليه يدخل عادي
      .catch(() => { if (alive) setTraineeHasMaterials(false) })
    return () => { alive = false }
  }, [employee])

  // تحديث تلقائي كل نص ساعة + معالجة رجوع الموظف للتبويب بعد غياب طويل
  useAutoRefresh(!!employee)

  const toggleSidebar = () => {
    if (typeof window !== 'undefined' && window.innerWidth < 1024) setMobileOpen((o) => !o)
    else setCollapsed((c) => !c)
  }

  const setEmployee = (emp: Employee | null) => {
    // المالك (OWNER) لازم يشوف ويسوي كل شي مدير النظام (ADMIN) يسويه، وأكثر —
    // نطبّع role إلى 'ADMIN' حتى كل شرط role === 'ADMIN' بالواجهة يشتغل له
    // تلقائياً بدون تعديل كل مكان، ونحفظ الدور الحقيقي بـ actualRole للعرض
    // وللتحقق الحصري بصفحة المراقبة الخلفية.
    // 🔍 «تسجيل الخروج» بوضع الفحص يرجّع المالك لحسابه، مو لشاشة الدخول
    if (!emp && isStealthSession()) { api.inspectExit(); return }
    const normalized = emp && emp.role === 'OWNER' ? { ...emp, actualRole: 'OWNER' as const, role: 'ADMIN' as const } : emp
    setEmployeeState(normalized)
    if (normalized) {
      localStorage.setItem('currentEmployee', JSON.stringify(normalized))
    } else {
      serverLogout()
      localStorage.removeItem('currentEmployee')
      localStorage.removeItem('authToken')
    }
  }


  // نتحقق من هوية الموظف الحقيقية من السيرفر مرة وحدة عند فتح النظام —
  // هذا يصحح تلقائياً أي بيانات جلسة قديمة/معدَّلة (مثلاً بأدوات المطورين
  // بالمتصفح) بقيت محفوظة بذاكرة المتصفح المحلية من قبل، ويسجل خروج
  // الحساب تلقائياً إذا صار موقوف (SUSPENDED) بينما الجلسة القديمة لسه مفتوحة
  useEffect(() => {
    if (!employee) return
    api.getMe()
      .then((fresh) => setEmployee(fresh))
      .catch(() => setEmployee(null))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    // Clearing notifications when the user logs out is a guard-clause reset of local
    // state tied to the `employee` dependency, not a fetch; safe to keep as-is.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (!employee) { setNotifications([]); setUnreadCount(0); return }
    const load = () => api.getNotifications().then((r) => { setNotifications(r.notifications); setUnreadCount(r.unreadCount) }).catch(swallow)
    load()
    const stop = pollVisible(load, 60_000)
    // إشعار تذكير ماتركس يتعلّم مقروء لمن ينحل — العدد ينزل بعد الحفظ مباشرة.
    window.addEventListener('matrix-refresh', load)
    return () => { stop(); window.removeEventListener('matrix-refresh', load) }
  }, [employee])

  // ═══ إغلاق قائمة الإشعارات ═══
  //
  // ⚠️ بمستمع على المستند مو بحجاب شفاف فوگ الشاشة. الحجاب أسهل
  // بالكتابة بس يبلع كل تفاعل: التمرير ينضرب بيه فالصفحة تتجمّد،
  // وضغطة الجرس نفسه ما توصله.
  //
  // ⚠️ و`pointerdown` مو `click`: لو الموظف ضغط على زر ثاني بالصفحة،
  // الإغلاق يصير قبل ما ينفّذ الزر — فما تنسد الطريق على ضغطة وحدة.
  //
  // ⚠️ والتمرير يغلقها بعد: القائمة معلّقة بمكان الجرس، فلو الصفحة
  // تحركت وهي مفتوحة تبقى طايفة بالفراغ فوگ محتوى ما يخصّها.
  useEffect(() => {
    if (!notifOpen) return
    const close = () => setNotifOpen(false)
    const onDown = (e: PointerEvent) => {
      const t = e.target as Node
      if (notifPanelRef.current?.contains(t)) return
      if (notifBtnRef.current?.contains(t)) return   // الجرس يبدّل بنفسه
      close()
    }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') close() }
    document.addEventListener('pointerdown', onDown)
    window.addEventListener('keydown', onKey)
    // ⚠️ التمرير **جوّا اللوحة** ما يغلقها — وهذا عيب مقاس: القائمة
    // فيها `max-h-96 overflow-y-auto`، والمستمع بمرحلة الالتقاط چان
    // يغلقها على **أي** تمرير، يعني الموظف ما يكدر ينزل يقرا إشعاراته
    // إطلاقاً. الي يغلقها هو تمرير الصفحة وراها بس.
    const onScroll = (e: Event) => {
      const t = e.target as Node | null
      if (t && notifPanelRef.current?.contains(t)) return
      close()
    }
    // `true` = مرحلة الالتقاط: التمرير داخل `main` ما يوصل `window` بالفقاعة
    document.addEventListener('scroll', onScroll, true)
    return () => {
      document.removeEventListener('pointerdown', onDown)
      window.removeEventListener('keydown', onKey)
      document.removeEventListener('scroll', onScroll, true)
    }
  }, [notifOpen])

  const handleNotifClick = async (n: import('../api').Notification) => {
    if (!n.read) {
      try {
        await api.markNotificationRead(n.id)
        setNotifications((prev) => prev.map((x) => (x.id === n.id ? { ...x, read: true } : x)))
        setUnreadCount((c) => Math.max(0, c - 1))
      } catch { /* ignore */ }
    }
    // الإشعار بلا وجهة يخلي الموظف يدوّر بيده على الشاشة الي تخص الخبر —
    // وأحياناً ما يلكها أصلاً. كل نوع يوديه لمحله مباشرة.
    const target = notifTarget(n, canOpenPath)
    if (target) {
      setNotifOpen(false)
      navigate(target)
    } else {
      // بلا وجهة: النص كامل قدامه بدل ما «ما يصير شي»
      setNotifFull(n.message)
    }
  }

  const handleMarkAllRead = async () => {
    try {
      await api.markAllNotificationsRead()
      setNotifications((prev) => prev.map((x) => ({ ...x, read: true })))
      setUnreadCount(0)
    } catch { /* ignore */ }
  }

  useEffect(() => {
    // Guard-clause reset when logged out; not part of the fetch itself.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (!employee) { setEmployeePermissions([]); return }
    // 👑 ون بيس (11-10): صلاحيات المالك المنطاة لمدير النظام تجي كـ«owner:<فعل>»
    // ويا صلاحياته — حتى بنود وشاشات المالك الي انعطت إله تطلعله.
    Promise.all([
      api.getEmployeePermissions(employee.id).then((perms) => perms.map((p) => p.name)).catch(() => [] as string[]),
      employee.actualRole === 'ADMIN' || employee.role === 'ADMIN' ? api.getMyOwnerGrants().catch(() => [] as string[]) : Promise.resolve([] as string[]),
      api.getMyViewPermissions().catch(() => [] as string[]),
    ]).then(([perms, grants, view]) => setEmployeePermissions(expandOversight([...new Set([...perms, ...view]), ...grants.map((g) => 'owner:' + g)])))
  }, [employee])

  useEffect(() => {
    // Guard-clause reset when logged out; not part of the fetch itself.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (!employee) { setGpsServiceId(null); return }
    api.getServices()
      .then((services) => setGpsServiceId(services.find((s) => s.name === 'GPS')?.id || null))
      .catch(() => setGpsServiceId(null))
  }, [employee])

  useEffect(() => {
    const orgGroup = orgNavigationGroupForPath(location.pathname, { employee, permissions: employeePermissions, gpsServiceId, orgMemberships })
    const v2Group = v2GroupForPath(location.pathname)
    if (v2Group) queueMicrotask(() => setExpandedGroups((prev) => (prev[v2Group] ? prev : { ...prev, [v2Group]: true })))
    if (orgGroup) {
      // (11-02) بلا تغيير إذا مفتوحة أصلاً — كائن جديد بكل مرة چان يسوي حلقة رسم لا نهائية
      queueMicrotask(() => setExpandedGroups((prev) => (prev[orgGroup] ? prev : { ...prev, [orgGroup]: true })))
    }
    const autoExpand = (items: NavItem[]) => {
      items.forEach((item) => {
        if (item.children && hasActiveChild(item, location.pathname)) {
          const key = item.to || item.label
          setExpandedGroups((prev) => (prev[key] ? prev : { ...prev, [key]: true }))
          autoExpand(item.children)
        }
      })
    }
    autoExpand(navItems)
  }, [location.pathname, employee, employeePermissions, gpsServiceId, orgMemberships])

  if (!employee) {
    return (
      <SessionContext.Provider value={{ employee, setEmployee, permissions: employeePermissions, gpsServiceId }}>
        <Login />
      </SessionContext.Provider>
    )
  }

  // ═══ مركز القيادة ═══
  // نفس اليوزر دخل بباسورد ثاني → نظام ثاني بالكامل (فكرة PPSK).
  // ⚠️ الفصل الحقيقي بالسيرفر (توكن القيادة ينرفض على مسارات
  // الموظفين) — هذا الشرط للعرض بس، مو حماية.
  if (api.currentRealm() === 'command') {
    return (
      <CommandApp
        onExit={() => {
          localStorage.removeItem('authToken')
          localStorage.removeItem('authRealm')
          window.location.reload()
        }}
      />
    )
  }

  // موظف قيد التدريب: يشوف صفحة التدريب فقط، بدون أي وصول لباقي النظام.
  //
  // بس بشرط: لازم يكون المدير ناشر مواد تدريبية فعلاً. قبل، مجرد ما
  // ينتأشر الموظف «متدرب» ينحبس بشاشة مكتوب بيها «لا توجد مواد تدريبية
  // لهذه الخدمة بعد» — ما يشوف مهامه ولا يسجّل دوام ولا يسوي ولا شي،
  // وما عنده حتى شنو يدرس. حبس بلا فايدة.
  //
  // هسه: ما اكو مواد = ما اكو تدريب، والموظف يدخل النظام عادي. الحبس
  // يشتغل بس لمن المدير يحدد المواد — وهو صاحب القرار.
  // (دازاي 11-18) التدريب ما يحبس الموظف بعد — تنبيه بوقته (TrainingBanner) والشغل يبقى مفتوح.

  const role = employee?.role
  // «السكرتير» تطبيق مالك مستقل: يستعمل نفس الجلسة وحراسة الخادم، بس ما
  // يحمل القائمة أو هيدر نظام الموظفين. إبقاؤه داخل Layout ضروري حتى تبقى
  // SessionContext والجلسة الحقيقية موجودة، مو نسخة محلية قابلة للتلاعب.
  if (location.pathname === '/secretary') {
    return (
      <SessionContext.Provider value={{ employee, setEmployee, permissions: employeePermissions, gpsServiceId }}>
        <ErrorBoundary inline key={location.pathname}><Outlet /></ErrorBoundary>
      </SessionContext.Provider>
    )
  }
  // صاحب صلاحية monitoring يشوف قائمة المراقب نفسها — (ع) 10-16
  // (دازاي 11-29) «علي اركان مدير الرقابة والتدقيق وما يطلعله تصنيف المدراء بالقائمة»: الشاشات الي صارت
  // تبويبات بمكتب المراقب تنشال من القائمة **للمراقب الأصلي بس**. صاحب منصب (مدير/نائب) أخذ الرقابة
  // من الهيكل تطلعله بالقائمة الجانبية مباشرة.
  // (دازاي 11-29، بعدها) «المراقب صار مدير عمليات… كلشي لازم يطلع بالقائمة الجانبية»: ماكو إخفاء بعد —
  // الشاشات تبقى تبويبات بمكتب المراقب هم، بس ما تنشال من القائمة لأحد.
  const monitorDeskOnly = false
  // (دازاي 11-28) الأشياء الشخصية (دوامي، تقييمي) صارت بـ«ملفي الشخصي» — تنشال من القائمة للموظف.
  // الرابط يبقى شغّال (الحارس ما يتغيّر)، والمدير يبقى يشوفها لأنها عنده شاشات الكل.
  const personalOnly = !isAdminOrOwner(employee) && role !== 'MONITOR'
  const isVisible = (item: NavItem, unitGranted = false): boolean =>
    !(personalOnly && (item.to === '/attendance' || item.to === '/my-ranking')) &&
    isNavVisible(item, { employee, permissions: employeePermissions, gpsServiceId, orgMemberships }, unitGranted)
  // ⚠️ عزل شغل المراقب: عنصر ظاهر بصلاحية ممنوحة زيادة عن دوره، مو
  // من صميم شغله (الإشراف). يُشار له بشارة صغيرة بس — بلا نقل ولا
  // إخفاء، حتى ما تفترق القائمة عن الوصول الفعلي.
  const isExtra = (item: NavItem, unitGranted = false): boolean =>
    isExtraForMonitor(item, { employee, permissions: employeePermissions, gpsServiceId, orgMemberships }, unitGranted)
  // الفني العادي (مو ليدر): قائمته مسطّحة — تنستعمل بترتيب العرض تحت
  const isPlainTechnician = (role === 'TECHNICIAN' || role === 'TECHNICAL') && !employee?.isLeader

  // ═══ تنظيف الشجرة قبل العرض ═══
  //
  // القائمة كانت تتبنى مثل ما هي مكتوبة بالكود، فطلعت:
  //  • ٣٣ شاشة مكررة — نفس الصفحة تحت «الإدارة» ومرة ثانية تحت «الوحدات»
  //    (تدقيق الحسابات، الدوار، المشاريع، الحجوزات... كلها مرتين)
  //  • مجموعات بولد واحد: «إدارة المركبات ← إدارة المركبات»
  //  • تفرعات لخمس مستويات للوصول لشاشة وحدة
  //
  // بدل ما نحذف بالإيد عنصر عنصر (ويرجع الخلل أول ما ينضاف عنصر جديد)،
  // ننضّف بقاعدتين عامتين تشتغلن لحالهن على أي عنصر ينضاف بالمستقبل:
  //   ١. الشاشة تظهر بأول محل توصلها بيه بس — التكرار بعدها ينشال.
  //   ٢. المجموعة الي ما بقى بيها إلا ولد واحد تنفك، والولد يطلع بمحلها.
  type PrunedItem = DisplayNavItem

  // insideUnit: هل احنا جوّا وحدة إدارية؟ الوحدات مستثناة من قاعدة
  // «الشاشة تظهر بأول محل بس» — لأن محتواها كله موجود أصلاً تحت
  // «الإدارة»، فالقاعدة جانت تفرّغ الوحدات وتشيلها كاملة عن مدير
  // النظام. الوحدة باب مستقل يلمّ شغل قسم معيّن، مو تكرار.
  // تقرير ١ (A1/A2): الشاشة الي تطلع للشخص داخل وحدة عنده، ما تتكرر تحت «العمل».
  const unitPaths = new Set<string>()
  const collectUnit = (items: NavItem[], granted: boolean, inUnit: boolean) => {
    for (const it of items) {
      if (!isVisible(it, granted)) continue
      if (it.monitorMenuHide && monitorDeskOnly) continue
      const g = granted || (!!it.unitPermission && (role === 'ADMIN' || employeePermissions.includes(it.unitPermission)))
      if (it.children) collectUnit(it.children, g, inUnit || !!it.unitPermission)
      else if (inUnit && it.to) unitPaths.add(it.to)
    }
  }
  collectUnit(navItems, false, false)

  const prune = (items: NavItem[], unitGranted: boolean, seen: Set<string>, depth = 0, insideUnit = false): PrunedItem[] => {
    const out: PrunedItem[] = []
    for (const item of items) {
      if (!isVisible(item, unitGranted)) continue
      // ترتيب (ع) لقائمة المراقب: البند صار تبويباً بشاشة ثانية — ينشال من القائمة بس.
      if (item.monitorMenuHide && monitorDeskOnly) continue
      const granted =
        unitGranted ||
        (!!item.unitPermission && (role === 'ADMIN' || employeePermissions.includes(item.unitPermission)))

      if (item.divider) { out.push({ ...item, children: undefined, granted }); continue }

      if (item.children) {
        const kids = prune(item.children, granted, seen, depth + 1, insideUnit || !!item.unitPermission)
        if (!kids.length) continue
        // مجموعة بولد واحد = تفرع بلا فايدة: نطلّع الولد محلها.
        // بس مو بالمستوى الأول — هناك الولد يطلع يتيم بلا عنوان يدل
        // على وين هو (مثلاً «تقييم الأداء» طايح جنب «سياسة الخصوصية»).
        // قائمة الفني العادي مسطّحة بالكامل: مجموعات المستوى الأول تنفك
        // وأولادها يطلعون مباشرة. عنده ست شاشات بس، فأي تفرع فوقهن
        // ضغطة زايدة بلا فايدة.
        if (isPlainTechnician && depth === 0) { out.push(...kids); continue }
        if (depth > 0 && kids.length === 1 && !kids[0].divider) { out.push(kids[0]); continue }
        // بالمستوى الأول ما ننفك عموماً (الولد يطلع يتيم بلا عنوان يدل
        // على وين هو). الاستثناء: المجموعة الي ما بقى بيها إلا نفس شاشة
        // عنوانها — مثل «تصنيفي ← تصنيفي» لمن الموظف مو ليدر. هذي
        // تفرع على نفسها، تنفك.
        if (depth === 0 && kids.length === 1 && kids[0].to === item.to) { out.push(kids[0]); continue }
        out.push({ ...item, granted, children: kids })
        continue
      }

      // نفس الشاشة ما تتكرر — أول محل يوصلها هو محلها.
      // المفتاح يشمل الـ query لأن نفس الصفحة تشتغل شغلتين مختلفتين حسبه:
      // ‎/leader-invoices/new?mode=estimate‎ حساب استفساري ما ينحفظ، و
      // ‎/leader-invoices/new‎ فاتورة مربوطة بحجز.
      const key = item.to || ''
      if (!insideUnit) {
        if (key && unitPaths.has(key)) continue
        if (key && seen.has(key)) continue
        if (key) seen.add(key)
      }
      out.push({ ...item, children: undefined, granted })
    }
    // فاصل ما يتبعه ولا عنصر (مثلاً "── الوحدات ──" وكل الوحدات انشالت
    // لأن محتواها ظاهر فوق) ما إله معنى
    return out.filter((it, idx, arr) => {
      if (!it.divider) return true
      const next = arr[idx + 1]
      return !!next && !next.divider
    })
  }

  // (دازاي 11-01) مجموعة «الوحدات حسب الهيكل الجديد» = وحدات منصبه بس
  const orgAllowedUnits: Set<string> | null = (isAdminOrOwner(employee))
    ? null
    : new Set((orgMemberships ?? []).flatMap((m) => m.unitId
      ? [m.unitId]
      : Object.values(orgGroupUnit).filter((u) => u.startsWith(m.divisionId + '.'))))
  // insideUnit=true: شاشات المركز (المشاريع، العروض، السيتات) ساكنة جوه وحدات بقائمة الشركة، فما نشيلها كتكرار
  const pcItems = prune(PC_NAV, false, new Set<string>(), 0, true)
  const navCtx = { employee, permissions: employeePermissions, gpsServiceId, orgMemberships }
  const visibleItems = pc
    ? pcItems
    : navLayout === 'v2'
      ? organizeV2Navigation(prune(navItems, false, new Set<string>()), navCtx, orgUnitLabel)
      : organizeOrgNavigation(prune(navItems, false, new Set<string>()), orgAllowedUnits)

  const groupKeys = visibleItems.filter((i) => i.children).map((i) => i.to)
  const soleGroup = navLayout === 'v2' && !pc && groupKeys.length === 1 ? groupKeys[0] : undefined
  const toggle = (label: string) => setExpandedGroups((p) => ({ ...p, [label]: !(p[label] ?? label === soleGroup) }))

  // (المرحلة ٤) وجهة «شغلي» بشريط الموبايل: أول شاشة شغل ظاهرة بقائمته (مثل v2)
  const visiblePaths = new Set<string>()
  const collectPaths = (list: DisplayNavItem[]) => list.forEach((i) => (i.children ? collectPaths(i.children) : visiblePaths.add(i.to)))
  collectPaths(visibleItems)
  const workTab = ([
    { to: '/my-tasks', label: 'مهامي', icon: '🔧' },
    { to: '/bookings', label: 'الحجوزات', icon: '📋' },
    { to: '/projects', label: 'المشاريع', icon: '🏗️' },
    { to: '/attendance', label: 'دوامي', icon: '🕘' },
  ] as const).find((t) => visiblePaths.has(t.to))

  const gradientClass = roleGradient(employee.role)

  // unitGranted ينتقل للأولاد: لما الموظف عنده صلاحية الوحدة، كل صفحاتها
  // تنعرض له بدون فحص صلاحياتها التفصيلية.
  // العنصر وصلنا منضّف من prune — ما نفلتر ولا نحسب صلاحيات هنا من جديد.
  const badgeOf = (it: PrunedItem): number => it.children
    ? it.children.reduce((n, c) => n + badgeOf(c as PrunedItem), 0)
    : (courierBadges[it.to] || 0)
  const courierPill = (n: number) => n > 0
    ? <span title="شغل وجّهه المدير وما فتحته بعد" className="ms-auto rounded-full bg-red-600 px-1.5 text-[10px] font-extrabold leading-4 text-white shadow">{n}</span>
    : null
  const renderNavItem = (rawItem: PrunedItem, depth: number = 0): React.ReactNode => {
    // اسم البند حسب الي يشوفه — `labelFor` تبدّل الاسم وبس، ما تفتح
    // ولا تقيّد ولا تبدّل المسار.
    const item: PrunedItem = rawItem.labelFor
      ? { ...rawItem, label: rawItem.labelFor({ employee, permissions: employeePermissions, gpsServiceId }) }
      : rawItem
    // ⚠️ صلاحية ممنوحة زيادة عن دور المراقب — شارة بصرية بس، بلا
    // تأثير على الظهور أو الترتيب.
    const extra = !item.divider && isExtra(item, item.granted)

    if (item.divider) {
      // عنوان قسم بسيط (بلا خطوط) مقابل الفاصل الي يفصل مجموعتين
      if (item.plain) {
        if (collapsed) return <div key={item.to || item.label} className="my-2 h-px bg-white/10" />
        return (
          <p key={item.to || item.label} className="mb-1 mt-2.5 px-2 text-[9.5px] font-bold tracking-wide text-white/55">
            {item.label}
          </p>
        )
      }
      return (
        <div key={item.to || item.label} className="my-2 flex items-center gap-2 px-1">
          <span className="h-px flex-1 bg-white/20" />
          {!collapsed && <span className="text-[11px] font-bold text-white/50">{item.label}</span>}
          <span className="h-px flex-1 bg-white/20" />
        </div>
      )
    }

    if (item.children) {
      const kids = item.children
      // (المرحلة ٣) قائمة v2 بقسم واحد (الفني: «أنا» بس) — مفتوح من البداية
      const open = expandedGroups[item.to || item.label] ?? (item.to === soleGroup)
      const active = hasActiveChild(item, location.pathname)

      if (depth === 0) {
        return (
          <div key={item.to || item.label}>
            <button
              onClick={() => toggle(item.to || item.label)}
              className={`group relative flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-[13px] font-bold transition-all duration-300 ${
                active
                  ? 'bg-gradient-to-l from-[#2563eb] to-[#1e40af] text-white shadow-[0_0_18px_rgba(59,130,246,0.45)] ring-1 ring-sky-400/40'
                  : 'bg-white/[0.04] text-blue-100/70 hover:bg-white/[0.08] hover:text-white hover:shadow-[0_0_12px_rgba(59,130,246,0.18)]'
              }`}
            >
              {active && <span className="absolute left-0 top-1/2 h-5 w-[3px] -translate-y-1/2 rounded-r-full bg-sky-300 shadow-[0_0_10px_2px_rgba(125,211,252,0.9)]" />}
              {!collapsed && (
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"
                  className={`ml-0.5 transition-transform duration-300 ${open ? 'rotate-180' : ''}`} style={{ flexShrink: 0 }}>
                  <polyline points="6 9 12 15 18 9"/>
                </svg>
              )}
              {!collapsed && <span className="flex-1 text-right">{item.label}</span>}
              {!collapsed && courierPill(badgeOf(item))}
              {/* الأيقونة بمربّع — نفس التصميم: صندوق صغير بحافة دائرية
                  يميّز العنصر النشط ويخلي الأيقونات على خط واحد. */}
              <span className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-md transition-all duration-300 ${
                active ? 'bg-white/25 text-white' : 'bg-white/[0.07] text-blue-100/70 group-hover:bg-white/[0.12]'
              }`}>{item.icon}</span>
            </button>
            {open && !collapsed && (
              <div className="mt-1 flex flex-col gap-1 rounded-lg bg-black/25 p-1 animate-in">
                {kids.map(child => renderNavItem(child, 1))}
              </div>
            )}
          </div>
        )
      }

      return (
        <div key={item.to || item.label}>
          <button
            onClick={() => toggle(item.to || item.label)}
            className={`group flex w-full items-center gap-2 rounded-lg px-3 py-2 text-[13px] font-bold transition-all duration-200 ${
              active ? 'bg-white/[0.08] text-white' : 'text-slate-400 hover:bg-white/[0.04] hover:text-slate-200'
            }`}
          >
            <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"
              className={`transition-transform duration-300 ${open ? 'rotate-180' : ''}`} style={{ flexShrink: 0 }}>
              <polyline points="6 9 12 15 18 9"/>
            </svg>
            <span className="flex-1 text-right">{item.label}</span>
            {courierPill(badgeOf(item))}
            {active && <span className="h-1.5 w-1.5 rounded-full bg-emerald-400 animate-pulse" style={{ flexShrink: 0 }}/>}
          </button>
          {open && (
            <div className="mr-4 flex flex-col gap-0.5 border-r border-white/[0.06] pr-2">
              {kids.map(child => renderNavItem(child, 2))}
            </div>
          )}
        </div>
      )
    }

    // Leaf
    if (depth === 0) {
      // بنود لوحتي مدير النظام نفس المسار «/» ويفرّقهن ?board= — NavLink
      // يقارن المسار بس، فبدون هذا الاثنين يضوون سوا.
      const boardOf = (to: string) => new URLSearchParams(to.split('?')[1] || '').get('board')
      const active = (isActive: boolean) => {
        if (!item.to.includes('?board=')) return isActive
        const cur = new URLSearchParams(location.search).get('board') || 'follow'
        return location.pathname === '/' && boardOf(item.to) === cur
      }
      return (
        <NavLink key={item.to} to={item.to} end={item.end}
          className={({ isActive: rawActive }) => { const isActive = active(rawActive); return (
            `group relative flex items-center gap-2 rounded-lg px-2 py-1.5 text-[13px] font-bold transition-all duration-300 ${
              isActive
                ? 'bg-gradient-to-l from-[#2563eb] to-[#1e40af] text-white shadow-[0_0_18px_rgba(59,130,246,0.45)] ring-1 ring-sky-400/40'
                : 'bg-white/[0.04] text-blue-100/70 hover:bg-white/[0.08] hover:text-white hover:shadow-[0_0_12px_rgba(59,130,246,0.18)]'
            }`) }
          }>
          {({ isActive: rawActive }) => { const isActive = active(rawActive); return (
            <>
              {/* شريط أزرق على الحافة اليسرى للعنصر النشط */}
              {/* شعاع الإنارة على الحافة: يمشي مع العنصر النشط */}
              {isActive && <span className="absolute left-0 top-1/2 h-5 w-[3px] -translate-y-1/2 rounded-r-full bg-sky-300 shadow-[0_0_10px_2px_rgba(125,211,252,0.9)]" />}
              {!collapsed && (
                <span className="flex flex-1 items-center gap-1.5 text-right">
                  {item.label}
                  {extra && (
                    <span title="صلاحية إضافية عن دورك الأساسي كمراقب"
                      className="rounded-full bg-amber-400/20 px-1.5 py-0.5 text-[9px] font-bold text-amber-200 ring-1 ring-amber-300/40">
                      إضافية
                    </span>
                  )}
                  {courierPill(badgeOf(item))}
                </span>
              )}
              <span className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-md transition-all duration-300 ${
                isActive ? 'bg-white/25 text-white' : 'bg-white/[0.07] text-blue-100/70 group-hover:bg-white/[0.12]'
              }`}>{item.icon}</span>
            </>
          ) }}
        </NavLink>
      )
    }

    // Leaf مباشرة تحت مجموعة رئيسية (زي "الإدارة") — نفس شكل عناوين المجموعات
    // الشقيقة (بولد وأبيض) حتى ما توهم إنها ابن تابع لمجموعة ثانية فوقها.
    if (depth === 1) {
      return (
        <NavLink key={item.to} to={item.to} end={item.end}
          className={({ isActive }) =>
            `group flex items-center gap-2 rounded-lg px-3 py-2 text-[13px] font-bold transition-all duration-200 ${
              isActive ? 'bg-white/[0.08] text-white' : 'text-slate-300 hover:bg-white/[0.04] hover:text-white'
            }`
          }>
          {({ isActive }) => (
            <>
              <span className="flex flex-1 items-center gap-1.5 text-right">
                {item.label}
                {extra && (
                  <span title="صلاحية إضافية عن دورك الأساسي كمراقب"
                    className="rounded-full bg-amber-400/20 px-1.5 py-0.5 text-[9px] font-bold text-amber-200 ring-1 ring-amber-300/40">
                    إضافية
                  </span>
                )}
                {courierPill(badgeOf(item))}
              </span>
              {isActive && <span className="h-1.5 w-1.5 rounded-full bg-emerald-400 animate-pulse" style={{ flexShrink: 0 }}/>}
            </>
          )}
        </NavLink>
      )
    }

    // ── بند داخل مجموعة ──
    // نقطة زرقاء صغيرة بدل الخط الجانبي: تربط البند بمجموعته بلمحة
    // وتخلي العنصر النشط يبيّن بلا ما ياخذ لون كامل يزاحم عنوان
    // المجموعة فوقه.
    return (
      <NavLink key={item.to} to={item.to} end={item.end}
        className={({ isActive }) =>
          `group flex items-center gap-2 rounded-md px-2.5 py-1.5 text-right text-[12px] transition-all duration-300 ${
            isActive
              ? 'bg-sky-500/25 font-bold text-white shadow-[0_0_12px_rgba(56,189,248,0.35)] ring-1 ring-sky-400/30'
              : 'bg-white/[0.03] font-medium text-blue-100/55 hover:bg-white/[0.08] hover:text-blue-100/85'
          }`
        }>
        {({ isActive }) => (
          <>
            <span className={`h-1.5 w-1.5 shrink-0 rounded-full transition-all duration-300 ${
              isActive ? 'bg-sky-300 shadow-[0_0_8px_2px_rgba(125,211,252,0.8)]' : 'bg-white/20 group-hover:bg-white/40'
            }`} />
            <span className="flex flex-1 items-center gap-1.5 text-right">
              {item.label}
              {extra && (
                <span title="صلاحية إضافية عن دورك الأساسي كمراقب"
                  className="rounded-full bg-amber-400/20 px-1.5 py-0.5 text-[9px] font-bold text-amber-200 ring-1 ring-amber-300/40">
                  إضافية
                </span>
              )}
              {courierPill(badgeOf(item))}
            </span>
          </>
        )}
      </NavLink>
    )
  }

  return (
    <SessionContext.Provider value={{ employee, setEmployee, permissions: employeePermissions, gpsServiceId }}>
      {/* سياسة الخصوصية: تنعرض أول دخول ولما تنضاف نقاط جديدة */}
      <PrivacyPolicyGate />
      {notifFull && (
        <Modal onClose={() => setNotifFull(null)} size="md" layer="z-[80]" bodyClassName="p-5 text-sm leading-relaxed text-slate-800">
            <p className="whitespace-pre-wrap">{notifFull}</p>
            <button type="button" onClick={() => setNotifFull(null)} className="mt-4 w-full rounded-xl bg-[#0f2040] py-2 font-bold text-white">تمام</button>
        </Modal>
      )}
      <div dir="ltr" className={`app-shell flex bg-[#f0f4f9]${pc ? ' pc-mode' : ''}`}>

        {/* ===== Main Area ===== */}
        <div dir="rtl" className="flex min-w-0 flex-1 flex-col">
          {/* Top Header — Glass effect */}
          <header className="sticky top-0 z-40 flex h-16 items-center justify-between border-b border-slate-200/60 bg-white/80 backdrop-blur-xl px-3 sm:px-5 lg:px-8">
            <div className="flex items-center gap-2 sm:gap-3">
              <button
                onClick={toggleSidebar}
                className="flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-lg text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600"
              >
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <line x1="3" y1="6" x2="21" y2="6"/><line x1="3" y1="12" x2="15" y2="12"/><line x1="3" y1="18" x2="21" y2="18"/>
                </svg>
              </button>
              <div className="hidden h-8 w-px bg-slate-200 sm:block"/>
              {/* (11-07) بموبايل ٣٧٥ الشريط چان يطلع ٢٢٠px برا الحافة — الجرس والصورة والوضع الليلي ما ينوصلون.
                  العنوان موجود بالقائمة الجانبية، فيختفي تحت ٤٨٠. */}
              <span className="hidden truncate text-sm font-extrabold text-[#0f2040] tracking-tight min-[480px]:inline sm:text-lg">نظام شركة الأماني</span>
            </div>
            <div className="flex items-center gap-1 sm:gap-3">
              <div className="relative">
                <button
                  onClick={() => setSettingsOpen((o) => !o)}
                  className="flex h-10 w-10 items-center justify-center rounded-full text-slate-400 transition-all hover:bg-slate-100 hover:text-slate-600"
                  title="الإعدادات"
                >
                  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                    <circle cx="12" cy="12" r="3"/>
                    <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.6a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09A1.65 1.65 0 0 0 15 4.6a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>
                  </svg>
                </button>
                {settingsOpen && <SettingsPanel onClose={() => setSettingsOpen(false)} />}
              </div>
              {/* ═══ التنبيهات الحيّة ═══
                  «أريد توصل إشعارات لأجهزتهم وإشعارات للحاسبات».
                  الزر يطلع لمن ما ينطلب الإذن بعد — وبعدها يختفي. */}
              <LiveAlerts />
              {/* 🆘 بلاغ مشكلة بالنظام — لكل موظف (دازاي 11-05) */}
              <ReportProblemButton />
              {/* 💡 عندي فكرة — لكل موظف (دازاي 11-21، كايزن) */}
              <IdeaButton />
              {/* 🔍 البحث بكل النظام — شاشات (ويا طريقها)، حجوزات، زبائن، موظفين. Ctrl+K */}
              <GlobalSearch />
              {/* عين ماتركس — تتابع وتنتبه لكل إجراء، ولونها حسب الدور والحالة */}
              <MatrixEye />
              {/* رسول ماتركس — عين المدير تجي تسلّم الشغل الموجّه (ع 10-13) */}
              <MatrixCourier />
              {/* عدّاد ساعات البيت — لصاحب الصلاحية، بكل الشاشات */}
              <RemoteTimerChip />
              {/* الوضع الليلي — اختياره ينحفظ بالجهاز */}
              {/* بالموبايل ينتقل للوحة الإعدادات (11-07) */}
              <div className="hidden sm:block"><ThemeToggle /></div>
              <div className="relative">
                <button
                  ref={notifBtnRef}
                  onClick={() => setNotifOpen((o) => !o)}
                  aria-expanded={notifOpen}
                  aria-label={`الإشعارات${unreadCount > 0 ? ` — ${unreadCount} غير مقروء` : ''}`}
                  className="relative flex h-10 w-10 items-center justify-center rounded-xl text-slate-400 transition-all hover:bg-slate-100 hover:text-slate-600"
                >
                  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                    <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9M13.73 21a2 2 0 0 1-3.46 0"/>
                  </svg>
                  {unreadCount > 0 && (
                    <span className="absolute -top-0.5 -left-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-red-600 px-1 text-[10px] font-bold text-white">
                      {unreadCount > 9 ? '9+' : unreadCount}
                    </span>
                  )}
                </button>
                {notifOpen && (
                  <>
                    {/* ⚠️ ماكو حجاب شفاف يغطّي الشاشة — الإغلاق يصير
                        بمستمع على المستند (تحت). الحجاب چان يبلع كل شي:
                        عجلة الماوس تنضرب بيه فالصفحة تتجمّد ورا القائمة
                        («تضل فوگ» والموظف يظن النظام علّق)، وحتى ضغطة
                        الجرس نفسه ما توصله فما يكدر يغلقها من نفس الزر.
                        ⚠️ ظل قوي وحلقة: بلاهن اللوحة بيضة على خلفية
                        فاتحة بلا فصل، فتبين ملزوقة بالصفحة مو طايفة
                        فوگها.
                        ⚠️ وبالموبايل تنشدّ للحافتين: الجرس بحافة الشاشة،
                        و`left-0` چانت تطلّعها برّا الحافة. */}
                    <div
                      ref={notifPanelRef}
                      className="absolute top-12 z-50 w-80 overflow-hidden rounded-2xl bg-white shadow-2xl ring-1 ring-slate-900/10 max-sm:fixed max-sm:inset-x-3 max-sm:w-auto sm:left-0"
                    >
                      <div className="flex items-center justify-between border-b border-slate-100 px-4 py-3">
                        <span className="text-sm font-bold text-slate-800">الإشعارات</span>
                        {unreadCount > 0 && (
                          <button onClick={handleMarkAllRead} className="text-xs font-medium text-brand-600 hover:underline">تحديد الكل كمقروء</button>
                        )}
                      </div>
                      {/* (ع) 11-08: إشعارات حقيقية على الموبايل */}
                      <PushToggle />
                      <div className="max-h-96 overflow-y-auto">
                        {notifications.length === 0 && (
                          <p className="px-4 py-6 text-center text-sm text-slate-400">لا توجد إشعارات</p>
                        )}
                        {notifications.map((n) => (
                          <button
                            key={n.id}
                            onClick={() => handleNotifClick(n)}
                            className={`block w-full border-b border-slate-50 px-4 py-3 text-right text-sm transition-colors hover:bg-slate-50 ${n.read ? 'text-slate-500' : 'bg-brand-50/50 font-medium text-slate-800'}`}
                          >
                            <p>{n.message}</p>
                            <div className="mt-1 flex items-center justify-between">
                              <span className="text-[11px] text-slate-400">{new Date(n.createdAt).toLocaleString('ar-IQ')}</span>
                              {/* سهم يبيّن إن الإشعار ينفتح على شاشة */}
                              {notifTarget(n, canOpenPath) && (
                                <span className="text-[11px] font-bold text-brand-600">افتحها ←</span>
                              )}
                            </div>
                          </button>
                        ))}
                      </div>
                    </div>
                  </>
                )}
              </div>
              {/* (دازاي 11-28) الضغط على الاسم = ملفي الشخصي */}
              <div role="button" tabIndex={0} title="ملفي الشخصي" onClick={() => navigate('/profile')}
                onKeyDown={(e) => { if (e.key === 'Enter') navigate('/profile') }}
                className="flex cursor-pointer items-center gap-2 rounded-xl bg-slate-50/80 px-2 py-1.5 transition-colors hover:bg-slate-100 sm:gap-3 sm:px-3">
                <div className="hidden text-left sm:block">
                  <p className="text-sm font-bold text-slate-800">{employee.name}</p>
                  <p className="text-[11px] text-slate-400">{orgTitle ?? roleLabel(employee.actualRole || employee.role)}</p>
                </div>
                <div className={`relative flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-xl bg-gradient-to-br ${gradientClass} text-sm font-bold text-white shadow-md sm:h-10 sm:w-10`}>
                  {employee.attendanceIcon || employee.name.charAt(0)}
                  <span className="absolute -bottom-0.5 -left-0.5 h-3 w-3 rounded-full border-2 border-white bg-emerald-500"/>
                </div>
              </div>
            </div>
          </header>

          <InstallBanner />
          {/* شريط الإعلانات — يشوفه كل موظف تحت الهيدر مباشرة */}
          <AnnouncementTicker />
          <LastBookingPrompt />
          <AutoCheckoutPrompt />
          <JustificationPrompt />
          <WorkGate />

          {/* Content */}
          <main className="min-w-0 flex-1 overflow-x-hidden overflow-y-auto p-3 pb-24 sm:p-5 sm:pb-24 lg:p-8">
            <InspectBar />
            <MyExamBanner />
            <TrainingBanner hasMaterials={traineeHasMaterials} />
            {/* خطأ بشاشة وحدة يبقى بيها — القائمة تبقى شغّالة */}
            <GlobalBack path={location.pathname} />
            <GlobalBackContext.Provider value={true}>
            <ErrorBoundary inline key={location.pathname}>
              {/* حارس الرابط: نفس قرار القائمة — الشاشة الي ما تطلعلك بالقائمة ما تنفتح بالرابط */}
              {employee?.actualRole !== 'OWNER' && isPathAllowed(location.pathname, { employee, permissions: employeePermissions, gpsServiceId, orgMemberships }) === false
                ? <NoAccess />
                : <AttendanceGate><Outlet /></AttendanceGate>}
            </ErrorBoundary>
            <MatrixChatBubble />
            </GlobalBackContext.Provider>
          </main>
        </div>

        {/* (المرحلة ٤ — 12-10) الموبايل مثل v2: أهم أربع وجهات تحت الإبهام، والباقي بـ«القائمة» */}
        {!pc && (
          <nav aria-label="التنقل السريع" dir="rtl"
            className="fixed inset-x-0 bottom-0 z-40 grid grid-cols-4 border-t border-slate-200 bg-white/95 pb-[env(safe-area-inset-bottom)] backdrop-blur lg:hidden">
            {[
              { to: '/', label: 'الرئيسية', icon: '🏠' },
              ...(workTab ? [workTab] : []),
            ].map((t) => (
              <NavLink key={t.to} to={t.to} end
                className={({ isActive }) => `flex flex-col items-center gap-0.5 py-2 text-[11px] font-bold ${isActive ? 'text-[#1e40af]' : 'text-slate-500'}`}>
                <span className="text-lg leading-none" aria-hidden>{t.icon}</span>{t.label}
              </NavLink>
            ))}
            {!workTab && <span />}
            <button onClick={() => { window.scrollTo({ top: 0 }); setNotifOpen(true) }}
              className="relative flex flex-col items-center gap-0.5 py-2 text-[11px] font-bold text-slate-500">
              <span className="text-lg leading-none" aria-hidden>🔔</span>الإشعارات
              {unreadCount > 0 && <span className="absolute right-1/2 top-1 translate-x-4 rounded-full bg-red-600 px-1 text-[9px] font-bold leading-4 text-white">{unreadCount > 9 ? '9+' : unreadCount}</span>}
            </button>
            <button onClick={() => setMobileOpen(true)} aria-expanded={mobileOpen}
              className="flex flex-col items-center gap-0.5 py-2 text-[11px] font-bold text-slate-500">
              <span className="text-lg leading-none" aria-hidden>☰</span>القائمة
            </button>
          </nav>
        )}

        {/* Mobile backdrop */}
        {mobileOpen && (
          <div onClick={() => setMobileOpen(false)} className="fixed inset-0 z-40 bg-black/40 lg:hidden" />
        )}

        {/* ===== Right Sidebar — Premium ===== */}
        <aside
          dir="rtl"
          // ⚠️ isolate + overflow-hidden: هالة الضوء تحت مطلقة الموضع،
          // وبدونهن تطلع برّا القائمة وتغطي محتوى الصفحة.
          className={`app-sidebar glossy-dark isolate fixed inset-y-0 right-0 z-50 flex flex-col overflow-hidden bg-[#0f2040] transition-transform duration-300 ease-in-out lg:sticky lg:top-0 lg:z-auto lg:h-auto lg:translate-x-0 ${
            mobileOpen ? 'translate-x-0' : 'translate-x-full'
          }`}
          style={{ width: collapsed ? 72 : 270, minWidth: collapsed ? 72 : 270 }}
        >
          {/* ═══ هالة الإنارة ═══
              ضوء أزرق خفيف ينزل من أعلى القائمة، يعطيها العمق الي
              بالتصميم بدل الكحلي المسطّح.
              ⚠️ pointer-events-none: طبقة زينة، وبدونها تبلع ضغطات
              أول بندين بالقائمة. */}
          <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-72 bg-[radial-gradient(120%_70%_at_50%_0%,rgba(56,120,255,0.28),transparent_70%)]" />

          {/* Logo */}
          <div className={`flex items-center ${collapsed ? 'justify-center' : 'justify-center gap-3'} px-4 py-5`}>
            {/* شعار الشركة الحقيقي بدل المكعّب العام.
                ⚠️ على خلفية بيضا: الشعار أزرق غامق، وعلى خلفية القائمة
                الكحلية ما يبيّن — نفس اللونين تقريباً. */}
            <div className="relative flex h-11 w-11 items-center justify-center rounded-xl bg-white shadow-lg shadow-blue-900/40">
              <img src={`${import.meta.env.BASE_URL}favicon.png?v=3`} alt="شعار شركة الأماني" className="h-8 w-8 object-contain" />
              <span className="absolute -top-1 -left-1 h-3 w-3 rounded-full border-2 border-[#0f2040] bg-emerald-400"/>
            </div>
            {!collapsed && (
              <div>
                <p className="text-sm font-extrabold text-white tracking-tight">{pc ? 'مركز المشاريع' : 'الأماني'}</p>
                <p className="text-[10px] text-blue-300/75 font-medium">{pc ? 'المقاولات · المشاريع · الأملاك' : 'Management System'}</p>
              </div>
            )}
          </div>

          {/* User card */}
          {!collapsed ? (
            <div className="mx-3 mb-4 overflow-hidden rounded-2xl bg-gradient-to-br from-white/[0.08] to-white/[0.03] p-4 shadow-[inset_0_0_0_1px_rgba(255,255,255,0.06)]">
              <div className="flex items-center gap-3">
                <div className="flex-1 cursor-pointer text-right" role="button" tabIndex={0} title="ملفي الشخصي" onClick={() => navigate('/profile')}>
                  <p className="text-sm font-bold text-white">{employee.name}</p>
                  <p className="text-[11px] text-blue-300/80">{orgTitle ?? roleLabel(employee.actualRole || employee.role)}</p>
                </div>
                {/* ═══ صورة الموظف — عرض بس ═══
                    «اقفلها بيد الإدارة بس».
                    ⚠️ والسيرفر كان يفرضها من الأصل: تعديل بيانات
                    الموظف (`PUT /employees/{id}`) محصور بمدير النظام،
                    فزر الرفع هنا چان يفشل بـ٤٠٣ لأي موظف عادي —
                    يعني زر يوعد بشي ما يكدر يسويه. الصورة تنضاف من
                    شاشة الموظفين، وهنا تنشاف وتنفتح بس. */}
                <div className="relative">
                  <EmployeeAvatar
                    name={employee.name}
                    photoUrl={employee.photoUrl}
                    size="md"
                    rounded="xl"
                  />
                  <span className="pointer-events-none absolute -bottom-0.5 -left-0.5 h-3 w-3 rounded-full border-2 border-[#0f2040] bg-emerald-400"/>
                </div>
              </div>
              <div className="mt-3 flex items-center gap-2">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400 animate-pulse"/>
                <span className="text-[10px] text-emerald-400/80 font-medium">متصل الآن</span>
                <span className={`mr-auto rounded-full bg-gradient-to-l ${gradientClass} px-2.5 py-0.5 text-[10px] font-bold text-white shadow-sm`}>
                  {orgTitle ?? roleLabel(employee.actualRole || employee.role)}
                </span>
              </div>
            </div>
          ) : (
            <div className="mx-auto mb-3">
              <div className="relative">
                <EmployeeAvatar name={employee.name} photoUrl={employee.photoUrl} size="md" rounded="xl" />
                <span className="pointer-events-none absolute -bottom-0.5 -left-0.5 h-2.5 w-2.5 rounded-full border-2 border-[#0f2040] bg-emerald-400"/>
              </div>
            </div>
          )}

          {/* Divider */}
          <div className="mx-4 mb-2 h-px bg-gradient-to-l from-transparent via-white/10 to-transparent"/>

          {/* Nav */}
          <nav className="flex flex-1 flex-col gap-1 overflow-y-auto px-2.5 pb-3 scrollbar-thin">
            {/* (12-10) التنقل بين نظام الشركة ومركز المشاريع — يطلع بس لمن إله شاشة بالمركز غير النظرة العامة */}
            {(pc || pcItems.length > 1) && (
              <button
                type="button"
                className={`pc-switch mb-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-bold ${collapsed ? 'justify-center' : ''}`}
                onClick={() => { setPc(!pc); navigate(pc ? '/' : '/pc') }}
                title={pc ? 'رجوع لنظام الشركة' : 'مركز المشاريع'}
              >
                <span aria-hidden>{pc ? '🏢' : '◆'}</span>{!collapsed && (pc ? 'نظام الشركة' : 'مركز المشاريع')}
              </button>
            )}
            {visibleItems.map(item => renderNavItem(item, 0))}
            {/* (12-10) روابط المالك الإضافية تخص نظام الشركة — بمركز المشاريع القائمة قائمته بس */}
            {!pc && (<>
            {employee.actualRole === 'OWNER' && (
              <NavLink
                to="/owner-security"
                className={({ isActive }) =>
                  `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                👁️ لوحة المراقبة الخلفية
              </NavLink>
            )}
            {/* النسخ الاحتياطية: للمالك وحده — actualRole مو role، لأن
                role يتطبّع لـ'ADMIN' فوق وهذا يكشفها لكل مدير */}
            {/* ⚠️ «الطلبات» انشالت من هنا — صارت بطاقة بالواجهة
                الرئيسية جنب «جردي». الموظف يفتح النظام ويشوفها
                قدامه، بدل ما ينزّل بالقائمة الجانبية يدوّر عليها.
                (المسار ‎/letters‎ باقي شغّال لمن عنده رابط مباشر.) */}
            {employee.actualRole === 'OWNER' && (
              <NavLink
                to="/command-code"
                className={({ isActive }) =>
                  `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                🔐 رمز مركز القيادة
              </NavLink>
            )}
            {employee.actualRole === 'OWNER' && (
              <NavLink
                to="/owner-backups"
                className={({ isActive }) =>
                  `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                🔐 النسخ الاحتياطية
              </NavLink>
            )}
            {(employee.actualRole === 'OWNER' || employee.actualRole === 'ADMIN') && (
              <NavLink
                to="/owner-settings"
                className={() => {
                  const on = ['/owner-settings', '/owner-settings-score', '/owner-settings-solar', '/owner-money-audit', '/owner-money-split', '/owner-costs', '/service-invoice-options'].some((x) => location.pathname.startsWith(x))
                  return `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    on ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }}
              >
                ⚙️ الإعدادات (الفلوس والحسابات)
              </NavLink>
            )}
            {employee.actualRole === 'OWNER' && (
              <NavLink
                to="/owner-integrity"
                className={({ isActive }) =>
                  `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                🩺 سلامة البيانات
              </NavLink>
            )}
            {employee.actualRole === 'OWNER' && (
              <NavLink
                to="/owner-deleted"
                className={({ isActive }) =>
                  `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                🗑️ المحذوفات
              </NavLink>
            )}
            {employee.actualRole === 'OWNER' && (
              <NavLink
                to="/assistant-conversations"
                className={({ isActive }) =>
                  `mt-1 flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                💬 محادثات المساعد الذكي
              </NavLink>
            )}
            </>)}
          </nav>

          {/* سياسة الخصوصية — قراءة متاحة لكل موظف بدون أي صلاحية، ثابتة فوق
              زر تسجيل الخروج. إضافة/تعديل النقاط شي ثاني تماماً: صلاحية
              "privacy_policy_manage" وتظهر داخل وحدة الرقابة. */}
          <div className="mx-3 mt-1">
            <NavLink
              to="/privacy-policy"
              className={({ isActive }) =>
                `flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                  isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                }`
              }
            >
              {collapsed ? '🔒' : '🔒 سياسة الخصوصية'}
            </NavLink>
          </div>

          {/* لوحة الإعلانات — ثابتة بالأسفل تحت سياسة الخصوصية، مو داخل
              أي وحدة، لأنها تخص المالك ومدير النظام وحدهم. */}
          {(role === 'ADMIN' || role === 'OWNER') && (
            <div className="mx-3 mt-1">
              <NavLink
                to="/announcements"
                className={({ isActive }) =>
                  `flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                    isActive ? 'bg-white/10 text-white' : 'text-white/60 hover:bg-white/5 hover:text-white'
                  }`
                }
              >
                {collapsed ? '📢' : '📢 لوحة الإعلانات'}
              </NavLink>
            </div>
          )}

          {/* (المرحلة ٤ — 12-10) تثبيت التطبيق على الهاتف */}
          {!pc && <InstallAppButton collapsed={collapsed} />}

          {/* (المرحلة ٣ — 12-10) التبديل بين قائمة v2 والقائمة السابقة أثناء الانتقال */}
          {!pc && !collapsed && (
            <div className="mx-3 mt-1">
              <button
                onClick={() => {
                  const next = navLayout === 'v2' ? 'classic' : 'v2'
                  localStorage.setItem(NAV_LAYOUT_KEY, next)
                  setNavLayout(next)
                }}
                className="flex w-full items-center gap-3 rounded-xl px-3 py-2 text-xs font-medium text-white/45 transition-colors hover:bg-white/5 hover:text-white"
              >
                {navLayout === 'v2' ? '↩️ عرض القائمة السابقة' : '✨ عرض القائمة الجديدة'}
              </button>
            </div>
          )}

          {/* Logout */}
          <div className="mx-3 mb-3 mt-1">
            <div className="h-px bg-gradient-to-l from-transparent via-white/10 to-transparent mb-3"/>
            <button onClick={() => setEmployee(null)}
              className="group flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-red-300/80 transition-all duration-200 hover:bg-red-500/10 hover:text-red-300">
              {!collapsed && <span className="flex-1 text-right">تسجيل الخروج</span>}
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="opacity-60 group-hover:opacity-100 transition-opacity">
                <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9"/>
              </svg>
            </button>
          </div>
        </aside>
      </div>
    </SessionContext.Provider>
  )
}

function NoAccess() {
  return (
    <div className="mx-auto mt-10 flex max-w-md flex-col items-center gap-3 rounded-2xl border border-red-200 bg-red-50 p-8 text-center">
      <span className="text-4xl">🚫</span>
      <p className="text-lg font-bold text-red-700">لا تملك صلاحية الوصول إلى هذه الشاشة</p>
      <p className="text-sm text-red-500">إذا كنت تحتاجها في عملك، فاطلب الصلاحية من إدارة النظام.</p>
    </div>
  )
}
