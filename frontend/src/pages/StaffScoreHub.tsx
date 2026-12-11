import TabbedHub from '../components/TabbedHub'
import { lazyRetry } from '../utils/staleReload'

// ═══ 🏆 تصنيف المدراء والموظفين — دازاي 11-12 ═══
// «صار عدي هواي تقييمات (تصنيف المدراء، الإحصائيات، تقييمات ماتركس) — مشتت للانتباه.
//  خليهن كلهن بمكان واحد سميه تصنيف المدراء والموظفين… تقييم ماتركس يضل بمكانه وبنفس الوقت
//  يندمج… وما اريده يظهر بالإحصائيات». كل تبويب شاشته القديمة ومساره القديم (حراسه نفسها)،
// والتبويب يطلع بس للي يگدر يفتحه.
const DirectorsRankingPage = lazyRetry(() => import('./DirectorsRankingPage'))
const StaffScorePage = lazyRetry(() => import('./StaffScorePage'))
const EmployeeIndicatorsPage = lazyRetry(() => import('./EmployeeIndicatorsPage'))
const EmployeeMonthlyStatsPage = lazyRetry(() => import('./EmployeeMonthlyStatsPage'))
const StatsPage = lazyRetry(() => import('./StatsPage'))
const MoneyRankingPage = lazyRetry(() => import('./MoneyRankingPage'))
const EmployeeRevenuePage = lazyRetry(() => import('./EmployeeRevenuePage'))
const FragilityPage = lazyRetry(() => import('./FragilityPage'))

export default function StaffScoreHub() {
  return (
    <div className="space-y-3">
      <h1 className="text-2xl font-extrabold text-[#0f2040]">🏆 تصنيف المدراء والموظفين</h1>
      <TabbedHub tabs={[
        { path: '/org/directors-ranking', label: '🏛️ تصنيف القيادة', hint: 'رقم منفصل عن التقييم الشهري: المدراء والنواب والوحدات والموظفين', render: () => <DirectorsRankingPage /> },
        { path: '/staff-score', label: '🏅 الموظفين — ماتركس', hint: 'التقييم النهائي: بنود كل دور ٨٠٪ + رأي ماتركس ٢٠٪', render: () => <StaffScorePage /> },
        { path: '/employee-indicators', label: '📈 المؤشرات', hint: 'مؤشرات أداء كل موظف', render: () => <EmployeeIndicatorsPage /> },
        { path: '/money-ranking', label: '💰 الفلوس والأهداف', hint: 'كم أدخل كل موظف من هدفه، وأخطاؤه وتصحيحاته — (ل) 11-24', render: () => <MoneyRankingPage /> },
        { path: '/employee-revenue', label: '💵 وارد الموظفين', hint: 'كم جلب كل موظف من وارد في الشهر: داخل الشركة وخارجها والصيانة', render: () => <EmployeeRevenuePage /> },
        { path: '/fragility', label: '🧩 هشاشة النظام', hint: 'أين يعتمد العمل على موظف واحد — (ل) 11-25', render: () => <FragilityPage /> },
        { path: '/employee-stats', label: '📆 أرقام الشهر', hint: 'أرقام كل موظف بالشهر حسب دوره', render: () => <EmployeeMonthlyStatsPage /> },
        { path: '/staff-numbers', label: '👥 أرقام الأقسام', hint: 'المبيعات والتنسيق والفنيين', render: () => <StatsPage /> },
      ]} />
    </div>
  )
}
