import type { DisplayNavItem, NavContext } from './navTree'

// ═══ المرحلة ٣ (12-10): القائمة بترتيب v2 ═══
//
// «أنا» ثم «مكتب الإدارة» ثم الوحدات الـ١٥ (دازاي 12-13) ثم «النظام والصلاحيات»، بترتيب ثابت. الصلاحية تُظهر البند أو تخفيه فقط، ولا تغيّر الترتيب أبداً.
//
// ⚠️ عرض فقط: المدخل لازم يكون مفلتراً بالصلاحيات (prune) قبل ما يوصل هنا. هذا الملف ما
// يفتح ولا يقيّد شيئاً — يعيد ترتيب البنود الظاهرة ويعطيها أسماءها بالفصحى. والبند الظاهر الي
// ما إله مكان بالخريطة ينحط بقسم «أخرى» بالنهاية، فماكو بند يختفي على أحد.

export type V2Group = 'me' | 'inbox' | 'eval' | 'money' | 'oversight' | 'auditing' | 'materials' | 'people' | 'bookings' | 'lines' | 'training' | 'projects' | 'design' | 'quality' | 'procurement' | 'pr' | 'it' | 'system' | 'other'

// (دازاي 12-11) «بدل الوارد والإعلانات يصير مكتب الإدارة وبداخله التفاصيل».
// (دازاي 12-13) «الوحدات الي جانن ضاهرات رجعهن وضيف بداخل كل وحده الشغل الي يخصها»: بعد «أنا»
// و«مكتب الإدارة» تجي الوحدات الـ١٥ بترتيب القائمة السابقة (orgNavigationGroups بـnavTree)، وكل شاشة
// داخل وحدتها. المفاتيح القديمة (bookings/money/…) بقت لنفس الوحدات حتى ما ينقفل قسم مفتوح عند أحد.
export const V2_GROUPS: { key: V2Group; label: string; icon: string }[] = [
  { key: 'me', label: 'أنا', icon: '👤' },
  { key: 'inbox', label: 'مكتب الإدارة', icon: '🏛️' },
  { key: 'eval', label: 'مراقبة الوحدات', icon: '👁️' },
  { key: 'money', label: 'الحسابات', icon: '💰' },
  { key: 'oversight', label: 'الرقابة', icon: '🛡️' },
  { key: 'auditing', label: 'التدقيق', icon: '🔍' },
  { key: 'materials', label: 'العُدد والمركبات', icon: '🚗' },
  { key: 'people', label: 'إدارة الكوادر', icon: '👥' },
  { key: 'bookings', label: 'الحجوزات والتنسيق', icon: '📅' },
  { key: 'lines', label: 'التقنيين والخدمات', icon: '🧩' },
  { key: 'training', label: 'التدريب', icon: '🎯' },
  { key: 'projects', label: 'إدارة المشاريع', icon: '🏗️' },
  { key: 'design', label: 'التصميم', icon: '🎨' },
  { key: 'quality', label: 'متابعة الجودة والشكاوي', icon: '⭐' },
  { key: 'procurement', label: 'المشتريات والمخزن', icon: '🛒' },
  { key: 'pr', label: 'الإعلام والعلاقات العامة', icon: '📣' },
  { key: 'it', label: 'التقنية IT', icon: '🖥️' },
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
  // (دازاي 12-14) «بمكتب المدير فدشي اسمه مقاس الوحدات»
  '/unit-measures': e('inbox', 2.245, '📏 مقاس الوحدات'),
  // (دازاي 12-11) خيار واحد «الخطط» وبداخله تختار خطة أي إدارة
  '/org/plans': e('inbox', 2.25, '📋 الخطط'),
  '/bot-reports': e('inbox', 2.3, '📩 بلاغات الموظفين'),

  // ── مراقبة الوحدات ──
  '/revisits': e('eval', 31.1, '🔁 زيارات الإعادة'),
  '/reports-desk': e('eval', 33, '📑 تقارير الحجوزات والمشاريع'),
  '/tech-contact-reports': e('eval', 33.2, '☎️ تقارير اتصال التقنيين'),
  '/field-map': e('eval', 33.4, '🗺️ خريطة الميدان'),
  '/late-audit': e('eval', 33.5, '🔍 فحص المتأخرات'),
  '/employee-dossier': e('eval', 11, '📂 ملف الموظف'),
  '/staff-reports': e('eval', 12, '🧾 تقارير الموظفين'),
  '/workplace-issues': e('eval', 45, '🤝 المشكلات الوظيفية'),
  '/peer-voice': e('eval', 46, '🗣️ صوت الموظفين'),
  '/weekly-report': e('eval', 49, '📊 التقرير الأسبوعي'),
  '/monitor-desk': e('eval', 69, '🗂️ مكتب المراقب'),
  '/staff-score': e('eval', 70, '🏆 تصنيف المدراء والموظفين'),
  '/org/directors-ranking': e('eval', 71, '🏛️ تصنيف القيادة'),
  '/org/score-monitor': e('eval', 72, '🔍 مراقبة التقييم'),
  '/achievements': e('eval', 73, '📋 الإنجازات'),
  '/matrix/decisions': e('eval', 74, '🤖 صندوق قرارات ماتركس'),
  '/matrix-selfcheck': e('eval', 76, '🧪 فحص دقة ماتركس'),
  '/ai-insights': e('eval', 77, '🧠 مؤشرات الذكاء الاصطناعي'),

  // ── الحسابات ──
  '/decor-rates': e('money', 57.9, '🪚 أسعار الديكور'),
  '/finance-desk': e('money', 57.9, '🧾 التدقيق والصندوق الدوّار'),
  '/accountant-desk': e('money', 57.95, '🧾 مكتب المحاسب'),
  '/finance': e('money', 58, '📊 تدقيق الحسابات'),
  '/daily-audit': e('money', 58.1, '📅 التدقيق اليومي'),
  '/cost-calc': e('money', 58.7, '🧮 حساب الكلفة'),
  '/leader-invoices/new': e('money', 58.71, '🧮 فاتورة جديدة'),
  '/credits': e('money', 59, '⏳ الآجل'),
  '/expenses': e('money', 63, '💸 إدارة المصاريف'),
  '/revolving-fund': e('money', 64, '👛 الصندوق الدوّار'),
  '/vouchers': e('money', 65, '📤 سندات الصرف'),
  '/owner-costs': e('money', 68, '💼 الرواتب والتكاليف والأهداف'),

  // ── الرقابة ──
  '/privacy-policy': e('oversight', 99, '🔒 سياسة الخصوصية'),

  // ── التدقيق ──
  '/crew-bookings-audit': e('auditing', 33.1, '🔍 تدقيق تنسيق الحجوزات'),
  '/leader-invoices': e('auditing', 58.5, '🧾 فواتير قادة الفرق'),
  '/audit-issues': e('auditing', 61, '🚩 بلاغات أخطاء التدقيق'),
  '/duplicate-review': e('auditing', 75, '🤖 ماتركس: التكرار'),

  // ── العُدد والمركبات ──
  '/inventory': e('materials', 45, '🔧 جرد الأدوات'),
  '/store-tools': e('materials', 46, '🏬 أدوات المخزن'),
  '/vehicles': e('materials', 55, '🚗 إدارة المركبات'),
  '/vehicle-drivers': e('materials', 55.1, '🪪 السائقون وبطاقات الوقود'),
  '/vehicle-tracking': e('materials', 55.2, '📍 متابعة المركبات'),
  '/fleet-dashboard': e('materials', 55.3, '📊 لوحة الأسطول'),
  '/vehicle-bookings': e('materials', 55.4, '📅 حجز المركبات'),
  '/vehicle-missions': e('materials', 55.5, '🧭 مهمات المركبات'),

  // ── إدارة الكوادر ──
  '/staff-management-desk': e('people', 10, '👥 إدارة الموظفين'),
  '/mgmt-employees': e('people', 10.1, '👥 الموظفون'),
  '/work-schedule': e('people', 40, '🕘 جدول الدوام'),
  '/staff-leaves': e('people', 42, '🏖️ إجازات الموظفين'),
  '/company-time': e('people', 43, '⏳ وقت الموظفين في الشركة'),
  '/discipline-record': e('people', 44, '📒 سجل الانضباط الوظيفي'),
  '/deductions': e('people', 44.5, '📏 قواعد الخصم'),
  '/action-plans': e('people', 47, '🛡️ معالجة الحالات الحرجة'),
  '/stats-management': e('people', 48, '📊 الإحصائيات'),

  // ── الحجوزات والتنسيق ──
  '/bookings': e('bookings', 29, '📋 الحجوزات'),
  '/customers': e('bookings', 30, '👥 الزبائن'),
  '/bookings-archive': e('bookings', 30.3, '🗃️ أرشيف الحجوزات'),
  '/site-photos': e('bookings', 30.35, '📸 الكادر بالموقع'),
  '/sales-opportunities': e('bookings', 30.4, '💡 فرص البيع'),
  '/missions': e('bookings', 33.3, '🧭 تتبع المهام'),

  // ── التقنيين والخدمات ──
  '/tech-bookings': e('lines', 29.5, '🛠️ حجوزات التقنيين'),
  '/device-maintenance': e('lines', 31.17, '🔧 صيانة الأجهزة'),
  '/mgmt-services': e('lines', 32, '🛠️ إدارة الخدمات'),
  '/service-managers': e('lines', 32.1, '👷 مسؤولو الخدمات'),
  '/network-prices': e('lines', 32.2, '🏷️ أسعار الشبكات'),
  '/service-invoice-options': e('lines', 32.3, '🧾 تفاصيل فاتورة الخدمات (تجريبي)'),
  '/service-studies': e('lines', 32.4, '🧪 دراسات الخدمات'),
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
  '/tech-products': e('lines', 57.7, '📦 المنتجات والمعارض'),
  '/tech-content': e('lines', 57.8, '📚 المحتوى التقني'),
  '/tech-suppliers': e('lines', 51, '🛠️ موردو التقنيين'),
  '/supplier-relations': e('lines', 51.5, '🤝 العلاقات مع الموردين'),
  '/gps-install-costs': e('lines', 58.8, '🔧 تكاليف التركيب'),

  // ── التدريب ──
  '/training-center': e('training', 31.25, '🎯 مركز التدريب'),

  // ── إدارة المشاريع ──
  '/quotations': e('projects', 29.75, '🧾 عروض الأسعار'),
  '/projects': e('projects', 54, '🏗️ المشاريع'),
  '/projects?add=1': e('projects', 54.1, '➕ إضافة مشروع جديد'),
  '/project-payments': e('projects', 55, '💰 أموال المشاريع'),
  '/project-statistics': e('projects', 55.5, '📊 إحصائيات المشاريع'),
  '/staff-requests': e('projects', 56, '👷 طلبات الكادر'),
  '/checklists': e('projects', 56.5, '✅ الكشوفات'),
  '/project-work-types': e('projects', 57.5, '⚙️ أنواع الأعمال'),
  '/products': e('projects', 57.6, '📦 المنتجات'),

  // ── التصميم ──
  '/design-sets': e('design', 32, '🏗️ مجموعة التصاميم'),
  '/plan-sets': e('design', 32.1, '📐 مجموعة المخططات'),
  '/design-forms': e('design', 32.3, '📝 استمارة التصميم'),
  '/design-forms/quick-add': e('design', 32.31, '➕ إضافة سؤال إلى الاستمارة'),
  '/design-gallery': e('design', 32.4, '🎨 معرض التصاميم'),

  // ── متابعة الجودة والشكاوي ──
  '/quality-desk': e('quality', 31, '⭐ مكتب الجودة'),
  '/quality': e('quality', 31.01, '📝 مراجعة تقارير العمل'),
  '/work-reports-review': e('quality', 31.02, '📝 مراجعة تقارير العمل (الوحدة)'),
  '/rework': e('quality', 31.11, '🔧 الخطأ الفني وتصحيحه'),

  // ── المشتريات والمخزن ──
  '/procurement': e('procurement', 48, '🛒 طلبات المواد'),
  '/suppliers': e('procurement', 49, '🏭 الموردون'),
  '/stock': e('procurement', 49.5, '📦 المخزن'),

  // ── الإعلام والعلاقات العامة ──
  '/vip-customers': e('pr', 30.1, '⭐ كبار الشخصيات'),
  '/customer-app': e('pr', 30.2, '📱 تطبيق الزبائن'),
  '/media': e('pr', 32.5, '📸 مشاريع التصوير'),

  // ── التقنية IT ──
  '/it-assets': e('it', 60, '🖥️ جرد الأجهزة'),
  '/it-stats': e('it', 60.1, '📊 إحصائيات تقنية المعلومات'),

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
}

// بنود تبقى بأعلى القائمة كما هي (الرئيسية، ومكتب المدير بدلها لمدير النظام)
const TOP = new Set(['/', '/?board=desk'])

// الاسم المتغيّر حسب الشخص (labelFor) — نسخته بالفصحى
const DYNAMIC: Record<string, string> = {
  '🧾 فواتير خدماتي': '🧾 فواتير خدماتي',
  '➕ إضافة مشروع': '➕ إضافة مشروع',
}

const unitOf = (to: string) => decodeURIComponent(to.split('unit=')[1] ?? '')

// الوحدة بالهيكل (OrgSeed) ← قسمها بالقائمة، لخطة الوحدة (نفس orgGroupUnit بـnavTree)
const UNIT_GROUP: Record<string, V2Group> = {
  'admin.monitoring': 'eval', 'admin.accounts': 'money', 'admin.oversight': 'oversight',
  'ops.audit': 'auditing', 'ops.fleet': 'materials', 'ops.staff': 'people', 'ops.bookings': 'bookings',
  'bizdev.tech': 'lines', 'bizdev.training': 'training', 'eng.projects': 'projects', 'eng.design': 'design',
  'quality.followup': 'quality', 'supply.procurement': 'procurement', 'contracts.media': 'pr', 'it.main': 'it',
}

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
  // (دازاي 12-13) ومن لا يرى «الخطط»: خطة كل وحدة أول بند داخل وحدتها (مثل 11-08 «تطلع الخطة من ضمن خيارات الوحدة»).
  if (!seen.has('/org/plans')) for (const p of unitPlans) {
    const g = UNIT_GROUP[unitOf(p.item.to)]
    if (g) put(g, 0, { ...p.item, label: '📋 خطة الوحدة' })
    else put('inbox', 2.26, { ...p.item, label: `📋 خطة ${p.name ?? 'الوحدة'}` })
  }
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
