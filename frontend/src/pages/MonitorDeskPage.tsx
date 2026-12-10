// ═══ مكتب المراقب ═══
//
// «رتّبلي الشغل كله بواجهة المراقب المدقق».
//
// شغل المراقب چان موزّعاً على **عشر شاشات**، ويشوف المشكلة بشاشة
// ولازم يطلع لشاشة ثانية حتى يتصرّف. والخادم أصلاً مصمَّم عكس هذا —
// تعليق جدول `MonitorReview` يقول حرفياً «الشغل يجي له، مو هو يدور
// عليه». الواجهة بنت عشر أبواب بدل باب واحد.
//
// ⚠️⚠️ **المكتب يضمّ الشاشات — ما ينسخها.** كل قسم هو **الشاشة
// نفسها** بخاصية `embedded` تخفي ترويستها بس. نسخ المحتوى يعني إن
// أول تصحيح يوصل نسخة وينسى الثانية، فالمراقب يشوف بلاغاً بشاشة
// ومحلولاً بالثانية — ويفقد الثقة بالاثنتين.
//
// ⚠️ والنمط موجود بالنظام أصلاً: `MyTasks` تضمّ شاشة فواتير الليدر
// بنفس الطريقة. فما نخترع نمطاً — نمشي على الي انبنى.
//
// ⚠️ والشاشات القديمة **تبقى بمساراتها**: اكو روابط محفوظة بمتصفحات
// الموظفين، وحذف مسار يعني صفحة بيضاء بلا تفسير.

import { Suspense, useEffect, useState } from 'react'
import { useLocation, useSearchParams } from 'react-router-dom'

import { api, type MonitorDeskCounts, purchaseApi } from '../api'
import { useSession } from '../session'
import { isFullMonitor, monCan, type MonSub } from '../utils/monAccess'
import { lazyRetry } from '../utils/staleReload'

import { notify } from '../ui/notify'
const MonitorInboxPage = lazyRetry(() => import('./MonitorInboxPage'))
const MonitorCrewBookingsPage = lazyRetry(() => import('./MonitorCrewBookingsPage'))
const MonitorGpsPage = lazyRetry(() => import('./MonitorGpsPage'))
const MonitorInventoryPage = lazyRetry(() => import('./MonitorInventoryPage'))
const MonitorDashboard = lazyRetry(() => import('./MonitorDashboard'))
const MatrixWatchEyes = lazyRetry(() => import('../components/MatrixWatchEyes'))
const PeerVoicePage = lazyRetry(() => import('./PeerVoicePage'))
const AttendanceClaims = lazyRetry(() => import('../components/AttendanceClaims'))
const PeriodicRatings = lazyRetry(() => import('../components/StaffRating').then((m) => ({ default: m.PeriodicRatings })))
const WorkplaceIssuesPage = lazyRetry(() => import('./WorkplaceIssuesPage'))
const ProjectPaymentsPage = lazyRetry(() => import('./ProjectPaymentsPage'))
const LateHub = lazyRetry(() => import('../components/LateHub'))
const FieldMapPage = lazyRetry(() => import('./FieldMapPage'))
const ProcurementWatchPanel = lazyRetry(() => import('../components/ProcurementWatchPanel'))

type SectionId = 'eyes' | 'ratings' | 'scores' | 'peer' | 'inbox' | 'crew' | 'quality' | 'invoices' | 'gps' | 'inventory' | 'missions' | 'board' | 'projects' | 'delays' | 'stores' | 'late' | 'fieldmap' | 'quotes'

interface Section {
  id: SectionId
  label: string
  icon: string
  /** سطر يقول **شنو القرار** المطلوب بهالقسم — مو وصفاً عاماً. */
  todo: string
}

const SECTIONS: Section[] = [
  // طلب (ع) 10-05: «لازم اكو رقابه بكل مكان… وتروح للمراقب ويا تحليل ماتركس».
  { id: 'eyes', label: 'عيون الرقابة', icon: '🔎', todo: 'المخزن والسيارات ورأي الزبائن وتقنية المعلومات والطلبات المعلّقة — مع اقتراح ماتركس' },
  { id: 'ratings', label: 'تقييماتي والانصراف', icon: '⭐', todo: 'طلبات تصحيح الانصراف، وقيّم الليدر والإداري، وشغل المكاتب كل نص شهر' },
  // قرار (ع) 10-16: «صوت الموظفين» و«المشاكل الوظيفية» نفس الشي — تبويب واحد
  { id: 'peer', label: 'صوت الموظفين', icon: '🗣️', todo: 'تقارير ماتركس عن مشاكل الموظفين، وسجل المشاكل وإجراءاتها' },
  { id: 'inbox', label: 'صندوق المراقب', icon: '👁️', todo: 'كل صف: سليم أو عندي ملاحظة' },
  // قرار (ع) 10-16: «بلاغات التدقيق» انشالت — الفاتورة تجي بالصندوق والمراقب يسجّل بيها خطأ لو لا
  // ⚠️ الجودة والشكاوى **شاشة وحدة** للمراقب — «ماريد خيارين بلقائمة
  // الجانبية». الاثنان شغل جودة واحد: الشكوى تجي، والمتابعة تحسمها.
  { id: 'crew', label: 'تنسيق الحجوزات', icon: '📋', todo: 'حجوزات تنتظر تثبيت الإداري' },
  // ⚠️ الجي بي اس **نتائج بس**: ست شاشات تشغيلية انخفت عن المراقب
  // بالقائمة، وصارت تبويباً واحداً هنا. وما انزادت ولا محطة بصندوقه —
  // «ما تخلي وحدة هيج، ماريد أزيد ازدحامها».
  // قرار (ع) 10-08: «فلوس المشاريع» صارت تدقيق مشاريع بالمكتب — من البداية لحد ما المشرف يستلم الفلوس ويگول تم.
  { id: 'projects', label: 'تدقيق المشاريع', icon: '🏗️', todo: 'كل مشروع من البداية حتى يستلم المشرف المبلغ ويقول تم' },
  // قرار (ع) 10-10: ليش المشروع متأخر ومنو ما اشتغل اليوم
  // (ع) 10-16: رقابة المشرفين — استلم ← تواصل ← عرض سعر
  // قرار (ع) 10-10: شغل أبو الكميات بعين ماتركس والمراقب
  // قرار (ع) 10-16: «شغل المخازن ومتابعة الجرد خانة وحدة اسمها المخزن والجرد»
  { id: 'stores', label: 'المخزن والجرد', icon: '📦', todo: 'من جرد ومن لم يجرد، والأدوات الناقصة، وطلبات المواد والأدوات المعلّقة، والسيارات' },
  // قرار (ع) 10-15: انشالن من القائمة الجانبية وصارن هنا.
  { id: 'fieldmap', label: 'خريطة الميدان', icon: '🗺️', todo: 'أين الفرق الآن، والمسار والتوقفات' },
  // قرار (ع) 10-16: عروض الأسعار + تأخير المشاريع + فحص المتأخرات + المحاسب = «المتأخر»
  { id: 'late', label: 'المتأخر', icon: '⏰', todo: 'اختار: المشاريع، الحجوزات، الفواتير والمحاسب — واطلب تفسير من المقصّر' },
  { id: 'gps', label: 'الجي بي اس', icon: '📡', todo: 'اشتراكات قربت تنتهي ومشاكل مفتوحة — عرض بلا تنفيذ' },
  // ⚠️ **متابعة** الجرد، مو شاشة `/inventory` مال أبو الكميات (الي
  // يضيف ويحذف أدوات ويوافق على الطلبات). المراقب يشوف منو جرد ومنو
  // ما جرد وشنو ناقص وليش — ويحاسب، ما ينفّذ.
  // ترتيب (ع) 10-04: «تتبع المهام» و«لوحة المراقبة» صارن هنا بدل القائمة.
  { id: 'board', label: 'لوحة المراقبة', icon: '🖥️', todo: 'نظرة عامة على الحجوزات والكوادر' },
]

// عدّاد كل قسم — واحد لكل طابور، من مسار عدّ واحد يجمع الخمسة
// (`GET /monitor-desk/counts`) بدل ما يفتح المراقب كل تبويب ليشوف
// بنفسه. تعريف كل رقم منسوخ من نفس فلترة الشاشة المستقلة بالخادم —
// مو محسوب هنا بمنطق ثانٍ.
// ⚠️ الجي بي اس **مو بالخريطة قصداً**: هذا قسم عرض لا طابور قرار،
// وشارة رقمية عليه توحي إن اكو شي ينتظر ضغطة وماكو. وحطّه على
// `inbox` چان يعرض عدّاد الصندوق على تبويب الجي بي اس — رقم كاذب.
const COUNT_KEY: Partial<Record<SectionId, keyof MonitorDeskCounts>> = {
  inbox: 'inbox', invoices: 'invoices', quality: 'quality', crew: 'crew',
}

export default function MonitorDeskPage() {
  const { employee, permissions } = useSession()
  // ٧و (11-05): بند «لوحة المراقبة» انشال — رابطه /monitor يفتح المكتب على تبويب اللوحة
  const { pathname } = useLocation()
  const [active, setActive] = useState<SectionId>(pathname.replace(/\/+$/, '').endsWith('/monitor') ? 'board' : 'inbox')
  const [, setParams] = useSearchParams()
  const [issuesKey, setIssuesKey] = useState(0)
  const [counts, setCounts] = useState<MonitorDeskCounts | null>(null)

  useEffect(() => {
    let alive = true
    api.getMonitorDeskCounts()
      .then((c) => { if (alive) setCounts(c) })
      .catch(() => { /* العدّاد زينة — غيابه ما يمنع الشغل */ })
    return () => { alive = false }
  }, [])

  const inboxCount = counts?.inbox ?? null

  // ⚠️⚠️ **دور أو صلاحية — نفس منطق القائمة.** الاعتماد على الصلاحية
  // وحدها يخفي القسم عن مراقب حقيقي: صفوف الصلاحيات تنعطى بالطلب،
  // والمراقب الي دوره MONITOR يوصل الشاشة أصلاً بدونها. (وهذا الي طلع
  // بالفحص: التبويبان انخفوا عن حساب مراقب سليم.)
  const role = employee?.actualRole ?? employee?.role
  const isMon = isFullMonitor(role, permissions)
  const canQuality = isMon || role === 'QUALITY_ENGINEER' || permissions.includes('quality_control')
  // ⚠️⚠️ **المكتب ما يصير يفوّت حارساً.** شاشة «تنسيق الحجوزات»
  // المستقلة محروسة بـ`RequirePermission("crew_management")`، فلو
  // ضمّيناها هنا بشرط الدور، المراقب يشوف بالمكتب شي تمنعه الشاشة —
  // وهذا باب خلفي بنيناه بيدنا وإحنا نرتّب.
  //
  // (والفحص مسكها: التبويب ظهر لمراقب والشاشة المستقلة رفضته.)
  const canCrew = permissions.includes('crew_management')
  // نفس منطق بقية الأقسام: دور المراقب أو صلاحية الجي بي اس صراحةً.
  const canGps = isMon || permissions.includes('gps_system')
  // «متابعة الجرد» صلاحية مستقلة تنمنح فرد-فرد · و`inventory` صلاحية
  // المراقب الافتراضية · والليدر يشوف جروده هو (الخادم يفرّق).
  const canInventory = isMon || permissions.includes('inventory_follow') || permissions.includes('inventory')
  // ⚠️ القسم الي ما عنده صلاحيته **ما يظهر أصلاً**: قسم فاضي بلا
  // تفسير يخلّي المراقب يظن النظام مكسوراً، وقسم يفتح ويرفض أسوأ.
  // (دازاي 10-26) صاحب صلاحية مراقب صغيرة يشوف بس أقسامها — كل قسم يطلع إذا عنده
  // **كل** الصلاحيات الي تناديها شاشته، حتى ما ينرفض ويسجّل مخالفة.
  const full = isFullMonitor(role, permissions)
  const SUB_NEEDS: Record<string, MonSub[]> = {
    inbox: ['mon_inbox'], peer: ['mon_staff'], ratings: ['mon_attendance', 'mon_staff'],
    fieldmap: ['mon_field'], late: ['mon_inbox', 'mon_field'],
  }
  const subOk = (id: string) => full || (SUB_NEEDS[id] ? monCan(role, permissions, ...SUB_NEEDS[id]) : false)
  // صاحب «التبريرات» بس يشوف صندوق المراقب بتبويب التبريرات وحده
  const justOnly = !full && !permissions.includes('mon_inbox') && permissions.includes('mon_justifications')
  const shown = SECTIONS.filter((s) =>
    (full || subOk(s.id) || (s.id === 'inbox' && justOnly) || ['quality', 'crew', 'gps', 'stores', 'missions'].includes(s.id))
    && (s.id !== 'quality' || canQuality) && (s.id !== 'crew' || canCrew) && (s.id !== 'gps' || canGps)
    && (s.id !== 'inventory' || canInventory)
    && (s.id !== 'missions' || isMon || permissions.includes('mission_tracking'))
    && ((s.id !== 'late' && s.id !== 'fieldmap' && s.id !== 'quotes') || isMon || permissions.includes('monitoring'))
    && (s.id !== 'board' || isMon || permissions.includes('monitoring')))

  const cur = shown.find((s) => s.id === active) ?? shown[0]

  return (
    <div dir="rtl" className="space-y-4">
      {/* ═══ الترويسة ═══
          ⚠️ بنفس هوية شاشات المحاسب (التدرّج) — الشاشتان شغل واحد،
          واختلاف الهوية بينهما يخلّي المراقب يحس إنه انتقل لنظام ثاني. */}
      <div
        className="relative overflow-hidden rounded-2xl p-6 shadow-md"
        style={{ background: 'linear-gradient(135deg, #1a3a5c 0%, #24507e 55%, #2f6ba8 100%)' }}
      >
        <div className="relative flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-2xl font-black text-white">🗂️ مكتب المراقب</h1>
            <p className="mt-1 max-w-2xl text-sm text-blue-100">
              كل شغلك بمكان واحد — الصندوق والبلاغات والفواتير والجودة والتنسيق.
              كل قسم فيه <b className="text-white">قرار</b>، وتسويه من هنا بلا ما تطلع.
            </p>
          </div>
          {inboxCount !== null && inboxCount > 0 && (
            <div className="rounded-xl bg-amber-400/20 px-4 py-2 text-center ring-1 ring-amber-200/40 backdrop-blur">
              <p className="text-2xl font-black leading-none text-amber-100">{inboxCount}</p>
              <p className="mt-1 text-[11px] text-amber-50">بانتظار قرارك</p>
            </div>
          )}
        </div>
      </div>

      {/* ═══ الأقسام ═══
          ⚠️ تبويبات مو صفحة طويلة: خمسة طوابير فوق بعض تعني تمريراً
          بلا نهاية، والمراقب يضيع بأيّها هو. */}
      <div className="flex flex-wrap gap-2">
        {shown.map((s) => (
          <button
            key={s.id}
            onClick={() => setActive(s.id)}
            className={`rounded-xl border px-4 py-2 text-sm font-bold transition-all ${
              active === s.id
                ? 'border-transparent bg-gradient-to-l from-brand-500 to-brand-800 text-white shadow'
                : 'border-slate-200 bg-white text-slate-600 hover:border-brand-300 hover:text-brand-700'
            }`}
          >
            {s.icon} {s.label}
            {counts && COUNT_KEY[s.id] && counts[COUNT_KEY[s.id]!] > 0 && (
              <span className={`mr-1.5 rounded-full px-1.5 py-0.5 text-[10.5px] tabular-nums ${
                active === s.id ? 'bg-white/25' : 'bg-amber-100 text-amber-800'}`}>{counts[COUNT_KEY[s.id]!]}</span>
            )}
          </button>
        ))}
      </div>

      {/* ⚠️ سطر يقول **شنو القرار** المطلوب بالقسم — عنوان بلا مهمة
          يخلّي المراقب يفتح ويتفرّج. */}
      {cur && (
        <p className="rounded-xl border border-slate-200 bg-slate-50 px-4 py-2 text-[12.5px] font-bold text-slate-600">
          {cur.icon} {cur.todo}
        </p>
      )}

      <Suspense fallback={<p className="py-16 text-center text-slate-400">جاري التحميل…</p>}>
        {active === 'eyes' && <MatrixWatchEyes />}
        {active === 'ratings' && <div className="space-y-4"><AttendanceClaims /><PeriodicRatings /></div>}
        {active === 'peer' && (
          <div className="space-y-6">
            <PeerVoicePage onOpenIssue={(q) => {
              // نفتح نموذج المشكلة جوّا نفس التبويب (WorkplaceIssuesPage تقرا الرابط)
              setParams((p) => { const n = new URLSearchParams(p); q.forEach((v, k) => n.set(k, v)); return n })
              setIssuesKey((k) => k + 1)
              setTimeout(() => document.getElementById('desk-issues')?.scrollIntoView({ behavior: 'smooth' }), 100)
            }} />
            <div id="desk-issues" className="border-t-2 border-slate-200 pt-4">
              <WorkplaceIssuesPage key={issuesKey} />
            </div>
          </div>
        )}
        {active === 'inbox' && <MonitorInboxPage embedded />}
        {active === 'crew' && canCrew && <MonitorCrewBookingsPage embedded />}
        {active === 'gps' && canGps && <MonitorGpsPage embedded />}
        {cur?.id === 'board' && <MonitorDashboard />}
        {cur?.id === 'projects' && <ProjectPaymentsPage />}
        {cur?.id === 'stores' && (
          <div className="space-y-6">
            {canInventory && <MonitorInventoryPage embedded />}
            <div className="border-t-2 border-slate-200 pt-4"><ProcurementWatchPanel /></div>
            {/* (ع) 10-17: «الإكسل الي يطلع لأبو الكميات كله يطلع للمراقب» */}
            <div className="flex flex-wrap items-center gap-2 rounded-xl bg-emerald-50 p-3">
              <span className="text-sm font-bold text-emerald-900">⬇️ إكسل المشتريات الشهري (نفس ملف أبو الكميات):</span>
              <input type="month" defaultValue={new Date().toISOString().slice(0, 7)} id="mon-purchase-month" className="rounded-lg border border-slate-300 px-2 py-1 text-sm" />
              <button type="button" onClick={() => {
                const m = (document.getElementById('mon-purchase-month') as HTMLInputElement | null)?.value || new Date().toISOString().slice(0, 7)
                purchaseApi.monthlyExcel(m).catch((e) => notify(e instanceof Error ? e.message : 'تعذر'))
              }} className="rounded-lg bg-emerald-700 px-3 py-1.5 text-sm font-bold text-white">نزّل</button>
            </div>
          </div>
        )}
        {cur?.id === 'late' && <LateHub />}
        {cur?.id === 'fieldmap' && <FieldMapPage />}
      </Suspense>
    </div>
  )
}
