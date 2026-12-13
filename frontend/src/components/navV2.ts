import type { DisplayNavItem, NavContext } from './navTree'

// ═══ المرحلة ٣ (12-10): القائمة بترتيب v2 ═══
//
// نفس أقسام v2 الثابتة (web/src/lib/pages.ts بفرع v2): «أنا» ثم «لوحة الإدارة» بتسعة أقسام
// بترتيب ثابت. الصلاحية تُظهر البند أو تخفيه فقط، ولا تغيّر الترتيب أبداً.
//
// ⚠️ عرض فقط: المدخل لازم يكون مفلتراً بالصلاحيات (prune) قبل ما يوصل هنا. هذا الملف ما
// يفتح ولا يقيّد شيئاً — يعيد ترتيب البنود الظاهرة ويعطيها أسماءها بالفصحى. والبند الظاهر الي
// ما إله مكان بالخريطة ينحط بقسم «أخرى» بالنهاية، فماكو بند يختفي على أحد.

export type V2Group = 'me' | 'inbox' | 'bookings' | 'lines' | 'projects' | 'materials' | 'money' | 'people' | 'eval' | 'system' | 'other'

export const V2_GROUPS: { key: V2Group; label: string; icon: string }[] = [
  { key: 'me', label: 'أنا', icon: '👤' },
  // (دازاي 12-11) «بدل الوارد والإعلانات يصير مكتب الإدارة وبداخله التفاصيل»
  { key: 'inbox', label: 'مكتب الإدارة', icon: '🏛️' },
  // (دازاي 12-11) «نفس الترتيب بالضبط… بس أسماء الخيارات تصير أسماء الوحدات القديمة»: كل قسم باسم
  // الوحدة القديمة الي أغلب بنوده منها. «النظام والصلاحيات» ما إله وحدة قديمة، فبقى باسمه.
  { key: 'bookings', label: 'الحجوزات والتنسيق', icon: '📅' },
  { key: 'lines', label: 'التقنيين والخدمات', icon: '🧩' },
  { key: 'projects', label: 'إدارة المشاريع', icon: '🏗️' },
  { key: 'materials', label: 'العُدد والمركبات', icon: '📦' },
  { key: 'money', label: 'الحسابات', icon: '💰' },
  { key: 'people', label: 'إدارة الكوادر', icon: '👥' },
  { key: 'eval', label: 'مراقبة الوحدات', icon: '⭐' },
  { key: 'system', label: 'النظام والصلاحيات', icon: '⚙️' },
  { key: 'other', label: 'أخرى', icon: '📁' },
]

type Entry = { group: V2Group; order: number; label: string }
const e = (group: V2Group, order: number, label: string): Entry => ({ group, order, label })

// المسار ← القسم والترتيب والاسم بالفصحى. الترتيب يتبع أرقام v2 حيث للصفحة نظير هناك.
export const V2_MAP: Record<string, Entry> = {
  // ── أنا ──
  '/my-tasks': e('me', 12, '🔧 مهام الميدان'),
  '/my-handovers': e('me', 12.1, '🛠️ حجوزاتي المسلَّمة'),
  '/handover-invoices': e('me', 12.2, '🧾 فواتير حجوزاتي المرحَّلة'),
  '/my-paperwork': e('me', 12.3, '📄 أوراق حجوزاتي السابقة'),
  '/leader-invoices/new?service=1': e('me', 12.4, '🛰️ فاتورة خدمة'),
  '/my-work': e('me', 12.5, '✅ مهامي وإنجازاتي'),
  '/work-reports': e('me', 12.6, '📝 تقرير خدمة'),
  '/tool-custody': e('me', 13, '🧰 عهدة الأدوات'),
  '/my-inventory': e('me', 13.1, '📋 جرد عهدتي'),
  '/attendance': e('me', 15, '🕘 دوامي'),
  '/leaves': e('me', 15.5, '🗓️ الإجازات'),
  '/remote-hours': e('me', 16, '🏠 ساعات العمل من المنزل'),
  '/my-projects': e('me', 17, '📥 المشاريع الموجَّهة إليّ'),
  '/tech-projects': e('me', 17.1, '🏗️ مشاريعي'),
  '/my-expenses': e('me', 18, '🧾 مصاريفي'),
  '/my-org': e('me', 20, '🪪 منصبي'),
  '/approvals': e('me', 20.5, '✅ موافقاتي'),
  '/my-ranking': e('me', 23, '⭐ تقييمي'),
  '/manager-requests': e('me', 27, '📨 طلب إلى المدير'),
  '/gps/employee': e('me', 37, '📍 لوحة الـGPS الخاصة بي'),
  '/car-wash': e('me', 38.5, '🧽 غسل السيارات'),

  // ── مكتب الإدارة ──
  '/org/desk': e('inbox', 2.24, '🏛️ لوحة الإدارات'),
  // (دازاي 12-11) خيار واحد «الخطط» وبداخله تختار خطة أي إدارة
  '/org/plans': e('inbox', 2.25, '📋 الخطط'),
  '/bot-reports': e('inbox', 2.3, '📩 بلاغات الموظفين'),

  // ── الحجوزات والزبائن ──
  '/bookings': e('bookings', 29, '📋 الحجوزات'),
  '/tech-bookings': e('bookings', 29.5, '🛠️ حجوزات التقنيين'),
  '/quotations': e('bookings', 29.75, '🧾 عروض الأسعار'),
  '/customers': e('bookings', 30, '👥 الزبائن'),
  '/vip-customers': e('bookings', 30.1, '⭐ كبار الشخصيات'),
  '/customer-app': e('bookings', 30.2, '📱 تطبيق الزبائن'),
  '/bookings-archive': e('bookings', 30.3, '🗃️ أرشيف الحجوزات'),
  '/sales-opportunities': e('bookings', 30.4, '💡 فرص البيع'),
  '/quality-desk': e('bookings', 31, '⭐ مكتب الجودة'),
  '/quality': e('bookings', 31.01, '📝 مراجعة تقارير العمل'),
  '/work-reports-review': e('bookings', 31.02, '📝 مراجعة تقارير العمل (الوحدة)'),
  '/revisits': e('bookings', 31.1, '🔁 زيارات الإعادة'),
  '/rework': e('bookings', 31.11, '🔧 الخطأ الفني وتصحيحه'),
  '/device-maintenance': e('bookings', 31.17, '🔧 صيانة الأجهزة'),
  '/mgmt-services': e('bookings', 32, '🛠️ إدارة الخدمات'),
  '/service-managers': e('bookings', 32.1, '👷 مسؤولو الخدمات'),
  '/network-prices': e('bookings', 32.2, '🏷️ أسعار الشبكات'),
  '/service-invoice-options': e('bookings', 32.3, '🧾 تفاصيل فاتورة الخدمات (تجريبي)'),
  '/service-studies': e('bookings', 32.4, '🧪 دراسات الخدمات'),
  '/reports-desk': e('bookings', 33, '📑 تقارير الحجوزات والمشاريع'),
  '/crew-bookings-audit': e('bookings', 33.1, '🔍 تدقيق تنسيق الحجوزات'),
  '/tech-contact-reports': e('bookings', 33.2, '☎️ تقارير اتصال التقنيين'),
  '/missions': e('bookings', 33.3, '🧭 تتبع المهام'),
  '/field-map': e('bookings', 33.4, '🗺️ خريطة الميدان'),
  '/late-audit': e('bookings', 33.5, '🔍 فحص المتأخرات'),

  // ── الـGPS والطاقة الشمسية والتصاميم ──
  '/gps': e('lines', 31.2, '📡 نظام الـGPS'),
  '/gps/requests-hub': e('lines', 31.3, '📥 طلبات الـGPS'),
  '/gps/purchase': e('lines', 31.31, '🛒 طلب GPS جديد'),
  '/gps/delivery': e('lines', 31.32, '📦 تسليم أجهزة الـGPS'),
  '/gps/renewal': e('lines', 31.33, '🔄 طلب تجديد GPS'),
  '/gps/maintenance-request': e('lines', 31.34, '🔧 طلب صيانة GPS'),
  '/gps/follow-up': e('lines', 31.4, '☎️ متابعة تجديد الاشتراكات'),
  '/solar': e('lines', 31.7, '☀️ الطاقة الشمسية'),
  '/solar-inquiries': e('lines', 31.71, '📞 استفسارات الطاقة الشمسية'),
  '/owner-settings-solar': e('lines', 31.8, '⚙️ أسعار الطاقة الشمسية'),
  '/design-sets': e('lines', 32, '🏗️ مجموعة التصاميم'),
  '/plan-sets': e('lines', 32.1, '📐 مجموعة المخططات'),
  '/design-forms': e('lines', 32.3, '📝 استمارة التصميم'),
  '/design-forms/quick-add': e('lines', 32.31, '➕ إضافة سؤال إلى الاستمارة'),
  '/design-gallery': e('lines', 32.4, '🎨 معرض التصاميم'),
  '/media': e('lines', 32.5, '📸 مشاريع التصوير'),

  // ── المشاريع ──
  '/projects': e('projects', 54, '🏗️ المشاريع'),
  '/projects?add=1': e('projects', 54.1, '➕ إضافة مشروع جديد'),
  '/project-payments': e('projects', 55, '💰 أموال المشاريع'),
  '/project-statistics': e('projects', 55.5, '📊 إحصائيات المشاريع'),
  '/staff-requests': e('projects', 56, '👷 طلبات الكادر'),
  '/checklists': e('projects', 56.5, '✅ الكشوفات'),
  '/project-work-types': e('projects', 57.5, '⚙️ أنواع الأعمال'),
  '/products': e('projects', 57.6, '📦 المنتجات'),
  '/tech-products': e('projects', 57.7, '📦 المنتجات والمعارض'),
  '/tech-content': e('projects', 57.8, '📚 المحتوى التقني'),
  '/decor-rates': e('projects', 57.9, '🪚 أسعار الديكور'),

  // ── المواد والمركبات والأجهزة ──
  '/inventory': e('materials', 45, '🔧 جرد الأدوات'),
  '/store-tools': e('materials', 46, '🏬 أدوات المخزن'),
  '/procurement': e('materials', 48, '🛒 طلبات المواد'),
  '/suppliers': e('materials', 49, '🏭 الموردون'),
  '/stock': e('materials', 49.5, '📦 المخزن'),
  '/tech-suppliers': e('materials', 51, '🛠️ موردو التقنيين'),
  '/supplier-relations': e('materials', 51.5, '🤝 العلاقات مع الموردين'),
  '/vehicles': e('materials', 55, '🚗 إدارة المركبات'),
  '/vehicle-drivers': e('materials', 55.1, '🪪 السائقون وبطاقات الوقود'),
  '/vehicle-tracking': e('materials', 55.2, '📍 متابعة المركبات'),
  '/fleet-dashboard': e('materials', 55.3, '📊 لوحة الأسطول'),
  '/vehicle-bookings': e('materials', 55.4, '📅 حجز المركبات'),
  '/vehicle-missions': e('materials', 55.5, '🧭 مهمات المركبات'),
  '/it-assets': e('materials', 60, '🖥️ جرد الأجهزة'),
  '/it-stats': e('materials', 60.1, '📊 إحصائيات تقنية المعلومات'),

  // ── الأموال والرواتب ──
  '/finance-desk': e('money', 57.9, '🧾 التدقيق والصندوق الدوّار'),
  '/accountant-desk': e('money', 57.95, '🧾 مكتب المحاسب'),
  '/finance': e('money', 58, '📊 تدقيق الحسابات'),
  '/daily-audit': e('money', 58.1, '📅 التدقيق اليومي'),
  '/leader-invoices': e('money', 58.5, '🧾 فواتير قادة الفرق'),
  '/cost-calc': e('money', 58.7, '🧮 حساب الكلفة'),
  '/leader-invoices/new': e('money', 58.71, '🧮 فاتورة جديدة'),
  '/gps-install-costs': e('money', 58.8, '🔧 تكاليف التركيب'),
  '/credits': e('money', 59, '⏳ الآجل'),
  '/audit-issues': e('money', 61, '🚩 بلاغات أخطاء التدقيق'),
  '/expenses': e('money', 63, '💸 إدارة المصاريف'),
  '/revolving-fund': e('money', 64, '👛 الصندوق الدوّار'),
  '/vouchers': e('money', 65, '📤 سندات الصرف'),
  '/owner-costs': e('money', 68, '💼 الرواتب والتكاليف والأهداف'),

  // ── الموظفون والدوام ──
  '/staff-management-desk': e('people', 10, '👥 إدارة الموظفين'),
  '/mgmt-employees': e('people', 10.1, '👥 الموظفون'),
  '/employee-dossier': e('people', 11, '📂 ملف الموظف'),
  '/staff-reports': e('people', 12, '🧾 تقارير الموظفين'),
  '/training-center': e('people', 31.25, '🎯 مركز التدريب'),
  '/work-schedule': e('people', 40, '🕘 جدول الدوام'),
  '/staff-leaves': e('people', 42, '🏖️ إجازات الموظفين'),
  '/company-time': e('people', 43, '⏳ وقت الموظفين في الشركة'),
  '/discipline-record': e('people', 44, '📒 سجل الانضباط الوظيفي'),
  '/deductions': e('people', 44.5, '📏 قواعد الخصم'),
  '/workplace-issues': e('people', 45, '🤝 المشكلات الوظيفية'),
  '/peer-voice': e('people', 46, '🗣️ صوت الموظفين'),
  '/action-plans': e('people', 47, '🛡️ معالجة الحالات الحرجة'),
  '/stats-management': e('people', 48, '📊 الإحصائيات'),
  '/weekly-report': e('people', 49, '📊 التقرير الأسبوعي'),

  // ── التقييم والرقابة ──
  '/monitor-desk': e('eval', 69, '🗂️ مكتب المراقب'),
  '/staff-score': e('eval', 70, '🏆 تصنيف المدراء والموظفين'),
  '/org/directors-ranking': e('eval', 71, '🏛️ تصنيف القيادة'),
  '/org/score-monitor': e('eval', 72, '🔍 مراقبة التقييم'),
  '/achievements': e('eval', 73, '📋 الإنجازات'),
  '/matrix/decisions': e('eval', 74, '🤖 صندوق قرارات ماتركس'),
  '/duplicate-review': e('eval', 75, '🤖 ماتركس: التكرار'),
  '/matrix-selfcheck': e('eval', 76, '🧪 فحص دقة ماتركس'),
  '/ai-insights': e('eval', 77, '🧠 مؤشرات الذكاء الاصطناعي'),

  // ── النظام والصلاحيات ──
  '/secretary': e('system', 1.5, '🗂️ إيريس'),
  '/ai-agents': e('system', 2, '🤖 وكلاء الذكاء'),
  '/ai-suggestions': e('system', 2.1, '🧠 اقتراحات الذكاء'),
  '/formulas': e('system', 19, '🧮 المعادلات'),
  '/org': e('system', 20, '🏛️ الهيكل والمناصب'),
  '/core-matrix': e('system', 55, '🏴‍☠️ مصفوفة الصلاحيات'),
  '/owner-grants': e('system', 56, '👑 صلاحياتي لمدير النظام'),
  '/audit-log': e('system', 65, '🔎 سجل التدقيق'),
  '/core-admin': e('system', 90, '🗄️ لوحة مدير النظام'),
  '/privacy-policy': e('system', 99, '🔒 سياسة الخصوصية'),
}

// بنود تبقى بأعلى القائمة كما هي (الرئيسية، ومكتب المدير بدلها لمدير النظام)
const TOP = new Set(['/', '/?board=desk'])

// الاسم المتغيّر حسب الشخص (labelFor) — نسخته بالفصحى
const DYNAMIC: Record<string, string> = {
  '🧾 فواتير خدماتي': '🧾 فواتير خدماتي',
  '➕ إضافة مشروع': '➕ إضافة مشروع',
}

const unitOf = (to: string) => decodeURIComponent(to.split('unit=')[1] ?? '')

/** مفتاح القسم لمسار (لفتح القسم الي بيه الصفحة الحالية تلقائياً). */
export function v2GroupForPath(path: string): string | undefined {
  const clean = path.split('?')[0].replace(/\/+$/, '') || '/'
  let best: { len: number; group: V2Group } | undefined
  for (const [to, entry] of Object.entries(V2_MAP)) {
    const p = to.split('?')[0]
    if ((clean === p || clean.startsWith(p + '/')) && (!best || p.length > best.len)) best = { len: p.length, group: entry.group }
  }
  if (!best && clean.startsWith('/org/desk/')) return groupKey('inbox')
  return best ? groupKey(best.group) : undefined
}

const groupKey = (g: V2Group) => `/v2-nav/${g}`

/** يعيد ترتيب البنود الظاهرة بأقسام v2. unitLabel: اسم الوحدة لبند «خطة الوحدة». */
export function organizeV2Navigation(
  items: DisplayNavItem[],
  ctx: NavContext,
  unitLabel: (unitId: string) => string | undefined,
): DisplayNavItem[] {
  const top: DisplayNavItem[] = []
  const buckets = new Map<V2Group, { item: DisplayNavItem; order: number }[]>()
  const seen = new Set<string>()
  const unitPlans: { item: DisplayNavItem; name?: string }[] = []
  const put = (group: V2Group, order: number, item: DisplayNavItem) => {
    if (!buckets.has(group)) buckets.set(group, [])
    buckets.get(group)!.push({ item, order })
  }
  const walk = (list: DisplayNavItem[]) => {
    for (const raw of list) {
      if (raw.divider) continue
      if (raw.children) {
        walk(raw.children)
        continue
      }
      if (seen.has(raw.to)) continue
      seen.add(raw.to)
      const computed = raw.labelFor ? raw.labelFor(ctx) : raw.label
      const base: DisplayNavItem = { ...raw, labelFor: undefined, children: undefined }
      if (TOP.has(raw.to)) {
        top.push(base)
        continue
      }
      if (raw.to.startsWith('/org/desk/') && raw.to.includes('unit=')) {
        unitPlans.push({ item: base, name: unitLabel(unitOf(raw.to)) })
        continue
      }
      const entry = V2_MAP[raw.to]
      if (!entry) {
        put('other', 999, { ...base, label: DYNAMIC[computed] ?? computed })
        continue
      }
      put(entry.group, entry.order, { ...base, label: raw.labelFor ? (DYNAMIC[computed] ?? entry.label) : entry.label })
    }
  }
  walk(items)
  // (دازاي 12-11) خيار واحد «📋 الخطط»: من يرى «الخطط» (كل الإدارات) لا يرى خطط الوحدات منفردة،
  // ومن عنده خطة وحدة واحدة فقط يراها باسم «الخطط». أكثر من خطة بلا الشاشة العامة: كل واحدة باسمها.
  if (!seen.has('/org/plans') && unitPlans.length === 1) put('inbox', 2.25, { ...unitPlans[0].item, label: '📋 الخطط' })
  else if (!seen.has('/org/plans')) for (const p of unitPlans) put('inbox', 2.26, { ...p.item, label: `📋 خطة ${p.name ?? 'الوحدة'}` })
  const groups: DisplayNavItem[] = V2_GROUPS.flatMap((g) => {
    const list = buckets.get(g.key)
    if (!list?.length) return []
    list.sort((a, b) => a.order - b.order || a.item.label.localeCompare(b.item.label, 'ar'))
    return [{ to: groupKey(g.key), label: g.label, icon: g.icon, granted: false, children: list.map((x) => x.item) }]
  })
  return [
    { to: '/nav-main-label', label: 'التنقل الرئيسي', icon: null, divider: true, plain: true, granted: false },
    ...top,
    ...groups,
  ]
}
