import { Suspense, useState } from 'react'
import { useSession } from '../session'
import { lazyRetry } from '../utils/staleReload'
import MaintenanceDueList from '../components/MaintenanceDueList'

// ═══ مكتب الجودة — قرار (ع) 10-16 ═══
// شغلتين مختلفات: «متابعة الجودة» (نتواصل ويا الزبون ونتأكد الشغل تم وهو راضي)
// و«الشكاوى» (زبون اشتكى — مهندس الجودة يتابعها لحد ما تخلص، والمراقب يدقق).
// نفس الصفحة للمراقب ولمهندس الجودة، وكل وحدة بخيارها فوك — مو وحدة جوّا الثانية.
const QualityAuditView = lazyRetry(() => import('../components/QualityAuditView'))
const ComplaintsPage = lazyRetry(() => import('./ComplaintsPage'))
// (ع) 10-16: «الي يطلع للمراقب يختلف عن الي يطلع لمهندس الجودة» — المهندس
// يشتغل (يتواصل ويا الزبائن ويحكم)، والمراقب يدقق (شنو سوّى المهندس).
const QualityFollowUpsPage = lazyRetry(() => import('./QualityFollowUpsPage'))

type View = 'quality' | 'complaints' | 'maintenance'

export default function QualityDeskPage() {
  const { employee, permissions } = useSession()
  const role = employee?.role
  const isAuditor = role === 'ADMIN' || role === 'MONITOR' || (role !== 'QUALITY_ENGINEER' && permissions.includes('monitoring'))
  // كل خيار يطلع بس لمنو يسمحله الخادم — حتى ما ينادي شي يرجّع 403 ويسجّل مخالفة.
  // (الشكاوى ومتابعة الجودة انشالن من القائمة وصارن هنا بس — ع 10-16)
  const canQuality = isAuditor || role === 'QUALITY_ENGINEER' || permissions.includes('quality_control')
  const canComplaints = isAuditor || role === 'QUALITY_ENGINEER' || role === 'HR_COORDINATOR' || permissions.includes('complaints')
  // 🛠️ الصيانة الوقائية (11-06): نفس شرط الخادم (requireCustomerRead) حتى ما ينادي شي يرجّع 403
  const canMaint = role === 'ADMIN' || role === 'OWNER' || role === 'MONITOR' || role === 'HR_COORDINATOR' ||
    ['complaints', 'quality_control', 'monitoring', 'manage_customers'].some((p) => permissions.includes(p))
  const [picked, setView] = useState<View>(canQuality ? 'quality' : 'complaints')
  const view: View = picked === 'quality' && !canQuality ? 'complaints' : picked
  const btn = (v: View, label: string, hint: string) => (
    <button type="button" onClick={() => setView(v)}
      className={`flex-1 rounded-2xl px-4 py-3 text-right transition ${view === v ? 'bg-[#0f2040] text-white shadow' : 'bg-white text-slate-700 ring-1 ring-slate-200 hover:bg-slate-50'}`}>
      <span className="block text-base font-extrabold">{label}</span>
      <span className={`block text-xs ${view === v ? 'text-blue-100' : 'text-slate-400'}`}>{hint}</span>
    </button>
  )
  return (
    <div className="space-y-4" dir="rtl">
      <div className="rounded-2xl bg-gradient-to-l from-[#0f2040] to-[#2c5aad] p-5 text-white shadow">
        <h1 className="text-2xl font-black">⭐ مكتب الجودة</h1>
        <p className="mt-1 text-sm text-blue-100">متابعة رضا الزبون بعد العمل، والشكاوى التي يجب أن ينهيها مهندس الجودة.</p>
      </div>
      <div className="flex flex-col gap-2 sm:flex-row">
        {canQuality && btn('quality', '⭐ متابعة الجودة', 'تواصل مهندس الجودة مع الزبون وتأكد أن العمل تمّ وأنه راضٍ')}
        {canComplaints && btn('complaints', '⚠️ الشكاوى', 'الشكاوى المفتوحة — هل تابعها مهندس الجودة؟ وماذا جرى فيها')}
        {canMaint && btn('maintenance', '🛠️ صيانة وقائية', 'زبائن فات ٦ أشهر على شغلهم أو عندهم شكاوى — اتصل واعرض صيانة')}
      </div>
      <Suspense fallback={<p className="py-10 text-center text-slate-400">جاري التحميل…</p>}>
        {view === 'maintenance' ? <MaintenanceDueList /> : view === 'quality' ? (isAuditor ? <QualityAuditView /> : <QualityFollowUpsPage embedded />) : <ComplaintsPage />}
      </Suspense>
    </div>
  )
}
