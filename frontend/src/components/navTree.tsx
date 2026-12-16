import { MON_SUBS } from '../utils/monAccess'
import type { OrgPerson } from '../org'
import { orgDeskAllowed } from '../orgDeskAccess'
import type { Employee, EmployeeRole } from '../api'
import { hasGpsSkill, isAdminOrOwner } from '../session'
import { canUseQuotations } from '../utils/quotationAccess'

// ═══ شجرة القائمة ومنو يشوف شنو ═══
//
// ⚠️ بملف لحاله مو داخل `Layout.tsx`: التحديث السريع بالتطوير
// (Fast Refresh) ينكسر لو الملف صدّر مكوّناً وثوابت وياه — يعني كل
// تعديل بالقائمة چان يعيد تحميل الصفحة كلها بدل ما يحدّث المكوّن.
//
// وفصلها إله فايدة ثانية: شاشة «شوف النظام بعين الموظف» وشاشة دليل
// الأدوار تستوردنّ من هنا، بلا ما تسحبن معاهن كل الـLayout.

export interface NavItem {
  to: string
  label: string
  icon: React.ReactNode
  end?: boolean
  roles?: EmployeeRole[]
  permission?: string
  anyPermission?: string[]
  leaderOnly?: boolean
  gpsSkillOnly?: boolean
  // (دازاي 11-01) للفني العادي بس (بلا منصب ولا ليدر) — نسخة احتياط بقائمته الميدانية
  plainFieldOnly?: boolean
  // صلاحية ظهور الوحدة كاملة: منحها للموظف يفتحله الوحدة وكل صفحاتها،
  // بغض النظر عن صلاحياته التفصيلية — هذا معنى "أنطيه الصلاحية ويشوف".
  unitPermission?: string
  // شغل الميدان مو إدارة: العنصر ينحجب عن الفني والتيم ليدر مهما جانت
  // صلاحياتهم. الليدر عنده صلاحيات إدارية (مشاريع، طلبات مواد) بس محلها
  // مجموعة «العمل» مالته — مو باب «الإدارة».
  hideFromFieldStaff?: boolean
  // unlockPermission: صلاحية **تفتح** العنصر وما تقيّده أبداً.
  //
  // الفرق عن permission: هذيچ شرط (ما عندك الصلاحية = ما تشوف)، وهاي
  // مفتاح (عندك الصلاحية = تشوف، مهما كان دورك). كل عنصر جان إله roles
  // بس ما جان ينفتح بأي منح — وهاي المشكلة الي شكه منها صاحب العمل:
  // «صلاحية من أنطيها لأحد يلا تظهر إله».
  unlockPermission?: string
  // unlockAnyPermission: نفس `unlockPermission` بالضبط — **تفتح ولا
  // تقيّد** — بس بأكثر من مفتاح. لازمناها لمّا صار عندنا مفتاحان
  // يفتحون نفس الشاشة (مفتاح الشاشة نفسها + مفتاح التدقيق العام).
  //
  // ⚠️ ولا تُستبدل بـ`anyPermission`: هاذيچ **شرط** — حوّلناها مرة
  // وانكشف بالقياس إن المراقب **فقد** بنداً چان يشوفه بدوره
  // («بلاغات أخطاء التدقيق»)، لأن الشرط انطبق عليه بلا ما عنده مفتاح.
  unlockAnyPermission?: string[]
  // capability (11-04 — محرك الصلاحيات، المرحلة ٢): الظهور يقرا جدول `can` من السيرفر
  // (نفس قاعدة الحارس بالضبط). إذا الجلسة قديمة بلا `can`، يرجع للفحوصات القديمة.
  capability?: string
  // labelFor: اسم البند يتبدّل حسب الي يشوفه.
  //
  // ⚠️ الحاجة إلها: البند الواحد ممكن يفتح شغلاً مختلفاً حسب الصلاحية.
  // «الحجوزات» لمن عنده `sales_booking` بس ما تفتح محطات الشركة —
  // تفتح نموذج تسجيل حجز وبس. فاسم «الحجوزات» **يكذب عليه**، ويخليه
  // يظن إن الشاشة ناقصة. «بدل الحجوزات يطلعلي إنشاء حجز».
  //
  // ⚠️ اسماً بس — ما تفتح ولا تقيّد ولا تبدّل المسار.
  labelFor?: (ctx: NavContext) => string
  // ownerOnly: الاستثناء الوحيد الي المنح ما يكسره — شاشات المالك.
  ownerOnly?: boolean
  // 👑 ون بيس: فعل النواة الي يفتح هالبند — المالك يگدر ينطيه لمدير النظام
  ownerAction?: string
  // strict: حارس البند ينفحص حتى لو الوحدة ممنوحة — صلاحية الوحدة ما تفتحه وحدها (10-13)
  strict?: boolean
  // hideForRoles: منع صريح لدور معيّن — يشتغل **قبل** كل شي، حتى قبل
  // «الصلاحية الممنوحة تفتح العنصر». استعماله الوحيد: نفس الشاشة
  // موجودة بمحل أنسب لهذا الدور، فما نريدها تتكرر بالقائمة مرتين.
  hideForRoles?: EmployeeRole[]
  // hideIfAnyPermission: يختفي إذا عنده وحدة من هالصلاحيات — لأن نفس الشاشة
  // تطلعله بمكان ثاني (مثلاً «المشاريع الموجّهة لي» داخل «العمل»).
  hideIfAnyPermission?: string[]
  /** يخفي البند من **قائمة** المراقب بس (ترتيب (ع) 10-04) — الرابط يبقى مسموح،
   *  لأن الشاشة صارت تبويباً بشاشة ثانية (مكتب المراقب، الحجوزات، …). */
  monitorMenuHide?: boolean
  // fieldStaffOnly: عكس hideFromFieldStaff — صندوق شغل الميدان. ما يطلع
  // لأي دور مكتبي مهما انمنحت له صلاحيات، لأن الصلاحية الوحدة (مثل
  // execution_cost) جانت تفتح أبناءه فيطلع للمحاسب «العمل» **مرتين**:
  // واحدة مالته وواحدة مال الفني. مدير النظام ما ينتأثر.
  fieldStaffOnly?: boolean
  children?: NavItem[]
  divider?: boolean
  /** عنوان قسم بلا خطوط جانبية — «التنقل الرئيسي» بأعلى القائمة */
  plain?: boolean
}

// ⚠️ دالة صغيرة بحرف صغير مو مكوّن بحرف كبير: الملف هذا يصدّر
// بيانات (شجرة القائمة) مو مكوّنات، ووجود مكوّن وياها يكسر التحديث
// السريع بالتطوير.
const icon = (d: string) => (
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d={d} /></svg>
)

// ═══ قائمة الفني العادي ═══
// الفني ما يشوف إلا شغله: الرئيسية، الحضور، الإجازات، تصنيفي، جرد
// أدواته، ومهامه. كل شي غير هذا يختفي عنه — حتى لو انفتح بصلاحية
// جماعية أو انضاف عنصر جديد للقائمة بعدين.
// قرار (ع) 10-07: التقني ومسؤول الخدمة إلهم ترتيب خاص بـ«العمل» (الحجوزات،
// إدارة الخدمات بفواتيرها، والمشاريع). قائمة المدير والباقين ما تتغيّر.
const TECH_ROLES: EmployeeRole[] = ['TECHNICAL', 'SERVICE_MANAGER']

// قرار (ع) 10-09: عامل الغسل قائمته مقفلة على غسل السيارات + دوامه وتقييمه.
export const CAR_WASHER_NAV = ['/', '/car-wash', '/attendance', '/leaves', '/my-ranking', '/tool-custody', '/privacy-policy']
// قرار (ع) 10-10: مطوّر الخدمات — يكتشف خدمات جديدة ويطوّر الموجودة (دراسات الخدمات).
export const SERVICE_DEVELOPER_NAV = ['/', '/service-studies', '/attendance', '/leaves', '/my-ranking', '/my-work', '/tool-custody', '/privacy-policy']

const TECHNICIAN_NAV = [
  '/', '/attendance', '/leaves', '/my-ranking', '/my-tasks', '/my-extra-tasks', '/my-inventory', '/my-achievements', '/my-work', '/tool-custody', '/privacy-policy',
  // (ك 11-23) الحجوزات المرحّلة للتقني — بندها مقيّد بدور TECHNICAL، بس القائمة المقفلة چانت تحجبها عنه
  '/my-handovers',
]

// تقرير ١ (A6): نفس الشاشة بأسمين — الاسم يتبع الشخص: صاحب صلاحية الحسابات
// يشوف «فواتير الليدر» (الكل)، والباقين «فواتير الخدمة مالتي».
const leaderInvoicesLabel = (ctx: NavContext) =>
  ctx.employee?.role === 'ADMIN' || ['leader_invoices_view', 'finance', 'finance_audit', 'leader_basket'].some((p) => ctx.permissions.includes(p))
    ? '🧾 فواتير الليدر' : '🧾 فواتير خدماتي'

export const navItems: NavItem[] = [
  // Access definitions (including legacy unit gates) stay unchanged. Layout
  // calls organizeOrgNavigation AFTER filtering/pruning to ADD OrgSeed shortcuts.
  // Existing entries stay in place, with no grants, revocations or removals.
  // عنوان القسم — يفصل التنقل عن رأس القائمة (الشعار وبطاقة الموظف)،
  // فالعين تعرف وين تبدي بدل ما تلگه كتلة أزرار ملزوقة بالبطاقة.
  { to: '/nav-main-label', label: 'التنقل الرئيسي', icon: <></>, divider: true, plain: true },
  { to: '/', label: 'الرئيسية', end: true, icon: icon('M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z M9 22V12h6v10'), hideForRoles: ['ADMIN'] },
  // مدير النظام: «ميريد خانة اسمها الرئيسية» — لوحتين بدلها.
  // ترتيب (ع) 10-04: المتابعة والإجراءات وماتركس بند واحد «مكتب المدير» —
  // ينفتح على الثلاثة واحنا نختار.
  { to: '/?board=desk', label: '🏛️ مكتب المدير', icon: icon('M3 21h18M5 21V8l7-5 7 5v13M9 21v-6h6v6'), roles: ['ADMIN'] },
  // (ع) 10-23: «الرابط مال السكرتير وين؟» — تطبيق مستقل بلا قائمة، فزر يوديله للمالك بس.
  { ownerOnly: true, to: '/secretary', label: '🗂️ ايريس', icon: icon('M12 3a4 4 0 100 8 4 4 0 000-8zM4 21v-1a6 6 0 016-6h4a6 6 0 016 6v1'), roles: ['ADMIN'] },
  { ownerOnly: true, to: '/ai-agents', label: '🤖 وكلاء الذكاء', icon: <></>, roles: ['ADMIN'] },
  // 🏴‍☠️ ون بيس (11-10): تدقيق الصلاحيات ولوحة الأدمن التلقائية
  { ownerOnly: true, ownerAction: 'system.matrix', to: '/core-matrix', label: '🏴‍☠️ مصفوفة الصلاحيات', icon: <></>, roles: ['ADMIN'] },
  { ownerOnly: true, ownerAction: 'system.admin_tables', to: '/core-admin', label: '🗄️ لوحة مدير النظام', icon: <></>, roles: ['ADMIN'] },
  { ownerOnly: true, to: '/owner-grants', label: '👑 صلاحياتي لمدير النظام', icon: <></>, roles: ['ADMIN'] },
  { to: '/ai-suggestions', label: '🧠 اقتراحات الذكاء', icon: <></>, roles: ['ADMIN'] },
  { to: '/org', label: '🏛️ الهيكل التنظيمي', icon: <></>, roles: ['ADMIN'] },
  // (المرحلة ٢ — 12-10) سجل التدقيق الموحّد مثل v2
  { to: '/audit-log', label: '🧾 سجل التدقيق', icon: <></>, roles: ['ADMIN'] },
  // (ل) 11-24 دازاي: خيارات الفاتورة لكل خدمة — تجريبي (المالك ومدير النظام)
  // (دازاي 11-28) صلاحية «تفاصيل فاتورة الخدمات» تفتحها لموظف — يختار الخدمة ويحفظ بنودها وأسعارها
  // (دازاي 11-28) صلاحية «أسعار الطاقة الشمسية» تفتح إعداداتها لموظف
  { to: '/owner-settings-solar', label: '☀️ أسعار الطاقة الشمسية', icon: <></>, permission: 'solar_prices', hideForRoles: ['OWNER', 'ADMIN'] },
  { to: '/service-invoice-options', label: '🧾 تفاصيل فاتورة الخدمات (تجريبي)', icon: <></>, roles: ['ADMIN'], unlockPermission: 'service_prices' },
  // (دازاي 11-28) صلاحية «الرواتب والتكاليف» — مفتاح المالك: يدخّل ساعات الموظف وراتبه وهدفه اليومي
  { to: '/owner-costs', label: '💼 الرواتب والتكاليف والأهداف', icon: <></>, permission: 'company_costs', hideForRoles: ['OWNER'] },
  // (دازاي 11-29) صلاحية «تصنيف القيادة» تفتحه لغير المدير — ومدير الإدارة ونائبه ياخذوه لحالهم
  { to: '/org/directors-ranking', label: '🏛️ تصنيف القيادة (المدراء)', icon: <></>, roles: ['ADMIN'], unlockPermission: 'directors_ranking' },
  // (ل) 11-11 دازاي: مراقبة التقييم — نفس حارس تصنيف المدراء وأعذار التأخير (ADMIN/OWNER)
  { to: '/org/score-monitor', label: '🔍 مراقبة التقييم', icon: <></>, roles: ['ADMIN'] },
  // (دازاي 11-08) كل الخطط بمكان واحد — نفس حارس GET /api/org/plans/overview (ADMIN/OWNER)
  { to: '/org/plans', label: '📋 خطط الإدارات والوحدات', icon: <></>, roles: ['ADMIN'] },
  { to: '/my-org', label: '🏛️ مكاني', icon: <></> },
  { to: '/org/desk', label: '🏛️ مكتب الإدارة', icon: <></> },
  // (المرحلة ٧ب — 12-12) محرّك الموافقات: للمالك والمدير بس لحد ما المالك يربط أول نوع طلب بيه (قراره 12-12)
  { to: '/approvals', label: '✅ موافقاتي', icon: <></>, roles: ['ADMIN'] },
  // (دازاي 12-12) قواعد الخصم — المالك والمدير والمراقب، ومدير الوحدة أو الإدارة (يوافق على خصم موظفيه)
  { to: '/deductions', label: '📏 قواعد الخصم', icon: <></> },
  // (دازاي 12-13) 🧮 المعادلات — المالك يكتب ويعتمد، ومدير النظام يشوف ويجرّب (نفس حارس /api/formulas)
  // (دازاي 12-16) وصاحب «كتابة المعادلات» أو «اعتماد المعادلات» — مفتاحا مالك ينمنحن للشخص
  { to: '/formulas', label: '🧮 المعادلات', icon: <></>, roles: ['ADMIN'], anyPermission: ['formulas_write', 'formulas_approve'] },
  // (دازاي 12-14) 📏 مقاس الوحدات بمكتب الإدارة — نسب معادلات كل وحدة (نفس حارس /api/formulas)
  { to: '/unit-measures', label: '📏 مقاس الوحدات', icon: <></>, roles: ['ADMIN'] },
  // (ع 12-16) 📸 «اريد صلاحيه انطيها لموظف… الكادر الان بالموقع اطلب منهم صور» — صاحب «تنبيهات الميدان» (والمالك والمدير)
  { to: '/site-photos', label: '📸 الكادر بالموقع', icon: <></>, roles: ['ADMIN'], anyPermission: ['site_photo_alerts'] },
  // (دازاي 10-29) محادثة ماتركس لصاحب الصلاحية — أدواته بحدود صلاحياته بالخادم
  // (دازاي 11-28) محادثة ماتركس صارت فقاعة دردشة أسفل اليسار (MatrixChatBubble) — مو بالقائمة
  // (دازاي 12-11) «محادثات الواتساب» و«وضع تجربة الواتساب» انشالن — يرجعن ويا الموظف الرد الآلي
  // (دازاي 11-05) بلاغات الموظفين من بوت التلغرام — مفتاح مالك
  { to: '/bot-reports', label: '📩 بلاغات الموظفين', icon: <></>, capability: 'bot_reports', permission: 'bot_reports' },
  { to: '/service-studies', label: '🧪 دراسات الخدمات', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M9 3h6M10 3v6L4.5 19a1.5 1.5 0 0 0 1.3 2h12.4a1.5 1.5 0 0 0 1.3-2L14 9V3"/></svg>, roles: ['SERVICE_DEVELOPER'] },
  { to: '/car-wash', label: '🧽 غسل السيارات', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M5 17h14l-1.5-6h-11z"/><circle cx="8" cy="18" r="1.5"/><circle cx="16" cy="18" r="1.5"/><path d="M9 7c0-1 1-2 1-3M13 7c0-1 1-2 1-3"/></svg>, roles: ['CAR_WASHER'] },
  { to: '/attendance', label: 'جدول دوامي', labelFor: (ctx) => (isAdminOrOwner(ctx.employee) ? 'جدول دوام الموظفين' : 'جدول دوامي'), icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg> },
  // ⚠️ مهامي الإضافية بلا قيد دور ولا صلاحية — هاي **مهام الموظف
  // نفسه**، مو مهام غيره. كانت محصورة بشاشة «مهامي» (فنيين فقط)،
  // يعني المدير يوجّه مهمة لإداري أو محاسب وما توصله إلا كإشعار
  // يضيع. المهمة الي ما إلها مكان ثابت تنعرض بيه تنتنسى.
  //
  // أما **توجيه** المهام لغيره فيحتاج صلاحية extra_tasks_assign.
  // الإنجازات: تقرير يومي حر بلا قيد دور — كل موظف يسوي شي، حتى لو
  // مو شغله المباشر (المراقب يدقّق، المحاسب يطابق...). يوصل لمدير
  // النظام والمالك حصراً — شوف backend `Achievement`.
  // ترتيب (ع) للمراقب: «مهامي الإضافية» و«إنجازاتي اليوم» شاشة وحدة بتبويبين.
  // قرار (ع) 10-08: نفس الشي لكل الأدوار — خانة وحدة «مهامي وإنجازاتي».
  // (ع) 10-11: المالك والمدير ما عدهم مهام — يشوفون مهام وإنجازات الموظفين
  { to: '/my-work', label: 'مهامي وإنجازاتي', labelFor: (ctx) => (isAdminOrOwner(ctx.employee) ? 'مهام وإنجازات الموظفين' : 'مهامي وإنجازاتي'), icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2"/><rect x="9" y="3" width="6" height="4" rx="1"/><path d="m9 14 2 2 4-4"/></svg> },
  // ساعات البيت لأي موظف عنده الصلاحية (لنفسه أو مسؤول) — بالقائمة الرئيسية حتى الفني يوصلها.
  { monitorMenuHide: true, to: '/remote-hours', label: '🏠 ساعات العمل من البيت', icon: <></>, roles: ['ADMIN'], anyPermission: ['remote_hours_self', 'remote_hours_manage'] },
  // ⚠️ «حساب الكلفة» انشال من القائمة العلوية: كان يطلع مرتين —
  // مرة فوگ ومرة داخل «العمل» بعنوانين مختلفين لنفس الشاشة، فالليدر
  // يحتار أي وحدة يفتح.
  //
  // صار مدخل واحد داخل «العمل»، والشاشة نفسها تسأل: استفسار لو
  // مربوط بحجز. الفرق قرار **جوّا الشاشة** مو رابطين بالقائمة.
  // الإجازات: مع نظام الحضور — أي موظف يقدّم طلبه من هنا، والمخوّل يشوف صندوق الموافقات
  // تصنيفي: صفحة شخصية عامة لكل الأدوار — لازم تبقى بمستوى مستقل بره "الإدارة"،
  // لأنه الفني/الليدر ما عندهم وصول لأي شي ثاني بالإدارة، فتضل قائمة فاضية
  // بالنسبة الهم لو حطيناها جوه.
  // مجموعة «تصنيفي»: تصنيف الموظف نفسه، وتحته تقييم فريقه إذا كان ليدر.
  // لمن ما يكون بيها إلا «تصنيفي» تنفك المجموعة وتطلع الشاشة مباشرة —
  // فباقي الأدوار ما ينتغيّر عندهم شي.
  // ═══ «التقييم» بند واحد ═══
  // كانت مجموعة تنفتح على «تصنيفي» و«تقييم الأداء». صارت بند واحد
  // يفتح الشاشة، والاختيار بين «تقييمي وتصنيفي» و«تقييم فريقي» من
  // فوگ بالواجهة — نفس نمط «مهامي» و«الجرد».
  { monitorMenuHide: true, hideForRoles: ['ADMIN', 'OWNER'], to: '/my-ranking', label: 'التقييم', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>,
    roles: ['ADMIN', 'SALES', 'HR_COORDINATOR', 'TECHNICIAN', 'MONITOR', 'FINANCE', 'GPS_ADMIN', 'QUALITY_ENGINEER', 'PROCUREMENT_ADMIN', 'TECHNICAL'] },
  // (ل) 11-25 دازاي: عهدة الأدوات — الموظف ياخذ ويسلّم بصورة، والمالك/المدير/إداري الكميات يدقق.
  // (ك) 12-01: لكل الموظفين — بالمستوى الأول لأن «العمل» ما تطلع لكادر الميدان.
  // (دازاي 11-28) «عهدة الأدوات تضهر وي شغلات العدد»: صاحب وحدة العدد يشوفها هناك
  { to: '/tool-custody', label: '🧰 عهدة الأدوات', icon: <></>, hideIfAnyPermission: ['unit_fleet'] },

  // ── الإدارة ──
  {
    // مجموعة الإدارة بدون قيد أدوار — ظهورها يعتمد على أبنائها (كل ابن مقيّد بدوره/صلاحيته)،
    // حتى أي موظف ينمنح صلاحية إدارية (مثل إدارة المشاريع) توصله من دون تغيير دوره.
    // ما تطلع لكادر الميدان أبداً — الفني ما إله شغل بيها، والتيم ليدر
    // شغله الإداري (المشاريع، طلبات المواد) محله مجموعة «العمل» مالته.
    hideFromFieldStaff: true, // تقرير ١ (D4): بنود TECH_ROLES هنا تطلع لمسؤول الخدمة بس — التقني ياخذ «العمل» مالته (/tech-work-group).
    to: '/admin-group', label: 'العمل', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9"/></svg>,
    children: [
      // قرار (ع) 10-08: المحاسب — «العمل» وحدة: التدقيق والدوار، حساب الكلفة، فواتير الليدر.
      { to: '/finance-desk', label: '🧾 التدقيق والدوار', icon: <></>, roles: ['FINANCE'] },
      { to: '/cost-calc', label: '🧮 حساب الكلفة', icon: <></>, roles: ['FINANCE'] },
      { to: '/leader-invoices', label: '🧾 فواتير الليدر', icon: <></>, roles: ['FINANCE'] },
      // قرار (ع) 10-08: مكتب المراقب جوّا «العمل» — أول بند.
      { to: '/monitor-desk', label: '🗂️ مكتب المراقب', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', ...MON_SUBS] },
      // قرار (ع) 10-16: مكتب المراقب = مراقبة بس — الفواتير والجودة لمكاتبهن، بالصلاحية
      { to: '/accountant-desk', label: '🧾 مكتب المحاسب', icon: <></>, roles: ['ADMIN'], anyPermission: ['finance', 'finance_audit'], hideForRoles: ['FINANCE'] },
      { to: '/quality-desk', label: '⭐ مكتب الجودة', icon: <></>, roles: ['ADMIN', 'QUALITY_ENGINEER'], anyPermission: ['quality_control', 'complaints'] },
      { to: '/reports-desk', label: '📑 تقارير الحجوزات والمشاريع', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'mon_reports'], hideForRoles: ['QUALITY_ENGINEER'] },
      // (ع) 10-23: الإنجازات اليومية «تطلع للمدير والمالك والمراقب» — المدير يوصلها من الإجراءات
      { to: '/achievements', label: '📋 الإنجازات', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'mon_attendance'], hideForRoles: ['ADMIN', 'OWNER'] },
      // قرار (ع) 10-15: الخريطة وفحص المتأخرات تبويبات بمكتب المراقب · فحص الدقة للمالك بس.
      { monitorMenuHide: true, to: '/field-map', label: '🗺️ خريطة الميدان', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'mon_field'] },
      { monitorMenuHide: true, to: '/late-audit', label: '🔍 فحص المتأخرات', icon: <></>, roles: ['ADMIN', 'MONITOR'], permission: 'monitoring' },
      { ownerOnly: true, to: '/matrix-selfcheck', label: '🧪 فحص دقة ماتركس', icon: <></>, roles: ['ADMIN'] },
      {
        // بدون قيد أدوار هنا أيضاً — نفس مبدأ مجموعة "الإدارة" الأعلى: قيد على المجموعة
        // الوسيطة يمنع ظهورها بالكامل حتى لو ابن معيّن مسموح لدور/صلاحية موظف غير
        // مذكور بهذي القائمة (مثال حقيقي: PROCUREMENT_ADMIN مع صلاحية "جرد الأدوات").
        to: '/mgmt-employees', label: 'إدارة الموظفين', icon: <></>,
        children: [
          // ترتيب (ع) للمراقب: ساعات البيت والتقييم ينزلن هنا بدل القائمة الرئيسية.
          { to: '/remote-hours', label: '🏠 ساعات العمل من البيت', icon: <></>, roles: ['MONITOR'], anyPermission: ['remote_hours_manage', 'remote_hours_self'] },
          { to: '/my-ranking', label: '⭐ التقييم', icon: <></>, roles: ['MONITOR'] },
          // ═══ الوصول بالصلاحية مو بالدور ═══
          //
          // «إداري الكوادر» كان ياخذ هاي الشاشات لمجرد إن دوره اسمه
          // هيچ — بلا ما ينطيه أحد صلاحية. وهاي هي المشكلة نفسها الي
          // تظهر بالتصنيف: النظام يحكم بالمسمّى مو بالشغل.
          //
          // شلناه من قوائم الأدوار. صاحب الصلاحية يشوفها، والي ما عنده
          // ما يشوفها — مهما كان اسم دوره.
          //
          // ⚠️⚠️ أربعة بنود (إدارة الكوادر · نقاط الكي بي اي · تقييم
          // الأداء · طلبات الكادر) صارت بند واحد يفتح مكتباً بتبويبات
          // — نفس نمط «مكتب المراقب» بالضبط. الشرط هنا **اتحاد OR**
          // لشروط الأربعة الأصلية: ADMIN/MONITOR بالدور، أو أي وحدة
          // من الصلاحيات الأربعة ممنوحة (`permission`/`unlockPermission`
          // يتصرفان نفس التصرف بـ`isNavVisible` — تفتح العنصر بغض
          // النظر عن الدور)، فـ`anyPermission` تغطي الاثنين سوا.
          // والشاشات الأربع القديمة تبقى بمساراتها (`/employees` وغيرها)
          // — المكتب يضمّها بخاصية `embedded`، ما ينسخها.
          {
            to: '/staff-management-desk', label: 'إدارة الموظفين', icon: <></>,
            roles: ['ADMIN', 'MONITOR'],
            anyPermission: ['staff_management', 'kpi_management', 'performance_review', 'staff_requests'],
          },
          // الصلاحيات جانت مدفونة جوّا مجموعة «إدارة الصلاحيات» — يعني
          // خمس مستويات للوصول لشاشة وحدة. المجموعة انشالت والشاشتين
          // صعدن هنا مباشرة.
          // ⚠️ `permission` يقيّد ويفتح: المالك ومدير النظام يشوفونها
          // بأدوارهم، وأي أحد ثاني بس إذا انمنحله `departments_manage`
          // بالإيد — «بعدين نقرر المن ننطيها».
          // ⚠️ الإجازات انشالت من القائمة العلوية: الموظف يطلبها من
          // «جدول دوامي» مباشرة. بس المدير لازم يضل يوصل صندوق الطلبات
          // حتى يوافق — بلا هذا المدخل الطلبات تنتراكم وماكو منو يشوفها.
          // ═══ الموافقة على الإجازات = صلاحية تُمنح فرد-فرد ═══
      //
      // ⚠️ چان `roles` يتضمن MONITOR — يعني المراقب يوصله **بدوره**
      // بلا ما ينمنح شي، وغيره ما يوصله ولو أراد صاحب النظام ينطيه.
      // «اريد صلاحية للموافقة على الإجازات أنطيها لأي شخص يعجبني».
      //
      // ⚠️ المالك ومدير النظام يبقون بالدور — هما فوق نظام الصلاحيات
      // أصلاً، والخادم يعطيهما كل الشفتات (routesFor).
      { to: '/leaves', label: '🗓️ طلبات الإجازات', icon: <></>, roles: ['ADMIN', 'OWNER'], anyPermission: ['leave_approve_morning', 'leave_approve_evening'], hideForRoles: ['ADMIN', 'OWNER'] },
          // ⚠️ ADMIN بس — StatsPage.tsx نفسها تقفل على غير ADMIN
          // (role !== 'ADMIN')، وكان المراقب يشوف الرابط هنا ويفتح
          // دائماً على «غير مصرح». والخادم (`GET /api/stats`) صار
          // محمياً بـ`requireAdmin` نفسه — القفلان يطابقان القائمة.
        ],
      },
      // إدارة الإحصائيات — عنصر مستقل مباشر تحت "الإدارة"، مو داخل إدارة
      // الموظفين، حصراً لمدير النظام.
      { to: '/stats-management', label: '📊 الإحصائيات', icon: <></>, roles: ['ADMIN'], unlockPermission: 'employee_stats', hideForRoles: ['ADMIN', 'OWNER'] },
      // (دازاي 11-29) شبكة الشركة: شوكت وصل كل موظف، وشكد قعد قبل أول شغل
      { to: '/company-time', label: '⏳ وقت الموظفين بالشركة', icon: <></>, roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_attendance', 'staff_management'] },
      // (ك) 11-28: «معالجة الحالات الحرجة» لصاحب الصلاحية بلا وحدة الكوادر (مثل نائب الإدارة) — المدير والمالك يلگونها بوحدة الكوادر
      { to: '/action-plans', label: '🛡️ معالجة الحالات الحرجة', icon: <></>, roles: ['ADMIN'], unlockPermission: 'action_plan', hideForRoles: ['ADMIN', 'OWNER'] },
      // ═══ «إدارة العمل» انفكّت ═══
      // كانت مجموعة جوّا مجموعة: تضغط «الإدارة» فتنفتح «إدارة العمل»
      // فتنفتح الشاشات — ثلاث ضغطات. هسه محتوياتها مباشرة تحت «العمل».
      //
      // ═══ ودمج الحجوزات ═══
      // «الحجوزات» و«حجز جديد» و«تنسيق الحجوزات» صارن **بند واحد**،
      // والثلاثة خيارات من فوگ بالشاشة. الثلاثة نفس الشغلة: حجز
      // تسجّله، تنسّقه، وتتابعه.
      {
        to: '/bookings', label: '📋 الحجوزات', icon: <></>,
        roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR', 'FINANCE'],
        anyPermission: ['view_bookings', 'coordinator', 'sales_booking'],
        unlockPermission: 'view_bookings',
        // منو عنده حق **التسجيل** بس، الشاشة تفتحله «حجز جديد» وبس —
        // فالاسم يگول شغله الحقيقي بدل ما يوهمه بمحطات ما يشوفها.
        labelFor: (ctx) => {
          const canViewAll = isAdminOrOwner(ctx.employee)
            || ['HR_COORDINATOR', 'MONITOR', 'FINANCE', 'PROJECT_MANAGER', 'PROCUREMENT_ADMIN']
              .includes(ctx.employee?.role ?? '')
            || ['view_bookings', 'coordinator', 'crew_management', 'mission_tracking',
              'procurement', 'monitoring', 'finance'].some((p) => ctx.permissions.includes(p))
          return canViewAll ? '📋 الحجوزات' : '＋ إنشاء حجز'
        },
      },
      { to: '/my-handovers', label: '🛠️ حجوزاتي المسلّمة', icon: <></>, roles: TECH_ROLES },
      // (ل) 11-24 دازاي: الخطأ الفني والتصحيح — الكادر يسجّل، المراقب يوافق
      // (دازاي 11-28) أبو الجودة يسجّل الخطأ من الاتصال أو الشكوى
      { to: '/rework', label: '🔧 الخطأ الفني والتصحيح', icon: <></>, roles: [...TECH_ROLES, 'TECHNICIAN', 'MONITOR', 'ADMIN', 'QUALITY_ENGINEER'], hideIfAnyPermission: ['unit_quality'] },
      // (ع) 11-08: 🔄 عقود الصيانة الدورية — نفس حارس /api/maintenance-contracts (ADMIN أو coordinator)
      // (دازاي 11-28) انشالت من القائمة لحد ما تنحتاج — تنفتح من «⚙️ الإعدادات ← 🔄 عقود الصيانة»
      // ماتركس — فرص البيع: نفس حارس GET /api/ai/opportunities (ADMIN/OWNER أو sales_booking).
      { monitorMenuHide: true, to: '/sales-opportunities', label: '💡 فرص البيع', icon: <></>, roles: ['ADMIN'], permission: 'sales_booking', hideForRoles: [...TECH_ROLES, 'SALES', 'ADMIN'] }, // قرار (ع) 10-08: ما تطلع للمبيعات
      // قرار (ع) 10-08: طلبات GPS للمبيعات صارت جوّا «العمل».
      {
        to: '/gps-group', label: '📡 GPS', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M21 10c0 7-9 13-9 13s-9-6-9-13a9 9 0 0 1 18 0z"/><circle cx="12" cy="10" r="3"/></svg>,
        roles: ['SALES'],
        children: [
          { to: '/gps/purchase', label: 'طلب GPS جديد', icon: <></>, roles: ['SALES'], unlockPermission: 'gps_requests' },
          { to: '/gps/delivery', label: 'تسليم أجهزة GPS', icon: <></>, roles: ['SALES'], unlockPermission: 'gps_requests' },
          { to: '/gps/renewal', label: 'طلب تجديد GPS', icon: <></>, roles: ['SALES'], unlockPermission: 'gps_requests' },
          { to: '/gps/maintenance-request', label: 'طلب صيانة GPS', icon: <></>, roles: ['SALES'], unlockPermission: 'gps_requests' },
        ],
      },
      { monitorMenuHide: true, to: '/customers', label: 'الزبائن', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR'], permission: 'manage_customers' },
      // ⚠️ «📅 الحجوزات المؤجلة» انشالت: نفس حجوزاتها تطلع بسلّة
      // «حجوزات مؤجّلة» جوّا «ما وصلت للتنفيذ» بشاشة الحجوزات، مع
      // نفس إمكانية تحديد موعد جديد.
      { monitorMenuHide: true, to: '/bookings-archive', label: 'أرشيف الحجوزات', icon: <></>, roles: ['ADMIN', 'MONITOR'], permission: 'bookings_archive', hideForRoles: ['ADMIN'] }, // (ع) 10-13: للمدير والمالك تبويب جوّا الحجوزات
      // ⚠️ «🔄 حجوزات تحتاج إكمال» انشالت: صارت محطة جوّا شاشة
      // الحجوزات بين «مكلّف» و«تم الإنجاز» — «ما أريدها بالقائمة
      // الجانبية، أريدها تطلع بجانب الحجوزات وحجوزات بانتظار
      // التثبيت».
      // ⚠️ «ما وصلت للتنفيذ» انشالت من القائمة: نفس الحجوزات تطلع
      // بشاشة «الحجوزات» بفلاترها، وبند ثاني إلها يعني نفس الحجز
      // بمكانين والإداري يشتغل على وحدة وينسى الثانية.
      // ⚠️ المالك ومدير النظام بس — تحليل سلوك موظف بيد زميله يتحول لسلاح.
      { to: '/ai-insights', label: '🧠 مؤشرات الذكاء الاصطناعي', icon: <></>, roles: ['ADMIN'] },
      // ماتركس — تقرير المالك الأسبوعي: نفس حارس GET /api/ai/weekly-report (ADMIN/OWNER بس).
      { to: '/weekly-report', label: '📊 التقرير الأسبوعي', icon: <></>, roles: ['ADMIN'] },
      // (ع) 11-04: طلبات الموظفين للمدير — نفس حارس GET /api/manager-requests (ADMIN/OWNER)
      { to: '/manager-requests', label: '📨 طلبات للمدير', icon: <></>, roles: ['ADMIN'] },
      // قرار (ع) 10-05: كل خصم من أول يوم بالنظام — للمدير والمالك بس.
      { to: '/discipline-record', label: '📒 سجل الانضباط الوظيفي', icon: <></>, roles: ['ADMIN'], hideForRoles: ['ADMIN', 'OWNER'] },
      // قرار (ع) 10-05: الفضفضة والمشاكل الوظيفية — نفس حارس requireMonitor.
      // قرار (ع) 10-05: ماتركس ٦٠٪ + البشر ٤٠٪ — نفس حارس GET /api/staff-score (requireMonitor).
      // قرار (ع) 10-06: فلوس المشاريع — نفس حارس GET /api/project-payments/overview.
      { monitorMenuHide: true, to: '/project-payments', label: '💰 فلوس المشاريع', icon: <></>, roles: ['ADMIN', 'FINANCE', 'PROJECT_MANAGER', 'MONITOR'], anyPermission: ['finance', 'finance_audit', 'project_management', 'monitoring'] },
      { monitorMenuHide: true, hideForRoles: ['QUALITY_ENGINEER', 'ADMIN', 'OWNER'], to: '/staff-score', label: '🏆 تصنيف المدراء والموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
      { hideForRoles: ['QUALITY_ENGINEER'], to: '/staff-reports', label: '🧾 تقارير الموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_staff', 'staff_management'] },
      { hideForRoles: ['QUALITY_ENGINEER'], to: '/employee-dossier', label: '📂 ملف الموظف', icon: <></>, roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_staff', 'staff_management'] },
      { monitorMenuHide: true, hideForRoles: ['QUALITY_ENGINEER'], to: '/peer-voice', label: '🗣️ صوت الموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
      // (ع) 11-07: 🔁 الرجعات — نفس حارس GET /api/revisits (requireMonitor)
      { hideForRoles: ['QUALITY_ENGINEER'], to: '/revisits', label: '🔁 الرجعات', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing'] },
      { monitorMenuHide: true, hideForRoles: ['QUALITY_ENGINEER'], to: '/workplace-issues', label: '🤝 المشاكل الوظيفية', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
      // ماتركس — صندوق القرارات: نفس حارس GET /api/ai/decisions (ADMIN/OWNER بس).
      { to: '/matrix/decisions', label: '🤖 صندوق قرارات ماتركس', icon: <></>, roles: ['ADMIN'] },
      // نفس منطق الأعلى: تحليل تكرار حجوزات/زبائن بيد موظف ثاني حساس بنفس الطريقة
      { monitorMenuHide: true, to: '/duplicate-review', label: '🤖 ماتركس — التكرار', icon: <></>, roles: ['ADMIN'], permission: 'duplicate_review' },
      { to: '/achievements', label: '📋 الإنجازات', icon: <></>, roles: ['ADMIN'], hideForRoles: ['ADMIN', 'OWNER'] },
      // دليل الأدوار — يوضّح منو يوصل لوين، فمحله عند من يوزّع الصلاحيات
      { to: '/solar', label: '☀️ الطاقة الشمسية', icon: <></>, roles: ['ADMIN', 'OWNER', 'MONITOR', 'TECHNICIAN', 'SERVICE_MANAGER'], permission: 'solar_system' },
      // (ل) 11-12 دازاي: استفسارات الطاقة الشمسية — نفس حارس /api/solar-inquiries (الخدمة: الصلاحيات الثلاث أو المدير)
      { to: '/solar-inquiries', label: '📞 استفسارات الطاقة الشمسية', icon: <></>, roles: ['ADMIN', 'QUALITY_ENGINEER'], anyPermission: ['solar_inquiry', 'solar_inquiry_tech', 'quality_control'] },
          { monitorMenuHide: true, to: '/missions', label: 'تتبع المهام', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR'], permission: 'mission_tracking', hideForRoles: ['FINANCE'] },
          // الشكاوى ومتابعة الجودة جانن تحت «إدارة الموظفين» — وهنّ شغل
          // على الزبون مو على ملف الموظف. محلهن هنا مع باقي شغل العمل.
          // شاشة البت بطلبات حذف الحجوزات. كانت مدفونة جوّا وحدة العلاقات
          // العامة، ووحدة كاملة تنحجب عن أي واحد ما عنده صلاحية الوحدة —
          // فالمالك كان يوصله إشعار الطلب وما يلكه مكان يوافق بيه. محلها
          // المنطقي هنا: هي قرار على حجز.
      // ⚠️ «طلبات حذف الحجوزات» انشالت من القائمة — صارت **خانة وحدة**
      // بشاشة الحجوزات نفسها («بانتظار قرار الحذف»)، وين الحجز موجود
      // أصلاً. بندان لنفس الشغلة يخلّي الإداري يدوّر بمكانين.
      // ⚠️ والمسار `/booking-delete-requests` يبقى شغّالاً — روابط
      // محفوظة وإشعارات تودّي إله.
      {
        // الجي بي اس صارت خدمة بتحكم صلاحية "gps_system" — مو دور وظيفي منفصل،
        // فأي موظف عنده هذي الصلاحية (مسؤول خدمة الجي بي اس أو المراقب) يشوفها.
        to: '/mgmt-services', label: 'إدارة الخدمات', icon: <></>,
        children: [
          // ═══ ⚠️ الست شاشات مخفية عن المراقب ═══
          //
          // «ماريدها تضهر بهاي الطريقة للمراقب — أريد تضهر كنتائج:
          // يشوف أسماء الزبائن والمشاكل والاشتراكات وشوكت تخلص. ما
          // تخلي وحدة هيج، ماريد أزيد ازدحامها».
          //
          // هذي شاشات **تشغيل** (يوافق على طلب، يحرق شريحة، يجدّد
          // اشتراك) — شغل مسؤول الجي بي اس، مو شغل مراقب. المراقب
          // ياخذ النتائج بتبويب واحد جوّا مكتبه بدل ست بنود بقائمته.
          //
          // ⚠️ `hideForRoles` يشتغل **قبل أي منح** — فحتى لو انمنح
          // المراقب `gps_system` (وهي من صلاحياته الافتراضية)، ما
          // يشوف هذي البنود. وإداري الجي بي اس ما يتأثر إطلاقاً.
          // ═══ ستة بنود صارن اثنين ═══
          //
          // «المفروض يتوزعن ع الواجهات: طلبات الصيانة وطلبات جديد
          // وطلبات معلقة يكونن بواجهة وحدهن، والشرائح والمتابعة ونظام
          // الجي بي اس يكونن بواجهة وحدهن».
          //
          // فالتقسيم صار بالشغل مو بالشاشة:
          //  • «نظام GPS» = المتابعة والحالة (نظرة عامة · الاشتراكات ·
          //    الشرائح · متابعة التجديد) — تبويبات جوّا الشاشة.
          //  • «طلبات GPS» = البتّ (معلقة · تجديد · صيانة).
          //
          // ⚠️ الشاشات نفسها ما انلمست — نفس الملفات تنعرض بـ`embedded`،
          // ومسارتها القديمة باقية شغّالة فما ينكسر رابط محفوظ.
          { to: '/gps', label: '📡 نظام GPS', icon: <></>, permission: 'gps_system', hideForRoles: ['MONITOR', ...TECH_ROLES] },
          // للتقني ومسؤول الخدمة: بند واحد «جي بي اس» — الطلبات صارت تبويب جوّاه.
          { to: '/gps', label: '📡 نظام GPS', icon: <></>, permission: 'gps_system', roles: TECH_ROLES, hideForRoles: ['MONITOR'] }, // المراقب: الجي بي اس تبويب بمكتبه
          // (دازاي 11-01) «لوحتي GPS» جوّا خدمة الجي بي اس — مو خيار وحده بالقائمة
          { to: '/gps/employee', label: '📍 لوحتي GPS', icon: <></>, roles: ['TECHNICIAN'], gpsSkillOnly: true },
          { to: '/gps/requests-hub', label: '📥 طلبات GPS', icon: <></>, permission: 'gps_system', hideForRoles: ['MONITOR', ...TECH_ROLES] },
          // فواتير وتقارير الخدمة جوّا «إدارة الخدمات» للتقني ومسؤول الخدمة (مو طايفة برّا).
          { to: '/leader-invoices/new?service=1', label: '🛰️ فاتورة خدمة', icon: <></>, anyPermission: ['invoice_gps', 'invoice_dashcam'], roles: TECH_ROLES },
          { to: '/work-reports', label: '📝 تقرير خدمة', icon: <></>, anyPermission: ['invoice_gps', 'invoice_dashcam'], roles: TECH_ROLES },
          { to: '/leader-invoices', label: '🧾 فواتير خدماتي', icon: <></>, labelFor: leaderInvoicesLabel,  anyPermission: ['invoice_gps', 'invoice_dashcam'], roles: TECH_ROLES },
          // ⚠️ متابعة التجديد بند مستقل **بعد** لمهندس الجودة: هو عنده
          // `quality_control` بلا `gps_system`، فلو انشال البند يفقد
          // شغله كله — والتبويب جوّا «نظام GPS» ما يوصله.
          { to: '/gps/follow-up', label: '🔄 متابعة تجديد الاشتراكات', icon: <></>, permission: 'quality_control', hideForRoles: ['MONITOR'] },
          { to: '/service-managers', label: 'مسؤولو الخدمات', icon: <></>, roles: ['ADMIN'], unlockPermission: 'service_managers' },
          // أسعار الشبكات — تنعدّل من الشاشة لأنها لسه تتبني وتتغيّر
          { to: '/network-prices', label: 'أسعار الشبكات', icon: <></>, roles: ['ADMIN'], unlockPermission: 'network_prices' },
        ],
      },
      {
        // إدارة المشاريع صارت صلاحية: أي موظف عنده project_management يشوفها بغض النظر عن دوره
        to: '/mgmt-projects', label: 'إدارة المشاريع', icon: <></>,
        hideForRoles: TECH_ROLES,
        // قرار (ع) 10-09: الي عنده «إضافة مشروع» أو «عرض سعر» بس يشوفها «المشاريع»
        labelFor: (ctx) => (ctx.permissions.includes('project_management') || ['ADMIN', 'PROJECT_MANAGER'].includes(ctx.employee?.role ?? '') ? 'إدارة المشاريع' : 'المشاريع'),
        children: [
          { to: '/projects', label: '🏗️ المشاريع', icon: <></>, anyPermission: ['project_management', 'project_create_only'], unlockPermission: 'project_management', labelFor: projectsLabel },
          { to: '/project-work-types', label: 'إعدادات: أنواع الأعمال', icon: <></>, permission: 'project_management' },
          { to: '/project-statistics', label: '📊 إحصائيات المشاريع', icon: <></>, permission: 'project_management' },
      { to: '/checklists', label: 'الكشوفات', icon: <></>, permission: 'project_management' },
          { to: '/staff-requests', label: 'طلبات الكادر', icon: <></>, permission: 'project_management', hideForRoles: ['ADMIN', 'OWNER'] },
          { to: '/quotations', label: 'عروض الأسعار', icon: <></>, anyPermission: ['quotation_create', 'quotation_edit_own', 'quotation_manage_all', 'quotation_system'] },
          { to: '/products', label: '📦 المنتجات', icon: <></>, anyPermission: ['quotation_manage_all', 'quotation_system', 'content_technician', 'quotation_create'] },
        ],
      },
      // قرار (ع) 10-07: للتقني ومسؤول الخدمة «المشاريع» بدل «إدارة المشاريع».
      // قرار (ع) 10-08: «عروض الأسعار» بدل «إنشاء عرض سعر» حتى يشوفون عروضهم القديمة — الإنشاء زر داخلها.
      {
        to: '/tech-projects', label: '🏗️ المشاريع', icon: <></>, roles: TECH_ROLES,
        children: [
          { to: '/projects?add=1', label: '➕ إضافة مشروع جديد', icon: <></>, anyPermission: ['project_management', 'project_create_only'], roles: TECH_ROLES },
          { to: '/quotations', label: '📄 عروض الأسعار', icon: <></>, anyPermission: ['quotation_create', 'quotation_edit_own', 'quotation_manage_all', 'quotation_system'], roles: TECH_ROLES },
          { to: '/products', label: '📦 المنتجات', icon: <></>, anyPermission: ['quotation_manage_all', 'quotation_system', 'content_technician', 'quotation_create'], roles: TECH_ROLES },
          { to: '/my-projects', label: '📥 المشاريع الموجّهة لي', icon: <></>, permission: 'my_projects', roles: TECH_ROLES },
        ],
      },
      // قرار (ع) 10-06: «المشاريع الموجّهة لي» مباشرة تحت «العمل» جنب «إضافة مشروع».
      { to: '/my-projects', label: 'المشاريع الموجّهة لي', icon: <></>, permission: 'my_projects', hideForRoles: [...TECH_ROLES, 'ADMIN', 'OWNER'] },
      // قرار (ع) 10-06: موردين التقنيين — التقني يضيف والمدير يختار لكل تقني.
      // قرار (ع) 10-07: مكانه «وحدة التقنيين» — هنا يبقى بس للي ما عنده الوحدة.
      { to: '/tech-suppliers', label: '🏪 موردين التقنيين', icon: <></>, roles: ['ADMIN', 'ENGINEER', 'TECHNICAL', 'SERVICE_MANAGER'], unlockPermission: 'tech_suppliers', hideForRoles: ['ADMIN'], hideIfAnyPermission: ['unit_technicians'] },
      {
        to: '/mgmt-finance', label: 'إدارة الحسابات', icon: <></>,
        // (دازاي 11-28) «ادارة الحسابات تكون داخل وحدة الحسابات»: صاحب الوحدة يشوفها هناك بس
        hideIfAnyPermission: ['unit_accounts'],
        // ⚠️ محجوبة عن المحاسب: محتواها **نفسه** محتوى «العمل» مالته
        // كلمة بكلمة، فكان يشوف نفس التسع شاشات مرتين — مرة بالإدارة
        // ومرة بالعمل. «ماريد الأوامر تتكرر… أحتاج واحد مو ثنينهن».
        // للمدير والمراقب تبقى مثل ما هي: هذول ما عندهم «العمل» مال
        // المحاسب أصلاً، فما يتكرر عندهم شي.
        hideForRoles: ['FINANCE'],
        children: [
          // ⚠️ جانن مخفيّات عن المراقب بحجة إن «الخادم يرفضه» — وهاي
          // **غلط**: المراقب عنده صلاحية «المالية» بافتراضي دوره فالخادم
          // يقبله أصلاً. والأسوأ إن `hideForRoles` تُفحص **قبل** قاعدة
          // «المنح يفتح»، فصار المالك ينطي صلاحية وما تظهر ولا شاشة —
          // ويجيب رابط الشاشة باليد من المحاسب ويدزّه للمراقب.
          // هسه: يشوفهن، والقرار داخلهن بيد صاحب `finance_audit` وبس.
          // ⚠️ ونسخ نفس البنود بمجموعة «وحدة الحسابات» جوّه تبقى
          // محجوبة عن المراقب — هذا الي يمنع تكرار الشاشة بمحلين.
          { to: '/finance', label: 'تدقيق الحسابات', icon: <></>, roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance', 'finance_audit'] },
      { to: '/daily-audit', label: '📅 التدقيق اليومي', icon: <></>, roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance', 'finance_audit'] },
      // (ع) 10-14: سجل الآجل — نفس حارس التدقيق
      { to: '/credits', label: '⏳ الآجل', icon: <></>, capability: 'credits', roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance', 'finance_audit'] },
          // فواتير الليدر تترحّل للمحاسب بتفاصيلها حتى يدققها ويعتمدها
          { to: '/revolving-fund', label: '💵 الدوار', icon: <></>, capability: 'funds', permission: 'revolving_fund' },
      { to: '/vouchers', label: '🧾 سندات الصرف', icon: <></>, roles: ['ADMIN'], unlockAnyPermission: ['finance'] },
          // (ل) 11-25 دازاي: سندات الصرف
          { to: '/vouchers', label: '🧾 سندات الصرف', icon: <></>, roles: ['ADMIN'], unlockAnyPermission: ['finance'] },
      { to: '/audit-issues', label: '💸 بلاغات أخطاء التدقيق', icon: <></>, roles: ['ADMIN', 'MONITOR', 'QUALITY_ENGINEER', 'FINANCE'], unlockAnyPermission: ['audit_issues', 'finance_audit'] },
      // موجودة بالقائمة الرئيسية كمان — منحطة هنا لأن محلها المنطقي الحسابات
      { to: '/leader-invoices/new', label: '🧮 حساب الكلفة', icon: <></>, permission: 'execution_cost' },
      { to: '/decor-rates', label: '🪚 أسعار الديكور', icon: <></>, roles: ['ADMIN'], strict: true },
          { to: '/gps-install-costs', label: '🔧 حساب تكاليف الشد', icon: <></>, roles: ['ADMIN', 'FINANCE'], unlockPermission: 'gps_install_costs' },
          // شاشة مراجعة كل الفواتير — للمحاسب والمراقب والمدير والمالك.
          // الليدر إله بنده الخاص تحت (يشوف فواتيره هو بس).
          { to: '/leader-invoices', label: '🧾 فواتير الليدر', icon: <></>, labelFor: leaderInvoicesLabel,  roles: ['ADMIN'], anyPermission: ['leader_invoices_view', 'finance', 'finance_audit', 'leader_basket'] },
          { to: '/expenses', label: 'إدارة المصاريف', icon: <></>, roles: ['ADMIN', 'FINANCE'], unlockPermission: 'expenses_manage' },
        ],
      },
      {
        to: '/mgmt-procurement', label: 'المشتريات والمخازن', icon: <></>,
        // (دازاي 11-28) «المشتريات والمخازن الي بداخل العمل تصير بداخل وحدة المشتريات»
        hideIfAnyPermission: ['unit_procurement'],
        children: [
          { to: '/procurement', label: 'طلبات المواد', icon: <></>, roles: ['ADMIN', 'MONITOR', 'PROJECT_MANAGER', 'TECHNICIAN', 'PROCUREMENT_ADMIN'], permission: 'procurement' },
          // جرد الأدوات جان تحت «إدارة الموظفين» — وهو مخزن مو ملف موظف
          { to: '/inventory', label: 'جرد الأدوات', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR', 'PROCUREMENT_ADMIN'], permission: 'inventory', hideForRoles: ['MONITOR'] },
          // (ع) 10-16: أبو الكميات — يضيف الأدوات التخصصية وعددها وينطي منها (نفس حارس الخادم: ADMIN/PROCUREMENT_ADMIN)
          { to: '/store-tools', label: '🧰 أدوات المخزن', icon: <></>, roles: ['ADMIN', 'PROCUREMENT_ADMIN'], strict: true },
          { to: '/suppliers', label: 'الموردون', icon: <></>, anyPermission: ['suppliers_management'] },
          { to: '/stock', label: '📦 المخزن', icon: <></>, anyPermission: ['stock_view', 'stock_move', 'stock_manage'] },
        ],
      },
      {
        // إدارة المركبات ما تظل معزولة بره قائمة الإدارة — صارت مجموعة فرعية هنا
        to: '/mgmt-vehicles', label: 'المركبات', icon: <></>,
        children: [
          { to: '/vehicles', label: 'إدارة المركبات', icon: <></>, permission: 'vehicle_management' },
          { to: '/vehicle-drivers', label: '🪪 السائقون وبطاقات الوقود', icon: <></>, permission: 'vehicle_management' },
          { to: '/vehicle-tracking', label: '🚗 متابعة السيارات', icon: <></>, permission: 'vehicle_management' },
          // لوحة الأسطول جانت تحت «وحدة المشتريات والمخازن» — ما إلها علاقة
          { to: '/fleet-dashboard', label: 'لوحة تحكم الأسطول', icon: <></>, permission: 'vehicle_management', hideForRoles: ['PROCUREMENT_ADMIN'] },
          // الحجز والمهمات — مساراتهم بالباك كلها requireVehicleMgmt
          { to: '/vehicle-bookings', label: 'حجز المركبات', icon: <></>, permission: 'vehicle_management' },
          { to: '/vehicle-missions', label: 'مهمات المركبات', icon: <></>, permission: 'vehicle_management' },
        ],
      },
    ],
  },

  // صندوق المراقب أول شي بباب المراقبة: هو الي «يوصله» شغل، وبقية
  // الشاشات تفرّج بس.
  // ⚠️ المكتب **أول** بند: هو الباب الي نريد المراقب يدخل منه، وحطّه
  // بالآخر يخلّيه يفتح الأبواب القديمة بالعادة ولا يشوفه أبداً.
  // ⚠️ «صندوق المراقب» انشال من القائمة — هو **نفس الشاشة** الي تنعرض
  // كأول تبويب بمكتب المراقب (بخاصية embedded). بندان يودّيان لنفس
  // الشي = تكرار صرف. والمسار `/monitor-inbox` يبقى شغّالاً للروابط
  // المحفوظة والإشعارات.
  // (دازاي 10-26) ليدر سابق يكمّل ورق حجوزاته — يطلع بس لصاحب الصلاحية المؤقتة
  { to: '/my-paperwork', label: '📄 ورق حجوزاتي القديمة', icon: <span>📄</span>, permission: 'paperwork_carryover' },
  // (ك 11-23) تقارير اتصال التقنيين — المراقب ومدير/نائب العمليات والإدارة (الفحص بـisNavVisible ونفسه بالخادم)
  // (دازاي 11-28) «داخل وحدة الرقابة»: صاحب الوحدة يشوفها هناك، والباقين بمكانها
  { to: '/tech-contact-reports', label: '☎️ تقارير اتصال التقنيين', icon: <span>☎️</span>, hideIfAnyPermission: ['unit_monitoring'] },
  // "خريطة المواقع" انشالت من القائمة — الفني هسه يشوف طريق مهمته مباشرة
  // من صفحة "مهامي" (بوب-أب داخل نفس الصفحة، بدون تحويل لصفحة ثانية).
  // مدير المشاريع مدير مو فني: ما عنده مهام تنستلم ولا تقييم ولا تصنيف ولا تقارير عمل
  // تقرير ٢: «مصاريفي» لمدير المشاريع — چانت جوّا «العمل» مال الميدان (fieldStaffOnly) فما تطلعله.
  { to: '/my-expenses', label: 'مصاريفي', icon: icon('M12 1v22 M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6'), roles: ['PROJECT_MANAGER'] },
  {
    // مجموعة "العمل" للفني/الليدر — مهامه اليومية ومصاريفه وتقاريره وفواتيره
    fieldStaffOnly: true,
    to: '/tech-work-group', label: 'العمل', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>,
    children: [
      // الفني العادي (بلا قائمة إدارية) يلگى «لوحتي GPS» هنا — نفس الحارس
      { to: '/gps/employee', label: '📍 لوحتي GPS', icon: <></>, roles: ['TECHNICIAN'], gpsSkillOnly: true, plainFieldOnly: true },
      // موردين التقنيين للفني الي عنده الصلاحية (مسؤول خدمة مثلاً).
      { to: '/tech-suppliers', label: '🏪 موردين التقنيين', icon: <></>, permission: 'tech_suppliers', hideIfAnyPermission: ['unit_technicians'] },
      // ⚠️ «التقارير» و«فواتير الليدر» انشالن من هنا عن قصد — صاروا
      // خيارين جوّا شاشة «مهامي» نفسها.
      //
      // الثلاثة نفس الشغل: حجزك، وفاتورة حجزك، وتقرير حجزك. لما كانوا
      // ثلاث بنود بالقائمة، الفني يخلص الحجز ويطلع للقائمة ويدور على
      // البند الثاني حتى يكمّل نفس الشغلة — وأغلبهم ما كانوا يدورون.
      //
      // (المحاسب والمراقب والمدير إلهم بندهم الخاص بمجموعة الحسابات
      // — ذاك يشوف فواتير **الكل**، وهذا يشوف فواتيره هو.)
      { to: '/my-tasks', label: '🔧 مهام الميدان', icon: <></>, roles: ['TECHNICIAN', 'TECHNICAL'] },
      { to: '/my-handovers', label: '🛠️ حجوزاتي المسلّمة', icon: <></>, roles: ['TECHNICAL'] },
      // ⚠️ «مصاريفي» انشالت من هنا — صارت خيار جوّا «مهامي» ويّا
      // الحجوزات والفواتير والتقارير. الأربعة يخصّون نفس الشغل:
      // حجزك، وفاتورة حجزك، وتقرير حجزك، ومصاريف حجزك.
      //
      // (مدير المشاريع ما عنده «مهامي»، فيبقى بنده هنا — بدونه
      // يفقد الوصول لمصاريفه نهائياً.)
      // حسبتان مختلفتان بنفس المحرك:
      //  • «استفسار زبون» = رقم بس، ما ينحفظ ولا ينربط بحجز — للزبون
      //    الي يسأل عن السعر قبل ما يحجز.
      //  • «حساب كلفة زبون (حجز)» = نفس الحساب بس مربوط بالحجز الي
      //    راح يطلع له الليدر، ويترحّل فاتورة للمحاسب.
      // مدخل واحد للاثنين — الشاشة نفسها تسأل: استفسار لو مربوط بحجز
      { to: '/leader-invoices/new', label: '🧮 حساب الكلفة', icon: <></>, roles: ['TECHNICIAN', 'TECHNICAL'], leaderOnly: true, permission: 'execution_cost' },
      // (دازاي 10-28) التقني يكتب فاتورة الحجز المرحّل إله (والي انحل بالتلفون بلا فاتورة)
      { to: '/handover-invoices', label: '🧾 فواتير حجوزاتي المرحّلة', icon: <></>, roles: ['TECHNICIAN', 'TECHNICAL'] },
      // ⚠️ «حساب كلفة الكاميرات» و«حساب كلفة الشبكات» انشالن من هنا —
      // الثلاثة كانوا ثلاث بنود متشابهة الأسماء بالقائمة، والليدر
      // يحتار أي وحدة يفتح.
      //
      // صاروا **خيارين جوّا «حساب الكلفة»** بخانة اختيار نوع العمل:
      // تختار كاميرات أو شبكات فيوديك لحاسبتها. وهذا أصح منطقياً
      // بعد — الاثنين تسعيرتهن **شرائح** (الشبكات: ١٢٬٠٠٠ لحد ٢٠م
      // وبعدها للمتر؛ الكاميرات: شيت مستقل بمعادلة غير)، فما ينفع
      // ينحسبن بجدول المنظومات العادي.
      //
      // (المحاسب والمدير إلهم بندهم الخاص بمجموعة الحسابات — ذاك
      // مدخل تسعير مستقل مو مربوط بشغل ليدر معيّن.)
      // صيانة الأجهزة العامة: حصراً للتيم ليدر (شيت "صيانة الاجهزة")
      { to: '/device-maintenance', label: 'صيانة الأجهزة', icon: <></>, roles: ['TECHNICIAN', 'TECHNICAL'], leaderOnly: true, unlockPermission: 'device_maintenance' },
      // طلبات المواد — شغل ميدان مو إدارة، فمحلها هنا مو باب «الإدارة»
      { to: '/procurement', label: 'طلبات المواد', icon: <></>, roles: ['TECHNICIAN', 'TECHNICAL'], permission: 'procurement' },
      // ═══ «الجرد» بند واحد ═══
      // كان مجموعة تنفتح على بندين («جرد أدواتي» و«جرد أدوات فريقي»)،
      // يعني ضغطتين حتى توصل لشغلة وحدة. صار بند واحد يفتح الشاشة،
      // والاختيار بين «جرد عدتي» و«جرد أدوات فريقي» من فوگ بالواجهة.
      { to: '/my-inventory', label: 'الجرد', icon: <></>, roles: ['TECHNICIAN', 'TECHNICAL'] },
      // ═══ «المشاريع» بند واحد ═══
      // كانت مجموعة تنفتح على بندين. صارت بند واحد يفتح الشاشة،
      // والاختيار بين «كل المشاريع» و«الموجّهة لي» وزر «إضافة مشروع»
      // من فوگ بالواجهة — نفس نمط «مهامي» و«الجرد» و«التقييم».
      //
      // ⚠️ المدخل ‎/my-projects‎ لأن الفني الي ما عنده إدارة مشاريع
      // ما يشوف إلا الموجّهة له، والشاشة تفتح عليها مباشرة. ومن عنده
      // الإدارة يلگه الخيارين من فوگ.
      // قرار (ع) 10-08: «خيار المشاريع ما يطلع لليدر ولا للفني» — التقني بس (أو منح my_projects بالإيد).
      { to: '/my-projects', label: '🏗️ المشاريع', icon: <></>, roles: ['TECHNICAL'], unlockPermission: 'my_projects' },
    ],
  },

  // ═══ فاصل: تحته "الوحدات" — كل وحدة إدارية تجمع محتوياتها تحت باب واحد.
  // الجودة/مراجعة تقارير العمل صارت بس داخل "وحدة الجودة والسلامة المهنية"،
  // وتدقيق تنسيق الحجوزات صار بس داخل "وحدة الرقابة" — ما ضلوا عناصر
  // منفصلة هنا حتى ما تتكرر بالقائمة.
  // ملاحظة: وحدات "الإعلام والعلاقات العامة" و"التصميم" و"التقنيات (IT)" ما
  // ضفناها لأنه ما عندها صفحات مبنية بالنظام بعد — تحتاج طلب منفصل لبنائها.

  // ═══ فاتورة خدمة (جي بي اس / داش كام) ═══
  //
  // 🔴 **الصلاحية چانت موجودة والباب مفقود**: مالك النظام منح
  // `invoice_gps` و`invoice_dashcam` لموظفين اثنين و«ما طلعت عدهم».
  // والسبب إن **كل** بنود «حساب الكلفة» (٣ بنود) مشروطة بصلاحية
  // **ثانية** هي `execution_cost`، وواحد منها يشترط زيادةً دور
  // فني/تقني + ليدر. فالموظف الي عنده صلاحية الفاتورة وما عنده
  // `execution_cost` **ما يشوف ولا رابط** — والخادم أصلاً يقبل
  // فاتورته (شوف حارس `POST /api/leader-invoices/service`).
  //
  // ⚠️ **بند مستقل مو تعديل على بنود `execution_cost`**: تعديلها
  // يمسّ ليدرات شغّالين، وهذا الباب يخص شغلاً ثانياً تماماً —
  // «الداش كام والجي بي اس ما يرادلهن تيم وليدر».
  //
  // ⚠️ و**على المستوى الأعلى مو جوّا مجموعة**: بنود حساب الكلفة
  // ساكنة بمجموعة «الحسابات» و«العمل»، والمجموعة نفسها محجوبة عن
  // موظف عادي — فباب جوّاها يبقى مقفولاً.
  //
  // و`?service=1` تفتح وضع فاتورة الخدمة تلقائياً بالشاشة.
  //
  // 🔴 **والوسم بلا نوع بقصد**: چان «فاتورة خدمة (جي بي اس / داش
  // كام)» — نص ثابت يطلع للكل، فالموظف الي عنده `invoice_dashcam`
  // وبس يشوف **«جي بي اس»** بقائمته، والعكس. يعني القائمة تگوله
  // إنه يكدر يسوي شي ما يكدر عليه. والوسم واحد لكل الموظفين
  // (`label` نص مو دالة)، فأي نوع نكتبه يكذب على نصهم.
  // ⚠️ وما انكسر لبندين: (ع) رفض التكرار بالقائمة صراحةً («ماريد
  // تطلع بخانة وحدها»)، والي عنده الاثنين راح يشوف بندين لنفس
  // الشاشة. والنوع ينختار جوّا الشاشة، وهي **تعرض المسموح وبس**.
  // قرار (ع) 10-07: «الحجوزات» المرحّلة — التقني ومسؤول الخدمة يشوفونها جوّا «العمل»؛
  // هذا البند لمسؤول خدمة دوره غير (ينعرف بصلاحية الفواتير).
  { to: '/my-handovers', label: '🛠️ حجوزاتي المسلّمة', icon: icon('M8 2v4M16 2v4M3 10h18M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z'), anyPermission: ['invoice_gps', 'invoice_dashcam'], hideForRoles: ['ADMIN', ...TECH_ROLES] },
  // (ع) 10-11: للمدير والمالك هاي بوحدة الخدمة — ما تطلع خانة رئيسية
  { to: '/leader-invoices/new?service=1', label: '🛰️ فاتورة خدمة', icon: icon('M12 2v4M12 18v4M2 12h4M18 12h4M7.8 7.8 4.9 4.9M16.2 7.8l2.9-2.9M7.8 16.2l-2.9 2.9M16.2 16.2l2.9 2.9'), anyPermission: ['invoice_gps', 'invoice_dashcam'], hideForRoles: [...TECH_ROLES, 'ADMIN'] },
  // «فواتير **وتقارير**»: نفس الصلاحيتين يسوّون تقرير حجوزات نوعهم.
  { to: '/work-reports', label: '📝 تقرير خدمة', icon: icon('M9 12h6M9 16h6M7 3h7l5 5v11a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z'), anyPermission: ['invoice_gps', 'invoice_dashcam'], hideForRoles: [...TECH_ROLES, 'ADMIN'] },
  // وفواتيره هو: بلا هذا يحفظ الفاتورة ويشوف رقمها **مرة وحدة** وخلاص.
  // ⚠️ والخادم يقصّر القائمة على فواتير صاحبها حصراً (`List` يفرض
  // معرّف الطالب لكل من ما يملك مراجعة) — فما يشوف فواتير غيره.
  { to: '/leader-invoices', label: '🧾 فواتير خدماتي', labelFor: leaderInvoicesLabel, icon: icon('M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z M14 2v6h6'), anyPermission: ['invoice_gps', 'invoice_dashcam'], hideForRoles: TECH_ROLES },
  // ═══ فاتورة الشغل داخل الشركة ═══
  //
  // «لازم الليدر يسوي فاتورة حتى للحجوزات داخل الشركة — ياما يقدرها
  // إداري الكوادر ياما الليدر». فالباب `anyPermission` بلا شرط دور:
  // إداري الكوادر **مو ليدر**، وأي شرط ليدرية يقفله بوجهه.
  // 🔴 **ماكو بند قائمة لـ`invoice_internal`** (انشالن ١٦ أيلول ٢٠٢٦).
  // چان بندان: «فاتورة شغل داخل الشركة» و«فواتير الشغل الداخلي» —
  // وصاحب النظام كال: «هذا غلط، مو هيج المفروض يطلع. بحساب الكلفة
  // يحدد حجز داخل الشركة، يطلع الحجز الي طلعله هو نفسه يسويله
  // فاتورة. ماريد تطلع بخانة وحدها».
  //
  // والوصول محفوظ: مفتاح «🏢 فاتورة شغل داخل الشركة» موجود **جوّا**
  // شاشة «حساب الكلفة» (`LeaderInvoiceNew.tsx`) بنفس نمط «كلفة
  // يدوية» و«فاتورة خدمة» — فالبند بالقائمة چان تكراراً، والثاني
  // چان يفتح شاشة المحاسب لفني.

  // للمحاسب ما بقى فوگ الفاصل ولا شي (الإدارة انحجبت عنه لأنها مكرّرة)،
  // فالفاصل يصير خط يفصل الفراغ عن «العمل» — ضجيج بلا معنى.
  { to: '/units-divider', label: '── الوحدات ──', icon: <></>, divider: true, hideForRoles: ['FINANCE'] },
  // قرار (ع) 10-09: «العمل» الثانية (وحدة الحسابات unit_finance) انشالت — كل بنودها
  // موجودة بـ«إدارة الحسابات» جوّا العمل، فچانت تطلع مرتين.
  {
    to: '/unit-hr', label: 'وحدة إدارة الكوادر', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="8.5" cy="7" r="4"/></svg>,
    unitPermission: 'unit_hr',
    // قرار (ع) 10-09: «ما يخص هذا الموظف» — إداري الكميات ما تطلعله
    hideForRoles: ['PROCUREMENT_ADMIN'],
    children: [
      // ═══ قرار (ع) 10-13: «وحدة إدارة الكوادر» — كل شغل الموظفين بمكان واحد ═══
      // (ع) 10-13: الحجوزات والزبائن هنا، مو بإدارة الخدمة.
      // «حجز جديد» و«تنسيق الحجوزات» و«الأرشيف» و«فرص البيع» انشالن: تبويبات جوّا «الحجوزات» نفسها
      { to: '/nav-hr-bookings', label: '📋 الحجوزات', icon: <></>, divider: true, plain: true },
      { to: '/bookings', label: 'الحجوزات', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR', 'FINANCE'], permission: 'view_bookings' },
      { monitorMenuHide: true, to: '/missions', label: 'تتبع المهام', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR'], permission: 'mission_tracking', hideForRoles: ['FINANCE'] },
      { monitorMenuHide: true, to: '/customers', label: 'الزبائن', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR'], permission: 'manage_customers' },
      // البنود المنقولة strict: صلاحية الوحدة ما تفتحها، كل وحدة بحارسها.
      { to: '/nav-hr-staff', label: '👥 الموظفين', icon: <></>, divider: true, plain: true },
      { strict: true, to: '/staff-management-desk', label: 'إدارة الموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['staff_management', 'kpi_management', 'performance_review', 'staff_requests'] },
      { to: '/nav-hr-time', label: '🕘 الدوام', icon: <></>, divider: true, plain: true },
      // نفس حارس GET /api/work-schedule: الأدوار الثلاثة، أو صلاحية الجدول أو إدارة الكوادر.
      { to: '/work-schedule', label: '🕘 جدول الدوام', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR'], unlockAnyPermission: ['work_schedule_manage', 'staff_management'] },
      // نفس حارس /api/remote-hours: المدير أو صلاحية «تسجيل ساعات العمل من البيت».
      { monitorMenuHide: true, to: '/remote-hours', label: '🏠 ساعات العمل من البيت', icon: <></>, roles: ['ADMIN'], anyPermission: ['remote_hours_manage', 'remote_hours_self'] },
      // (ع) 10-23: «خانه مخصصه لاجازات الموظفين» — نفس حارس GET /api/leaves/register
      { strict: true, to: '/staff-leaves', label: '🗓️ إجازات الموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['staff_management', 'monitoring', 'leave_approve_morning', 'leave_approve_evening'] },
      { to: '/nav-hr-stats', label: '📊 الإحصائيات', icon: <></>, divider: true, plain: true },
      { strict: true, to: '/stats-management', label: '📊 الإحصائيات', icon: <></>, roles: ['ADMIN'], unlockPermission: 'employee_stats' },
      // (ك) 11-28 زينا: معالجة الحالات الحرجة — الإدارة والمالك
      { strict: true, to: '/action-plans', label: '🛡️ معالجة الحالات الحرجة', icon: <></>, roles: ['ADMIN'], unlockPermission: 'action_plan' },
    ],
  },
  {
    // وحدة التقنيين: خمس فقرات منفصلة بالقائمة الجانبية (كل ضغطة تفتح صفحتها
    // هي بس، مو كل الفقرات مع بعض) — إدارة المعارض / المنتجات / الخدمات /
    // مفردات التدريب (ترحّلت من وحدة التدريب المستقلة السابقة) / معرض الأعمال.
    // permission: 'unit_technicians' على المجموعة نفسها (مو بس على الأبناء) —
    // بوابة إضافية فوق بوابات الأبناء، حتى الوحدة كاملة تختفي عن أي حد ما
    // يملك هذي الصلاحية تحديداً، بغض النظر عن أي صلاحيات ثانية عنده (كان
    // content_technician لحاله كافي يفتحها بالغلط لأي حد يملكها من مكان ثاني).
    to: '/unit-technicians', label: 'وحدة التقنيين', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>,
    unitPermission: 'unit_technicians',
    permission: 'unit_technicians',
    children: [
      // ═══ ستة بنود صارن اثنين ═══
      //
      // «هاي بوحدة التقنيين ذن يكونن بواجهة وحدة، ما أريدهن يكونن هيج
      // بالقائمة الجانبية… وهذن بواجهة ثانية».
      //
      // التقسيم بالشغل مو بالشاشة:
      //  • «المنتجات والمعارض» = سلسلة المنتج (يقترح ← ينضاف ← ينعرض).
      //  • «المحتوى التقني» = الي يُكتب ويُنشر (دراسة · مفردة · عمل).
      //
      // ⚠️ الشاشات نفسها ما انلمست — تنعرض بـ`embedded`، ومسارتها
      // المفردة باقية شغّالة فما ينكسر رابط محفوظ.
      // قرار (ع) 10-09: المالك والمدير يتابعون الحجوزات المرحّلة للتقنيين
      { to: '/tech-bookings', label: '🛠️ حجوزات التقنيين', icon: <></>, roles: ['ADMIN'] },
      { to: '/tech-products', label: '📦 المنتجات والمعارض', icon: <></>, permission: 'unit_technicians' },
      { to: '/tech-content', label: '📚 المحتوى التقني', icon: <></>, anyPermission: ['unit_technicians', 'content_technician'] },
      // قرار (ع) 10-07: «موردين التقنيين» داخل وحدة التقنيين.
      { to: '/tech-suppliers', label: '🏪 موردين التقنيين', icon: <></>, roles: ['ADMIN', 'ENGINEER', 'TECHNICAL', 'SERVICE_MANAGER'], unlockPermission: 'tech_suppliers' },
      { to: '/supplier-relations', label: '🤝 علاقات الموردين', icon: <></>, roles: ['ADMIN', 'PUBLIC_RELATIONS', 'MONITOR'], unlockAnyPermission: ['supplier_relations', 'suppliers_management', 'tech_suppliers', 'unit_technicians'] },
    ],
  },
  {
    // قرار (ع) 10-13: وحدة التدريب
    to: '/unit-training', label: 'وحدة التدريب', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M22 10 12 5 2 10l10 5 10-5z"/><path d="M6 12v5c3 3 9 3 12 0v-5"/></svg>,
    unitPermission: 'unit_training',
    children: [
      // (ع) 10-13: مركز التدريب — ماتركس يحدد الواجب تدريبهم، الخطة، الاختبارات
      { to: '/training-center', label: '🧠 مركز التدريب', icon: <></>, roles: ['ADMIN', 'OWNER'], permission: 'training_manage' },
    ],
  },
  {
    to: '/unit-projects', label: 'وحدة إدارة المشاريع', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/></svg>,
    unitPermission: 'unit_projects',
    children: [
      { to: '/projects', label: '🏗️ المشاريع', icon: <></>, anyPermission: ['project_management', 'project_create_only'], unlockPermission: 'project_management', labelFor: projectsLabel },
          { to: '/project-work-types', label: 'إعدادات: أنواع الأعمال', icon: <></>, permission: 'project_management' },
      { to: '/project-statistics', label: '📊 إحصائيات المشاريع', icon: <></>, permission: 'project_management' },
      { to: '/checklists', label: 'الكشوفات', icon: <></>, permission: 'project_management' },
      { to: '/quotations', label: 'عروض الأسعار', icon: <></>, anyPermission: ['quotation_create', 'quotation_edit_own', 'quotation_manage_all', 'quotation_system'] },
      { to: '/products', label: '📦 المنتجات', icon: <></>, anyPermission: ['quotation_manage_all', 'quotation_system', 'content_technician', 'quotation_create'] },
      // قرار (ع) 10-13: فلوس المشاريع والمشاريع الموجّهة لي هنا
      { monitorMenuHide: true, to: '/project-payments', label: '💰 فلوس المشاريع', icon: <></>, roles: ['ADMIN', 'FINANCE', 'PROJECT_MANAGER', 'MONITOR'], anyPermission: ['finance', 'finance_audit', 'project_management', 'monitoring'] },
      { to: '/my-projects', label: 'المشاريع الموجّهة لي', icon: <></>, permission: 'my_projects', hideForRoles: [...TECH_ROLES, 'ADMIN', 'OWNER'] },
    ],
  },

  {
    // وحدة الخدمة: استقبال وتنسيق طلبات الزبائن وتنفيذها
    to: '/unit-service', label: 'وحدة إدارة الخدمة', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>,
    unitPermission: 'unit_service',
    children: [
      // ═══ قرار (ع) 10-13: «وحدة إدارة الخدمة» — الخدمات قسم جواها ═══
      // (الحجوزات والزبائن راحت لوحدة إدارة الكوادر، والتدريب لوحدته)
      { to: '/nav-svc-services', label: '🛠️ الخدمات', icon: <></>, divider: true, plain: true },
      { to: '/gps', label: '📡 نظام GPS', icon: <></>, permission: 'gps_system', hideForRoles: ['MONITOR', ...TECH_ROLES] },
      { to: '/gps/requests-hub', label: '📥 طلبات GPS', icon: <></>, permission: 'gps_system', hideForRoles: ['MONITOR', ...TECH_ROLES] },
      { to: '/gps/follow-up', label: '🔄 متابعة تجديد الاشتراكات', icon: <></>, permission: 'quality_control', hideForRoles: ['MONITOR'] },
      { to: '/solar', label: '☀️ الطاقة الشمسية', icon: <></>, roles: ['ADMIN', 'OWNER', 'MONITOR', 'TECHNICIAN', 'SERVICE_MANAGER'], permission: 'solar_system' },
      // (ل) 11-12 دازاي: استفسارات الطاقة الشمسية — نفس حارس /api/solar-inquiries (الخدمة: الصلاحيات الثلاث أو المدير)
      { to: '/solar-inquiries', label: '📞 استفسارات الطاقة الشمسية', icon: <></>, roles: ['ADMIN', 'QUALITY_ENGINEER'], anyPermission: ['solar_inquiry', 'solar_inquiry_tech', 'quality_control'] },
      { to: '/nav-svc-papers', label: '🧾 أوراق الخدمة', icon: <></>, divider: true, plain: true },
      { to: '/leader-invoices/new?service=1', label: '🛰️ فاتورة خدمة', icon: <></>, roles: ['ADMIN'], anyPermission: ['invoice_gps', 'invoice_dashcam'], hideForRoles: TECH_ROLES },
      { to: '/work-reports', label: '📝 تقرير خدمة', icon: <></>, roles: ['ADMIN'], anyPermission: ['invoice_gps', 'invoice_dashcam'], hideForRoles: TECH_ROLES },
      { to: '/leader-invoices/new', label: '🧮 حساب الكلفة', icon: <></>, permission: 'execution_cost', hideForRoles: TECH_ROLES },
      { to: '/nav-svc-settings', label: '⚙️ إعدادات الخدمة', icon: <></>, divider: true, plain: true },
      { to: '/service-managers', label: 'مسؤولو الخدمات', icon: <></>, roles: ['ADMIN'], unlockPermission: 'service_managers' },
      { to: '/network-prices', label: 'أسعار الشبكات', icon: <></>, roles: ['ADMIN'], unlockPermission: 'network_prices' },
      { to: '/gps-install-costs', label: '🔧 حساب تكاليف الشد', icon: <></>, roles: ['ADMIN', 'FINANCE'], unlockPermission: 'gps_install_costs' },
    ],
  },
  {
    // وحدة الإعلام والعلاقات العامة: علاقات الشركة مع زبائنها — الشخصيات
    // المهمة (VIP) الي يأشّرها الموظفون، وسياسة الخصوصية المعلنة.
    to: '/unit-pr', label: 'وحدة الإعلام والعلاقات العامة', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M11 5L6 9H2v6h4l5 4V5z"/><path d="M15.5 8.5a5 5 0 0 1 0 7"/></svg>,
    unitPermission: 'unit_pr',
    children: [
      { to: '/vip-customers', label: '⭐ الشخصيات المهمة', icon: <></>, permission: 'vip_manual_add' },
      { to: '/supplier-relations', label: '🤝 علاقات الموردين', icon: <></>, roles: ['ADMIN', 'PUBLIC_RELATIONS', 'MONITOR'], unlockAnyPermission: ['supplier_relations', 'suppliers_management', 'tech_suppliers', 'unit_technicians'] },
      { to: '/media', label: '📸 مشاريع للتصوير', icon: <></>, roles: ['ADMIN', 'MEDIA', 'PUBLIC_RELATIONS'], anyPermission: ['media', 'project_management'] },
      // (ع) 10-14: تطبيق الزبائن — العروض والأعمال ومحادثات ماتركس (المالك والمدير)
      { strict: true, to: '/customer-app', label: '📱 تطبيق الزبائن', icon: <></>, roles: ['ADMIN'] },
    ],
  },
  {
    // وحدة الرقابة: كل أدوات المراقبة والتدقيق العام بمكان واحد
    to: '/unit-monitoring', label: 'وحدة الرقابة', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>,
    unitPermission: 'unit_monitoring',
    children: [
      { to: '/monitor-desk', label: '🗂️ مكتب المراقب', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', ...MON_SUBS] },
      // قرار (ع) 10-15: الخريطة وفحص المتأخرات تبويبات بمكتب المراقب · فحص الدقة للمالك بس.
      { monitorMenuHide: true, to: '/field-map', label: '🗺️ خريطة الميدان', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'mon_field'] },
      { monitorMenuHide: true, to: '/late-audit', label: '🔍 فحص المتأخرات', icon: <></>, roles: ['ADMIN', 'MONITOR'], permission: 'monitoring' },
      { ownerOnly: true, to: '/matrix-selfcheck', label: '🧪 فحص دقة ماتركس', icon: <></>, roles: ['ADMIN'] },
      // ⚠️ «صندوق المراقب» انشال من القائمة — هو **نفس الشاشة** الي تنعرض
  // كأول تبويب بمكتب المراقب (بخاصية embedded). بندان يودّيان لنفس
  // الشي = تكرار صرف. والمسار `/monitor-inbox` يبقى شغّالاً للروابط
  // المحفوظة والإشعارات.
      { to: '/crew-bookings-audit', label: 'تدقيق تنسيق الحجوزات', icon: <></>, permission: 'crew_management' },
      { to: '/tech-contact-reports', label: '☎️ تقارير اتصال التقنيين', icon: <></> },
      // إدارة سياسة الخصوصية (إضافة/تعديل النقاط) — صلاحية مستقلة تماماً عن
      // قراءتها. القراءة متاحة لكل موظف من الرابط فوق "تسجيل الخروج".
      { to: '/privacy-policy', label: '🔒 إدارة سياسة الخصوصية', icon: <></>, permission: 'privacy_policy_manage' },
    ],
  },

  {
    // ═══ قرار (ع) 10-13: وحدة الحسابات ═══
    to: '/unit-accounts', label: 'وحدة الحسابات', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><rect x="4" y="2" width="16" height="20" rx="2"/><path d="M8 6h8M8 10h8M8 14h4"/></svg>,
    unitPermission: 'unit_accounts',
    hideForRoles: ['FINANCE'],
    children: [
      { to: '/finance', label: 'تدقيق الحسابات', icon: <></>, roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance', 'finance_audit'] },
      { to: '/daily-audit', label: '📅 التدقيق اليومي', icon: <></>, roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance', 'finance_audit'] },
      // (ع) 10-14: سجل الآجل — نفس حارس التدقيق
      { to: '/credits', label: '⏳ الآجل', icon: <></>, capability: 'credits', roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance', 'finance_audit'] },
      { to: '/audit-issues', label: '💸 بلاغات أخطاء التدقيق', icon: <></>, roles: ['ADMIN', 'MONITOR', 'QUALITY_ENGINEER', 'FINANCE'], unlockAnyPermission: ['audit_issues', 'finance_audit'] },
      { to: '/leader-invoices', label: '🧾 فواتير الليدر', icon: <></>, labelFor: leaderInvoicesLabel, roles: ['ADMIN'], anyPermission: ['leader_invoices_view', 'finance', 'finance_audit', 'leader_basket'] },
      { to: '/revolving-fund', label: '💵 الدوار', icon: <></>, capability: 'funds', permission: 'revolving_fund' },
      { to: '/expenses', label: 'إدارة المصاريف', icon: <></>, roles: ['ADMIN', 'FINANCE'], unlockPermission: 'expenses_manage' },
      // (دازاي 11-28) الي چانت بـ«إدارة الحسابات» جوّا العمل
      { to: '/vouchers', label: '🧾 سندات الصرف', icon: <></>, roles: ['ADMIN'], unlockAnyPermission: ['finance'] },
      { to: '/leader-invoices/new', label: '🧮 حساب الكلفة', icon: <></>, permission: 'execution_cost' },
      { to: '/decor-rates', label: '🪚 أسعار الديكور', icon: <></>, roles: ['ADMIN'], strict: true },
      { to: '/gps-install-costs', label: '🔧 حساب تكاليف الشد', icon: <></>, roles: ['ADMIN', 'FINANCE'], unlockPermission: 'gps_install_costs' },
    ],
  },
  {
    to: '/unit-procurement', label: 'وحدة المشتريات والمخازن', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M3 3h18v18H3z"/></svg>,
    unitPermission: 'unit_procurement',
    children: [
      { to: '/procurement', label: 'طلبات المواد', icon: <></>, roles: ['ADMIN', 'MONITOR', 'PROJECT_MANAGER', 'TECHNICIAN', 'PROCUREMENT_ADMIN'], permission: 'procurement' },
      { to: '/suppliers', label: 'الموردون', icon: <></>, anyPermission: ['suppliers_management'] },
      // (المرحلة ٧ — 12-11) المخزن بالرصيد: مواقع وحركات، والرصيد منها فقط
      { to: '/stock', label: '📦 المخزن', icon: <></>, anyPermission: ['stock_view', 'stock_move', 'stock_manage'] },
      // (دازاي 11-28) الجرد وأدوات المخزن هنا لصاحب الوحدة الي ما عنده «وحدة العدد»
      { to: '/inventory', label: 'جرد الأدوات', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR', 'PROCUREMENT_ADMIN'], permission: 'inventory', hideForRoles: ['MONITOR'], hideIfAnyPermission: ['unit_fleet'] },
      { to: '/store-tools', label: '🧰 أدوات المخزن', icon: <></>, roles: ['ADMIN', 'PROCUREMENT_ADMIN'], strict: true, hideIfAnyPermission: ['unit_fleet'] },
      // (ع) 10-13: جرد الأدوات انتقل لـ«وحدة العدد والمركبات»
      // قرار (ع) 10-09: إدارة المركبات انشالت من هنا — محلها «المركبات» جوّا العمل
      // لوحة تحكم الأسطول محلها هنا — المخازن هيه المسؤولة عن الأسطول
    ],
  },
  {
    // ═══ قرار (ع) 10-13: وحدة العدد والمركبات ═══
    to: '/unit-fleet', label: 'وحدة العدد والمركبات', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M5 17h14l-1.5-6h-11z"/><circle cx="8" cy="18" r="1.5"/><circle cx="16" cy="18" r="1.5"/></svg>,
    unitPermission: 'unit_fleet',
    children: [
      { to: '/vehicles', label: 'إدارة المركبات', icon: <></>, permission: 'vehicle_management' },
      { to: '/vehicle-tracking', label: '🚗 متابعة السيارات', icon: <></>, permission: 'vehicle_management' },
      { to: '/fleet-dashboard', label: 'لوحة تحكم الأسطول', icon: <></>, permission: 'vehicle_management', hideForRoles: ['PROCUREMENT_ADMIN'] },
      { to: '/vehicle-bookings', label: 'حجز المركبات', icon: <></>, permission: 'vehicle_management' },
      { to: '/vehicle-missions', label: 'مهمات المركبات', icon: <></>, permission: 'vehicle_management' },
      { to: '/inventory', label: 'جرد الأدوات', icon: <></>, roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR', 'PROCUREMENT_ADMIN'], permission: 'inventory', hideForRoles: ['MONITOR'] },
          // (ع) 10-16: أبو الكميات — يضيف الأدوات التخصصية وعددها وينطي منها (نفس حارس الخادم: ADMIN/PROCUREMENT_ADMIN)
          { to: '/store-tools', label: '🧰 أدوات المخزن', icon: <></>, roles: ['ADMIN', 'PROCUREMENT_ADMIN'], strict: true },
      { to: '/tool-custody', label: '🧰 عهدة الأدوات', icon: <></> },
    ],
  },
  {
    // ═══ قرار (ع) 10-13: وحدة المراقبون ماتركس ═══
    to: '/unit-matrix', label: 'وحدة المراقبون — ماتركس', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="3"/></svg>,
    unitPermission: 'unit_matrix',
    children: [
      { to: '/matrix/decisions', label: '🤖 صندوق قرارات ماتركس', icon: <></>, roles: ['ADMIN'] },
      { to: '/ai-insights', label: '🧠 مؤشرات الذكاء الاصطناعي', icon: <></>, roles: ['ADMIN'] },
      { to: '/weekly-report', label: '📊 التقرير الأسبوعي', icon: <></>, roles: ['ADMIN'] },
      // (ع) 11-04: طلبات الموظفين للمدير — نفس حارس GET /api/manager-requests (ADMIN/OWNER)
      { to: '/manager-requests', label: '📨 طلبات للمدير', icon: <></>, roles: ['ADMIN'] },
      { monitorMenuHide: true, hideForRoles: ['QUALITY_ENGINEER', 'ADMIN', 'OWNER'], to: '/staff-score', label: '🏆 تصنيف المدراء والموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
      { hideForRoles: ['QUALITY_ENGINEER'], to: '/staff-reports', label: '🧾 تقارير الموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_staff', 'staff_management'] },
      { hideForRoles: ['QUALITY_ENGINEER'], to: '/employee-dossier', label: '📂 ملف الموظف', icon: <></>, roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_staff', 'staff_management'] },
      { monitorMenuHide: true, hideForRoles: ['QUALITY_ENGINEER'], to: '/peer-voice', label: '🗣️ صوت الموظفين', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
      // (ع) 11-07: 🔁 الرجعات — نفس حارس GET /api/revisits (requireMonitor)
      { hideForRoles: ['QUALITY_ENGINEER'], to: '/revisits', label: '🔁 الرجعات', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing'] },
      { monitorMenuHide: true, hideForRoles: ['QUALITY_ENGINEER'], to: '/workplace-issues', label: '🤝 المشاكل الوظيفية', icon: <></>, roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
      { monitorMenuHide: true, to: '/duplicate-review', label: '🤖 ماتركس — التكرار', icon: <></>, roles: ['ADMIN'], permission: 'duplicate_review' },
    ],
  },

  {
    to: '/unit-quality', label: 'وحدة الجودة والسلامة المهنية', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z"/></svg>,
    unitPermission: 'unit_quality',
    children: [
      { to: '/quality', label: '📝 مراجعة تقارير العمل', icon: <></>, permission: 'quality_control' },
      { to: '/rework', label: '🔧 الخطأ الفني والتصحيح', icon: <></>, anyPermission: ['quality_control', 'complaints'] },
      { to: '/work-reports-review', label: 'مراجعة تقارير العمل', icon: <></>, anyPermission: ['monitoring', 'quality_control'] },
    ],
  },
  // وحدتان فارغتان مؤقتاً (بانتظار تحديد آلية العمل والصلاحيات المطلوبة لكل
  // وحدة) — تطلعان لمدير النظام بس، وتفتحان صفحة "قريباً" بدل ما تختفيان بالكامل.
  {
    to: '/unit-design-group', label: 'وحدة التصميم', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 2a4.5 4.5 0 0 0 0 9 4.5 4.5 0 0 1 0 9"/></svg>, roles: ['ADMIN'],
    // ⚠️ `roles: ['ADMIN']` وحده چان يحجب المجموعة كلها عن المصممة
    // مهما انمنحت — فالبنود جوّاها ما تظهر أبداً. `anyPermission`
    // يفتح المجموعة لصاحب أي صلاحية تصميم، والبنود تبقى بحراسها.
    anyPermission: ['design_forms', 'design_gallery', 'project_management'],
    unitPermission: 'unit_design',
    children: [
      // (ع) 11-08: 🏗️ صيت التصاميم — الخادم يحصرها (المالك/المدير، الهندسة ووحدة التصميم، إدارة المشاريع، والمصمم المكلّف)
      { to: '/design-sets', label: '🏗️ سيت التصاميم', icon: <></> },
      // (ك) 11-10: 📐 سيت المخططات بطلب دازاي — بند جديد، نفس شرط صيت التصاميم
      { to: '/plan-sets', label: '📐 سيت المخططات', icon: <></> },
      { to: '/design-forms/quick-add', label: 'إضافة سؤال', icon: <></>, roles: ['ADMIN'], unlockPermission: 'design_forms' },
      { to: '/design-forms', label: 'فورمة التصميم', icon: <></>, roles: ['ADMIN'], unlockPermission: 'design_forms' },
      { to: '/design-gallery', label: '🎨 معرض التصاميم', icon: <></>, roles: ['ADMIN'], unlockPermission: 'design_gallery' },
    ],
  },
  {
    // وحدة الـIT: الدور والصلاحيات انبنت (0278) وما چانت إلها ولا شاشة.
    to: '/unit-it', label: 'وحدة تقنية المعلومات', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/></svg>,
    unitPermission: 'unit_it',
    children: [
      { to: '/it-assets', label: '🖥️ جرد الأجهزة', icon: <></>, permission: 'it_assets' },
      { to: '/it-stats', label: '📊 إحصائيات الـIT', icon: <></>, anyPermission: ['it_stats', 'it_assets'] },
    ],
  },
  {
    // الإعلام والعلاقات العامة — قرار (ع) 10-05: المشاريع تتحوّل إلهم قبل التنفيذ حتى يصوّرون.
    to: '/unit-media', label: 'الإعلام والعلاقات العامة', icon: <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M23 19a2 2 0 0 1-2 2H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4l2-3h6l2 3h4a2 2 0 0 1 2 2z"/><circle cx="12" cy="13" r="4"/></svg>,
    // (ع) 10-13: للمدير والمالك محتواها صار بـ«وحدة الإعلام والعلاقات العامة» — تبقى لأصحاب صلاحيتها
    hideForRoles: ['ADMIN'],
    unitPermission: 'media',
    children: [
      { to: '/media', label: '📸 مشاريع للتصوير', icon: <></>, roles: ['ADMIN', 'MEDIA', 'PUBLIC_RELATIONS'], anyPermission: ['media', 'project_management'] },
    ],
  },
  // ── اختصارات سريعة (أهم إجراءات المبيعات) ──
  // قرار (ع) 10-08: «حجز جديد» مكرر ويا «＋ إنشاء حجز» جوّا «العمل» — يبقى واحد.

]

export type DisplayNavItem = Omit<NavItem, 'children'> & {
  granted: boolean
  children?: DisplayNavItem[]
}

// Presentation only: these are group buttons, not routes or permission bundles.
// Keep the access-bearing leaf objects and their original `granted` context.
const orgNavigationGroups = [
  {
    to: '/unit-monitoring',
    label: 'مراقبة الوحدات',
    legacy: ['/unit-monitoring', '/unit-matrix'],
    paths: [
      '/monitor-desk',
      '/field-map',
      '/late-audit',
      '/matrix-selfcheck',
      '/monitor',
      '/reports-desk',
      '/achievements',
      '/matrix/decisions',
      '/ai-insights',
      '/weekly-report',
      '/manager-requests',
      '/staff-score',
      '/staff-reports',
      '/employee-dossier',
      '/employee-indicators',
      '/peer-voice',
      '/workplace-issues',
      '/revisits',
    ],
  },
  {
    to: '/unit-accounts',
    label: 'الحسابات',
    legacy: ['/unit-accounts'],
    paths: [
      '/finance-desk',
      '/accountant-desk',
      '/finance',
      '/daily-audit',
      '/credits',
      '/revolving-fund',
      '/expenses',
      '/cost-calc',
      '/decor-rates',
    ],
  },
  {
    to: '/unit-oversight',
    label: 'الرقابة',
    legacy: [],
    paths: ['/privacy-policy'],
  },
  {
    to: '/unit-auditing',
    label: 'التدقيق',
    legacy: [],
    paths: [
      '/audit-issues',
      '/duplicate-review',
      '/leader-invoices',
      '/crew-bookings-audit',
    ],
  },
  {
    to: '/unit-fleet',
    label: 'العُدد والمركبات',
    legacy: ['/unit-fleet'],
    paths: [
      '/vehicles',
      '/vehicle-drivers',
      '/vehicle-tracking',
      '/fleet-dashboard',
      '/vehicle-bookings',
      '/vehicle-missions',
      '/inventory',
      '/store-tools',
    ],
  },
  {
    to: '/unit-hr',
    label: 'إدارة الكوادر',
    legacy: ['/unit-hr'],
    paths: [
      '/staff-management-desk',
      '/work-schedule',
      '/staff-leaves',
      '/stats-management',
      '/remote-hours',
    ],
  },
  {
    to: '/unit-bookings',
    label: 'الحجوزات والتنسيق',
    legacy: [],
    paths: [
      '/bookings',
      '/missions',
      '/customers',
      '/bookings-archive',
      '/sales-opportunities',
    ],
  },
  {
    to: '/unit-technicians',
    label: 'التقنيين والخدمات',
    legacy: ['/unit-technicians', '/unit-service'],
    paths: [
      '/tech-bookings',
      '/tech-products',
      '/tech-content',
      '/tech-suppliers',
      '/supplier-relations',
      '/gps',
      '/gps/requests-hub',
      '/gps/follow-up',
      '/solar',
      '/solar-inquiries',
      '/service-managers',
      '/network-prices',
      '/gps-install-costs',
    ],
  },
  {
    to: '/unit-training',
    label: 'التدريب',
    legacy: ['/unit-training'],
    paths: ['/training-center', '/training-programs'],
  },
  {
    to: '/unit-projects',
    label: 'إدارة المشاريع',
    legacy: ['/unit-projects'],
    paths: [
      '/projects',
      '/project-work-types',
      '/project-statistics',
      '/checklists',
      '/quotations',
      '/products',
      '/project-payments',
    ],
  },
  {
    to: '/unit-design-group',
    label: 'التصميم',
    legacy: ['/unit-design-group'],
    paths: ['/design-forms/quick-add', '/design-forms', '/design-gallery', '/design-sets'],
  },
  {
    to: '/unit-quality',
    label: 'متابعة الجودة والشكاوي',
    legacy: ['/unit-quality'],
    paths: ['/quality-desk', '/quality', '/work-reports-review'],
  },
  {
    to: '/unit-procurement',
    label: 'المشتريات والمخزن',
    legacy: ['/unit-procurement'],
    paths: ['/procurement', '/suppliers', '/stock'],
  },
  {
    to: '/unit-pr',
    label: 'الإعلام والعلاقات العامة',
    legacy: ['/unit-pr', '/unit-media'],
    paths: ['/vip-customers', '/media', '/customer-app'],
  },
  {
    to: '/unit-it',
    label: 'التقنية IT',
    legacy: ['/unit-it'],
    paths: ['/it-assets', '/it-stats'],
  },
]
const orgGroupByPath = new Map(
  orgNavigationGroups.flatMap((group) =>
    group.paths.map((path) => [path, group.to] as const),
  ),
)
const orgGroupByLegacy = new Map(
  orgNavigationGroups.flatMap((group) =>
    group.legacy.map((path) => [path, group.to] as const),
  ),
)
// Group buttons are not page routes. Avoid duplicate React keys/toggles with
// the legacy unit buttons, which must stay present in their original places.
const orgDisplayGroupTo = (to: string) => orgGroupByLegacy.has(to) ? `/org-nav${to}` : to

/** Active-group expansion uses the same display mapping, not a second list. */
export function orgNavigationGroupForPath(path: string, ctx: NavContext): string | undefined {
  const clean = (value: string) =>
    value.split('?')[0].replace(/\/+$/, '') || '/'
  const target = clean(path)
  const isMonitor = ctx.employee?.role === 'MONITOR' || (ctx.employee?.role !== 'ADMIN' && ctx.permissions.includes('monitoring'))
  let best: { length: number; group?: string } | undefined
  const find = (items: NavItem[], granted = false, inherited?: string): void => {
    for (const item of items) {
      if (!isNavVisible(item, ctx, granted) || (item.monitorMenuHide && isMonitor)) continue
      const group = orgGroupByLegacy.get(item.to) ?? inherited
      if (item.children) {
        const childGranted = granted || (!!item.unitPermission && (ctx.employee?.role === 'ADMIN' || ctx.permissions.includes(item.unitPermission)))
        find(item.children, childGranted, group)
      } else if (!item.divider) {
        const candidate = clean(item.to)
        if (candidate !== target && !target.startsWith(candidate + '/')) continue
        const destination = orgGroupByPath.get(item.to) ?? group
        if (!best || candidate.length > best.length || (candidate.length === best.length && destination)) best = { length: candidate.length, group: destination }
      }
    }
  }
  find(navItems)
  return best?.group ? orgDisplayGroupTo(best.group) : undefined
}

/** (المرحلة ٣ — 12-10) اسم الوحدة لبند «خطة الوحدة» بقائمة v2. */
export function orgUnitLabel(unitId: string): string | undefined {
  const to = Object.entries(orgGroupUnit).find(([, u]) => u === unitId)?.[0]
  const label = orgNavigationGroups.find((g) => g.to === to)?.label
  return label ? `وحدة ${label}` : undefined
}

/** (دازاي 11-01) مجموعة الهيكل ← وحدتها بـOrgSeed: المجموعة تطلع بس لأصحاب
 * المنصب بوحدتها (أو بإدارتها)، مو لكل من عنده شاشة منها بصلاحية قديمة. */
export const orgGroupUnit: Record<string, string> = {
  '/unit-monitoring': 'admin.monitoring', '/unit-accounts': 'admin.accounts', '/unit-oversight': 'admin.oversight',
  '/unit-auditing': 'ops.audit', '/unit-fleet': 'ops.fleet', '/unit-hr': 'ops.staff', '/unit-bookings': 'ops.bookings',
  '/unit-technicians': 'bizdev.tech', '/unit-training': 'bizdev.training',
  '/unit-projects': 'eng.projects', '/unit-design-group': 'eng.design',
  '/unit-quality': 'quality.followup', '/unit-procurement': 'supply.procurement',
  '/unit-pr': 'contracts.media', '/unit-it': 'it.main',
}

// (دازاي 11-08) «اريد بداخل كل وحدة تطلع الخطة من ضمن خيارات الوحدة» — أول بند بكل
// مجموعة وحدة: خطة هالوحدة بمكتب إدارتها. يطلع لمدير/نائب الوحدة أو إدارتها، وللمالك ومدير النظام.
export const unitPlanPath = (unitId: string) =>
  `/org/desk/${unitId.split('.')[0]}?tab=units&unit=${encodeURIComponent(unitId)}`
for (const g of navItems) {
  const unit = orgGroupUnit[g.to]
  if (unit && g.children && !g.children.some((c) => c.to.startsWith('/org/desk/'))) {
    g.children.unshift({ to: unitPlanPath(unit), label: '📋 خطة الوحدة', icon: <></> })
  }
}

/** Input MUST already be visibility-filtered. Never call this for authorization.
 * Add copies of visible leaves; preserve ALL original nodes and their positions.
 * Dedup only the NEW shortcuts, never an existing link, heading, button or group.
 */
export function organizeOrgNavigation(
  items: DisplayNavItem[],
  // وحدات منصبه — null = الكل (المالك ومدير النظام)
  allowedUnits: Set<string> | null = null,
): DisplayNavItem[] {
  if (allowedUnits && allowedUnits.size === 0) return items
  const buckets = new Map<string, Map<string, DisplayNavItem>>()
  const icons = new Map<string, React.ReactNode>()
  const walk = (
    list: DisplayNavItem[],
    inheritedGroup?: string,
  ): void => {
    for (const item of list) {
      const legacyGroup = orgGroupByLegacy.get(item.to)
      if (legacyGroup && !icons.has(legacyGroup))
        icons.set(legacyGroup, item.icon)
      if (item.children) {
        walk(item.children, legacyGroup ?? inheritedGroup)
      } else if (!item.divider) {
        const group = orgGroupByPath.get(item.to) ?? inheritedGroup
        if (!group) continue
        if (!buckets.has(group)) buckets.set(group, new Map())
        if (!buckets.get(group)!.has(item.to))
          buckets.get(group)!.set(item.to, item)
      }
    }
  }
  walk(items)
  const groups: DisplayNavItem[] = orgNavigationGroups.flatMap((group) => {
    if (allowedUnits && !allowedUnits.has(orgGroupUnit[group.to] ?? '')) return []
    const bucket = buckets.get(group.to)
    if (!bucket?.size) return []
    const rank = new Map(group.paths.map((path, i) => [path, i]))
    const children = [...bucket.values()].sort(
      (a, b) => (rank.get(a.to) ?? 999) - (rank.get(b.to) ?? 999),
    )
    return [
      {
        to: orgDisplayGroupTo(group.to),
        label: group.label,
        icon: icons.get(group.to) ?? icon('M9 5h10v14H5V5h4M9 3h6v4H9z'),
        granted: false,
        children,
      },
    ]
  })
  if (!groups.length) return items
  // (دازاي 11-01) «المكرر ينشال»: أي رابط انضاف لمجموعة الهيكل الجديد ينشال من مكانه
  // القديم، والوحدة القديمة الي تفضى تنشال وياه. الي ما انضاف (صلاحية يدوية من
  // وحدة ثانية) يبقى بمكانه — فماكو ثغرة: كل شي ظاهر يبقى ظاهر بمكان واحد.
  const copied = new Set(groups.flatMap((g) => (g.children ?? []).map((c) => c.to)))
  const strip = (list: DisplayNavItem[]): DisplayNavItem[] =>
    list.flatMap((item) => {
      if (item.children) {
        const children = strip(item.children)
        return children.some((c) => !c.divider) ? [{ ...item, children }] : []
      }
      return !item.divider && copied.has(item.to) ? [] : [item]
    })
  const kept = strip(items).filter((item, i, arr) =>
    !item.divider || (i + 1 < arr.length && !arr[i + 1].divider))
  return [
    ...kept,
    {
      to: '/org-units-divider',
      label: 'الوحدات حسب الهيكل الجديد',
      icon: <></>,
      divider: true,
      granted: false,
    },
    ...groups,
  ]
}


// «المشاريع» لصاحب «إضافة مشروع بس» تفتح نموذج الإضافة بس — فاسمها يگول هالشي (قرار (ع) 10-06).
function projectsLabel(ctx: NavContext): string {
  const role = ctx.employee?.role ?? ''
  return ctx.permissions.includes('project_management') || role === 'ADMIN' || role === 'PROJECT_MANAGER' ? '🏗️ المشاريع' : '➕ إضافة مشروع'
}

export type NavContext = {
  orgMemberships?: OrgPerson[] | null
  employee: Employee | null | undefined
  permissions: string[]
  gpsServiceId: string | null
}

// 👑 المالك، أو مدير نظام نطاه المالك فعل هالبند (owner:<فعل> — من /core/my-grants)
function ownerAllowed(item: NavItem, ctx: NavContext): boolean {
  return ctx.employee?.actualRole === 'OWNER' || (!!item.ownerAction && ctx.permissions.includes('owner:' + item.ownerAction))
}

export function isNavVisible(item: NavItem, ctx: NavContext, unitGranted = false): boolean {
  const role = ctx.employee?.role
  // (دازاي 11-01) صاحب مكتب الإدارة يشوف «مكاني» جوّا المكتب — خيار واحد بالقائمة
  if (item.to === '/my-org') return !!ctx.employee && !!ctx.orgMemberships?.length && !orgDeskAllowed(ctx.employee, ctx.orgMemberships)
  if (item.to === '/org/desk') return orgDeskAllowed(ctx.employee, ctx.orgMemberships)
  if (item.to === '/deductions') return isAdminOrOwner(ctx.employee) || role === 'MONITOR' || ctx.permissions.includes('monitoring')
    || !!ctx.orgMemberships?.some((m) => m.position === 'DIRECTOR')
  if (item.to === '/tech-contact-reports') {
    if (item.hideIfAnyPermission?.some((p) => ctx.permissions.includes(p))) return false
    return role === 'ADMIN' || ctx.employee?.actualRole === 'OWNER' || role === 'MONITOR' || ctx.permissions.includes('monitoring')
      || !!ctx.orgMemberships?.some((m) => (m.position === 'DIRECTOR' || m.position === 'DEPUTY') && !m.unitId && (m.divisionId === 'ops' || m.divisionId === 'admin'))
  }
  // (دازاي 11-08) خطة الوحدة: مدير/نائب الوحدة نفسها أو إدارتها، والمالك ومدير النظام
  if (item.to.startsWith('/org/desk/') && item.to.includes('unit=')) {
    const unit = decodeURIComponent(item.to.split('unit=')[1] ?? '')
    const div = unit.split('.')[0]
    return role === 'ADMIN' || ctx.employee?.actualRole === 'OWNER'
      || !!ctx.orgMemberships?.some((m) => (m.position === 'DIRECTOR' || m.position === 'DEPUTY')
        && (m.unitId === unit || (m.divisionId === div && !m.unitId)))
  }
  // (ع) 11-08: صيت التصاميم — نفس شرط الخادم تقريباً (والمكلّف من برّا يوصله رابط المهمة)
  if (item.to === '/design-sets' || item.to === '/plan-sets') {
    return role === 'ADMIN' || ctx.employee?.actualRole === 'OWNER' || role === 'PROJECT_MANAGER'
      || ['project_management', 'unit_design', 'design_forms', 'design_gallery'].some((p) => ctx.permissions.includes(p))
      || !!ctx.orgMemberships?.some((m) => m.divisionId === 'eng')
  }
  // These APIs are admin-only even when a whole unit is granted to staff.
  if (['/ai-suggestions', '/org', '/org/assign'].includes(item.to) && role !== 'ADMIN' && ctx.employee?.actualRole !== 'OWNER') return false
  const hasMonitor = role === 'MONITOR' || ctx.permissions.includes('monitoring')
  // قرار (ع) 10-08: مهندس الجودة يشوف شغله بس — صلاحية auditing ما تعامله كمراقب بالقائمة
  // (وشاشات المراقب نفسها عليها hideForRoles: QUALITY_ENGINEER).
  const hasAudit = ctx.permissions.includes('auditing') && role !== 'QUALITY_ENGINEER'
  // الفني والتقني العادي (مو ليدر) — قائمتهم مقفلة على شغلهم.
  // التقني نفس الفني بالميدان، بس يتولى أكثر من خدمة — فما إله شغل
  // بالشاشات الإدارية مثل ما ما إله شغل الفني.
  // (دازاي 11-01) فني صار إله منصب إداري بالهيكل (محاسب، كوادر…) ما يبقى «فني بس»
  const hasOrgRole = (ctx.employee?.orgRoles ?? []).length > 0
  const isPlainTechnician = (role === 'TECHNICIAN' || role === 'TECHNICAL') && !ctx.employee?.isLeader && !hasOrgRole
  // unitGranted: صحيح لما يكون الموظف عنده صلاحية الوحدة الي هذا العنصر
  // داخلها — وقتها كل شي جوّا الوحدة يظهر له بدون فحص صلاحيات تفصيلية.
  
    // منع صريح لدور — **قبل كل شي**، حتى قبل الفواصل وقاعدة «المنح
    // يفتح»: الفاصل يرجّع true بلا فحص، والصلاحية ترجّع العنصر وتخلي
    // الشاشة تتكرر بمحلين بقائمة نفس الموظف.
    if (item.hideForRoles && role && item.hideForRoles.includes(role as EmployeeRole)) return false
    // (ع) 10-16: صاحب صلاحية monitoring = مراقب — الي ينخفي عن المراقب ينخفي عنه هم،
    // حتى مراقب جديد بنفس الصلاحيات يطلعله نفس القائمة بالضبط.
    // (دازاي 10-26) بس إذا البند **مو** من شغله الأصلي: أبو الكميات الي انطى صلاحية
    // مراقبة يبقى يشوف «جرد الأدوات» — صلاحية إضافية ما تشيل شاشات دوره.
    if (item.hideForRoles?.includes('MONITOR') && role !== 'ADMIN' && ctx.permissions.includes('monitoring')
      && !(role && item.roles?.includes(role as EmployeeRole))) return false
    if (item.hideIfAnyPermission && item.hideIfAnyPermission.some((p) => ctx.permissions.includes(p))) return false

    if (item.divider) return true
    // (11-04) قاعدة السيرفر نفسها تحسم — ماكو 403 لبند يطلع ولا بند مخفي والسيرفر يسمح
    if (item.capability && ctx.employee?.can?.[item.capability] !== undefined) {
      if (item.ownerOnly && !ownerAllowed(item, ctx)) return false
      return !!ctx.employee.can[item.capability]
    }
    // تقرير ١ (A7): حتى المدير — «العمل» مال الفني يطلعله مجموعة ثالثة اسمها «العمل».
    if (item.fieldStaffOnly && !(role === 'TECHNICIAN' || role === 'TECHNICAL')) return false

    // ═══ قاعدة تعلو على كل شي: الصلاحية الممنوحة صراحةً تفتح العنصر ═══
    //
    // قبل، منح الصلاحية ما جان ينفع لأن أربع بوابات تشتغل **قبله**:
    // قائمة الفني البيضاء، وحجب كادر الميدان، وشرط الدور، وبوابة الوحدة.
    // فالمدير ينطي الصلاحية والموظف يضل ما يشوف الشاشة — وهاي بالضبط
    // شكوى صاحب العمل «صلاحية من أنطيها لأحد يلا تظهر إله».
    //
    // ⚠️ الاستثناء الوحيد ownerOnly: شاشات المالك ما تنفتح بالمنح أبداً.
    if (!item.ownerOnly) {
      const grantedExplicitly =
        (!!item.unlockPermission && ctx.permissions.includes(item.unlockPermission)) ||
        (!!item.unlockAnyPermission && item.unlockAnyPermission.some((p) => ctx.permissions.includes(p))) ||
        (!!item.permission && ctx.permissions.includes(item.permission)) ||
        (!!item.anyPermission && item.anyPermission.some((p) => ctx.permissions.includes(p))) ||
        // ⚠️ صلاحية الوحدة لحالها ما تطلّع مجموعة فاضية — الوحدة تطلع إذا بيها بند مسموح
        (!!item.unitPermission && !item.children && ctx.permissions.includes(item.unitPermission))
      if (grantedExplicitly) return true
    }
    if (item.ownerOnly && !ownerAllowed(item, ctx)) return false
    // كادر الميدان (فني أو ليدر): باب «الإدارة» ما يطلع لهم أبداً. شغل
    // الليدر الإداري موجود بمجموعة «العمل» مالته.
    if (item.hideFromFieldStaff && (role === 'TECHNICIAN' || role === 'TECHNICAL') && !hasOrgRole) return false
    // الوحدات: بوابة صارمة. الوحدة ما تطلع أبداً إلا لمن عنده صلاحية الوحدة
    // نفسها (أو مدير النظام). قبل، الوحدة جانت تطلع لمجرد إنه ابن واحد جوّاها
    // مسموح بصلاحية عامة — فصار الموظف يشوف وحدات مو إلها علاقة بشغله ويتكرر
    // نفس المحتوى مرتين (مرة بـ"الإدارة" ومرة بالوحدة).
    // القاعدة المطلوبة: "الإدارة" = كل شي الموظف عنده صلاحيته مهما كانت وحدته،
    // و"الوحدات" = بس الوحدة الي انمنحت له صراحةً.
    if (item.unitPermission && role !== 'ADMIN' && !ctx.permissions.includes(item.unitPermission)) {
      return false
    }
    // الفني العادي: قائمة مقفلة على شغله. العنصر الي إله رابط (مو
    // مجموعة) لازم يكون بالقائمة المسموحة، أو ينفتح بصلاحية منحها
    // المدير بيده — مو بصلاحية جات تلقائياً مع الدور.
    // مطوّر الخدمات: قائمته مقفلة، وأي شي ينمنحله صراحةً يطلع (قاعدة المنح فوك)
    if (role === 'SERVICE_DEVELOPER' && !item.children && !item.divider && !SERVICE_DEVELOPER_NAV.includes((item.to || '').split('?')[0])) return false
    if (role === 'CAR_WASHER' && !item.children && !item.divider && !CAR_WASHER_NAV.includes((item.to || '').split('?')[0])) return false
    if (isPlainTechnician && !item.children && !item.divider && !unitGranted) {
      const path = (item.to || '').split('?')[0]
      if (!TECHNICIAN_NAV.includes(path)) return false
    }
    // 🔴 صلاحية الوحدة **تظهر الوحدة** بس، مو كل صفحاتها: الخادم ما يعرف
    // صلاحيات unit_* أبداً، فالبند الي تفتحه الوحدة لحالها ينضغط وينرفض
    // ويتسجّل تجاوز على الموظف. كل صفحة تحتاج دورها أو صلاحيتها هي.
    const granted =
      (!!item.unitPermission && (role === 'ADMIN' || ctx.permissions.includes(item.unitPermission)))
    if (!granted || item.strict) {
      // الصلاحية الممنوحة فعلياً تكفي بحالها. قبل، العنصر كان يشترط الدور
      // *و* الصلاحية سوه — فلو منحت إداري الكميات صلاحية "عرض الحجوزات"
      // تضل مخفية عنه لأن دوره مو بقائمة الأدوار المسموحة. هذا خالف معنى
      // منح الصلاحية أصلاً، وكان يخلي صلاحيات كثيرة "ما تنطبق".
      const hasOwnPermission =
        (!!item.permission && ctx.permissions.includes(item.permission)) ||
        (!!item.anyPermission && item.anyPermission.some((p) => ctx.permissions.includes(p)))

      if (!hasOwnPermission) {
        // (دازاي 11-01) الدور من المنصب: صاحب منصب بالهيكل ياخذ أدوار وحدته الفعلية
        const orgRoleOk = !!item.roles && (ctx.employee?.orgRoles ?? []).some((r) => item.roles!.includes(r as EmployeeRole))
        if (item.roles && role && !item.roles.includes(role as EmployeeRole) && !orgRoleOk) {
          // ⚠️ التيم ليدر فني قبل كل شي — لازم يشوف شاشات الميدان
          // (مهامي، جردي، حساب الكلفة) حتى لو دوره مو TECHNICIAN.
          // بدون هذا كان لازم نخليه «ليدر **وفني**» بنفس الوقت حتى
          // يطلعله الحجز، وهذا مو معقول: الفاتورة يمّه والشغل يمّه.
          const leaderFieldItem = !!ctx.employee?.isLeader && item.roles.includes('TECHNICIAN')
          if (!leaderFieldItem && !((hasMonitor || hasAudit) && item.roles.includes('MONITOR'))) return false
        }
        if (item.permission && role !== 'ADMIN' && !ctx.permissions.includes(item.permission)) return false
        if (item.anyPermission && role !== 'ADMIN' && !item.anyPermission.some((p) => ctx.permissions.includes(p))) return false
      }
      if (item.leaderOnly && !ctx.employee?.isLeader && role !== 'ADMIN') return false
      if (item.gpsSkillOnly && role !== 'ADMIN' && !hasGpsSkill(ctx.employee ?? null, ctx.gpsServiceId)) return false
      if (item.plainFieldOnly && !isPlainTechnician) return false
      // الفني العادي بس ينمنع — الليدر يشوفه (نفس قيد السيرفر بالضبط)
    }
    if (item.children) return item.children.some((c) => isNavVisible(c, ctx, granted))
    return true
}

// ═══ عزل شغل المراقب الأساسي عن الصلاحيات الإضافية ═══
//
// «هذا المراقب اني منطي هواي صلاحيات... بس جاي يتهيه بينهن وبين
// الشغل الرئيسي مالته» — صاحب النظام يمنح المراقب صلاحيات تشغيلية
// زايدة عن دوره (تنسيق الحجوزات، طلبات حذف الحجوزات، ...)، وصار
// ما يميّز وين شغله الأساسي (الإشراف) ينتهي ووين يبدي شغله كمنفّذ
// لصلاحية ممنوحة. القرار: فصل بصري بس — بلا لمس أي صلاحية ولا حارس.
//
// ⚠️ نسخة طبق الأصل عن `RoleDefaultPermissions["MONITOR"]`
// (`internal/model/permission.go:100`) — أي تعديل هناك يلزم تعديلها هنا.
const MONITOR_CORE_PERMISSIONS = new Set([
  'staff_management', 'edit_employee_profile', 'kpi_management',
  'view_bookings', 'manage_customers', 'manage_services', 'mission_tracking',
  'inventory', 'complaints', 'finance', 'monitoring', 'auditing',
  'quality_control', 'gps_system',
])

// صلاحيات العنصر الي **تقيّد فعلاً** — بعكس `unlockPermission` الي
// «تفتح ولا تقيّد» (تعليق `NavItem.unlockPermission` أعلاه): عنصر
// إله `unlockPermission` بس وموجود بـ`roles` المراقب يظهر له دائماً
// بغض النظر عن الصلاحية، فما نعتبرها شرط فتح حقيقي هنا.
function structuralPermissions(item: NavItem): string[] {
  const list: string[] = []
  if (item.permission) list.push(item.permission)
  if (item.anyPermission) list.push(...item.anyPermission)
  if (item.unitPermission) list.push(item.unitPermission)
  return list
}

/**
 * isExtraForMonitor: هل هذا العنصر ظاهر للمراقب **بسبب صلاحية ممنوحة
 * زيادة**، مو بشغله الاعتيادي؟
 *
 * ⚠️ ما نقارن بمصفوفة صلاحيات افتراضية بالتجريد (`RoleDefaultPermissions`
 * بالخادم **ما تُطبَّق تلقائياً** — موظف حقيقي ممكن يوصل يشتغل بدون
 * حتى صلاحياته الأساسية مطبَّقة، وقتها أي مقارنة "لو عنده الافتراضي
 * بس" تعطي نتيجة مضلِّلة). بدلها: نفحص **شروط فتح العنصر نفسه**
 * (`permission`/`anyPermission`/`unitPermission`، لا `unlockPermission`
 * الي ما يقيّد أصلاً): لو أي شرط منها صلاحية أساسية، العنصر جزء من
 * شغله الاعتيادي — ولو كل الشروط صلاحيات زايدة، فهو ظاهر له بسببها بس.
 */
export function isExtraForMonitor(item: NavItem, ctx: NavContext, unitGranted = false): boolean {
  if (ctx.employee?.role !== 'MONITOR' && !(ctx.employee?.role !== 'ADMIN' && ctx.permissions.includes('monitoring'))) return false
  if (!isNavVisible(item, ctx, unitGranted)) return false
  const structural = structuralPermissions(item)
  if (structural.length === 0) return false
  return !structural.some((p) => MONITOR_CORE_PERMISSIONS.has(p))
}

/**
 * collectMonitorExtraLinks: كل شاشة ظاهرة للمراقب بصلاحية إضافية —
 * دفعة وحدة، مرتّبة كما تظهر بالقائمة. تستعملها الرئيسية حتى تعرض
 * **نفس** الروابط الي عليها شارة «إضافية» بالقائمة الجانبية، بلا
 * قائمة يدوية ثانية تفترق عن الأولى بأول تعديل.
 */
export function collectMonitorExtraLinks(items: NavItem[], ctx: NavContext, unitGranted = false): NavItem[] {
  if (ctx.employee?.role !== 'MONITOR' && !(ctx.employee?.role !== 'ADMIN' && ctx.permissions.includes('monitoring'))) return []
  const seen = new Set<string>()
  const out: NavItem[] = []
  const walk = (list: NavItem[], granted: boolean) => {
    for (const item of list) {
      if (item.divider) continue
      if (!isNavVisible(item, ctx, granted)) continue
      const childGranted =
        granted ||
        (!!item.unitPermission && (ctx.employee?.role === 'ADMIN' || ctx.permissions.includes(item.unitPermission)))
      if (item.children) { walk(item.children, childGranted); continue }
      if (!item.to || seen.has(item.to)) continue
      if (isExtraForMonitor(item, ctx, granted)) { seen.add(item.to); out.push(item) }
    }
  }
  walk(items, unitGranted)
  return out
}


// ═══ حارس الرابط ═══
//
// القائمة تخفي الشاشة عن غير المخوّل، بس الرابط چان مفتوح: يكتبه بيده
// فتنفتح الشاشة فاضية (الخادم يرفض بياناتها) أو بأزرار تنرفض. هنا نفس
// قرار القائمة بالضبط على المسار — حتى ما يفترقون أبداً.
//
// يرجّع null إذا المسار مو بالقائمة أصلاً (شاشة تفاصيل، رابط داخلي...) —
// وقتها ما نحكم ونخليها لحارس الشاشة نفسها والخادم.
export function isPathAllowed(path: string, ctx: NavContext): boolean | null {
  const clean = (p: string) => (p.split('?')[0].replace(/\/+$/, '') || '/')
  const target = clean(path)
  if (target === '/org/desk' || target.startsWith('/org/desk/')) {
    if (ctx.orgMemberships == null && ctx.employee?.role !== 'ADMIN' && ctx.employee?.actualRole !== 'OWNER') return null
    return orgDeskAllowed(ctx.employee, ctx.orgMemberships, target.split('/')[3])
  }
  if (target === '/') return null
  // صفحات عرض السعر الداخلية (جديد، تعديل، بروشور، مشاريع) — نفس حارس الخادم.
  if (target.startsWith('/quotations/')) return canUseQuotations(ctx.employee, ctx.permissions)
  const role = ctx.employee?.role
  let found = false
  let allowed = false
  const walk = (items: NavItem[], unitGranted: boolean) => {
    for (const item of items) {
      const visible = isNavVisible(item, ctx, unitGranted)
      if (item.to && clean(item.to) === target) {
        found = true
        if (visible) allowed = true
      }
      if (item.children) {
        const granted = unitGranted ||
          (!!item.unitPermission && (role === 'ADMIN' || ctx.permissions.includes(item.unitPermission)))
        walk(item.children, granted)
      }
    }
  }
  walk(navItems, false)
  if (found && allowed) return true
  // شاشات تتكيّف لحالها حسب الشخص (مثلاً «تتبع المهام» تعرض للفني والليدر
  // مهامه هو بس) وتنفتح من روابط داخلية حتى لو مو بقائمته.
  if (OPEN_PATHS.has(target)) return null
  const self = SELF_SCOPED[target]
  // (ع) 10-16: صاحب صلاحية monitoring = مراقب بكل قاعدة مكتوبة على الدور (نفس الخادم).
  const asMon = role !== 'ADMIN' && ctx.permissions.includes('monitoring')
  const roleOk = (rs?: EmployeeRole[]) => !!rs && (rs.includes(role as EmployeeRole) || (asMon && rs.includes('MONITOR'))
    || (ctx.employee?.orgRoles ?? []).some((r) => rs.includes(r as EmployeeRole)))
  if (self && (roleOk(self.roles) || (self.leader && ctx.employee?.isLeader)
    || (self.anyPermission ?? []).some((p) => ctx.permissions.includes(p)))) return true
  // (ع) 10-19: الشرط مكتوب وما انطبق = ممنوع. چان يكمّل لـnull فتنفتح
  // «إدارة الموظفين» و«الصلاحيات» لأي أحد يكتب الرابط بيده.
  if (self || found) return false
  // شاشات مو بالقائمة (تنفتح من روابط داخلية) — شرطها نفس حارس الخادم بالضبط.
  const rule = ROUTE_RULES[target]
  if (!rule) return null
  if (role === 'ADMIN' || roleOk(rule.roles)) return true
  if (rule.leader && ctx.employee?.isLeader) return true
  return (rule.anyPermission ?? []).some((p) => ctx.permissions.includes(p))
}

const SELF_SCOPED: Record<string, RouteRule> = {
  '/missions': { roles: ['TECHNICIAN', 'TECHNICAL'], leader: true }, // /missions/my/{id} — مهامه هو
  // (ع) 10-13: الأرشيف انشال من قائمة المدير (تبويب جوّا الحجوزات) — الرابط المباشر يبقى ينفتح
  '/bookings-archive': { roles: ['ADMIN', 'MONITOR'], anyPermission: ['bookings_archive'] },
  '/sales-opportunities': { roles: ['ADMIN'], anyPermission: ['sales_booking'] },
  // (ع) 10-13: «إدارة الكوادر» صارت تبويب جوّا «إدارة الموظفين» بس، والأقسام انتقلت للإعدادات (⚙️)
  '/employees': { roles: ['ADMIN', 'HR_COORDINATOR', 'MONITOR'], anyPermission: ['staff_management'] },
  '/departments': { roles: ['ADMIN'], anyPermission: ['departments_manage'] },
  // (ع) 10-13: الصلاحيات صارت تبويب جوّا «إدارة الموظفين»
  '/permissions': { roles: ['ADMIN'] },
  // (ع) 10-13: طلبات الكادر تبويب بإدارة الموظفين، والإجازات تبويب بجدول الدوام
  // (ع) 10-13: الإحصائيات الثلاث صارت واجهة وحدة، والإنجازات انشالت من القائمة
  '/stats': { roles: ['ADMIN'] },
  // (ع) 10-13: تقييم الأداء وسجل الانضباط تبويبات بإدارة الموظفين
  '/performance-review': { roles: ['ADMIN', 'HR_COORDINATOR'], anyPermission: ['performance_review'] },
  '/discipline-record': { roles: ['ADMIN'] },
  // (ع) 10-13: «التقييم» انشال من قائمة المدير/المالك — صار جوّا إدارة الموظفين
  '/my-ranking': { roles: ['ADMIN'] },
  '/employee-stats': { roles: ['ADMIN'], anyPermission: ['employee_stats'] },
  '/staff-numbers': { roles: ['ADMIN'], anyPermission: ['employee_stats'] },
  '/employee-revenue': { roles: ['ADMIN'], anyPermission: ['employee_stats'] },
  '/achievements': { roles: ['ADMIN', 'MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_attendance'] },
  '/kpi': { roles: ['ADMIN', 'MONITOR'], anyPermission: ['kpi_management'] },
  '/staff-requests': { roles: ['ADMIN', 'HR_COORDINATOR'], anyPermission: ['staff_requests'] },
  // فاتورة الحجز من «مهامي» — نفس requireLeaderBasket بالخادم.
  '/leader-invoices/new': { leader: true, anyPermission: ['leader_basket', 'invoice_gps', 'invoice_dashcam', 'invoice_internal', 'execution_cost', 'finance', 'finance_audit'] },
}

// شاشات ما يحكم عليها حارس الرابط: تتكيّف لحالها والخادم يقبل أي موظف مسجّل.
// 🔴 «تقرير العمل» ينفتح من «مهامي» لكل كادر مكلّف — بند القائمة مقيّد بصلاحية
// فواتير الجي بي اس، فالحارس چان يرفض الكادر وهو المفروض يكتب التقرير.
// تقرير ١ (B10): سياسة الخصوصية والإجازات روابطهن عند كل موظف، والصفحة تفرّق القراءة عن الإدارة.
const OPEN_PATHS = new Set(['/work-reports', '/privacy-policy', '/leaves', '/profile'])

// ⚠️ كل سطر = حارس GET الشاشة بـmain.go. إذا تغيّر الحارس هناك، غيّره هنا.
type RouteRule = { roles?: EmployeeRole[]; anyPermission?: string[]; leader?: boolean }
const GPS_DATA: RouteRule = { roles: ['OWNER', 'SALES'], anyPermission: ['gps_system'] } // requireGpsData
const ROUTE_RULES: Record<string, RouteRule> = {
  // (11-28) عقود الصيانة انشالت من القائمة — نفس حارس /api/maintenance-contracts
  '/maintenance-contracts': { roles: ['ADMIN'], anyPermission: ['coordinator'] },
  '/org/assign': { roles: ['ADMIN'] },
  '/org/directors-ranking': { roles: ['ADMIN'], anyPermission: ['directors_ranking'] },
  '/company-time': { roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_attendance', 'staff_management'] },
  '/staff-reports': { roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_staff', 'staff_management'] },
  '/employee-dossier': { roles: ['ADMIN', 'MONITOR', 'HR_COORDINATOR'], anyPermission: ['monitoring', 'mon_staff', 'staff_management'] },
  '/bot-reports': { anyPermission: ['bot_reports'] },
  '/booking-delete-requests': { roles: ['OWNER', 'MONITOR'], anyPermission: ['booking_delete_approve'] }, // requireDeleteApprove
  '/extra-tasks': { anyPermission: ['extra_tasks_assign'] }, // requireExtraTaskAssign
  // (ع) 10-16: انشالن من القائمة (صارن جوّا «مكتب الجودة») — الروابط الداخلية تبقى تشتغل
  '/complaints': { roles: ['HR_COORDINATOR', 'MONITOR', 'QUALITY_ENGINEER'], anyPermission: ['complaints'] },
  '/quality-follow-ups': { roles: ['MONITOR', 'QUALITY_ENGINEER'], anyPermission: ['quality_control'] },
  // ٧و (11-05): انشال من القائمة (صار تبويب بمركز التدريب) — الرابط يبقى بنفس شرط البند القديم
  '/training-programs': { roles: ['ADMIN', 'OWNER'], anyPermission: ['training_manage'] },
  // ٧و (11-05): بنود انشالت من القائمة (صارت تبويبات) — روابطها تبقى بنفس شروط البنود القديمة
  '/employee-indicators': { roles: ['MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_staff'] },
  '/monitor': { roles: ['MONITOR'], anyPermission: ['monitoring'] },
  '/monitor-inbox': { roles: ['MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_inbox', 'mon_justifications'] }, // requireMonitor
  '/matrix-missions': { roles: ['MONITOR'], anyPermission: ['monitoring', 'auditing', 'mon_matrix'] }, // requireMonitor
  '/stage-buckets': { anyPermission: ['coordinator'] }, // requireCoordinator
  '/gps/customers': GPS_DATA,
  '/gps/devices': GPS_DATA,
  '/gps/sims': GPS_DATA,
  '/gps/requests': GPS_DATA,
  // تقرير ١ (B11): التجديد والصيانة ببيانات الزبائن — نفس requireGpsData.
  '/gps/renewals': GPS_DATA,
  '/gps/maintenance': GPS_DATA,
  '/gps/renewals-review': GPS_DATA,
  '/gps/maintenance-review': GPS_DATA,
  // تقرير ١ (B15): نفس حراس الخادم.
  '/map': { anyPermission: ['coordinator', 'crew_management', 'view_bookings', 'mission_tracking', 'sales_booking'] }, // requireBookingEdit
  '/team-inventory': { roles: ['MONITOR', 'HR_COORDINATOR', 'PROCUREMENT_ADMIN'], leader: true, anyPermission: ['inventory_follow', 'inventory'] }, // requireInventoryFollow
}
