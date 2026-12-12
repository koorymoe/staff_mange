import { useCallback, useEffect, useMemo, useState } from 'react'
import { Navigate, Route, Routes, useNavigate } from 'react-router-dom'
import { api, ApiError, put, post, SESSION_EXPIRED } from './lib/api'
import { clearMyPhoto } from './ui/myPhoto'
import { stopFieldQueue } from './ui/fieldQueue'
import { applyTheme, SessionCtx, type Session } from './lib/session'
import { pagesFor } from './lib/pages'
import type { Account, Capability, MenuItem, Profile } from './lib/types'
import { Toasts, toast } from './ui/toast'
import { Loading } from './ui/kit'
import Shell from './Shell'
import Login from './pages/Login'
import Home from './pages/Home'
import NotFound from './pages/NotFound'
import { MyProfile, MyPositions, MyCapabilities, ChangePassword } from './pages/Me'
import Notifications from './pages/Notifications'
import People from './admin/People'
import Structure from './admin/Structure'
import Roles from './admin/Roles'
import PositionRoles from './admin/PositionRoles'
import Grants from './admin/Grants'
import Preview from './admin/Preview'
import Localities from './admin/Localities'
import Settings from './admin/Settings'
import LimitsAdmin from './admin/Approvals'
import Paths from './admin/Paths'
import Attendance from './admin/Attendance'
import AttendanceCalendar from './admin/AttendanceCalendar'
import MyAttendance from './pages/MyAttendance'
import Leaves from './admin/Leaves'
import LeaveSettings from './admin/LeaveSettings'
import Remote from './admin/Remote'
import Customers from './admin/Customers'
import Complaints from './admin/Complaints'
import Followups from './admin/Followups'
import Contracts from './admin/Contracts'
import { SolarAdmin, SolarIntake, SolarSettings } from './admin/Solar'
import Gps, { GpsFollowup, GpsPrices, MyGps } from './admin/Gps'
import Fleet, { MyTrips } from './admin/Fleet'
import { WashPage } from './admin/FleetB'
import MyComplaints from './pages/MyComplaints'
import { MyRequests, RequestsInbox } from './pages/Requests'
import WhatsNew from './pages/WhatsNew'
import Services from './admin/Services'
import Bookings from './admin/Bookings'
import MyBookings from './pages/MyBookings'
import TechBookings from './admin/TechBookings'
import BookingSettings from './admin/BookingSettings'
import Quotations from './admin/Quotations'
import QuotationSettings from './admin/QuotationSettings'
import MyTools from './pages/MyTools'
import Tools from './admin/Tools'
import ToolStore from './admin/ToolStore'
import Stock from './admin/Stock'
import MyPurchasing from './pages/MyPurchasing'
import Purchasing from './admin/Purchasing'
import Suppliers, { TechSuppliers } from './admin/Suppliers'
import PurchaseMonitor from './admin/PurchaseMonitor'
import PurchaseReport from './admin/PurchaseReport'
import Projects from './admin/Projects'
import MyProjects from './pages/MyProjects'
import ProjectPayments from './admin/ProjectPayments'
import ProjectStats from './admin/ProjectStats'
import Backups from './admin/Backups'
import GpsInstallCosts from './admin/GpsInstallCosts'
import ProjectSettings from './admin/ProjectSettings'
import WhatsApp from './admin/WhatsApp'
import CostCalc from './admin/CostCalc'
import ProjectVisits from './admin/ProjectVisits'
import ProjectFollowup from './admin/ProjectFollowup'
import FinanceAudit, { Credits, FinanceMonitor, LeaderInvoices, Revenue } from './admin/Finance'
import Payroll, { MySalary } from './admin/Payroll'
import { MyTarget, PayrollTotals } from './admin/PayrollB'
import { EvalConfirm, EvalMonitor, EvalTeam, MyEvaluation, StandardTimes } from './admin/Evaluation'
import { EvalResults, EvalWeights, MyScore } from './admin/EvalScore'
import SystemMap from './admin/SystemMap'
import { ExpenseCheck, FinanceSettings, MyExpenses, MyPetty, NumberChecks, Petty, Vouchers } from './admin/FinanceB'
import MyRemote from './pages/MyRemote'
import Approvals from './pages/Approvals'
import { DesignReview, DesignSets, MyDesigns } from './admin/Design'
import { MyTraining, TrainingMatching } from './admin/Training'
import { IdeasInbox, MyIdeas } from './pages/Ideas'
import { LettersInbox, MyLetters } from './pages/Letters'
import { DevPlans, DevPlansReview } from './admin/DevPlans'
import { Employment } from './admin/Employment'
import { Repairs } from './admin/Repairs'
import { Audit } from './admin/Audit'
import { ITAssets, MyDevices } from './admin/ITAssets'
import { LegacyImport } from './admin/LegacyImport'
import Ai from './admin/Ai'
import Ear from './admin/Ear'
import OrgDesk from './admin/OrgDesk'
import Announcements from './admin/Announcements'
import Media from './admin/Media'
import { MyRegulations, RegulationsAdmin } from './pages/Regulations'
import CommandShell from './command/CommandShell'
import CommandHome from './command/Home'
import PlanSets from './command/PlanSets'
import ElecDesign from './command/ElecDesign'
import SolarCalc from './command/SolarCalc'
import { cmdPagesFor } from './command/pages'

// النظام الأحمر (مركز المشاريع): نفس المكوّنات لما الشاشة موجودة بنظام الشركة — ماكو منطق مكرر.
const CMD_COMPONENTS: Record<string, () => React.ReactNode> = {
  '/command/projects': Projects,
  '/command/quotations': Quotations,
  '/command/plans': PlanSets,
  '/command/elec': ElecDesign,
  '/command/design': DesignSets,
  '/command/design-review': DesignReview,
  '/command/solar': SolarCalc,
}

const PAGE_COMPONENTS: Record<string, () => React.ReactNode> = {
  '/me': MyProfile,
  '/me/positions': MyPositions,
  '/me/notifications': Notifications,
  '/me/capabilities': MyCapabilities,
  '/me/password': ChangePassword,
  '/admin/people': People,
  '/admin/structure': Structure,
  '/admin/roles': Roles,
  '/admin/position-roles': PositionRoles,
  '/admin/grants': Grants,
  '/admin/preview': Preview,
  '/admin/localities': Localities,
  '/admin/settings': Settings,
  '/admin/approvals': LimitsAdmin,
  '/admin/paths': Paths,
  '/admin/attendance': Attendance,
  '/admin/attendance-calendar': AttendanceCalendar,
  '/me/attendance': MyAttendance,
  '/admin/leaves': Leaves,
  '/admin/leave-settings': LeaveSettings,
  '/admin/remote': Remote,
  '/admin/customers': Customers,
  '/admin/complaints': Complaints,
  '/admin/followups': Followups,
  '/admin/contracts': Contracts,
  '/admin/solar': () => <SolarAdmin mode="tech" />,
  '/admin/solar-verify': () => <SolarAdmin mode="verify" />,
  '/admin/solar-settings': SolarSettings,
  '/me/solar': SolarIntake,
  '/me/designs': MyDesigns,
  '/admin/design': DesignSets,
  '/admin/design-review': DesignReview,
  '/admin/training': TrainingMatching,
  '/me/ideas': MyIdeas,
  '/admin/ideas': IdeasInbox,
  '/me/letters': MyLetters,
  '/admin/letters': LettersInbox,
  '/admin/devplans': DevPlans,
  '/admin/devplans-review': DevPlansReview,
  '/admin/employment': Employment,
  '/admin/repairs': Repairs,
  '/admin/audit': Audit,
  '/admin/it': ITAssets,
  '/me/devices': MyDevices,
  '/admin/announcements': Announcements,
  '/admin/media': Media,
  '/me/regulations': MyRegulations,
  '/admin/regulations': RegulationsAdmin,
  '/me/training': MyTraining,
  '/admin/gps': Gps,
  '/admin/gps-followup': GpsFollowup,
  '/admin/gps-prices': GpsPrices,
  '/me/gps': MyGps,
  '/admin/fleet': Fleet,
  '/me/trips': MyTrips,
  '/me/wash': WashPage,
  '/me/complaints': MyComplaints,
  '/me/requests': MyRequests,
  '/me/whats-new': WhatsNew,
  '/admin/requests': RequestsInbox,
  '/admin/services': Services,
  '/admin/bookings': Bookings,
  '/me/bookings': MyBookings,
  '/admin/tech-bookings': TechBookings,
  '/admin/booking-settings': BookingSettings,
  '/admin/quotations': Quotations,
  '/admin/quotation-settings': QuotationSettings,
  '/me/tools': MyTools,
  '/admin/tools': Tools,
  '/admin/tool-store': ToolStore,
  '/admin/stock': Stock,
  '/me/purchasing': MyPurchasing,
  '/admin/purchasing': Purchasing,
  '/admin/suppliers': Suppliers,
  '/admin/tech-suppliers': TechSuppliers,
  '/admin/purchase-monitor': PurchaseMonitor,
  '/admin/purchase-report': PurchaseReport,
  '/admin/projects': Projects,
  '/me/projects': MyProjects,
  '/admin/project-payments': ProjectPayments,
  '/admin/project-stats': ProjectStats,
  '/admin/cost-calc': CostCalc,
  '/admin/backups': Backups,
  '/admin/whatsapp': WhatsApp,
  '/admin/project-settings': ProjectSettings,
  '/admin/gps-install-costs': GpsInstallCosts,
  '/admin/project-visits': ProjectVisits,
  '/admin/project-followup': ProjectFollowup,
  '/admin/finance-audit': FinanceAudit,
  '/admin/leader-invoices': LeaderInvoices,
  '/admin/credits': Credits,
  '/admin/finance-monitor': FinanceMonitor,
  '/admin/revenue': Revenue,
  '/me/expenses': MyExpenses,
  '/me/petty': MyPetty,
  '/admin/expenses': ExpenseCheck,
  '/admin/petty': Petty,
  '/admin/vouchers': Vouchers,
  '/admin/number-checks': NumberChecks,
  '/admin/finance-settings': FinanceSettings,
  '/me/salary': MySalary,
  '/admin/payroll': Payroll,
  '/me/target': MyTarget,
  '/admin/payroll-totals': PayrollTotals,
  '/me/evaluation': MyEvaluation,
  '/admin/eval-team': EvalTeam,
  '/admin/eval-confirm': EvalConfirm,
  '/admin/eval-monitor': EvalMonitor,
  '/admin/standard-times': StandardTimes,
  '/me/score': MyScore,
  '/admin/eval-results': EvalResults,
  '/admin/eval-weights': EvalWeights,
  '/admin/system-map': SystemMap,
  '/admin/legacy-import': LegacyImport,
  '/admin/ai': Ai,
  '/admin/ear': Ear,
  '/admin/orgdesk': OrgDesk,
  '/me/remote': MyRemote,
  '/me/approvals': Approvals,
}

type Boot = { me: Account; caps: Capability[]; menu: MenuItem[]; theme: Profile['theme'] }

export default function App() {
  const [boot, setBoot] = useState<Boot | null | 'loading'>('loading')
  const [n, setN] = useState(0)
  const nav = useNavigate()

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const me = await api<Account>('/me')
        // كل اللي تحتاجه الواجهة من البداية: الصلاحيات، والدائرة، والوضع
        const [caps, menu] = await Promise.all([api<Capability[]>('/me/capabilities'), api<MenuItem[]>('/me/menu')])
        const theme = caps.some((c) => c.action === 'profile.view_own') ? (await api<Profile>('/me/profile')).theme : 'system'
        applyTheme(theme)
        if (alive) setBoot({ me, caps, menu, theme })
      } catch (e) {
        if (alive) setBoot(null)
        if (!(e instanceof ApiError && e.status === 401)) toast('تعذر الاتصال بالسيرفر', true)
      }
    })()
    return () => {
      alive = false
    }
  }, [n])

  // ATTENDANCE ٢.١ الحضور: أول اتصال باليوم من شبكة الشركة (السيرفر يقرر — برّا الشبكة ما يسجل شي).
  // مو بس بفتح النظام: كل ما ترجع للصفحة، أو يرجع النت، وكل 10 دقايق — لحد ما ينسجل حضور اليوم
  // (اللي فتح النظام بالبيت وبعدين وصل الشركة، أو التبويب مفتوح من البارحة، چان ينحسب غايب).
  const canCheckIn = !!boot && boot !== 'loading' && boot.caps.some((c) => c.action === 'attendance.check_in')
  useEffect(() => {
    if (!canCheckIn) return
    let doneDay = ''
    const day = () => new Date().toDateString()
    const tryIt = () => {
      if (doneDay === day() || document.visibilityState === 'hidden') return
      post<{ checkedIn: boolean }>('/me/attendance/check-in').then((r) => { if (r?.checkedIn) doneDay = day() }).catch(() => undefined)
    }
    tryIt()
    const onVis = () => { if (document.visibilityState === 'visible') tryIt() }
    document.addEventListener('visibilitychange', onVis)
    window.addEventListener('online', tryIt)
    const t = window.setInterval(tryIt, 10 * 60 * 1000)
    return () => { document.removeEventListener('visibilitychange', onVis); window.removeEventListener('online', tryIt); window.clearInterval(t) }
  }, [canCheckIn])

  // L21: الجلسة خلصت وهو جوّا (401 من أي صفحة) ← شاشة الدخول بدل صفحة نص محمّلة. المسودات المحلية تبقى.
  const signedIn = !!boot && boot !== 'loading'
  useEffect(() => {
    if (!signedIn) return
    let gone = false
    const onExpired = () => {
      if (gone) return // كم طلب يرجع 401 سوة — مرة وحدة
      gone = true
      clearMyPhoto()
      stopFieldQueue() // C31: حركات الميدان تبقى لصاحبها وما ترتفع بجلسة غيره
      setBoot(null)
      toast('خلصت الجلسة — سجّل دخول من جديد', true)
    }
    window.addEventListener(SESSION_EXPIRED, onExpired)
    return () => window.removeEventListener(SESSION_EXPIRED, onExpired)
  }, [signedIn])

  const refresh = useCallback(() => setN((x) => x + 1), [])

  const session = useMemo<Session | null>(() => {
    if (!boot || boot === 'loading') return null
    const map = new Map(boot.caps.map((c) => [c.action, c.scopes]))
    return {
      me: boot.me,
      can: (a) => map.has(a),
      scopes: (a) => map.get(a) ?? [],
      menu: boot.menu,
      theme: boot.theme,
      setTheme: async (t) => {
        applyTheme(t)
        setBoot((b) => (b && b !== 'loading' ? { ...b, theme: t } : b))
        await put('/me/profile', { theme: t }).catch(() => toast('ما انحفظ الوضع', true))
      },
      refresh,
      logout: async () => {
        // C34: الخروج لازم ينجح بالسيرفر (أو الجلسة أصلاً منتهية) — وإلا الكوكي يبقى والي بعده يدخل بحسابه
        try {
          await post('/auth/logout')
        } catch (e) {
          if (!(e instanceof ApiError && e.status === 401)) {
            toast('ما گدرنا نطلعك — تأكد من النت وحاول مرة ثانية', true)
            return
          }
        }
        clearMyPhoto()
        stopFieldQueue() // C31: حركات الميدان تبقى لصاحبها وما ترتفع بجلسة غيره
        nav('/') // الداخل الجاي يبدي من الرئيسية، مو من صفحة غيره
        setBoot(null)
      },
    }
  }, [boot, refresh, nav])

  if (boot === 'loading') return <Loading />
  if (!session) {
    // (12-10) تحت الواجهة القديمة (/v2/): شاشة الدخول وحدة = شاشة القديم، ونفس الكوكي يفتح v2
    if (import.meta.env.BASE_URL !== '/') {
      window.location.replace('/')
      return <Loading />
    }
    applyTheme('system')
    return (<><Login onDone={(to) => { nav(to); refresh() }} /><Toasts /></>)
  }

  const pages = pagesFor(session.can, session.me.isOwner)
  return (
    <SessionCtx.Provider value={session}>
      <Routes>
        <Route path="/command" element={<CommandShell />}>
          <Route index element={<CommandHome />} />
          {cmdPagesFor(session.can).map((p) => {
            const C = CMD_COMPONENTS[p.path]
            return <Route key={p.path} path={p.path} element={<C />} />
          })}
          <Route path="*" element={<NotFound />} />
        </Route>
        <Route element={<Shell />}>
          <Route index element={<Home />} />
          {pages.map((p) => {
            const C = PAGE_COMPONENTS[p.path]
            return <Route key={p.path} path={p.path} element={<C />} />
          })}
          <Route path="/login" element={<Navigate to="/" replace />} />
          {/* أي صفحة ما يملكها أو مو موجودة = نفس الرد، وما ننادي السيرفر أصلاً */}
          <Route path="*" element={<NotFound />} />
        </Route>
      </Routes>
      <Toasts />
    </SessionCtx.Provider>
  )
}
