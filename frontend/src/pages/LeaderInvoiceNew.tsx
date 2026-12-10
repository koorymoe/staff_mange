import { useEffect, useMemo, useState } from 'react'
import { onEnter } from '../utils/enterKey'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import DecorInvoiceForm from '../components/DecorInvoiceForm'
import InternalDepartmentContacts from '../components/InternalDepartmentContacts'
import FreeWorkBadge from '../components/FreeWorkBadge'
import { useSession, isAdminOrOwner } from '../session'
import { amBookingLeader, canListInternalBookings } from '../utils/bookingPaperwork'
import {
  api,
  type CreateMaterialLineRequest,
  type EstimateExecutionCostResponse,
  type ExecutionCostItem,
  type LeaderInvoice,
  type SystemPriceCatalog,
  type FreeWorkReason,
  type Booking,
  type DirectedProject,
  type Service,
} from '../api'
import { readMoney } from '../utils/money'

import EntityIdentity from '../components/EntityIdentity'
import { loadFailed } from '../netErrors'
import { swallow } from '../utils/swallow'

import { notify } from '../ui/notify'
import ReworkFlag from '../components/ReworkFlag'
import { emptyRework, fileRework, reworkProblem, type ReworkState } from '../utils/rework'
import { BackLink } from '../ui/BackLink'
import { BTN_DANGER_SOFT, BTN_GHOST, BTN_PRIMARY } from '../ui/classes'
// صفحة إنشاء فاتورة ليدر — تحل محل شيت جوجل "تكاليف المشروع" + "انشاء الفواتير":
// اختيار حتى 3 منظومات، بنود تنفيذ لكل منظومة (عدد/ارتفاع/تسليك/طول كيبل/برمجة)،
// مواد بالكود أو يدوية، خصم، وحساب المجموع الصافي وكود المحاسبة عند الحفظ
// (الحساب الفعلي والملزم يتم بالسيرفر دائماً — هذي معاينة تقريبية فقط للمستخدم).

interface DraftItem extends ExecutionCostItem {
  key: string
}

interface DraftMaterial extends CreateMaterialLineRequest {
  key: string
}

export default function LeaderInvoiceNew({ initialMode, handoverOnly = false }: { initialMode?: 'estimate' | 'booking'; handoverOnly?: boolean } = {}) {
  // تفصيل الحساب (المعادلات والحدود الدنيا) للمالك ومدير النظام فقط —
  // الليدر يشوف المبلغ وبس. هذي أسعار داخلية ما تنعرض لكل من يحسب كلفة.
  // (المالك ينطبّع دوره لـADMIN بالجلسة، فالشرط يغطي الاثنين.)
  const { employee, permissions } = useSession()
  const canSeeBreakdown = isAdminOrOwner(employee)
  // ⚠️ **يُقرا قبل كل الحالات**: `serviceMode` و`selectedBookingId`
  // و`mode` كلهن يبدون من الرابط، فتعريفه لازم يسبقهن — وإلا
  // «استُعمل قبل التعريف».
  const [params] = useSearchParams()

  // ═══ وضع «فاتورة خدمة» — جي بي اس / داش كام ═══
  //
  // «هذا ما يرادله تيم وليدر… والي يسوّي الفاتورة هو مسؤول الخدمة
  // نفسها، واني أخلي السعر بكيفي». صلاحيتان منفصلتان: مسؤول الجي بي
  // اس ما يفوتر داش كام.
  const isTopAdmin = isAdminOrOwner(employee)
  const canGps = isTopAdmin || permissions.includes('invoice_gps')
  const canDashcam = isTopAdmin || permissions.includes('invoice_dashcam')
  const canServiceInvoice = canGps || canDashcam
  // تقرير ١ (B14): فاتورة الحجز يحفظها الخادم لليدر ومسؤول خدمة الحجز بس
  // (requireLeaderOrServiceManager) — غيرهم كانت ترجعله 403.
  const canBookingInvoice = !!employee?.isLeader || ['ADMIN', 'OWNER', 'SERVICE_MANAGER', 'TECHNICAL'].includes(employee?.role ?? '')
    // (دازاي 10-26) ليدر سابق: فواتير حجوزاته القديمة بس — الخادم يتحقق حجز حجز
    || permissions.includes('paperwork_carryover')
    // (دازاي 10-28) التقني: فواتير حجوزاته المرحّلة — الخادم يتحقق حجز حجز
    || handoverOnly
  const carryoverOnly = !employee?.isLeader && permissions.includes('paperwork_carryover')
    && !['ADMIN', 'OWNER', 'SERVICE_MANAGER', 'TECHNICAL'].includes(employee?.role ?? '')
  /**
   * ⚠️ **يفتح من الرابط `?service=1`**: بند القائمة مال صاحب صلاحية
   * الفاتورة يوصله لهالشاشة، وهي شاشة **حساب كلفة** أصلاً — فلو
   * انفتحت على وضعها العادي يشوف جدول منظومات وبنود تنفيذ ما تخصه
   * ويحسب إنه غلط بالمحل. فالوضع الي يحتاجه يكون مفتوحاً قبل ما
   * يبحث عنه.
   */
  const [serviceMode, setServiceMode] = useState(() => params.get('service') === '1')
  /**
   * 🔴 **عيب انكشف بالتشغيل الحيّ، وهو الي شكى منه مالك النظام**:
   * هالحالة تُحسب **بأول رسم**، و`permissions` بهاللحظة **فاضية**
   * (تنجلب بـeffect بـ`Layout`) — فـ`canGps` تطلع false وتثبّت
   * الحالة على `DASHCAM`. وبعدها تجي الصلاحيات، فالقائمة تعرض
   * «فاتورة الجي بي اس» **وحدها** والمتصفح يبيّن أول خيار — بس
   * الحالة بقت `DASHCAM`.
   *
   * والنتيجة: موظف عنده صلاحية الجي بي اس **وبس** يشوف «جي بي اس»
   * بالشاشة، ويضغط حفظ، فيرجعله **٤٠٣ «ما عندك صلاحية فاتورة الداش
   * كام»** — رفض بشي ما اختاره أصلاً. (والي عنده الداش كام وحدها
   * يشتغل **بالغلط** لأن الافتراضي صادف صحيحاً.)
   *
   * ⚠️ فالتصحيح **إجباري بـeffect مو بقيمة ابتدائية**: `useState`
   * ما تُعاد حسبتها لمّا توصل الصلاحيات.
   */
  // ═══ نوع الخدمة — 🔴 كان متجمّداً على «داش كام» ═══
  //
  // `useState(canGps ? 'GPS' : 'DASHCAM')` تنحسب **بأول رسم**، وبذاك
  // الوقت `Layout` لسه ما جلب الصلاحيات — فـ`canGps` تكون `false`
  // والقيمة تتجمّد على `DASHCAM`. والأثر التصحيحي ماكان يصلّحها
  // لأنه يفحص «ما عنده داش كام» وهو عنده.
  //
  // النتيجة: **مسؤول الجي بي اس يفتح الشاشة ويلگى نفسه على داش
  // كام** — وماكان يبيّن قبل لأن القائمة ماكانت ترشّح أصلاً. أول ما
  // صارت ترشّح، طلعت حجوزات النوع الغلط.
  //
  // ⚠️ نفس الفخ الي انعضّينا منه **ثلاث مرات** بهذا النظام: أي
  // حالة تنحسب من `permissions` لازم **تنشتق بكل رسم** مو تنجمّد.
  const [serviceKindPick, setServiceKindPick] = useState<'GPS' | 'DASHCAM' | null>(null)
  const serviceKind: 'GPS' | 'DASHCAM' =
    serviceKindPick === 'GPS' && canGps ? 'GPS'
      : serviceKindPick === 'DASHCAM' && canDashcam ? 'DASHCAM'
        : canGps ? 'GPS' : 'DASHCAM'
  const setServiceKind = setServiceKindPick
  const [servicePrice, setServicePrice] = useState('')
  const [serviceNote, setServiceNote] = useState('')
  // الإضافات (دازاي 10-31): كيبل إضافي وغيره — ماكو مسافات تسليك بالداش كام
  const [serviceExtras, setServiceExtras] = useState<{ name: string; count: string; unitPrice: string }[]>([])

  // ═══ الكلفة اليدوية ═══
  //
  // شغل برّا جدول الكلفة: الليدر يكتب شنو اشتغل ويحطّ السعر بنفسه.
  // ⚠️ صلاحية معزولة تنمنح فرد-فرد — السعر الحر يشيل الحارس الوحيد
  // على التسعير، فما ينفتح لكل ليدر بالدور.
  const canManualInvoice = isTopAdmin || permissions.includes('invoice_manual')
  const [manualMode, setManualMode] = useState(false)

  // ═══ فاتورة شغل داخل الشركة ═══
  //
  // (ع): «لازم الليدر يسوي فاتورة حتى للحجوزات داخل الشركة — ياما
  // يقدرها إداري الكوادر ياما الليدر». فالصلاحية وحدة والاثنان
  // يشتغلون بيها، وماكو زبون ولا جدول كلفة: المبلغ **تقدير**.
  //
  // ⚠️ تنفتح من الرابط `?internal=1` (نفس نمط `?service=1`): البند
  // بالقائمة يوصل لهنا، فالوضع الي يحتاجه يكون جاهزاً قبل ما يبحث عنه.
  const canInternalInvoice = isTopAdmin || permissions.includes('invoice_internal')
  const canListInternal = canListInternalBookings(employee?.role, permissions)
  const [internalMode, setInternalMode] = useState(() => params.get('internal') === '1')
  const [internalWork, setInternalWork] = useState('')
  const [internalPrice, setInternalPrice] = useState('')
  const [internalNote, setInternalNote] = useState('')
  const [manualWork, setManualWork] = useState('')
  const [manualPrice, setManualPrice] = useState('')
  /** الخدمة الي تخص الكلفة اليدوية — منها يتعلّم النظام المعدّل. */
  const [manualServiceId, setManualServiceId] = useState('')
  // ⚠️ `GET /api/services` حارسه `requireAuth` وبس، فالمنتقي يوصله
  // كل موظف يوصل هاي الشاشة — ماكو باب ميّت.
  // والفشل يخلّي القائمة فاضية بهدوء: الخدمة **اختيارية**، فما يصير
  // خلل بجلب قائمة يمنع الليدر من فاتورته.
  const [services, setServices] = useState<Service[]>([])
  useEffect(() => { api.getServices().then(setServices).catch(() => setServices([])) }, [])
  const [manualNote, setManualNote] = useState('')
  const MANUAL_WORK_MIN = 10

  const navigate = useNavigate()
  // الحجز ممكن ييجي من الرابط (لما ينضغط من شاشة الحجز) أو ينختار من قائمة
  // الحجوزات المكتملة تحت — الليدر ما يحتاج يعرف رابط ولا معرّف.
  const [selectedBookingId, setSelectedBookingId] = useState(params.get('bookingId') || '')
  const bookingId = selectedBookingId || undefined
  const [completedBookings, setCompletedBookings] = useState<Booking[]>([])
  /**
   * ⚠️ بوضع الشغل الداخلي السلة تعرض **الحجوزات الداخلية وبس**:
   * الخادم يرفض أي حجز ثاني، فعرضه يعني خيار يطلع ٤٠٠ بعد التعب.
   * وبالوضع العادي نشيل الداخلية — إلها بابها ومبلغها تقدير.
   *
   * 🔴 قيمة مشتقّة بكل رسم مو `useState`: `internalMode` يتغيّر
   * بالمربّع، وأي حالة محسوبة مرة تبقى على أول قيمة.
   */
  // ⚠️ بوضع الخدمة ما نرشّح محلياً: الخادم رجّع خدماتي بالنوع
  // المضبوط أصلاً، وأي ترشيح زائد هنا يشيل حجوزات صحيحة.
  const pickableBookings = serviceMode
    ? completedBookings
    : completedBookings.filter((b) =>
      internalMode ? b.bookingType === 'INTERNAL' : b.bookingType !== 'INTERNAL')
  const internalBooking = completedBookings.find(
    (b) => b.id === selectedBookingId && b.bookingType === 'INTERNAL')
  // (ع) 10-16: حجز الديكور فاتورته من جدول أسعار الديكور — شاشة خاصة
  const decorBooking = completedBookings.find((b) => b.id === selectedBookingId && b.bookingType === 'DECOR')
  // (12-04 بلاغ #69) ليدر **هذا الحجز** (مو ليدر عام): يسوي فاتورته — حجز عادي أو شغل داخلي.
  // نفس سؤال «مهامي» (`leaderId`)، والخادم يفحص نفس الشي حجز حجز.
  const amSelectedLeader = amBookingLeader(completedBookings.find((b) => b.id === selectedBookingId), employee?.id)
  // المشاريع الموجّهة لهذا الموظف — هذي هي المصدر الأساسي للفاتورة: الليدر
  // يسوي فاتورة للشغل الموجّه له، مو من قائمة عامة بكل الحجوزات.
  const [myProjects, setMyProjects] = useState<DirectedProject[]>([])
  // ═══ استفسار ولا مربوط بحجز؟ ═══
  //
  // نفس محرك الحساب بالضبط، بس فرقين:
  //   استفسار  → رقم تقريبي بس، ما ينحفظ ولا ينربط بشي. للزبون الي
  //              يسأل عن السعر قبل ما يحجز.
  //   بحجز     → نفس الحساب مربوط بحجز، وينترحّل فاتورة للمحاسب.
  //
  // ⚠️ كان الفرق **رابطين مختلفين بالقائمة** بعنوانين مختلفين لنفس
  // الشاشة — فالليدر يحتار أي وحدة يفتح، وأحياناً يفتح الغلط ويكتشف
  // بعد ما يعبّي كلشي.
  //
  // صار قرار جوّا الشاشة: يفتح مدخل واحد ويختار من فوگ.
  //
  // الافتراضي «استفسار» لأنه الأكثر استعمالاً وما يحفظ شي — والخيار
  // الي ما يحفظ أسلم كافتراضي من الي يحفظ.
  // الوضع يجي إما من مكان النداء (لما تنفتح جوّا «فواتيري» تبدي
  // مربوطة بحجز مباشرة) أو من الرابط.
  //
  // ⚠️ **و`?service=1` تعني «فاتورة» مو «استفسار»**: مربّع فاتورة
  // الخدمة محجوب بوضع الاستفسار (`!estimateOnly`) — لأن الاستفسار
  // ما يحفظ شي. فبلا هالسطر الباب الجديد يوصّل الموظف لشاشة
  // **ما بيها شي يسويه**، وهاي انقاست فعلاً: صفر مربّع بالشاشة.
  const [mode, setMode] = useState<'estimate' | 'booking'>(
    // ⚠️ `internal=1` لازم تجبر وضع «مربوط بحجز» مثل `service=1`
    // بالضبط: الشاشة تنفتح افتراضياً على «استفسار» (`estimate`)،
    // و`estimateOnly` **تخفي كتلة الفاتورة الداخلية وسلة الحجوزات
    // كلها** — فالبند بالقائمة يفتح شاشة ماكو بيها شي يسويه الموظف.
    // نفس العيب الي انقاس بفاتورة الخدمة، وانقاس هنا مرة ثانية.
    initialMode ??
      (params.get('mode') === 'booking' || params.get('service') === '1' || params.get('internal') === '1' || !!params.get('bookingId')
        ? 'booking'
        : 'estimate'),
  )
  const estimateOnly = mode === 'estimate'

  // ═══ الخيار الواحد ═══
  //
  // الأوضاع الأربعة (استفسار · حجز · خدمة · يدوية · داخلية) كانت
  // موزّعة على بطاقتين وثلاث مربّعات، وهي **متعارضة** — فنجمعها
  // بقيمة وحدة مشتقّة، والضغط يضبط الأربعة سوه.
  //
  // 🔴 **مشتقّة بكل رسم مو `useState`**: الأوضاع تتبدّل من أماكن
  // ثانية (الرابط `?service=1` و`?internal=1`)، وحالة محسوبة مرة
  // تبقى على أول قيمة — نفس العلّة الي انعضّينا منها ثلاث مرات.
  const workKind: 'estimate' | 'booking' | 'service' | 'manual' | 'internal' =
    estimateOnly ? 'estimate'
      : serviceMode ? 'service'
        : manualMode ? 'manual'
          : internalMode ? 'internal'
            : 'booking'

  // ═══ اسم الزبون يكمّل نفسه ═══
  //
  // (ع): «ماريد إملاء يدوي — لو يختار من القائمة المنسدلة وتلقائياً
  // الخانات تنملي، لو يكتب الاسم والنظام يحدده ويملّي بقية
  // المربعات».
  //
  // الاختيار من قائمة الحجوزات يعبّي أصلاً. وهذا الطريق الثاني:
  // يكتب الاسم، والمتصفح يقترح عليه من `datalist` (اقتراح أصلي —
  // بلا مكوّن جديد ولا تصميم)، وأول ما يطابق اسماً موجوداً ينملي
  // الهاتف والعنوان.
  //
  // ⚠️ نمط منقول من `ComplaintsPage.tsx:98-107` مو مبني من جديد.
  // 🔴 **ما ننادي `getCustomers` هنا أبداً**: مساره محروس بحارس
  // يسجّل **مخالفة** لكل رفض، و**ثلاث مخالفات تقفل حساب الموظف
  // تلقائياً**. والفني ومسؤول الخدمة ماكو عندهم صلاحية قراءة
  // الزبائن — يعني كل فتحة شاشة تاخذ مخالفة، وبالثالثة ينقفل
  // حسابه وهو ما سوّى شي. (انكشفت بالقياس: ٤٠٣ بالكونسول.)
  //
  // والبديل **أدق وأرخص**: أسماء زبائن **حجوزاته هو** — واصلة
  // أصلاً مع `completedBookings`، بلا أي نداء زيادة وبلا صلاحية.
  // وهي الي يحتاجها فعلاً: زبائن شغله، مو كل زبائن الشركة.
  // المشاريع الموجّهة ما إلها معنى بأوضاع السعر اليدوي — تنخفي بالاشتقاق.
  const visibleProjects = internalMode || serviceMode ? [] : myProjects
  const serviceKindLabel = serviceKind === 'GPS' ? 'جي بي اس' : 'داش كام'
  const knownCustomers = completedBookings
    .map((b) => b.customer)
    .filter((c): c is NonNullable<typeof c> => !!c && !!c.name)
    .filter((c, i, all) => all.findIndex((x) => x.id === c.id) === i)

  /** يكتب الاسم → لو طابق زبوناً موجوداً، الهاتف والعنوان ينملّون. */
  const onCustomerNameChange = (value: string) => {
    setCustomerName(value)
    const match = knownCustomers.find((c) => c.name.trim() === value.trim())
    if (!match) return
    setCustomerPhone(match.phone || '')
    // ⚠️ العنوان ما ينمسح لو الزبون ماكو إله عنوان مسجّل — الي
    // كتبه الموظف بإيده أدق من فراغ بالقاعدة.
    if (match.location) setCustomerAddress(match.location)
  }

  /** ضغطة وحدة تضبط كل الأوضاع — بدل ما يفهم الموظف العلاقة بينهن. */
  const pickWorkKind = (k: 'estimate' | 'booking' | 'service' | 'manual' | 'internal') => {
    setMode(k === 'estimate' ? 'estimate' : 'booking')
    setServiceMode(k === 'service')
    setManualMode(k === 'manual')
    setInternalMode(k === 'internal')
  }

  const [catalog, setCatalog] = useState<SystemPriceCatalog[]>([])
  const [systems, setSystems] = useState<string[]>([])
  const [items, setItems] = useState<DraftItem[]>([])
  const [materials, setMaterials] = useState<DraftMaterial[]>([])
  const [customerName, setCustomerName] = useState('')
  const [customerPhone, setCustomerPhone] = useState('')
  const [customerAddress, setCustomerAddress] = useState('')
  const [discountValue, setDiscountValue] = useState(0)

  // ── الشغل المجاني ──
  // أكو حجوزات تنشتغل مجاناً (ضمان، إعادة عمل، تعويض شكوى). قبل هذا
  // الليدر إما يسوي فاتورة بصفر بلا سبب — فمحد يعرف ليش بعد شهر —
  // أو ما يسوي فاتورة أصلاً، فالشغل ينضاع من السجل كله.
  const [isFree, setIsFree] = useState(false)
  // (ل) 11-24 دازاي: «خطأ فني من الكادر السابق» — ينسجّل بعد الحفظ ويروح للمراقب
  const [rework, setRework] = useState<ReworkState>(emptyRework)
  const reworkFix = () => completedBookings.find((b) => b.id === selectedBookingId)?.code
  const [freeReasonId, setFreeReasonId] = useState('')
  const [freeReasonNote, setFreeReasonNote] = useState('')
  const [freeReasons, setFreeReasons] = useState<FreeWorkReason[]>([])
  useEffect(() => { api.getFreeWorkReasons().then(setFreeReasons).catch(swallow) }, [])
  const selectedReason = freeReasons.find((r) => r.id === freeReasonId)
  const serviceExtrasTotal = serviceExtras.reduce((n, x) => n + (Number(x.count) || 0) * (readMoney(x.unitPrice).value || 0), 0)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [result, setResult] = useState<LeaderInvoice | null>(null)
  const [estimateResult, setEstimateResult] = useState<EstimateExecutionCostResponse | null>(null)

  useEffect(() => {
    api.getSystemPriceCatalog().then(setCatalog).catch(loadFailed)
  }, [])

  // الحجوزات المكتملة الي يقدر الليدر يسويلها فاتورة — ما تنجلب بوضع الاستفسار
  //
  // 🔴 **وبوضع الشغل الداخلي مسار ثانٍ**: `getBookings` يضيّق النطاق
  // لحجوزات الموظف نفسه لمن ما عنده صلاحية قراءة شاملة (قيد أمان
  // بالخادم) — فصاحب `invoice_internal` جان يلگى السلّة **فاضية**
  // والصلاحية شكلية. `getInternalBookings` يرجّع الحجوزات الداخلية
  // وبس، وهي ماكو بيها زبون خارجي فما تكشف بيانات أحد.
  useEffect(() => {
    if (estimateOnly) return
    // 🔴 بوضع فاتورة الخدمة: **حجوزات خدمتي بالنوع المختار وبس**.
    // (ع): «من أختار الجي بي اس تطلعلي بس حجوزات الجي بي اس، ومن
    // أختار داش كام تطلعلي بس حجوزات الداش كام». چان يجيب **كل**
    // الحجوزات المكتملة بالشركة.
    // 🔴 **ما ننادي قبل ما توصل الصلاحيات**: `permissions` تنجلب
    // بـeffect بـ`Layout`، وبأول رسم تكون **فاضية** — فـ`canGps`
    // تطلع false و`serviceKind` تنزل على «داش كام»، والنداء يطلع
    // بالنوع الغلط. ومقيس: موظف عنده `invoice_gps` وبس طلع عنده
    // **٤٠٣ بكل فتحة شاشة** على `service-paperwork?kind=DASHCAM`.
    //
    // ⚠️ و٤٠٣ من مسار محروس بحارس الصلاحيات **يسجّل مخالفة، وثلاث
    // مخالفات تقفل الحساب**. هنا ما انقفل لأن الترفيض جاي من داخل
    // المعالج بعد ما مرّر الحارس (الموظف عنده وحدة من الصلاحيتين) —
    // بس الاعتماد على هالتفصيل خطر: أي تشديد بالحارس يخلي فتح
    // الشاشة **يقفل حساب الموظف**.
    //
    // فالشرط: ما نجلب قوائم الخدمة إلا لمن تكون الصلاحية **معروفة**.
    // وأول ما تصل، `serviceKind` تنشتق صح والـeffect يعاد بنفسه.
    // ⚠️ **ما نصفّر حالة هنا**: القيمة الابتدائية فاضية أصلاً،
    // والصلاحية تمشي من «مجهولة» لـ«معروفة» وبس — فالتصفير نداء
    // بلا فائدة يطلّع رسوماً متتالية (`react-hooks/set-state-in-effect`).
    if (serviceMode && !canServiceInvoice) return
    const load = internalMode
      // (12-04 بلاغ #69) الفني ليدر حجز داخلي ما يقرا قائمة الداخلي (٤٠٣ = مخالفة) — حجوزاته هو تكفي
      ? (canListInternal ? api.getInternalBookings('COMPLETED') : api.getBookings({ status: 'COMPLETED' }))
      : serviceMode
        // القائمة صارت «فواتير وتقارير»: حجز انفوتر ويبقى بيها لحد ما
        // ينكتب تقريره — فهنا ينشال حتى ما ينفوتر مرتين.
        ? api.getServicePaperwork(serviceKind).then((list) => list.filter((b) => !b.hasInvoice))
        // (دازاي 10-26) ليدر سابق: حجوزاته القديمة الناقصة فاتورة بس
        : handoverOnly
          ? api.getHandoverBookings()
          : carryoverOnly
          ? api.getCarryoverBookings()
          : api.getBookings({ status: 'COMPLETED' })
    load.then(setCompletedBookings).catch(() => setCompletedBookings([]))
    // ⚠️ والمشاريع الموجّهة تنخفي بالوضعين: ماكو علاقة بين مشروع
    // إنشائي وفاتورة جي بي اس، وعرض ٥١ مشروعاً بالقائمة هو الي
    // خلّى الموظف يدوخ. قرار (ع): «تنخفي تماماً».
    //
    // ⚠️ **الإخفاء بالاشتقاق مو بتصفير الحالة** (`visibleProjects`
    // تحت): التصفير داخل الـeffect يطلّع رسوماً متتالية
    // (`react-hooks/set-state-in-effect`)، ويخلّي «شنو معروض» يعتمد
    // على ترتيب تنفيذ الـeffects بدل ما يعتمد على الوضع الحالي.
    if (internalMode || serviceMode) return
    api.getProjectsDirectedToMe()
      .then((r) => setMyProjects(r.projects))
      .catch(() => setMyProjects([]))
    // ⚠️ `serviceKind` بالاعتماديات: بلاها تبديل جي بي اس ↔ داش كام
    // ما يعيد الجلب، فالقائمة تبقى على النوع الأول بهدوء.
  // ⚠️ `canListInternal` قيمة مشتقّة (boolean) مو `permissions` نفسها: المصفوفة تتبدّل مرجعها بكل جلب
  }, [estimateOnly, internalMode, serviceMode, serviceKind, canServiceInvoice, carryoverOnly, handoverOnly, canListInternal])

  const allSystemNames = useMemo(
    () => Array.from(new Set(catalog.map((c) => c.systemName))).sort(),
    [catalog],
  )

  const installItemsFor = (systemName: string) =>
    catalog.filter((c) => c.systemName === systemName && c.category === 'install')
  const wiringItemsFor = (systemName: string) =>
    catalog.filter((c) => c.systemName === systemName && c.category === 'wiring')
  const programmingItemsFor = (systemName: string) =>
    catalog.filter((c) => c.systemName === systemName && c.category === 'programming')

  const toggleSystem = (name: string) => {
    setSystems((prev) => {
      if (prev.includes(name)) {
        setItems((its) => its.filter((it) => it.systemName !== name))
        return prev.filter((s) => s !== name)
      }
      if (prev.length >= 3) return prev
      return [...prev, name]
    })
  }

  const addItem = (systemName: string) => {
    setItems((prev) => [
      ...prev,
      {
        key: `${Date.now()}-${Math.random()}`,
        systemName,
        itemName: '',
        count: 1,
        heightMeters: 4,
        wiringItemName: '',
        wiringHeightMeters: 0,
        cableLengthMeters: 0,
        programmingItem: '',
        notes: '',
      },
    ])
  }

  const updateItem = (key: string, patch: Partial<DraftItem>) => {
    setItems((prev) => prev.map((it) => (it.key === key ? { ...it, ...patch } : it)))
  }

  const removeItem = (key: string) => setItems((prev) => prev.filter((it) => it.key !== key))

  const addMaterial = () => {
    setMaterials((prev) => [
      ...prev,
      { key: `${Date.now()}-${Math.random()}`, materialCode: '', quantity: 1 },
    ])
  }

  const updateMaterial = (key: string, patch: Partial<DraftMaterial>) => {
    setMaterials((prev) => prev.map((m) => (m.key === key ? { ...m, ...patch } : m)))
  }

  const removeMaterial = (key: string) => setMaterials((prev) => prev.filter((m) => m.key !== key))

  // ═══ الملخّص المباشر ═══
  //
  // «ملخص الكلفة التقريبية» بالتصميم — يتحدّث وأنت تعبّي.
  //
  // 🔴 القرار المهم: نجيبه **من السيرفر** مو نحسبه بالمتصفح.
  //
  // الحساب بالمتصفح أسرع، بس يخلق **رقمين مختلفين بنفس الشاشة**:
  // واحد بالملخّص وواحد بالنتيجة النهائية. والليدر ينطي الزبون
  // الرقم الي شافه أول — وإذا فرق، الشركة تخسر أو الزبون ينزعج.
  // المعادلة بالسيرفر بيها حدود دنيا لكل منظومة وأوزان ارتفاع
  // ومضاعفات تسليك، ونسخها بالواجهة يعني نسختين تفترقن أول تعديل.
  //
  // ⚠️ وننادي بعد **٦٠٠ مللي من آخر تعديل** مو بكل ضغطة زر: بلا
  // هالتأخير، كتابة «١٥» بخانة الطول تدز نداءين، والليدر الي يعبّي
  // عشر خانات يدز عشرين نداء على انترنت موبايل.
  const [livePreview, setLivePreview] = useState<EstimateExecutionCostResponse | null>(null)
  const [previewing, setPreviewing] = useState(false)
  // ⚠️ لمن السيرفر يرفض الحساب (٤٠٣)، **نوقف الطلب التلقائي نهائياً**
  // ونعرض السبب. اقرا التعليق تحت — هذا إصلاح خلل حظر حسابات.
  const [previewDenied, setPreviewDenied] = useState(false)

  useEffect(() => {
    // ═══ ⚠️ إصلاح: الطلب التلقائي چان يحظر حساب الليدر ═══
    //
    // «عندي موظف اني مسوي ليدر، من يريد يسوي فاتورة ينحضر».
    //
    // السلسلة الي چانت تصير:
    //   ١. الليدر بلا صلاحية `execution_cost` يفتح الصفحة (الزر بشاشة
    //      «مهامي» مشروط بـisLeader بس).
    //   ٢. هذا المؤقّت يدزّ **POST** كل ٦٠٠ms سكون وهو يكتب.
    //   ٣. السيرفر يرد ٤٠٣، والفشل **ينبلع بصمت** فهو ما يشوف شي.
    //   ٤. كل ٤٠٣ على طلب كاتب ينعدّ **مخالفة وصول**.
    //   ٥. خمس مخالفات بعشر دقائق ← **حسابه ينحظر** وجلساته تنقتل.
    //
    // انصلح الجذر بالسيرفر (الحارس صار واعياً للّيدر)، بس نحطّ حاجزاً
    // ثانياً هنا: أول رفض يوقف التكرار. طلب واحد فاشل ما يضرّ؛ الي
    // يحظر هو **التكرار**.
    if (previewDenied) return
    // ⚠️ كلشي جوّا المؤقّت — حتى التصفير. تعديل الحالة **مباشرة** بجسم
    // الـeffect يولّد رندر متسلسل (وهذا الي يمنعه react-hooks).
    const t = setTimeout(() => {
      if (items.length === 0) { setLivePreview(null); setPreviewing(false); return }
      setPreviewing(true)
      const clean = items.map(({ key, ...rest }) => { void key; return rest })
      api.estimateLeaderInvoiceCost(clean, bookingId)
        .then((r) => { setLivePreview(r); setPreviewing(false) })
        .catch((e: unknown) => {
          setLivePreview(null)
          setPreviewing(false)
          // ⚠️ الرفض بسبب الصلاحية **ينعرض ويوقف التكرار**. باقي
          // الأخطاء (تعديل ناقص، انقطاع لحظي) تبقى صامتة مثل ما چانت:
          // هذا ملخّص مساعد، ورسالة على كل تعديل ناقص تزعج بلا فايدة.
          const msg = e instanceof Error ? e.message : ''
          if (/صلاحي|permission|forbidden|مخوّل|مخول/i.test(msg)) setPreviewDenied(true)
        })
    }, 600)
    return () => clearTimeout(t)
  }, [items, previewDenied, bookingId])

  // ═══ خانة «الأجهزة» بالملخّص ═══
  //
  // بالتصميم أربع خانات، وأول وحدة «الأجهزة». وهاي **مو** من محرك
  // التنفيذ — محرك التنفيذ يحسب الشغل (تركيب/تسليك/برمجة) مو ثمن
  // الجهاز نفسه. ثمن الأجهزة يجي من بنود المواد.
  //
  // ولأنه وضع الاستفسار ما بيه مواد أصلاً، الخانة تظل تحچي الصدق:
  // تنعرض «غير مشمولة» بدل رقم مخترع. رقم مخترع هنا يعني الليدر
  // ينطي الزبون سعر يشمل أجهزة ما انحسبت.
  const materialsTotal = materials.reduce(
    (n, m) => n + (Number(m.unitPrice) || 0) * (Number(m.quantity) || 0),
    0,
  )

  // ═══ تجميع الملخّص ═══
  //
  // 🔴 `?? []` مو زيادة احتياط — هاي **كانت تكسر الشاشة**:
  // Go يحوّل الـslice الفارغة لـ`null` مو `[]` بالـJSON. فأول ما
  // تضيف بند وما تختار عنصر تركيب بعد، السيرفر يرجّع
  // `breakdown: null`، و`null.reduce(...)` يرمي خطأ **بالرندر** —
  // يعني ما تطلع رسالة خطأ صغيرة، تطلع «صار خطأ غير متوقع» وتضيع
  // الشاشة كلها والبنود الي عبّاها الليدر.
  //
  // (نفس السبب موجود بالكود القديم بـ`systemMinimums?.length` — نفس
  // الفخ انلدغ بيه مرة قبل.)
  const breakdown = livePreview?.breakdown ?? []
  const summary = livePreview && {
    devicesTotal: materialsTotal,
    install: breakdown.reduce((n, b) => n + b.installTotal, 0),
    wiring: breakdown.reduce((n, b) => n + b.wiringTotal, 0),
    programming: breakdown.reduce((n, b) => n + b.programmingTotal, 0),
    total: (livePreview.executionCost || 0) + materialsTotal,
    devices: livePreview.totalDeviceCount || 0,
  }

  // ═══ حفظ كمسودة ═══
  //
  // بالتصميم زر «حفظ كمسودة». وما ينحفظ بالسيرفر عن قصد: الاستفسار
  // أصلاً ما ينحفظ (هذا تعريفه)، والفاتورة الناقصة إذا انحفظت
  // بالسيرفر تطلع بقوائم المحاسب كفاتورة حقيقية ناقصة.
  //
  // فالمسودة تظل بجهاز الليدر: يعبّي نص الحساب، يطلع لحجز، ويرجع
  // يكمّل بلا ما يعيد كلشي من الصفر.
  // (11-15) المسودة لكل ليدر ولكل حجز — چانت مفتاح واحد، فمسودة حجز (أو ليدر ثاني على نفس الجهاز) ترجع بحجز ثاني.
  const DRAFT_KEY = `leaderInvoiceDraft:${employee?.id ?? 'x'}:${bookingId ?? 'inquiry'}`
  const readDraft = () => { try { return localStorage.getItem(DRAFT_KEY) } catch { return null } }
  const [draftSaved, setDraftSaved] = useState(false)
  const saveDraft = () => {
    try {
      localStorage.setItem(DRAFT_KEY, JSON.stringify({ mode, systems, items, materials }))
      setDraftSaved(true)
      setTimeout(() => setDraftSaved(false), 2500)
    } catch { /* مساحة التخزين ممتلئة — المسودة ميزة مساعدة، ما توقف الشغل */ }
  }
  const [hasDraft, setHasDraft] = useState(() => !!readDraft())
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => { try { setHasDraft(!!localStorage.getItem(DRAFT_KEY)) } catch { setHasDraft(false) } }, [DRAFT_KEY])
  const restoreDraft = () => {
    try {
      const raw = readDraft()
      if (!raw) return
      const d = JSON.parse(raw)
      if (d.mode) setMode(d.mode)
      if (Array.isArray(d.systems)) setSystems(d.systems)
      if (Array.isArray(d.items)) setItems(d.items)
      if (Array.isArray(d.materials)) setMaterials(d.materials)
      setHasDraft(false)
    } catch { setHasDraft(false) }
  }

  // نص المشاركة — نفس النص بالنتيجة، حتى الزبون يوصله رقم واحد
  const shareText = (total: number, deviceCount: number) => [
    'الكلفة التقريبية — شركة الأماني',
    `المبلغ: ${total.toLocaleString()} د.ع`,
    `عدد الأجهزة: ${deviceCount}`,
    '',
    'ⓘ هذا تقدير تقريبي وليس فاتورة نهائية.',
  ].join('\n')

  const shareResult = async (txt: string) => {
    try {
      if (navigator.share) await navigator.share({ text: txt })
      else { await navigator.clipboard.writeText(txt); notify('نُسخ النص — يمكنك لصقه في الواتساب', 'success') }
    } catch { /* الموظف ألغى المشاركة — مو خطأ */ }
  }

  const handleSave = async () => {
    setError(null)
    // ⚠️ فاتورة الخدمة تتجاوز إلزامي المنظومات والبنود — وهذا **كل
    // الفرق**. إلزامي فاتورة الليدر يبقى مثل ما هو تحت.
    // ⚠️ قبل كل الفروع: الحجز الداخلي **إجباري** هنا — وهو الي يعزل
    // الصلاحية. والخادم يفحصه بعد (يرفض أي حجز مو داخلي)، فالفحص
    // هنا حتى الموظف يشوف السبب بلا رحلة للخادم.
    if (internalMode) {
      if (!bookingId) {
        setError('اختر الحجز الداخلي أول — فاتورة الشغل داخل الشركة لازم تكون مربوطة بحجز')
        return
      }
      const work = internalWork.trim()
      if (work.length < MANUAL_WORK_MIN) {
        setError(`اكتب ما أُنجز بالتفصيل (${MANUAL_WORK_MIN} حرف على الأقل)`)
        return
      }
      const price = Number(internalPrice)
      if (!Number.isFinite(price) || price <= 0) {
        setError('اكتب مبلغ الفاتورة')
        return
      }
      setSaving(true)
      try {
        if (reworkProblem(rework)) { setError(reworkProblem(rework)); return }
        const invoice = await api.createInternalInvoice({
          bookingId, work, price, note: internalNote.trim() || undefined,
        })
        setResult(invoice)
        void fileRework(rework, reworkFix())
      } catch (e) {
        setError(e instanceof Error ? e.message : 'تعذر حفظ الفاتورة')
      } finally {
        setSaving(false)
      }
      return
    }
    if (serviceMode) {
      // ⚠️ التوسيع بالحفظ هم مو بالخروج من الخانة وبس: لو ضغط
      // «حفظ» بلا ما يطلع من الخانة (أو بجهاز ما يطلّق blur)،
      // «١.٥» تنحفظ **دينار ونص** — مقيس فعلاً بالفحص. والحفظ هو
      // آخر باب، فالحراسة تكون عنده.
      const price = servicePrice.trim() === '' && isFree ? 0 : readMoney(servicePrice).value
      // مجانية: السعر ممكن يبقى صفر — بس السبب إجباري (دازاي 10-31)
      if (!Number.isFinite(price) || price < 0 || (price === 0 && !isFree)) {
        setError('اكتب سعر الفاتورة')
        return
      }
      if (isFree && !freeReasonId) { setError('اختار سبب المجانية'); return }
      const extras = serviceExtras
        .filter((x) => x.name.trim())
        .map((x) => ({ name: x.name.trim(), count: Number(x.count) || 0, unitPrice: readMoney(x.unitPrice).value }))
      if (extras.some((x) => x.count <= 0 || !Number.isFinite(x.unitPrice) || x.unitPrice < 0)) {
        setError('كمل كمية وسعر كل إضافة')
        return
      }
      setSaving(true)
      try {
        if (reworkProblem(rework)) { setError(reworkProblem(rework)); return }
        const invoice = await api.createServiceInvoice({
          kind: serviceKind,
          price,
          bookingId,
          customerName: customerName || undefined,
          customerPhone: customerPhone || undefined,
          customerAddress: customerAddress || undefined,
          note: serviceNote.trim() || undefined,
          extras,
          isFree,
          freeReasonId: isFree ? freeReasonId : undefined,
          freeReasonNote: isFree && freeReasonNote.trim() ? freeReasonNote.trim() : undefined,
        })
        setResult(invoice)
        void fileRework(rework, reworkFix())
      } catch (e) {
        setError(e instanceof Error ? e.message : 'تعذر حفظ الفاتورة')
      } finally {
        setSaving(false)
      }
      return
    }
    // ⚠️ نفس مبدأ فاتورة الخدمة: مسار منفصل يتجاوز إلزامي المنظومات
    // والبنود — وإلزامي فاتورة الليدر العادية يبقى مثل ما هو تحت.
    if (manualMode) {
      const work = manualWork.trim()
      if (work.length < MANUAL_WORK_MIN) {
        setError(`اكتب ما أنجزته للزبون بالتفصيل (${MANUAL_WORK_MIN} حرف على الأقل)`)
        return
      }
      // (دازاي 11-05) المجانية تقبل صفر (أو فراغ)، بس سببها إجباري — نفس فاتورة الخدمة
      const price = manualPrice.trim() === '' && isFree ? 0 : readMoney(manualPrice).value
      if (!Number.isFinite(price) || price < 0 || (price === 0 && !isFree)) {
        setError('اكتب سعر الفاتورة')
        return
      }
      if (isFree && !freeReasonId) { setError('اختار سبب المجانية'); return }
      setSaving(true)
      try {
        if (reworkProblem(rework)) { setError(reworkProblem(rework)); return }
        const invoice = await api.createManualInvoice({
          work,
          price,
          bookingId,
          customerName: customerName || undefined,
          customerPhone: customerPhone || undefined,
          customerAddress: customerAddress || undefined,
          systems: systems.length > 0 ? systems : undefined,
          serviceId: manualServiceId || undefined,
          note: manualNote.trim() || undefined,
          isFree,
          freeReasonId: isFree ? freeReasonId : undefined,
          freeReasonNote: isFree && freeReasonNote.trim() ? freeReasonNote.trim() : undefined,
        })
        setResult(invoice)
        void fileRework(rework, reworkFix())
      } catch (e) {
        setError(e instanceof Error ? e.message : 'تعذر حفظ الفاتورة')
      } finally {
        setSaving(false)
      }
      return
    }
    if (systems.length === 0) {
      setError('اختر منظومة واحدة على الأقل')
      return
    }
    if (items.length === 0) {
      setError('أضف بند تنفيذ واحد على الأقل')
      return
    }
    if (isFree && !freeReasonId) {
      setError('اختار سبب المجانية')
      return
    }
    setSaving(true)
    try {
      const cleanItems = items.map(({ key, ...rest }) => { void key; return rest })
      if (estimateOnly) {
        const est = await api.estimateLeaderInvoiceCost(cleanItems, bookingId)
        setEstimateResult(est)
        return
      }
      const payload = {
        bookingId,
        customerName: customerName || undefined,
        customerPhone: customerPhone || undefined,
        customerAddress: customerAddress || undefined,
        systems,
        items: cleanItems,
        materials: materials
          .filter((m) => m.quantity > 0 && (m.materialCode || m.name))
          .map(({ key, ...rest }) => { void key; return rest }),
        discountValue,
        isFree,
        freeReasonId: isFree ? freeReasonId : undefined,
        freeReasonNote: isFree ? freeReasonNote.trim() : undefined,
      }
      if (reworkProblem(rework)) { setError(reworkProblem(rework)); return }
      const invoice = await api.createLeaderInvoice(payload)
      setResult(invoice)
      void fileRework(rework, reworkFix())
    } catch (e) {
      setError(e instanceof Error ? e.message : (estimateOnly ? 'تعذر حساب الكلفة' : 'تعذر حفظ الفاتورة'))
    } finally {
      setSaving(false)
    }
  }

  // ⚠️ النتيجة كانت **تستبدل الشاشة كلها**: الليدر يضغط «احسب»
  // فيختفي كلشي عبّاه ويطلع رقم لحاله. وإذا أراد يعدّل بند واحد لازم
  // يرجع ويشوف شنو كان مكتوب — أو يعيد الإدخال من الصفر.
  //
  // هسه النتيجة تطلع **فوگ الصفحة** والبيانات تبقى تحتها، فيگدر
  // يعدّل ويعيد الحساب بلا ما يضيع شي.
  if (estimateResult) {
    return (
      <div className="mx-auto max-w-3xl">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-2xl font-bold text-brand-900">الكلفة التقريبية</h2>
          <button
            onClick={() => setEstimateResult(null)}
            className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-xs font-bold text-slate-600 transition hover:bg-slate-50"
          >
            ← رجوع وتعديل البنود
          </button>
        </div>
        <div className="mt-4 rounded-xl border border-white bg-white p-6 text-center shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <p className="text-sm text-slate-400">تكلفة التنفيذ التقريبية</p>
          <p className="mt-1 text-3xl font-bold text-brand-800">{estimateResult.executionCost.toLocaleString()} د.ع</p>
          <p className="mt-2 text-xs text-slate-400">إجمالي عدد الأجهزة: {estimateResult.totalDeviceCount}</p>
          <p className="mt-3 text-xs text-amber-600">هذا رقم تقريبي للاستفسار فقط — لا يُحفظ ولا يرتبط بأي حجز.</p>

          {/* ═══ مشاركة مع الزبون ═══
              الليدر يطلعله الرقم وهو واقف عند الزبون، والزبون يريد
              يشوفه أو ياخذه وياه. قبل، لازم يصوّر الشاشة بتلفونه
              ويدزها — أو يقرا الرقم بصوته والزبون يكتبه ويغلط.

              ⚠️ نستخدم مشاركة النظام إذا متوفرة (تلفون)، وإلا ننسخ
              للحافظة (كمبيوتر) — بدل ما نعتمد على وحدة وتفشل بالثانية. */}
          <button
            onClick={() => shareResult(shareText(estimateResult.executionCost, estimateResult.totalDeviceCount))}
            className="mt-4 w-full rounded-xl bg-emerald-700 px-4 py-3 text-sm font-bold text-white shadow-md transition hover:bg-emerald-800"
          >
            📤 مشاركة النتيجة مع الزبون
          </button>
        </div>

        {/* تفصيل الحساب — للمالك ومدير النظام فقط */}
        {canSeeBreakdown && estimateResult.breakdown?.length > 0 && (
          <div className="mt-4 rounded-xl border border-white bg-white p-5 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <h3 className="mb-3 font-bold text-brand-800">كيف حُسب الرقم؟</h3>
            <div className="space-y-3">
              {estimateResult.breakdown.map((b, i) => (
                <div key={i} className="rounded-xl border border-slate-100 bg-slate-50/60 p-4 text-sm">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="font-bold text-brand-900">{b.itemName}</span>
                    <span className="font-bold text-brand-700">{b.lineTotal.toLocaleString()} د.ع</span>
                  </div>
                  <div className="mt-2 space-y-1 text-xs text-slate-600">
                    <div>
                      <span className="text-slate-400">التركيب: </span>
                      {b.unitInstallPrice.toLocaleString()} × {b.count} قطعة
                      {b.heightMultiplier !== 1 && <> × {b.heightMultiplier} (ارتفاع {b.heightMeters}م)</>}
                      {' = '}<span className="font-bold">{b.installTotal.toLocaleString()}</span>
                      {b.wiringItemName && (
                        <span className="text-amber-600"> — تصفّرت لأنه البند بي تسليك (شرط الاكسل)</span>
                      )}
                    </div>
                    {b.wiringTotal > 0 && (
                      <div>
                        <span className="text-slate-400">التسليك ({b.wiringItemName}): </span>
                        نأخذ الأكبر لكل جهاز ثم × العدد ({b.count}) — حسب العدد الكلي{' '}
                        {b.wiringByDeviceCount.toLocaleString()} (بدون مضاعف نوع الكيبل) / حسب الطول{' '}
                        {b.wiringByCableLength.toLocaleString()}
                        {b.cableLengthMeters > 0 && (
                          <> ({b.wiringPricePerMeter.toLocaleString()}/م × {b.cableLengthMeters}م × {b.wiringMultiplier}
                          {b.wiringHeightWeight > 1 && <> × {b.wiringHeightWeight} (ارتفاع {b.wiringHeightMeters}م)</>}
                          {' '}× {b.count})</>
                        )}
                        {' → '}<span className="font-bold">{b.wiringTotal.toLocaleString()}</span>
                        <span className="text-slate-400"> (حسب {b.wiringBasis})</span>
                      </div>
                    )}
                    {b.programmingTotal > 0 && (
                      <div>
                        <span className="text-slate-400">البرمجة ({b.programmingItem}): </span>
                        <span className="font-bold">{b.programmingTotal.toLocaleString()}</span>
                        <span className="text-slate-400"> — سعر ثابت ما يتضاعف بالعدد</span>
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>
            {/* الحدود الدنيا — الشيت يطبّقها لكل منظومة على حدة قبل الجمع */}
            {estimateResult.systemMinimums?.length > 0 && (
              <div className="mt-4 rounded-xl border border-brand-100 bg-brand-50/50 p-4">
                <h4 className="mb-2 text-sm font-bold text-brand-800">الحدود الدنيا (لكل منظومة)</h4>
                <div className="space-y-2 text-xs">
                  {estimateResult.systemMinimums.map((m) => (
                    <div key={m.systemName} className="rounded-lg bg-white p-3">
                      <div className="font-bold text-brand-900">{m.systemName}</div>
                      <div className="mt-1 text-slate-600">
                        التركيب والتسليك: محسوب {m.installWiringCalculated.toLocaleString()} · الحد الأدنى{' '}
                        {m.deviceCount} جهاز × {m.installMinimumPerDevice.toLocaleString()} ={' '}
                        {m.installMinimumTotal.toLocaleString()} →{' '}
                        <span className="font-bold">{m.installApplied.toLocaleString()}</span>
                        {m.installFloorUsed && <span className="text-amber-600"> (انطبق الحد الأدنى)</span>}
                      </div>
                      {(m.programmingCount > 0 || m.programmingCalculated > 0) && (
                        <div className="mt-1 text-slate-600">
                          البرمجة: محسوب {m.programmingCalculated.toLocaleString()} · الحد الأدنى لـ
                          {m.programmingCount} خدمة = {m.programmingMinimum.toLocaleString()} →{' '}
                          <span className="font-bold">{m.programmingApplied.toLocaleString()}</span>
                          {m.programmingFloorUsed && <span className="text-amber-600"> (انطبق الحد الأدنى)</span>}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
                <p className="mt-2 text-[11px] text-slate-500">
                  الحد الأدنى للتركيب: ١-٤ أجهزة ١٤٠٠٠/جهاز · ٥-٨ ١٢٥٠٠ · ٩-١٦ ١١٥٠٠ · ١٧ فأكثر ١٠٠٠٠.
                  الحد الأدنى للبرمجة: خدمة ١٣٥٠٠ · خدمتين ٢٤٥٠٠ · ٣ خدمات ٣٢٥٠٠ · ٤ فأكثر ٣٥٠٠٠.
                </p>
              </div>
            )}
            <p className="mt-3 text-xs text-slate-400">
              المجموع النهائي يتقرّب لأعلى لأقرب ١٠٠٠ دينار.
            </p>
          </div>
        )}
        <button
          onClick={() => { setEstimateResult(null) }}
          className="mt-4 w-full rounded-lg bg-slate-100 px-4 py-2 text-sm font-bold text-slate-700 hover:bg-slate-200"
        >
          حساب استفسار ثاني
        </button>
      </div>
    )
  }

  if (result) {
    return (
      <div className="mx-auto max-w-2xl">
        <h2 className="text-2xl font-bold text-brand-900">تم إنشاء الفاتورة</h2>
        <div className="mt-4 rounded-xl border border-white bg-white p-6 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <p className="text-sm text-slate-500">كود المحاسبة</p>
          <p className="font-mono text-lg font-bold text-brand-800">{result.accountingCode}</p>
          {/* الليدر يشوف بعينه إن مجانيته انحفظت — قبل هيچ كان يأشّر
              المربّع ويطلعله صافي صفر بلا أي تأكيد إنها انسجّلت مجانية. */}
          <FreeWorkBadge isFree={result.isFree} reason={result.freeReasonLabel} note={result.freeReasonNote} className="mt-2" />
          <div className="mt-4 grid grid-cols-2 gap-3 text-sm">
            <div>
              <span className="text-slate-400">تكاليف التنفيذ: </span>
              {result.executionCost.toLocaleString()}
            </div>
            <div>
              <span className="text-slate-400">مجموع المواد: </span>
              {result.materialsTotal.toLocaleString()}
            </div>
            <div>
              <span className="text-slate-400">الخصم: </span>
              {result.discountValue.toLocaleString()}
            </div>
            <div className="font-bold text-brand-800">
              <span className="text-slate-400">المجموع الصافي: </span>
              {result.netTotal.toLocaleString()}
            </div>
          </div>
        </div>
        <button
          onClick={() => navigate('/leader-invoices')}
          className="mt-4 rounded-lg bg-gradient-to-l from-brand-500 to-brand-800 px-4 py-2 text-sm font-medium text-white shadow-md"
        >
          عرض كل الفواتير
        </button>
      </div>
    )
  }

  if (decorBooking) {
    return <DecorInvoiceForm booking={decorBooking} onBack={() => setSelectedBookingId('')} onDone={() => navigate('/leader-invoices')} />
  }

  return (
    // ترتيب (ع) 10-08: تملي شاشة الحاسبة، ومبسّطة بالموبايل.
    <div className="mx-auto w-full max-w-7xl" dir="rtl">
      <BackLink to="/leader-invoices" className="mb-2" />
      <div className="flex items-center gap-3">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-sky-50 text-lg sm:h-11 sm:w-11 sm:text-xl">🧮</span>
        <div className="min-w-0">
          <h2 className="text-xl font-black text-[#0f2040] sm:text-2xl">{handoverOnly ? '🧾 فواتير حجوزاتي المرحّلة' : 'حساب الكلفة'}</h2>
          <p className="text-[11px] text-slate-500 sm:text-xs">نفس محرك الحساب — تختار إذا استفسار لو مربوط بحجز</p>
        </div>
      </div>

      {/* ═══ سؤال واحد: شنو تريد تسوي؟ ═══
          الاختيار من فوگ قبل أي شي، لأنه يغيّر شنو ينحفظ. لو انحط
          بالآخر، الليدر يعبّي كلشي وبعدين يكتشف إنه بالوضع الغلط.

          🔴 **چانن خمس خيارات موزّعة**: بطاقتان هنا وثلاث مربّعات
          متفرقة تحت (كلفة يدوية · فاتورة خدمة · داخل الشركة). وهنّ
          **متعارضات أصلاً بالكود** (اختيار وحدة يطفّي الثانية) —
          يعني سؤال واحد معروض كخمسة، والموظف لازم يفهم العلاقة
          بينهن بنفسه. (ع): «ماريد الموظف يدوخ بيها».
          هسه كلهن بصف واحد بنفس شكل البطاقات ولونها — ما انبنى
          تصميم جديد، بس انجمع السؤال.

          ⚠️ والموظف العادي يشوف **بطاقتين وبس**: الزائدة تطلع
          لصاحب صلاحيتها حصراً. */}
      <div className="mt-4 grid grid-cols-2 gap-2 sm:flex sm:flex-wrap">
        {([
          { k: 'estimate', icon: '💬', title: 'استفسار زبون', desc: 'رقم تقريبي فقط — لا يُحفظ ولا يُربط بحجز', show: true },
          { k: 'booking',  icon: '🔖', title: 'فاتورة لحجز',  desc: 'الحساب من جدول الكلفة، وتترحّل للمحاسب', show: canBookingInvoice || amSelectedLeader },
          { k: 'service',  icon: '🛰️', title: 'فاتورة خدمة', desc: 'جي بي اس أو داش كام — السعر تحطّه أنت', show: canServiceInvoice },
          { k: 'manual',   icon: '✍️', title: 'كلفة يدوية',   desc: 'عمل ليس له بند في جدول الكلفة', show: canManualInvoice },
          { k: 'internal', icon: '🏢', title: 'شغل داخل الشركة', desc: 'لا يوجد زبون — المبلغ تقديري', show: canInternalInvoice || (amSelectedLeader && !!internalBooking) },
        ] as const).filter((o) => o.show).map((o) => (
          <button
            key={o.k}
            onClick={() => pickWorkKind(o.k)}
            className={`rounded-2xl border-2 p-3 text-right transition sm:min-w-[220px] sm:flex-1 ${
              workKind === o.k
                ? 'border-[#2c5aad] bg-sky-50 shadow-md'
                : 'border-slate-200 bg-white hover:border-slate-300'
            }`}
          >
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <p className={`text-sm font-extrabold ${workKind === o.k ? 'text-[#0f2040]' : 'text-slate-700'}`}>
                  {o.icon} {o.title}
                </p>
                <p className="mt-0.5 hidden text-[11px] leading-relaxed text-slate-500 sm:block">{o.desc}</p>
              </div>
              <span className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border-2 ${
                workKind === o.k ? 'border-[#2c5aad] bg-[#2c5aad]' : 'border-slate-300'
              }`}>
                {workKind === o.k && <span className="text-[10px] font-black text-white">✓</span>}
              </span>
            </div>
          </button>
        ))}
      </div>


      {/* ═══ فاتورة بكلفة يدوية ═══
          للشغل الي ماكو إله بند بجدول الكلفة. تظهر بس لصاحب صلاحية
          `invoice_manual`. ⚠️ ما تلمس فاتورة الليدر العادية: مسار
          ثاني بالسيرفر، وإلزامي المنظومات والبنود يبقى عليها. */}
      {/* ⚠️ المربّع انشال — الاختيار صار من بطاقات «شنو تريد تسوي»
          فوگ. والكتلة تنعرض بس لمّا يكون هذا الوضع مختاراً، فماكو
          مربّع فاضي يزحم الشاشة. التنسيق نفسه ما انتغيّر. */}
      {manualMode && (
        <div className="mt-3 rounded-2xl border border-amber-200 bg-amber-50/60 p-3">
          <p className="text-sm font-bold text-amber-900">✍️ كلفة يدوية — اكتب ما أنجزته وحدّد السعر</p>
          {manualMode && (
            <div className="mt-3 grid grid-cols-1 gap-3">
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-600">
                  ماذا أنجزت للزبون؟ * <span className="text-slate-400">({manualWork.trim().length}/{MANUAL_WORK_MIN} حرف على الأقل)</span>
                </label>
                <textarea value={manualWork} onChange={(e) => setManualWork(e.target.value)} rows={3}
                  placeholder="مثال: تبديل مغذي كاميرات وتمديد ٣٠ متر كيبل داخل السقف الثانوي وترتيب الكابينة"
                  className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-amber-500" />
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-xs font-medium text-slate-600">السعر (د.ع) {isFree ? '— مجانية: اكتب الكلفة لو تعرفها، أو خليه فارغ' : '*'}</label>
                  {/* 🔴 چان `replace(/[^\d]/g,'')` — يمحي أي فاصلة،
                      فـ«١.٥» تصير «١٥» و«١٧٠٠٠.٥» تصير «١٧٠٠٠٥».
                      يعني الكسور ما تنكتب أصلاً، و«١.٥ = ألف ونص» ما
                      إلها أي معنى بهاي الخانة. */}
                  <input value={manualPrice}
                    onChange={(e) => setManualPrice(e.target.value.replace(/[^\d.]/g, ''))}
                    onBlur={(e) => {
                      const m = readMoney(e.target.value)
                      if (m.converted) setManualPrice(String(m.value))
                    }}
                    dir="ltr" inputMode="decimal" placeholder="0"
                    className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-amber-500" />
                  {/* «١.٥ ← ١٬٥٠٠» — التبديل بالفلوس ما يصير بالخفية */}
                  {Number(manualPrice) > 0 && (
                    <p className="mt-1 text-[11px] font-bold text-amber-800">
                      المبلغ: {Number(manualPrice).toLocaleString('en-US', { maximumFractionDigits: 2 })} د.ع
                    </p>
                  )}
                </div>
                <div>
                  {/* ═══ الخدمة — هي الي تخلي النظام يتعلّم ═══
                      «النظام يدرس ويحلل هاي الأرقام حتى يطلع سعر
                      أفيرج حسب معدل الأخذ من الزبائن السابقين».
                      ⚠️ اختيارية بقصد: أكو شغل فعلاً ماكو إله خدمة
                      مسجّلة، ولو أجبرناها يختار الليدر أي خدمة حتى
                      يخلص — فتتلوّث كل العيّنات. */}
                  <label className="mb-1 block text-xs font-medium text-slate-600">
                    الخدمة (اختيارية) <span className="text-slate-400">— حتى النظام يتعلّم سعرها</span>
                  </label>
                  <select value={manualServiceId} onChange={(e) => setManualServiceId(e.target.value)}
                    className="w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm outline-none focus:border-amber-500">
                    <option value="">— ما أحددها</option>
                    {services.map((sv) => <option key={sv.id} value={sv.id}>{sv.name}</option>)}
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-slate-600">ملاحظة (اختيارية)</label>
                  <input value={manualNote} onChange={(e) => setManualNote(e.target.value)}
                    placeholder="سبب هذا السعر"
                    className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-amber-500" />
                </div>
              </div>
              <p className="text-[11px] leading-relaxed text-amber-900">
                ⓘ هذا الوضع للعمل الذي <b>ليس له بند في جدول الكلفة</b>. الوصف الذي
                تكتبه هو <b>المرجع الوحيد</b> الذي يدقّق به المحاسب — وتُوسَم الفاتورة
                بـ«كلفة يدوية» وتصل إلى صندوق المراقب مع وصفها.
                والمنظومات التي تختارها أعلاه (إن اخترت) تُحفظ <b>للتصنيف فقط</b>، ولا تدخل في أي حساب.
              </p>
            </div>
          )}
        </div>
      )}

      {/* ═══ فاتورة خدمة بسعر يدوي — جي بي اس / داش كام ═══
          تظهر بس لصاحب الصلاحية. ⚠️ ما تلمس فاتورة الليدر: هي مسار
          ثاني بالسيرفر، وإلزامي المنظومات والبنود يبقى عليها. */}
      {serviceMode && (
        <div className="mt-3 rounded-2xl border border-sky-200 bg-sky-50/60 p-3">
          <p className="text-sm font-bold text-sky-900">🛰️ فاتورة خدمة — جي بي اس أو داش كام</p>
          {serviceMode && (
            <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-600">نوع الخدمة</label>
                <select value={serviceKind} onChange={(e) => setServiceKind(e.target.value as 'GPS' | 'DASHCAM')}
                  className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-sky-500">
                  {canGps && <option value="GPS">فاتورة الجي بي اس</option>}
                  {canDashcam && <option value="DASHCAM">فاتورة الداش كام</option>}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-600">السعر (د.ع) *</label>
                {/* 🔴 چان `replace(/[^\d]/g,'')` يمحي أي فاصلة، فـ«١.٥»
                    تصير «١٥». و«١.٥ هيه نفسها ألف ونص» بكلامه. */}
                <input value={servicePrice}
                  onChange={(e) => setServicePrice(e.target.value.replace(/[^\d.]/g, ''))}
                  onBlur={(e) => {
                    const m = readMoney(e.target.value)
                    if (m.converted) setServicePrice(String(m.value))
                  }}
                  dir="ltr" inputMode="decimal" placeholder="0"
                  className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-sky-500" />
                {Number(servicePrice) > 0 && (
                  <p className="mt-1 text-[11px] font-bold text-sky-800">
                    المبلغ: {Number(servicePrice).toLocaleString('en-US', { maximumFractionDigits: 2 })} د.ع
                  </p>
                )}
              </div>
              <div>
                <label className="mb-1 block text-xs font-medium text-slate-600">ملاحظة (اختيارية)</label>
                <input value={serviceNote} onChange={(e) => setServiceNote(e.target.value)}
                  placeholder="ما الذي رُكّب بالتحديد"
                  className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-sky-500" />
              </div>
              {/* بلاغ #34 (مؤمل 11-12): وقت الشغل انتقل لتقرير الخدمة (يتعبّى من الحجز) — ما يطلع هنا */}
              <div className="sm:col-span-3">
                <div className="mb-1 flex items-center justify-between">
                  <label className="text-xs font-bold text-slate-600">➕ الإضافات (مثلاً كيبل إضافي)</label>
                  <button type="button" onClick={() => setServiceExtras((xs) => [...xs, { name: '', count: '1', unitPrice: '' }])}
                    className="rounded-lg bg-sky-600 px-3 py-1 text-xs font-bold text-white">+ إضافة</button>
                </div>
                {serviceExtras.map((x, i) => (
                  <div key={i} className="mb-2 grid grid-cols-12 gap-2">
                    <input value={x.name} onChange={(e) => setServiceExtras((xs) => xs.map((y, j) => j === i ? { ...y, name: e.target.value } : y))}
                      placeholder="ما الإضافة" className="col-span-5 rounded-lg border border-slate-300 px-2 py-1.5 text-sm" />
                    <input value={x.count} onChange={(e) => setServiceExtras((xs) => xs.map((y, j) => j === i ? { ...y, count: e.target.value.replace(/[^\d]/g, '') } : y))}
                      dir="ltr" inputMode="numeric" placeholder="الكمية" className="col-span-2 rounded-lg border border-slate-300 px-2 py-1.5 text-sm" />
                    <input value={x.unitPrice} onChange={(e) => setServiceExtras((xs) => xs.map((y, j) => j === i ? { ...y, unitPrice: e.target.value.replace(/[^\d.]/g, '') } : y))}
                      dir="ltr" inputMode="decimal" placeholder="سعر الوحدة" className="col-span-4 rounded-lg border border-slate-300 px-2 py-1.5 text-sm" />
                    <button type="button" onClick={() => setServiceExtras((xs) => xs.filter((_, j) => j !== i))}
                      className="col-span-1 rounded-lg text-red-600" aria-label="إزالة الإضافة">✕</button>
                  </div>
                ))}
                {serviceExtrasTotal > 0 && (
                  <p className="text-[11px] font-bold text-sky-800">
                    الإضافات: {serviceExtrasTotal.toLocaleString('en-US')} د.ع · المجموع: {(serviceExtrasTotal + (readMoney(servicePrice).value || 0)).toLocaleString('en-US')} د.ع
                  </p>
                )}
              </div>
              {selectedBookingId && <div className="sm:col-span-3"><ReworkFlag value={rework} onChange={setRework} /></div>}
              <div className={`rounded-xl border-2 p-3 sm:col-span-3 ${isFree ? 'border-emerald-400 bg-emerald-50' : 'border-slate-200 bg-white'}`}>
                <label className="flex cursor-pointer items-center gap-2">
                  <input type="checkbox" checked={isFree} className="h-4 w-4"
                    onChange={(e) => { setIsFree(e.target.checked); if (!e.target.checked) { setFreeReasonId(''); setFreeReasonNote('') } }} />
                  <span className="text-sm font-bold text-[#0f2040]">🎁 مجانية — لا يدفع الزبون شيئاً</span>
                </label>
                {isFree && (
                  <div className="mt-2 space-y-2">
                    <select value={freeReasonId} onChange={(e) => setFreeReasonId(e.target.value)}
                      className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm">
                      <option value="">— سبب المجانية * —</option>
                      {freeReasons.map((r) => <option key={r.id} value={r.id}>{r.label}</option>)}
                    </select>
                    {selectedReason?.needsNote && (
                      <input value={freeReasonNote} onChange={(e) => setFreeReasonNote(e.target.value)}
                        placeholder="وضّح أكثر *" className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm" />
                    )}
                    <p className="text-[11px] text-emerald-900">السعر اختياري هنا — إذا كتبته يُحفظ كلفةً، والصافي على الزبون صفر.</p>
                  </div>
                )}
              </div>
              <p className="text-[11px] leading-relaxed text-sky-800 sm:col-span-3">
                ⓘ هذه الخدمات ليس لها جدول كلفة — أنت من يحدّد السعر، وتذهب الفاتورة
                إلى المحاسب وتظهر في صندوق المراقب كأي فاتورة.
              </p>
            </div>
          )}
        </div>
      )}

      {/* ═══ فاتورة شغل داخل الشركة ═══
          ماكو زبون ولا جدول كلفة — الحجز الداخلي والمبلغ المقدَّر وبس. */}
      {internalMode && (
        <div className="mt-3 rounded-2xl border border-indigo-200 bg-indigo-50/60 p-3">
          <p className="text-sm font-bold text-indigo-900">🏢 فاتورة شغل داخل الشركة</p>
          {internalMode && (
            <div className="mt-3 space-y-3">
              {internalBooking ? (
                <InternalDepartmentContacts
                  departmentId={internalBooking.internalDepartmentId}
                  departmentName={internalBooking.internalDepartment}
                  requesterName={internalBooking.internalEmployeeName}
                  requesterPhone={internalBooking.internalEmployeePhone}
                />
              ) : (
                <p className="rounded-xl border border-amber-200 bg-amber-50 px-3 py-2 text-[11px] font-bold text-amber-900">
                  اختر الحجز الداخلي من قائمة «الحجوزات» في الأسفل — يجب أن تكون الفاتورة مربوطة بحجز.
                </p>
              )}
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div className="sm:col-span-2">
                  <label className="mb-1 block text-xs font-medium text-slate-600">ما الذي أُنجز بالتفصيل *</label>
                  <input value={internalWork} onChange={(e) => setInternalWork(e.target.value)}
                    placeholder="مثلاً: شد 4 كاميرات بمخزن القسم + تمديد 60 متر"
                    className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-indigo-500" />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-medium text-slate-600">المبلغ المقدَّر (د.ع) *</label>
                  <input value={internalPrice} onChange={(e) => setInternalPrice(e.target.value.replace(/[^\d]/g, ''))}
                    dir="ltr" inputMode="numeric" placeholder="0"
                    className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-indigo-500" />
                </div>
                <div className="sm:col-span-3">
                  <label className="mb-1 block text-xs font-medium text-slate-600">ملاحظة (اختيارية)</label>
                  <input value={internalNote} onChange={(e) => setInternalNote(e.target.value)}
                    placeholder="أي شيء يحتاجه المحاسب"
                    className="w-full rounded-xl border border-slate-300 px-3 py-2 text-sm outline-none focus:border-indigo-500" />
                </div>
                <p className="text-[11px] leading-relaxed text-indigo-800 sm:col-span-3">
                  ⓘ لا يوجد زبون ولا جدول كلفة في العمل الداخلي — المبلغ تقدير تضعه أنت،
                  وتُعرض الفاتورة على المحاسب والمراقب في تبويب «داخل الشركة» المستقل.
                </p>
              </div>
            </div>
          )}
        </div>
      )}

      {hasDraft && items.length === 0 && (
        <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-200 bg-amber-50 px-3 py-2">
          <p className="text-[11px] font-bold text-amber-900">📝 عندك مسودة محفوظة من آخر مرة</p>
          <div className="flex gap-2">
            <button onClick={restoreDraft} className="rounded-lg bg-amber-600 px-3 py-1 text-[11px] font-bold text-white hover:bg-amber-700">
              كمّلها
            </button>
            <button
              onClick={() => { try { localStorage.removeItem(DRAFT_KEY) } catch { /* بلا تخزين */ } setHasDraft(false) }}
              className={BTN_DANGER_SOFT}
            >
              احذفها
            </button>
          </div>
        </div>
      )}

      {/* ═══ خطوات الحساب ═══
          الشاشة طويلة وبيها خانات كثيرة. بلا شريط خطوات، الليدر ما
          يعرف وين واصل ولا شكد باقي عليه — فيوقف بالنص أو ينسى بند.
          الشريط يگله بالضبط بأي مرحلة هو، وتتقدّم لحالها من الحالة. */}
      {/* ⚠️ الشريط والخطوات الي بعده (نوع العمل · العناصر · المواد ·
          الخصم) **كلهن ما تخص الشغل داخل الشركة**: سعره تقدير يدوي
          وماكو جدول كلفة وراه. وعرضهن لإداري الكوادر يخليه يعبّي
          منظومات وبنود ويحسب إنها تدخل بالمبلغ — وهي ما تدخل. */}
      {/* 🔴 ينخفي بأوضاع السعر اليدوي هم: «إضافة العناصر» و«مراجعة
          الكلفة» ما إلهم أي معنى لمّا السعر يكتبه الموظف بإيده —
          ماكو عناصر تنضاف ولا كلفة تنحسب. چان مشروطاً بـ
          `internalMode` وبس، فالموظف بوضع فاتورة الخدمة يشوف أربع
          خطوات وقائمة منظومات ويحسب إنه لازم يعبّيهن. وهذا أكبر
          سبب للدوخة الي شكى منها (ع). */
      }
      {!internalMode && !manualMode && !serviceMode && (
      <ol className="mt-4 hidden items-center gap-2 rounded-2xl border border-slate-200 bg-white p-3 sm:flex">
        {[
          { n: 1, label: 'اختيار نوع العمل', done: systems.length > 0 },
          { n: 2, label: 'إضافة العناصر', done: items.length > 0 },
          { n: 3, label: 'مراجعة الكلفة', done: !!estimateResult },
          { n: 4, label: estimateOnly ? 'مشاركة النتيجة' : 'حفظ الفاتورة', done: false },
        ].map((st, i, arr) => {
          // الخطوة الحالية = أول وحدة ما خلصت
          const currentIdx = arr.findIndex((x) => !x.done)
          const isCurrent = i === (currentIdx === -1 ? arr.length - 1 : currentIdx)
          return (
            <li key={st.n} className="flex min-w-0 flex-1 items-center gap-1.5 sm:gap-2">
              <span className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-black sm:h-7 sm:w-7 sm:text-xs ${
                st.done ? 'bg-emerald-500 text-white'
                : isCurrent ? 'bg-[#2c5aad] text-white'
                : 'bg-slate-100 text-slate-400'
              }`}>
                {st.done ? '✓' : st.n}
              </span>
              <span className={`truncate text-[10px] font-bold sm:text-[11px] ${
                isCurrent ? 'text-[#0f2040]' : st.done ? 'text-emerald-700' : 'text-slate-400'
              }`}>
                {st.label}
              </span>
              {i < arr.length - 1 && <span className="hidden h-px flex-1 bg-slate-200 sm:block" />}
            </li>
          )
        })}
      </ol>
      )}

      {/* ═══ عمودين: الشغل يمين والملخّص يسار ═══
          بالتصميم الملخّص جنب الحقول مو تحتهن — لأن الليدر يحتاج يشوف
          الرقم وهو يعبّي. وبالموبايل ينقلب عمود واحد والملخّص فوگ
          (order-first) حتى يبقى بأول الشاشة بلا ما ينزّل ويطلع. */}
      <div className="mt-4 grid gap-4 lg:grid-cols-[1fr_360px] lg:items-start">
        <div className="min-w-0 space-y-4">

      {/* اختيار الحجز المكتمل — الليدر يلكه أسماء حجوزاته المكتملة ويسويلها
          فاتورة، ومعلومات الزبون تنملي تلقائياً منه. */}
      {!estimateOnly && (
        <div className="rounded-xl border border-brand-100 bg-brand-50/50 p-4">
          <label className="mb-1 block text-sm font-bold text-brand-800">
            اختر العمل الذي ستُصدر له فاتورة
          </label>
          <select
            value={selectedBookingId}
            onChange={(e) => {
              const id = e.target.value
              setSelectedBookingId(id)
              const b = completedBookings.find((x) => x.id === id)
              if (b) {
                setCustomerName(b.customer?.name || '')
                setCustomerPhone(b.customer?.phone || '')
                setCustomerAddress(b.customer?.location || '')
                return
              }
              const pr = visibleProjects.find((x) => x.bookingId === id || `project:${x.id}` === id)
              if (pr) {
                setCustomerName(pr.name || '')
                setCustomerPhone(pr.phone || '')
                setCustomerAddress(pr.location || '')
              }
            }}
            className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
          >
            <option value="">— بدون ربط (فاتورة مستقلة) —</option>
            {visibleProjects.length > 0 && (
              <optgroup label="📤 المشاريع الموجّهة لي">
                {visibleProjects.map((p) => (
                  <option key={p.id} value={p.bookingId || `project:${p.id}`}>
                    {p.code} — {p.name}{p.stage ? ` (${p.stage})` : ''}
                  </option>
                ))}
              </optgroup>
            )}
            {pickableBookings.length > 0 && (
              <optgroup label={internalMode ? 'حجوزات داخل الشركة' : 'حجوزات مكتملة'}>
                {pickableBookings.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.code ? `${b.code} — ` : ''}{b.customer?.name || 'بدون اسم'}
                    {b.scheduledAt ? ` (${new Date(b.scheduledAt).toLocaleDateString('ar-IQ')})` : ''}
                  </option>
                ))}
              </optgroup>
            )}
          </select>
          {/* بعد الاختيار: الهوية الكاملة للحجز المربوط. الفاتورة الغلط
              تنكتب لما الليدر يختار حجز ويطلع الزبون واحد ثاني. */}
          {(() => {
            const linked = completedBookings.find((x) => x.id === selectedBookingId)
            return linked ? <EntityIdentity booking={linked} variant="full" className="mt-2" /> : null
          })()}
          {/* 🔴 القائمة الفاضية لازم تگول **ليش** فاضية.
              (ع) فتحها بحساب المالك ولگى «— بدون ربط —» وحدها وسأل
              «ليش ما جاي تطلع؟» — والسطر الي چان تحته يحچي عن
              المشاريع، وهي منخفية أصلاً بوضع الخدمة، فما دلّه على
              شي. وقائمة فاضية بلا سبب تخلّي النظام يبين مكسوراً،
              وهذا أسوأ من منع صريح. */}
          <p className="mt-1 text-xs text-slate-500">
            {serviceMode
              ? pickableBookings.length > 0
                ? `${pickableBookings.length} حجز ${serviceKindLabel} منجز — عند اختيار أحدها تُملأ معلومات الزبون تلقائياً.`
                : services.some((sv) => sv.serviceKind === serviceKind)
                  ? `لا يوجد حجز ${serviceKindLabel} ينتظر فاتورة — إما أن كل الحجوزات صدرت لها فواتير، أو لا يوجد حجز منجز حتى الآن. تعرض القائمة الحجوزات المنجزة التي ليس لها فاتورة فقط، ويختفي الحجز منها فور حفظ فاتورته. ويمكنك إصدار فاتورة مستقلة وكتابة معلومات الزبون.`
                  : `🔴 لا توجد أي خدمة مؤشَّرة ${serviceKindLabel} في النظام — ومن دون التأشير لا يعرف النظام أي حجز هو ${serviceKindLabel}. الحل ضغطة واحدة من الرابط أدناه.`
              : visibleProjects.length > 0
                ? `${visibleProjects.length} مشروع موجّه إليك — عند اختيار أحدها تُملأ معلومات الزبون تلقائياً.`
                : 'لا يوجد مشروع موجّه إليك حالياً — يمكنك إصدار فاتورة مستقلة وكتابة معلومات الزبون يدوياً.'}
          </p>
          {/* 🔴 رابط مباشر بدل «روح لشاشة ثانية ودوّر»: (ع) وصل هنا
              مرتين والرسالة تدلّه على شاشة ثانية — والدلالة بلا طريق
              تخلّي العلاج نظرياً. والرابط يطلع للي يكدر يأشّر وبس
              (الشاشة محروسة `RequireAdmin`)، فما ننطي غيره رابطاً
              يوصله لمنع. */}
          {serviceMode && pickableBookings.length === 0
            && !services.some((sv) => sv.serviceKind === serviceKind)
            && (isAdminOrOwner(employee)) && (
            <Link
              to="/service-managers"
              className="mt-2 inline-block rounded-lg border border-amber-300 bg-amber-50 px-3 py-1.5 text-xs font-bold text-amber-800 transition-colors hover:bg-amber-100"
            >
              🛰️ افتح شاشة تأشير نوع الخدمة
            </Link>
          )}
        </div>
      )}

      {!estimateOnly && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <input
            placeholder="اسم الزبون — اكتب واختر من الاقتراحات"
            value={customerName}
            onChange={(e) => onCustomerNameChange(e.target.value)}
            list="lic-known-customers"
            className="rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
          />
          {/* اقتراحات أصلية بالمتصفح — تشتغل بالموبايل هم، وبلا
              مكتبة ولا مكوّن ولا تنسيق جديد. */}
          <datalist id="lic-known-customers">
            {knownCustomers.map((c) => <option key={c.id} value={c.name} />)}
          </datalist>
          <input
            placeholder="هاتف الزبون"
            value={customerPhone}
            onChange={(e) => setCustomerPhone(e.target.value)}
            className="rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
          />
          <input
            placeholder="العنوان"
            value={customerAddress}
            onChange={(e) => setCustomerAddress(e.target.value)}
            className="rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
          />
        </div>
      )}

      {/* ═══ (١) اختيار نوع العمل ═══ */}
      {/* 🔴 ينخفي بأوضاع السعر اليدوي هم: «إضافة العناصر» و«مراجعة
          الكلفة» ما إلهم أي معنى لمّا السعر يكتبه الموظف بإيده —
          ماكو عناصر تنضاف ولا كلفة تنحسب. چان مشروطاً بـ
          `internalMode` وبس، فالموظف بوضع فاتورة الخدمة يشوف أربع
          خطوات وقائمة منظومات ويحسب إنه لازم يعبّيهن. وهذا أكبر
          سبب للدوخة الي شكى منها (ع). */
      }
      {!internalMode && !manualMode && !serviceMode && (
      <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-[0_4px_20px_rgba(15,32,64,0.05)]">
      <h3 className="mb-1 flex flex-wrap items-center gap-2 font-bold text-brand-800">
        <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[#2c5aad] text-[11px] font-black text-white">1</span>
        اختيار نوع العمل <span className="text-xs font-normal text-slate-400">(حتى ٣)</span>
      </h3>
      <p className="mb-3 text-[11px] text-slate-400">اختر فئة أو أكثر لإضافة العناصر المتعلقة بها.</p>
      <div className="flex flex-wrap gap-2">
        {allSystemNames.map((name) => (
          <button
            key={name}
            onClick={() => toggleSystem(name)}
            className={`rounded-xl border-2 px-3 py-1.5 text-xs font-bold transition ${
              systems.includes(name)
                ? 'border-[#2c5aad] bg-sky-50 text-[#0f2040]'
                : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300'
            }`}
          >
            {systemIcon(name)} {name}
          </button>
        ))}
        {/* ═══ شبكات ═══
            «بجانب منظومة الصوت أكو خيار اسمه شبكات».
            ⚠️ ما انضافت كمنظومة عادية عن قصد: تسعير الشبكات **شرائح**
            (تسليك: ١٢٬٠٠٠ لحد ٢٠ متر وبعدها ١٬٤٠٠ للمتر؛ تنظيم الراك:
            سعر البورت يتغيّر بحجم السويتج). جدول المنظومات هنا يعرف سعر
            واحد ثابت للوحدة بس — يعني لو حطيناها هنا راح تطلع أرقام
            **غلط**. فالخيار يوديك للحاسبة الي تعرف الشرائح، ومنها تطلع
            الفاتورة بنفس الطريقة. */}
        <button
          onClick={() => navigate('/network-cost')}
          className="rounded-xl border-2 border-dashed border-brand-400 bg-white px-3 py-1.5 text-xs font-bold text-brand-700 hover:bg-brand-50"
        >
          🌐 شبكات ↗
        </button>
        {/* ═══ كاميرات المراقبة ═══
            نفس سبب الشبكات: شيت مستقل بمعادلة غير معادلة تكاليف
            المشروع. لو انحطت كمنظومة عادية هنا راح تطلع أرقام غلط. */}
        <button
          onClick={() => navigate('/camera-cost')}
          className="rounded-xl border-2 border-dashed border-brand-400 bg-white px-3 py-1.5 text-xs font-bold text-brand-700 hover:bg-brand-50"
        >
          📷 كاميرات المراقبة ↗
        </button>
      </div>
      <p className="mt-2 text-[11px] text-slate-400">
        الشبكات وكاميرات المراقبة سعرها بالشرائح — تُحسب كل واحدة بحاسبتها الخاصة وتصدر منها الفاتورة أو استفسار الزبون.
      </p>
      </div>
      )}

      {/* ═══ (٢) العناصر المختارة ═══
          بالتصميم البنود **بطاقات** جنب بعض مو صفوف طويلة — وهذا مو
          شكل بس: الصف الطويل بالموبايل يصير عمود من ٨ خانات بلا عنوان
          يجمعهن، فالليدر يضيع أي خانة تخص أي بند. البطاقة بيها راس
          باسم البند، فتضل مفهومة حتى بشاشة ٥ إنچ. */}
      {systems.length > 0 && !internalMode && (
      <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-[0_4px_20px_rgba(15,32,64,0.05)]">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="flex items-center gap-2 font-bold text-brand-800">
            <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[#2c5aad] text-[11px] font-black text-white">2</span>
            العناصر المختارة
            {items.length > 0 && <span className="text-xs font-normal text-slate-400">({items.length})</span>}
          </h3>
          {/* منظومة وحدة؟ زر واحد. أكثر؟ زر لكل منظومة — حتى الليدر
              ما يضيف بند وبعدين يكتشف إنه راح للمنظومة الغلط. */}
          <div className="flex flex-wrap gap-1.5">
            {systems.map((s) => (
              <button
                key={s}
                onClick={() => addItem(s)}
                className="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-[11px] font-bold text-brand-700 hover:bg-slate-100"
              >
                + إضافة بند{systems.length > 1 ? ` — ${s}` : ''}
              </button>
            ))}
          </div>
        </div>

        {items.length === 0 && (
          <p className="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 px-3 py-6 text-center text-xs text-slate-400">
            ما أضفت ولا بند بعد — اضغط «إضافة بند» وابدأ.
          </p>
        )}

        <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
          {items.map((it) => {
            const systemName = it.systemName
            return (
              <div key={it.key} className="rounded-2xl border border-slate-200 bg-slate-50/40 p-3">
                <div className="mb-2.5 flex items-center justify-between gap-2 border-b border-slate-200 pb-2">
                  <p className="min-w-0 truncate text-xs font-extrabold text-[#0f2040]">
                    {systemIcon(systemName)} {it.itemName || `بند جديد — ${systemName}`}
                  </p>
                  <button
                    onClick={() => removeItem(it.key)}
                    aria-label="حذف البند"
                    className="shrink-0 rounded-lg px-1.5 py-0.5 text-sm bg-red-50 text-red-700 ring-1 ring-red-200 hover:bg-red-100"
                  >
                    🗑
                  </button>
                </div>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                <div className="sm:col-span-1">
                <label className="mb-1 block text-[11px] font-bold text-slate-500">عنصر التركيب — ما العمل الذي سيُنجز</label>
                <select
                  value={it.itemName}
                  onChange={(e) => updateItem(it.key, { itemName: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                >
                  <option value="">اختر عنصر التركيب</option>
                  {installItemsFor(systemName).map((c) => (
                    <option key={c.id} value={c.itemName}>
                      {c.itemName} ({c.value.toLocaleString()})
                    </option>
                  ))}
                </select>
                </div>

                <div>
                <label className="mb-1 block text-[11px] font-bold text-slate-500">العدد — كل قطعة تزيد السعر</label>
                <input
                  type="number"
                  min={0}
                  placeholder="العدد"
                  value={it.count}
                  onChange={(e) => updateItem(it.key, { count: Number(e.target.value) })}
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                />
                </div>

                <div>
                <label className="mb-1 block text-[11px] font-bold text-slate-500">الارتفاع (م) — فوق ٤م يزيد السعر</label>
                <input
                  type="number"
                  min={0}
                  placeholder="الارتفاع (م)"
                  value={it.heightMeters}
                  onChange={(e) => updateItem(it.key, { heightMeters: Number(e.target.value) })}
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                />
                <p className="mt-0.5 text-[10px] text-slate-400">
                  ≤٤م بدون زيادة · ٥م ×١.١٥ · ٦م ×١.٣ · ٧م ×١.٥ · ٨م ×١.٧ · فوق ٨م ×٢
                </p>
                </div>

                <div>
                <label className="mb-1 block text-[11px] font-bold text-slate-500">نوع التسليك — نوع الكيبل المستخدم</label>
                <select
                  value={it.wiringItemName || ''}
                  onChange={(e) => updateItem(it.key, { wiringItemName: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                >
                  <option value="">بدون تسليك</option>
                  {wiringItemsFor(systemName).map((c) => (
                    <option key={c.id} value={c.itemName}>
                      {c.itemName} (×{c.value})
                    </option>
                  ))}
                </select>
                </div>

                {it.wiringItemName && (
                  <div>
                  <label className="mb-1 block text-[11px] font-bold text-slate-500">ارتفاع التسليك (م) — قاعدة غير ارتفاع التركيب</label>
                  <input
                    type="number"
                    min={0}
                    placeholder="ارتفاع التسليك (م)"
                    value={it.wiringHeightMeters ?? 0}
                    onChange={(e) => updateItem(it.key, { wiringHeightMeters: Number(e.target.value) })}
                    className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                  />
                  <p className="mt-0.5 text-[10px] text-amber-600">
                    أقل من ٥م بلا زيادة · ٥م فما فوق ×٢ مباشرة (ليس متدرجاً كالتركيب)
                  </p>
                  </div>
                )}

                {it.wiringItemName && (
                  <div className="sm:col-span-3 rounded-lg bg-amber-50 px-3 py-2 text-[11px] text-amber-700">
                    ⚠️ لأنك اخترت نوع تسليك لهذا البند، <b>لا تُحتسب</b> أجور التركيب — وتُعتمد قيمة التسليك فقط
                    (المبلغ المعتمد = الأكبر بين التسليك حسب العدد الكلي والتسليك حسب الطول). هذا شرط ملف الإكسل.
                  </div>
                )}

                <div>
                <label className="mb-1 block text-[11px] font-bold text-slate-500">طول الكيبل (م) — كل متر يزيد السعر</label>
                <input
                  type="number"
                  min={0}
                  placeholder="طول الكيبل (م)"
                  value={it.cableLengthMeters}
                  onChange={(e) => updateItem(it.key, { cableLengthMeters: Number(e.target.value) })}
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                />
                <p className="mt-0.5 text-[10px] text-slate-400">
                  ١-٤م: ١٠٠٠/م · ٥-١٠م: ٨٠٠/م · ١١-٢٩م: ينزل لـ٦٩٠/م · ≥٣٠م: ٧١٠/م
                </p>
                </div>

                <div>
                <label className="mb-1 block text-[11px] font-bold text-slate-500">البرمجة — خدمة إضافية بسعر ثابت</label>
                <select
                  value={it.programmingItem || ''}
                  onChange={(e) => updateItem(it.key, { programmingItem: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                >
                  <option value="">بدون برمجة</option>
                  {programmingItemsFor(systemName).map((c) => (
                    <option key={c.id} value={c.itemName}>
                      {c.itemName} ({c.value.toLocaleString()})
                    </option>
                  ))}
                </select>
                </div>

                {/* ملاحظة البند — ما تدخل بالحساب أبداً. الفني يوصل الموقع
                    ويعرف وين بالضبط، والمحاسب يعرف ليش السطر سعره هيج. */}
                <div className="sm:col-span-3">
                <label className="mb-1 block text-[11px] font-bold text-slate-500">ملاحظات قصيرة (اختيارية)</label>
                <input
                  value={it.notes || ''}
                  onChange={(e) => updateItem(it.key, { notes: e.target.value })}
                  placeholder="مثال: تركيب على الجدار قرب المدخل الرئيسي"
                  className="w-full rounded-lg border border-slate-300 px-2 py-1 text-sm"
                />
                </div>
              </div>
            </div>
            )
          })}
        </div>
      </div>
      )}

      {!estimateOnly && !internalMode && (
      <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-[0_4px_20px_rgba(15,32,64,0.05)]">
        <div className="flex items-center justify-between">
          <h4 className="font-bold text-brand-800">المواد</h4>
          <button
            onClick={addMaterial}
            className="rounded-lg bg-brand-50 px-3 py-1 text-xs font-bold text-brand-700 hover:bg-brand-100"
          >
            + إضافة مادة
          </button>
        </div>
        {materials.map((m) => (
          <div key={m.key} className="mt-3 grid grid-cols-1 gap-2 border-t border-slate-100 pt-3 sm:grid-cols-5">
            <input
              placeholder="كود المادة (أو اتركه فارغاً)"
              value={m.materialCode || ''}
              onChange={(e) => updateMaterial(m.key, { materialCode: e.target.value })}
              className="rounded-lg border border-slate-300 px-2 py-1 text-sm"
            />
            <input
              placeholder="اسم المادة (لو بدون كود)"
              value={m.name || ''}
              onChange={(e) => updateMaterial(m.key, { name: e.target.value })}
              className="rounded-lg border border-slate-300 px-2 py-1 text-sm"
            />
            <input
              type="number"
              min={0}
              placeholder="الكمية"
              value={m.quantity}
              onChange={(e) => updateMaterial(m.key, { quantity: Number(e.target.value) })}
              className="rounded-lg border border-slate-300 px-2 py-1 text-sm"
            />
            {/* ⚠️ Enter بآخر خانة = صف مادة جديد: الليدر يدخل عشر
                مواد، ولو لازم يمسك الماوس بين كل وحدة والثانية يصير
                إدخال الفاتورة أطول من الشغل نفسه. */}
            <input
              type="number"
              min={0}
              placeholder="سعر الوحدة (لو مادة يدوية)"
              value={m.unitPrice ?? ''}
              onChange={(e) => updateMaterial(m.key, { unitPrice: Number(e.target.value) })}
              {...onEnter(addMaterial)}
              className="rounded-lg border border-slate-300 px-2 py-1 text-sm"
            />
            <button
              onClick={() => removeMaterial(m.key)}
              className="rounded-lg border border-red-200 px-2 py-1 text-xs font-bold text-red-600 hover:bg-red-50"
            >
              حذف
            </button>
          </div>
        ))}
        {materials.length === 0 && <p className="mt-2 text-sm text-slate-400">لا توجد مواد مضافة بعد.</p>}
      </div>
      )}

      {!estimateOnly && !internalMode && (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <input
              type="number"
              min={0}
              placeholder="قيمة الخصم"
              value={discountValue}
              onChange={(e) => setDiscountValue(Number(e.target.value))}
              disabled={isFree}
              className="rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 disabled:bg-slate-100"
            />
          </div>

          {selectedBookingId && <ReworkFlag value={rework} onChange={setRework} />}

          {/* ── الشغل المجاني ── */}
          <div className={`rounded-xl border-2 p-4 ${isFree ? 'border-emerald-400 bg-emerald-50' : 'border-slate-200 bg-white'}`}>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={isFree}
                onChange={(e) => { setIsFree(e.target.checked); if (!e.target.checked) { setFreeReasonId(''); setFreeReasonNote('') } }}
                className="h-4 w-4"
              />
              <span className="text-sm font-bold text-[#0f2040]">🎁 هذا العمل مجاني — لا يدفع الزبون شيئاً</span>
            </label>

            {isFree && (
              <div className="mt-3 space-y-2">
                <div>
                  <label className="block text-xs font-bold text-slate-600">سبب المجانية <span className="text-red-500">*</span></label>
                  <select
                    value={freeReasonId}
                    onChange={(e) => setFreeReasonId(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  >
                    <option value="">— اختار السبب —</option>
                    {freeReasons.map((r) => (
                      <option key={r.id} value={r.id}>{r.label}</option>
                    ))}
                  </select>
                </div>
                {selectedReason?.needsNote && (
                  <div>
                    <label className="block text-xs font-bold text-slate-600">
                      وضّح أكثر <span className="text-red-500">*</span>
                    </label>
                    <input
                      value={freeReasonNote}
                      onChange={(e) => setFreeReasonNote(e.target.value)}
                      placeholder="مثال: رجعنا لأن الكاميرا الثالثة ما اشتغلت بالتركيب الأول"
                      className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                    />
                  </div>
                )}
                {/* الفرق المهم: الكلفة تبقى مسجّلة، الزبون بس ما يدفع */}
                <p className="rounded-lg bg-white/70 px-3 py-2 text-[11px] text-emerald-900">
                  💡 تُحفظ الفاتورة بكلفتها الحقيقية (عمل الكادر والمواد) والصافي على الزبون صفر —
                  لنعرف لاحقاً كم كلّفنا العمل المجاني فعلاً، بدلاً من أن يبدو مجانياً على الشركة أيضاً.
                </p>
              </div>
            )}
          </div>
        </>
      )}

        </div>

        {/* ═══ ملخّص الكلفة التقريبية ═══
            لاصق بالكمبيوتر (يضل ظاهر وأنت تنزل بالبنود)، وفوگ بالموبايل.

            🔴 **ويختفي بوضع فاتورة الخدمة**: سعر فاتورة الجي بي اس
            والداش كام **يدوي** — ماكو كلفة تُحسب إلها أصلاً. وأهم:
            صاحب صلاحية الفاتورة عادةً ما عنده `execution_cost`،
            فاللوحة تعرض له «حسابك ما عنده صلاحية حساب الكلفة
            التلقائي — راجع الإدارة» — وهي **ما تخص شغله** وتخليه
            يوقف ويتصل بالإدارة بلا سبب. */}
        {!serviceMode && !internalMode && (
        <aside className="order-first lg:sticky lg:top-4 lg:order-last">
          <div className="rounded-2xl border-2 border-sky-200 bg-white p-4 shadow-lg">
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs font-extrabold text-[#0f2040]">📋 ملخص الكلفة التقريبية</p>
              {previewing && <span className="text-[10px] text-slate-400">يحسب...</span>}
            </div>

            {summary ? (
              <>
                <div className="mt-3 space-y-1.5">
                  {/* الأجهزة أول سطر مثل التصميم — وبالاستفسار تحچي الصدق:
                      ماكو بنود مواد، فماكو ثمن أجهزة ينحسب. */}
                  <SumRow
                    label="الأجهزة"
                    value={summary.devicesTotal}
                    hint={summary.devicesTotal === 0 ? 'غير مشمولة' : undefined}
                  />
                  <SumRow label="مواد التسليك" value={summary.wiring} />
                  <SumRow label="البرمجة" value={summary.programming} />
                  <SumRow label="أجور التركيب" value={summary.install} />
                </div>
                <div className="mt-3 border-t border-slate-100 pt-3">
                  <p className="text-[10px] text-slate-500">الإجمالي التقريبي</p>
                  <p className="text-2xl font-black text-[#2c5aad]">
                    {summary.total.toLocaleString()} <span className="text-sm">د.ع</span>
                  </p>
                  <p className="mt-0.5 text-[10px] text-slate-400">عدد الأجهزة: {summary.devices}</p>
                </div>
                <p className="mt-2.5 rounded-lg bg-amber-50 px-2.5 py-1.5 text-[10px] leading-relaxed text-amber-800">
                  ⓘ هذه الكلفة تقديرية وليست فاتورة نهائية.
                </p>
              </>
            ) : (
              /* ⚠️ الرفض بالصلاحية **ينعرض** — قبل چان ينبلع بصمت،
                 فالليدر يضل يكتب والنظام يجمّع عليه مخالفات لحد ما
                 ينحظر حسابه بلا ما يعرف ليش. */
              previewDenied ? (
                <p className="mt-2 rounded-lg bg-amber-50 px-2.5 py-2 text-[11px] leading-relaxed text-amber-800">
                  ⚠️ حسابك ما عنده صلاحية حساب الكلفة التلقائي — راجع الإدارة.
                  <br />يمكنك إكمال الفاتورة كالمعتاد، لكن بلا ملخّص كلفة.
                </p>
              ) : (
                <p className="mt-2 text-[11px] text-slate-400">
                  {previewing ? 'يحسب الكلفة...' : 'أكمل بنود التنفيذ ليظهر لك الملخّص'}
                </p>
              )
            )}
          </div>
        </aside>
        )}
      </div>

      {error && <p className="mt-3 text-sm font-bold text-red-600">{error}</p>}

      {/* ═══ شريط الأزرار ═══
          بالتصميم ثلاثة أزرار بالأسفل. «مشاركة» و«مسودة» ينطفون لما
          ماكو شي ينشارك — زر يضغطه الليدر وما يصير شي أسوأ من زر مقفل. */}
      <div className="sticky bottom-0 z-20 mt-5 flex flex-col-reverse gap-2 border-t border-slate-200 bg-white/95 py-3 backdrop-blur sm:flex-row sm:items-center sm:justify-center">
        <button
          onClick={() => summary && shareResult(shareText(summary.total, summary.devices))}
          disabled={!summary}
          className="rounded-xl border border-emerald-300 px-4 py-2.5 text-sm font-bold text-emerald-700 transition hover:bg-emerald-50 disabled:opacity-40"
        >
          📤 مشاركة مع الزبون
        </button>
        <button
          onClick={saveDraft}
          disabled={items.length === 0}
          className={BTN_GHOST}
        >
          {draftSaved ? '✅ حُفظت المسودة' : '💾 حفظ كمسودة'}
        </button>
        <button
          onClick={handleSave}
          disabled={saving}
          className={BTN_PRIMARY}
        >
          {saving
            ? 'جاري الحساب...'
            : estimateOnly
              ? '🧮 احسب الكلفة التقريبية'
              : '🧾 حفظ الفاتورة'}
        </button>
      </div>
      {!estimateOnly && (
        <p className="mt-1 text-center text-[10px] text-slate-400">
          المجموع النهائي وكود المحاسبة يحسبهن السيرفر عند الحفظ.
        </p>
      )}
    </div>
  )
}

/* ───── أيقونة المنظومة ─────
   شكل بس — بس يفرّق: الليدر يلمح الأيقونة أسرع ما يقرا الاسم، خصوصاً
   لما تكون عشر بطاقات بالشاشة. أي منظومة جديدة تطلع بأيقونة عامة
   بدل ما تنكسر. */
function systemIcon(name: string): string {
  const n = name.toLowerCase()
  if (name.includes('بصمة') || n.includes('finger')) return '🔒'
  if (name.includes('قفل') || name.includes('أقفال') || n.includes('lock')) return '🔓'
  if (name.includes('كامير') || n.includes('cam') || n.includes('ip')) return '📹'
  if (name.includes('حريق') || n.includes('fire') || name.includes('إنذار')) return '🔥'
  if (name.includes('صوت') || n.includes('audio') || n.includes('sound')) return '🎙'
  if (name.includes('شبك') || n.includes('network')) return '🌐'
  if (name.includes('شمس') || n.includes('solar')) return '☀️'
  return '🔧'
}

/* ───── خانة بملخّص الكلفة ───── */

function SumRow({ label, value, hint }: { label: string; value: number; hint?: string }) {
  return (
    <div className="flex items-center justify-between gap-2 rounded-lg bg-slate-50/70 px-2.5 py-1.5">
      <span className="text-[11px] text-slate-600">{label}</span>
      {hint ? (
        <span className="text-[10px] text-slate-400">{hint}</span>
      ) : (
        <span className="text-xs font-black text-slate-800">{value.toLocaleString()} <span className="text-[9px] font-normal text-slate-400">د.ع</span></span>
      )}
    </div>
  )
}
