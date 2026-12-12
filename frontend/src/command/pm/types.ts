// أنواع ومسميات مشاريع مركز القيادة — نفس أسماء حقول الخادم (internal/service/pm.go).

export type Alert = { level: 'danger' | 'warn'; text: string }
export type Metrics = {
  plannedPct: number; actualPct: number; bac: number; sellBoq: number; pv: number; ev: number; ac: number
  spi: number | null; cpi: number | null; eac: number | null
  revisedContract: number; changesApproved: number; changesPending: number; extraDays: number
  revisedEnd: string | null; forecastEnd: string | null; delayDays: number
  forecastCost: number; forecastProfit: number; forecastMargin: number | null
  billed: number; collected: number; receivable: number; unbilled: number; cashPosition: number; retention: number
  overdueTasks: number; overdueBillings: number; openRisks: number; highRisks: number
  health: 'green' | 'amber' | 'red' | 'idle'; alerts: Alert[]
}
export type Project = {
  id: string; code: string; name: string; kind: string; status: string; clientName: string; clientPhone: string | null
  customerId: string | null; customerName: string | null; companyProjectId: string | null; companyProjectName: string | null
  siteAddress: string | null; managerId: string | null; managerName: string | null
  contractValue: number; advancePct: number; retentionPct: number; startDate: string | null; endDate: string | null
  notes: string | null; createdByName: string; createdAt: string; updatedAt: string
  handoverDate: string | null; handoverNote: string | null; handoverByName: string | null; dlpMonths: number; dlpEnd: string | null
  disciplines: string[] | null
}
export type Card = Project & { metrics: Metrics }
export type Portfolio = { projects: Card[]; totals: Record<string, number>; alerts: { projectId: string; code: string; name: string; level: 'danger' | 'warn'; text: string }[]; today: string; pulse: Record<string, number> }
export type Task = { id: string; code: string; name: string; weight: number; plannedStart: string; plannedEnd: string; actualStart: string | null; actualEnd: string | null; progress: number; ownerId: string | null; ownerName: string | null; predecessorId: string | null; sortOrder: number }
export type Boq = { id: string; code: string; section: string; description: string; unit: string; qty: number; unitCost: number; unitPrice: number; doneQty: number; taskId: string | null; spent: number
  overheadPct: number; profitPct: number; rates: number; rateCost: number; ratePrice: number }
export type Cost = { id: string; spentOn: string; category: string; description: string; amount: number; vendor: string | null; boqItemId: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null; createdAt: string }
export type Billing = { id: string; title: string; kind: string; amount: number; dueDate: string | null; status: string; invoicedAt: string | null; paidAt: string | null; paidAmount: number; note: string | null; voidedAt: string | null; voidReason: string | null }
export type Change = { id: string; code: string; title: string; reason: string; amount: number; days: number; status: string; requestedByName: string; requestedById: string; decidedByName: string | null; decidedAt: string | null; decisionNote: string | null; createdAt: string }
export type Risk = { id: string; kind: string; title: string; detail: string | null; probability: number; impact: number; ownerId: string | null; ownerName: string | null; mitigation: string | null; dueDate: string | null; status: string; closedAt: string | null; closeNote: string | null }
export type Log = { id: string; logDate: string; workers: number; weather: string | null; summary: string; problems: string | null; createdByName: string }
export type Event = { actorName: string; action: string; detail: string; createdAt: string }
export type Party = { id: string; name: string; trade: string; phone: string | null; note: string | null; contracts: number; totalValue: number; totalPaid: number; activeCount: number; ratingAvg: number | null; ratingCount: number }
export type Subcontract = {
  id: string; code: string; partyId: string; partyName: string; partyTrade: string; title: string; scope: string | null; value: number; retentionPct: number; advanceAmount: number
  startDate: string | null; endDate: string | null; status: string; certified: number; netApproved: number; paid: number; retentionHeld: number; retentionReleased: number; retentionReleasedAt: string | null
}
export type Certificate = {
  id: string; subcontractId: string | null; subCode: string | null; partyName: string | null; seq: number; periodEnd: string
  grossToDate: number; prevGross: number; thisGross: number; retention: number; advanceRecovery: number; deductions: number; net: number
  status: string; note: string | null; approvedByName: string | null; approvedAt: string | null; billingId: string | null; billingPaid: number | null
  paidAmount: number; paidAt: string | null; createdByName: string; createdById: string; voidedAt: string | null; voidReason: string | null; createdAt: string
}
export type Bond = {
  id: string; subcontractId: string | null; subCode: string | null; direction: string; kind: string; issuer: string; number: string | null; amount: number
  issuedOn: string | null; expiresOn: string; status: string; releasedAt: string | null; releaseNote: string | null; note: string | null; daysLeft: number
}
export type CertPreview = { seq: number; prevGross: number; suggested: number; suggestedFrom: string; cap: number; retentionPct: number; advanceLeft: number; openDraft: boolean
  calc: { thisGross: number; retention: number; advanceRecovery: number; deductions: number; net: number } | null }
export type CpmRow = { id: string; forecastStart: string; forecastEnd: string; float: number; critical: boolean; slip: number; done: boolean; cycle: boolean }
export type Schedule = {
  cpm: { rows: CpmRow[]; plannedFinish: string; forecastFinish: string; slipDays: number; criticalPath: string[] }
  baselines: { id: string; seq: number; label: string; note: string | null; createdByName: string; createdAt: string; tasks: number }[]
  baseline: Record<string, { taskId: string; plannedStart: string; plannedEnd: string }>
}
export type Detail = { project: Project; metrics: Metrics; tasks: Task[]; boq: Boq[]; costs: Cost[]; billings: Billing[]; changes: Change[]; risks: Risk[]; logs: Log[]; events: Event[]
  subcontracts: Subcontract[]; certificates: Certificate[]; bonds: Bond[]; costByCategory: Record<string, number>; today: string; schedule: Schedule }
export type Person = { id: string; name: string; role: string }
export type Ref = { id: string; name: string; sub: string }
export type Options = { people: Person[]; companyProjects: Ref[] }

export const KIND: Record<string, string> = { solar: '☀ طاقة شمسية', electrical: 'ϟ كهرباء', construction: '▦ إنشاءات', finishing: '◇ إكساء وتشطيب', maintenance: '⚙ صيانة', real_estate: '⌂ تطوير عقاري', other: '◦ أخرى' }
export const STATUS: Record<string, string> = { lead: 'فرصة', tender: 'عرض/مناقصة', contracted: 'متعاقد', active: 'قيد التنفيذ', on_hold: 'متوقف مؤقتاً', closing: 'بالتسليم', closed: 'مسلّم ومغلق', cancelled: 'ملغى' }
export const STATUS_TONE: Record<string, '' | 'ok' | 'warn' | 'danger' | 'info'> = { lead: '', tender: 'info', contracted: 'info', active: 'ok', on_hold: 'warn', closing: 'ok', closed: '', cancelled: 'danger' }
export const COST_CAT: Record<string, string> = { material: 'مواد', labor: 'عمالة', equipment: 'معدات', subcontract: 'مقاول ثانوي', transport: 'نقل', overhead: 'مصاريف عامة', other: 'أخرى' }
export const BILL_KIND: Record<string, string> = { advance: 'مقدمة', progress: 'مستخلص', final: 'نهائية', retention: 'إطلاق ضمان', variation: 'أمر تغييري' }
export const BILL_ST: Record<string, string> = { planned: 'مخططة', invoiced: 'مفوترة', paid: 'مستلمة' }
export const CHANGE_ST: Record<string, string> = { pending: 'ينتظر قرار', approved: 'موافق', rejected: 'مرفوض' }
export const EVENT: Record<string, string> = {
  'project.create': 'أنشأ المشروع', 'project.update': 'عدّل المشروع', 'project.archive': 'أرشف المشروع', 'project.handover': 'سلّم المشروع للزبون', 'project.disciplines': 'حدّث اختصاصات المشروع', 'template.apply': 'أضاف من قالب اختصاص', 'measure.add': 'أضاف قياساً لكشف الذرعة', 'measure.approve': 'اعتمد قياساً', 'measure.reject': 'رفض قياساً', 'measure.void': 'ألغى قياساً معتمداً', 'submittal.add': 'سجّل تقديماً للاستشاري', 'submittal.reply': 'سجّل رد الاستشاري', 'submittal.resubmit': 'أعاد التقديم بمراجعة جديدة', 'submittal.cancel': 'ألغى تقديماً', 'boq.rate.add': 'ضاف سطر لتحليل سعر بند', 'boq.rate.archive': 'شال سطر من تحليل السعر', 'boq.markup': 'غيّر نسب البند', 'boq.rate.apply': 'طبّق تحليل السعر على البند',
  'task.add': 'أضاف مرحلة', 'task.update': 'حدّث مرحلة', 'task.archive': 'شال مرحلة',
  'boq.add': 'أضاف بند كميات', 'boq.update': 'حدّث بند', 'boq.archive': 'شال بند',
  'cost.add': 'سجّل مصروف', 'cost.void': 'ألغى مصروف',
  'billing.add': 'أضاف دفعة', 'billing.invoice': 'فوتر دفعة', 'billing.pay': 'استلم دفعة', 'billing.void': 'ألغى دفعة',
  'change.add': 'طلب أمر تغييري', 'change.approved': 'وافق على أمر تغييري', 'change.rejected': 'رفض أمر تغييري',
  'risk.add': 'سجّل خطر', 'risk.update': 'حدّث خطر', 'risk.close': 'أغلق خطراً', 'log.save': 'كتب يومية الموقع', 'log.line': 'أضاف سطراً لليومية', 'log.line.void': 'ألغى سطراً من اليومية', 'equipment.use': 'سجّل تشغيل معدة', 'equipment.use.void': 'ألغى تشغيل معدة',
  'subcontract.add': 'أنشأ عقد باطن', 'subcontract.update': 'عدّل عقد باطن', 'subcontract.archive': 'شال عقد باطن', 'subcontract.release': 'أطلق محتجز الباطن',
  'certificate.add': 'أعدّ مستخلص', 'certificate.approve': 'اعتمد مستخلص', 'certificate.pay': 'صرف مستخلص باطن', 'certificate.void': 'ألغى مستخلص',
  'bond.add': 'سجّل خطاب ضمان', 'bond.update': 'مدّد/صحّح ضمان', 'bond.release': 'استرجع ضمان',
  'unit.add': 'أضاف وحدة للبيع', 'unit.update': 'عدّل وحدة', 'unit.archive': 'شال وحدة', 'reservation.add': 'حجز وحدة', 'reservation.cancel': 'ألغى حجز',
  'baseline.save': 'جمّد خط أساس للجدول',
  'site.add': 'فتح بند بسجل الموقع', 'site.update': 'عدّل بند موقع', 'site.start': 'بدأ معالجة بند', 'site.close': 'أغلق بند موقع', 'site.cancel': 'ألغى بند موقع', 'site.itp': 'ربط قائمة فحص جودة', 'site.check': 'سجّل نتائج فحص الجودة',
  'tender.save': 'سجّل بيانات المناقصة', 'tender.decide': 'قرار الدخول بالمناقصة', 'tender.submit': 'قدّم العطاء', 'tender.bid': 'سجّل سعر منافس', 'tender.bid.void': 'ألغى سعر منافس', 'tender.outcome': 'نتيجة المناقصة',
  'letter.add': 'سجّل كتاباً', 'letter.close': 'أغلق كتاباً بلا رد', 'letter.void': 'ألغى كتاباً',
  'drawing.add': 'سجّل مخططاً', 'drawing.rev': 'أصدر مراجعة مخطط', 'drawing.retire': 'سحب مخططاً', 'drawing.rev_void': 'ألغى مراجعة مخطط',
  'transmittal.add': 'أرسل مخططات', 'transmittal.ack': 'سجّل استلام مخططات', 'transmittal.void': 'ألغى كتاب إرسال',
  'material.request': 'طلب مواد من المخزن', 'material.decide': 'سجّل قرار المخزن على طلب مواد', 'material.issue': 'صرف مواد للمشروع',
  'material.receive': 'أكد استلام مواد بالموقع', 'material.issue_void': 'ألغى دفعة مواد', 'material.cancel': 'ألغى طلب مواد', 'material.close': 'أغلق طلب مواد',
  'purchase.order': 'سجّل أمر شراء', 'purchase.receive': 'استلم من أمر شراء', 'purchase.receive_void': 'ألغى استلاماً من أمر شراء',
  'purchase.cancel': 'ألغى أمر شراء', 'purchase.close': 'أغلق أمر شراء',
  'safety.event': 'سجّل حادث سلامة', 'safety.action': 'أضاف إجراء سلامة', 'safety.action_done': 'نفّذ إجراء سلامة', 'safety.action_void': 'ألغى إجراء سلامة',
  'safety.close': 'أغلق حادث سلامة', 'safety.void': 'ألغى حادث سلامة', 'safety.talk': 'سجّل حديث توعية', 'safety.talk_void': 'ألغى حديث توعية',
  'test.add': 'سجّل قياسات', 'test.void': 'ألغى قياساً',
  'crew.assign': 'حجز فرقة بالموقع', 'crew.cancel': 'ألغى أيام فرقة',
  'project.import': 'استورد من ملف',
  'payable.add': 'سجّل فاتورة مورد', 'payable.pay': 'دفع لمورد', 'payable.pay_void': 'ألغى دفعة لمورد', 'payable.void': 'ألغى فاتورة مورد',
  'weekly.issue': 'أصدر التقرير الأسبوعي', 'weekly.void': 'ألغى تقريراً أسبوعياً',
  'permit.add': 'سجّل رخصة', 'permit.submit': 'قدّم طلب رخصة', 'permit.decide': 'سجّل قرار جهة رسمية', 'permit.void': 'ألغى رخصة',
  'handover_doc.add': 'أضاف بنداً لملف التسليم', 'handover_doc.starter': 'أضاف القائمة المعتادة لملف التسليم', 'handover_doc.receive': 'استلم بند تسليم',
  'handover_doc.deliver': 'سلّم بنداً للزبون', 'handover_doc.waive': 'أعفى بند تسليم', 'handover_doc.void': 'ألغى بند تسليم',
  'meeting.add': 'سجّل محضر اجتماع', 'meeting.action': 'أضاف قرار اجتماع', 'meeting.action.close': 'أغلق قرار اجتماع', 'meeting.void': 'ألغى محضر اجتماع',
  'party.rate': 'قيّم مقاولاً أو مورداً', 'party.rate.void': 'ألغى تقييماً',
  'sale.commission': 'صرف عمولة وسيط', 'sale.transfer': 'سجّل تنازل عن وحدة',
  'sale.add': 'باع وحدة', 'sale.deliver': 'سلّم وحدة', 'sale.cancel': 'فسخ عقد بيع', 'receipt.add': 'قبض قسط', 'receipt.void': 'ألغى سند قبض',
}
export const TRADE: Record<string, string> = { general: 'مقاول عام', civil: 'مدني وإنشائي', electrical: 'كهرباء', solar: 'طاقة شمسية', mechanical: 'ميكانيك وتكييف', plumbing: 'صحيات', finishing: 'إكساء', steel: 'حديد وهياكل', supplier: 'مورد مواد', other: 'أخرى' }
export const SUB_ST: Record<string, string> = { active: 'سارٍ', completed: 'منتهي', terminated: 'مفسوخ' }
export const RATE_KIND: Record<string, string> = { material: 'مادة', labor: 'عمالة', equipment: 'معدة', subcontract: 'باطن', other: 'أخرى' }
export type BoqRate = { id: string; kind: string; description: string; unit: string; qtyPerUnit: number; rate: number; wastePct: number; lineCost: number; createdByName: string; createdAt: string }
export type BoqAnalysis = { item: Boq; lines: BoqRate[]; calc: { byKind: Record<string, number>; direct: number; cost: number; price: number } }
export const CERT_ST: Record<string, string> = { draft: 'مسودة', approved: 'معتمد', paid: 'مصروف' }
export const BOND_KIND: Record<string, string> = { bid: 'دخول مناقصة', performance: 'حسن تنفيذ', advance: 'دفعة مقدمة', retention: 'محتجز', other: 'آخر' }
export const BOND_DIR: Record<string, string> = { given: 'معطى للزبون', received: 'مستلم من مقاول' }
export const riskTone = (score: number) => (score >= 15 ? '#e0245e' : score >= 8 ? '#8b0f3a' : '#0e7490')

// ═══ بيع الوحدات ═══
export type SaleUnit = {
  id: string; code: string; block: string | null; floor: number | null; kind: string; area: number | null; rooms: number | null; facing: string | null; basePrice: number; notes: string | null
  status: 'available' | 'reserved' | 'sold' | 'delivered'; resId: string | null; resBuyer: string | null; resDeposit: number | null; resExpires: string | null
  saleId: string | null; saleBuyer: string | null; salePrice: number | null; openPunch: number
}
export type SaleReceipt = { id: string; amount: number; paidOn: string; method: string; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null }
export type Installment = {
  id: string; saleId: string; seq: number; label: string; dueKind: 'date' | 'milestone'; dueDate: string | null; taskId: string | null; taskName: string | null; taskProgress: number | null
  amount: number; paid: number; lateDays: number; receipts: SaleReceipt[]
}
export type Sale = {
  id: string; code: string; unitId: string; unitCode: string; buyerName: string; buyerPhone: string | null; price: number; saleDate: string; brokerName: string | null; brokerPct: number
  status: 'active' | 'cancelled'; deliveredOn: string | null; deliveryNote: string | null; cancelReason: string | null; note: string | null; collected: number; overdue: number; installments: Installment[]
  brokerDuePct: number; brokerPaidAt: string | null; commission: number; commissionDue: boolean
  transfers: { id: string; fromName: string; toName: string; fee: number; transferredOn: string; note: string | null; createdByName: string }[]
}
export type DueRow = { projectId: string; projectCode: string; saleCode: string; unitCode: string; buyerName: string; buyerPhone: string | null; label: string; dueDate: string; left: number; lateDays: number }
export type Reservation = { id: string; unitId: string; unitCode: string; buyerName: string; buyerPhone: string | null; deposit: number; expiresOn: string; status: string; closeNote: string | null; note: string | null; createdByName: string; createdOn: string }
export type SalesDetail = { units: SaleUnit[]; sales: Sale[]; reservations: Reservation[]; totals: Record<string, number> }
export type SalesRow = { projectId: string; code: string; name: string; units: number; sold: number; reserved: number; value: number; collected: number; overdue: number; due30: number }
export const UNIT_KIND: Record<string, string> = { apartment: 'شقة', house: 'بيت', villa: 'فيلا', shop: 'محل', office: 'مكتب', land: 'قطعة أرض', other: 'أخرى' }
export const UNIT_ST: Record<string, string> = { available: 'متاحة', reserved: 'محجوزة', sold: 'مبيوعة', delivered: 'مسلّمة' }
export const RES_ST: Record<string, string> = { active: 'فعّال', converted: 'تحوّل لبيع', expired: 'انتهى', cancelled: 'ملغي' }
export const PAY_METHOD: Record<string, string> = { cash: 'نقد', transfer: 'تحويل', cheque: 'صك' }

// ═══ سجل الموقع ═══
export type SiteKind = 'inspection' | 'ncr' | 'punch' | 'hse' | 'rfi'
export type SiteItem = {
  id: string; kind: SiteKind; code: string; title: string; description: string | null; location: string | null
  taskId: string | null; taskName: string | null; unitId: string | null; unitCode: string | null; subcontractId: string | null; subName: string | null
  parentId: string | null; parentCode: string | null; responsible: string | null; severity: 'low' | 'medium' | 'high' | 'critical'; dueDate: string | null; lateDays: number
  dlp: boolean
  status: 'open' | 'in_progress' | 'closed' | 'cancelled'; result: 'pass' | 'fail' | null; rootCause: string | null; action: string | null; answer: string | null
  closeNote: string | null; closedAt: string | null; closedByName: string | null; raisedById: string; raisedByName: string; createdAt: string
  checksTotal: number; checksDone: number; checksFail: number
}
export type SiteDetail = { items: SiteItem[]; summary: Record<SiteKind, { open: number; overdue: number; closed: number; critical: number }> }
export const SITE_KIND: Record<SiteKind, string> = { inspection: 'طلب فحص', ncr: 'عدم مطابقة', punch: 'نواقص', hse: 'سلامة', rfi: 'استفسار' }
export const SITE_HINT: Record<SiteKind, string> = {
  inspection: 'قبل الصب، قبل الغلق، قبل التشغيل — يُغلق بمقبول أو مرفوض، والمرفوض يفتح عدم مطابقة تلقائياً',
  ncr: 'شغل مخالف للمخطط أو المواصفة — يُغلق بالإجراء التصحيحي، ويغلقه شخص غير الذي فتحه',
  punch: 'نقص قبل التسليم — النقص الحرج المفتوح على وحدة يمنع تسليمها. وبعد تسليم المشروع أو الوحدة، يُعلَّم النقص «عيب ضمان» تلقائياً حتى تنتهي فترة الضمان',
  hse: 'حادث أو شبه حادث أو ملاحظة سلامة — تسجيل ومتابعة، بلا غرامات',
  rfi: 'سؤال من الموقع للتصميم — يُغلق بالجواب',
}
export const SEVERITY: Record<string, string> = { low: 'منخفضة', medium: 'متوسطة', high: 'عالية', critical: 'حرجة' }
export const SITE_ST: Record<string, string> = { open: 'مفتوح', in_progress: 'قيد المعالجة', closed: 'مغلق', cancelled: 'ملغي' }

// ═══ الاختصاصات ومكتبة القوالب (الوحدة ١٣) — المكتبة تأتي من الخادم ═══
export type TplPhase = { code: string; name: string }
export type TplItem = { code: string; section: string; description: string; unit: string }
export type Discipline = { key: string; name: string; icon: string; prefix: string; phases: TplPhase[]; items: TplItem[] }

// ═══ كشوف الذرعة (الوحدة ١٤) ═══
export type Measure = { id: string; boqItemId: string; measDate: string; location: string; count: number; length: number | null; width: number | null; height: number | null; qty: number; note: string | null; status: 'draft' | 'approved' | 'rejected' | 'voided'; createdById: string; createdByName: string; decidedByName: string | null; decidedAt: string | null; decisionNote: string | null }
export type MeasureSheet = { item: Boq; measures: Measure[]; approved: number; pending: number }
export const MEASURE_ST: Record<string, string> = { draft: 'مسودة — بانتظار الاعتماد', approved: 'معتمد', rejected: 'مرفوض', voided: 'ملغى' }

// ═══ التقديمات واعتماد المواد (الوحدة ١٥) ═══
export type Submittal = { id: string; seq: number; revision: number; parentId: string | null; kind: string; discipline: string | null; title: string; reviewer: string | null; submittedOn: string; dueDate: string | null; status: string; reply: string | null; repliedOn: string | null; createdByName: string; decidedByName: string | null; superseded: boolean; overdue: boolean }
export const SUB_KIND: Record<string, string> = { material: 'مادة', shop_drawing: 'مخطط ورشي', method: 'طريقة عمل', sample: 'نموذج', other: 'أخرى' }
export const SUBM_ST: Record<string, string> = { submitted: 'بانتظار الرد', approved: 'معتمد', approved_noted: 'معتمد بملاحظات', rejected: 'مرفوض', resubmit: 'إعادة تقديم', cancelled: 'ملغى' }

// ═══ 📋 التقرير اليومي الكامل (الموجة الثانية ١٦) ═══
export type LogLine = {
  id: string; logId: string; logDate: string; kind: 'crew' | 'equipment' | 'stoppage'; category: string; label: string
  partyId: string | null; partyName: string | null; qty: number | null; hours: number; note: string | null; createdByName: string
}
export type DailyDay = { date: string; logId: string | null; workers: number; headcount: number; manHours: number; equipHours: number; stopHours: number; byTrade: Record<string, number> }
export type DailyAgg = { label: string; hours: number; count: number }
export type DailyReport = {
  from: string; to: string; lines: LogLine[]; days: DailyDay[]; trades: DailyAgg[]; equipment: DailyAgg[]; stoppages: DailyAgg[]
  totals: { manHours: number; equipHours: number; stopHours: number; peakCrew: number; logDays: number }
}
export const LOG_KIND: Record<LogLine['kind'], string> = { crew: 'عمالة', equipment: 'معدات', stoppage: 'توقفات' }
export const LOG_CAT: Record<LogLine['kind'], Record<string, string>> = {
  crew: { own: 'كادرنا', sub: 'مقاول باطن' },
  equipment: { owned: 'مملوكة', rented: 'مؤجرة' },
  stoppage: {
    weather: 'الطقس', materials: 'نقص مواد', design: 'تصميم أو مخططات', client: 'الزبون أو الاستشاري', permits: 'موافقات وتصاريح',
    safety: 'سلامة', equipment: 'عطل معدات', labour: 'نقص عمالة', power: 'انقطاع كهرباء', other: 'أخرى',
  },
}
export const daysAgo = (n: number) => new Date(Date.now() + 3 * 3600_000 - n * 86400_000).toISOString().slice(0, 10)

// ═══ 🚜 سجل المعدات والآليات (الموجة الثانية ١٧) ═══
export type Equipment = {
  id: string; code: string; name: string; kind: string; ownership: 'owned' | 'rented'; partyId: string | null; partyName: string | null
  serial: string | null; hourlyCost: number; note: string | null; retiredAt: string | null; retireReason: string | null
  hoursMonth: number; costMonth: number; hoursTotal: number; costTotal: number; lastUse: string | null; lastProject: string | null
}
export type EquipmentUse = {
  id: string; equipmentId: string; code: string; name: string; projectId: string; projectName: string
  useDate: string; hours: number; rate: number; amount: number; note: string | null; createdByName: string
}
export const OWNERSHIP: Record<Equipment['ownership'], string> = { owned: 'مملوكة', rented: 'مؤجرة' }

// ═══ قوائم فحص الجودة ITP (الموجة الثانية ١٨) ═══
export type ChecklistItem = { id: string; seq: number; text: string; holdPoint: boolean; fails: number; checked: number; retired: boolean; retireReason: string | null }
export type Checklist = {
  id: string; code: string; trade: string; title: string; note: string | null; retiredAt: string | null; retireReason: string | null
  uses: number; passed: number; failed: number; items: ChecklistItem[]
}
export type CheckResult = 'pass' | 'fail' | 'na'
export type InspectionCheck = {
  id: string; checklistId: string; listCode: string; listTitle: string; trade: string; seq: number; text: string; holdPoint: boolean
  result: CheckResult | null; note: string | null; checkedByName: string | null; checkedAt: string | null
}
export type Quality = {
  trades: { trade: string; total: number; open: number; passed: number; failed: number }[]
  topFail: { text: string; list: string; count: number; last: string }[]
  ncrOpen: number
}
export const CHECK_RESULT: Record<CheckResult, string> = { pass: 'مطابق', fail: 'غير مطابق', na: 'لا ينطبق' }
