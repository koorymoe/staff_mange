
import TabHub from '../components/TabHub'
import { useSession, can } from '../session'
import { lazyRetry } from '../utils/staleReload'

const Finance = lazyRetry(() => import('./Finance'))
const DailyAuditPage = lazyRetry(() => import('./DailyAuditPage'))
const RevolvingFundPage = lazyRetry(() => import('./RevolvingFundPage'))
const ExpensesReview = lazyRetry(() => import('./ExpensesReview'))
const AuditIssuesPage = lazyRetry(() => import('./AuditIssuesPage'))
const CreditsPage = lazyRetry(() => import('./CreditsPage'))
const VouchersPage = lazyRetry(() => import('./VouchersPage'))

// «التدقيق والدوار» — شاشة المحاسب الوحدة (قرار (ع) 10-08). نفس شروط بنود القائمة القديمة.
export default function FinanceDeskPage() {
  const { employee, permissions } = useSession()
  const role = employee?.role
  const top = role === 'ADMIN' || employee?.actualRole === 'OWNER'
  const has = (...p: string[]) => top || p.some((x) => permissions.includes(x))
  const audit = top || role === 'FINANCE' || has('finance', 'finance_audit')
  return (
    <TabHub title="التدقيق والدوار" icon="🧾" subtitle="تدقيق الحسابات واليومي والدوار والمصاريف والبلاغات — من مكان واحد"
      tabs={[
        { id: 'audit', label: 'تدقيق الحسابات', icon: '📊', show: audit, render: () => <Finance /> },
        { id: 'daily', label: 'التدقيق اليومي', icon: '📅', show: audit, render: () => <DailyAuditPage /> },
        { id: 'fund', label: 'الدوار', icon: '💵', show: can(employee, 'funds') ?? has('revolving_fund'), render: () => <RevolvingFundPage /> },
        { id: 'expenses', label: 'إدارة المصاريف', icon: '🧾', show: top || role === 'FINANCE' || has('expenses_manage'), render: () => <ExpensesReview /> },
        { id: 'issues', label: 'أخطاء التدقيق', icon: '💸', show: top || role === 'FINANCE' || has('audit_issues', 'finance_audit'), render: () => <AuditIssuesPage /> },
        // (دازاي 11-29، الفحص الشامل) المحاسب چان ما يوصل الآجل وسندات الصرف أبد
        { id: 'credits', label: 'الآجل', icon: '⏳', show: can(employee, 'credits') ?? audit, render: () => <CreditsPage /> },
        { id: 'vouchers', label: 'سندات الصرف', icon: '🧾', show: top || has('finance'), render: () => <VouchersPage /> },
      ]} />
  )
}
