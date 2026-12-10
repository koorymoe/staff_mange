// ═══ سجل الصفحات — المصدر الوحيد للقائمة والمسارات ═══
// كل صفحة: مسار، واسم، وقسم، و**ترتيب ثابت**، و**الفعل المطلوب** (من كتالوج السيرفر).
// القائمة تتولد من هنا: الصلاحية تخفي أو تظهر بس، وما تغيّر الترتيب أبداً.
// الصفحة اللي ما تملك فعلها = «مو موجودة» بالواجهة، والسيرفر يرفضها هم.

export type Section = 'me' | 'admin'
export const SECTIONS: { key: Section; label: string }[] = [
  { key: 'me', label: 'أنا' },
  { key: 'admin', label: 'لوحة الإدارة' },
]

// PLAN ٩ب: لوحة الإدارة بأقسام ثابتة — كل صفحة إدارة إلها قسم، والأقسام بترتيب ثابت (الصلاحية تخفي القسم الفاضي بس).
export type AdminGroup = 'inbox' | 'bookings' | 'lines' | 'projects' | 'materials' | 'money' | 'people' | 'eval' | 'system'
export const ADMIN_GROUPS: { key: AdminGroup; label: string }[] = [
  { key: 'inbox', label: '📥 الوارد والإعلانات' },
  { key: 'bookings', label: '📅 الحجوزات والزبائن' },
  { key: 'lines', label: '🧩 الـGPS والشمسية والتصاميم' },
  { key: 'projects', label: '🏗️ المشاريع' },
  { key: 'materials', label: '📦 المواد والسيارات والأجهزة' },
  { key: 'money', label: '💰 الأموال والرواتب' },
  { key: 'people', label: '👥 الموظفين والدوام' },
  { key: 'eval', label: '⭐ التقييم' },
  { key: 'system', label: '⚙️ النظام والصلاحيات' },
]

export interface PageDef {
  path: string
  label: string
  icon: string
  section: Section
  order: number
  group?: AdminGroup // لازم لصفحات الإدارة
  action: string
  // staffOnly: صفحة «أنا» للموظف بس — المالك ما إله راتب ولا ينقيّم (قاعدة ثابتة)، فما تطلع بقائمته ولا تنفتح.
  staffOnly?: boolean
}

export const PAGES: PageDef[] = [
  { path: '/me', label: 'ملفي', icon: '👤', section: 'me', order: 10, action: 'profile.view_own' },
  { path: '/me/positions', label: 'مناصبي', icon: '🪪', section: 'me', order: 20, action: 'org.my_positions' },
  { path: '/me/bookings', label: 'حجوزاتي', icon: '🧰', section: 'me', order: 12, action: 'bookings.my' },
  { path: '/me/tools', label: 'عدتي', icon: '🪛', section: 'me', order: 13, action: 'tools.my' },
  { path: '/me/purchasing', label: 'طلباتي للمواد', icon: '🛒', section: 'me', order: 14, action: 'purchasing.my' },
  { path: '/me/projects', label: 'مشاريعي', icon: '🏗️', section: 'me', order: 17, action: 'projects.assigned' },
  { path: '/me/expenses', label: 'مصاريفي', icon: '🧾', section: 'me', order: 18, action: 'finance.my_expenses' },
  { path: '/me/petty', label: 'صندوقي الدوّار', icon: '👛', section: 'me', order: 19, action: 'finance.my_petty' },
  { path: '/me/salary', label: 'راتبي', icon: '💵', section: 'me', order: 21, staffOnly: true, action: 'payroll.my' },
  { path: '/me/target', label: 'هدفي والفريق', icon: '🎯', section: 'me', order: 22, staffOnly: true, action: 'payroll.my' },
  { path: '/me/evaluation', label: 'تقييماتي', icon: '⭐', section: 'me', order: 23, action: 'evaluation.my' },
  { path: '/me/score', label: 'تقييمي الشهري', icon: '📊', section: 'me', order: 24, staffOnly: true, action: 'evaluation.my' },
  { path: '/me/attendance', label: 'دوامي', icon: '🕘', section: 'me', order: 15, action: 'attendance.my' },
  { path: '/me/remote', label: 'ساعات البيت', icon: '🏠', section: 'me', order: 16, action: 'remotehours.track' },
  { path: '/me/notifications', label: 'إشعاراتي', icon: '🔔', section: 'me', order: 25, action: 'notifications.my_inbox' },
  { path: '/me/whats-new', label: 'شنو الجديد', icon: '✨', section: 'me', order: 99, action: 'system.whats_new' },
  { path: '/me/requests', label: 'طلب للمدير', icon: '📨', section: 'me', order: 27, action: 'requests.send' },
  { path: '/me/ideas', label: 'عندي فكرة', icon: '💡', section: 'me', order: 28, action: 'ideas.submit' },
  { path: '/me/letters', label: 'كتاب رسمي', icon: '📄', section: 'me', order: 29, action: 'letters.send' },
  { path: '/me/approvals', label: 'موافقاتي', icon: '✅', section: 'me', order: 26, action: 'workflow.my_requests' },
  { path: '/me/complaints', label: 'الشكاوى اللي سجلتها', icon: '📣', section: 'me', order: 35, action: 'quality.report' },
  { path: '/me/gps', label: 'طلبات الـGPS مالتي', icon: '📡', section: 'me', order: 37, action: 'gps.request' },
  { path: '/me/trips', label: 'مشاويري', icon: '🚗', section: 'me', order: 38, action: 'fleet.use' },
  { path: '/me/wash', label: 'غسل السيارات', icon: '🧽', section: 'me', order: 38.5, action: 'fleet.wash' },
  { path: '/me/solar', label: 'استفسار طاقة شمسية', icon: '☀️', section: 'me', order: 39, action: 'solar.inquiry' },
  { path: '/me/designs', label: 'تصاميمي', icon: '✏️', section: 'me', order: 40, action: 'design.work' },
  { path: '/me/training', label: 'تدريبي', icon: '🎓', section: 'me', order: 41, action: 'training.mine' },
  { path: '/me/devices', label: 'أجهزتي', icon: '💻', section: 'me', order: 42, action: 'itassets.mine' },
  { path: '/me/regulations', label: 'لائحة العمل', icon: '📜', section: 'me', order: 44, action: 'regulations.read' },
  { path: '/me/capabilities', label: 'صلاحياتي', icon: '🛡️', section: 'me', order: 30, action: 'authz.my_capabilities' },
  { path: '/me/password', label: 'كلمة السر', icon: '🔑', section: 'me', order: 40, action: 'accounts.change_own_password' },

  { path: '/admin/people', label: 'الموظفين والحسابات', icon: '👥', section: 'admin', order: 10, group: 'people', action: 'accounts.list' },
  { path: '/admin/backups', label: 'النسخ الاحتياطية', icon: '🗄️', section: 'admin', order: 95, group: 'system', action: 'backups.view' },
  { path: '/admin/structure', label: 'الهيكل والمناصب', icon: '🏛️', section: 'admin', order: 20, group: 'system', action: 'org.view' },
  { path: '/admin/roles', label: 'الأدوار', icon: '🧩', section: 'admin', order: 30, group: 'system', action: 'authz.inspect' },
  { path: '/admin/position-roles', label: 'صلاحيات المناصب', icon: '🔗', section: 'admin', order: 40, group: 'system', action: 'authz.inspect' },
  { path: '/admin/grants', label: 'الاستثناءات', icon: '⚠️', section: 'admin', order: 50, group: 'system', action: 'authz.inspect' },
  { path: '/admin/preview', label: 'معاينة صلاحيات موظف', icon: '🔍', section: 'admin', order: 60, group: 'system', action: 'authz.inspect' },
  { path: '/admin/audit', label: 'سجل التدقيق', icon: '🔎', section: 'admin', order: 65, group: 'system', action: 'audit.view' },
  { path: '/admin/localities', label: 'المناطق', icon: '🗺️', section: 'admin', order: 70, group: 'system', action: 'geo.manage_localities' },
  { path: '/admin/settings', label: 'القوائم المرجعية', icon: '⚙️', section: 'admin', order: 80, group: 'system', action: 'settings.manage' },
  { path: '/admin/approvals', label: 'حدود القرار', icon: '⚖️', section: 'admin', order: 85, group: 'system', action: 'workflow.manage_limits' },
  { path: '/admin/paths', label: 'مسارات الموافقة', icon: '🧭', section: 'admin', order: 86, group: 'system', action: 'workflow.manage_paths' },
  { path: '/admin/bookings', label: 'الحجوزات', icon: '📅', section: 'admin', order: 29, group: 'bookings', action: 'bookings.view' },
  { path: '/admin/whatsapp', label: 'محادثات الواتساب', icon: '💬', section: 'admin', order: 29.7, group: 'bookings', action: 'whatsapp.chats' },
  { path: '/admin/tech-bookings', label: 'حجوزات التقنيين', icon: '🛠', section: 'admin', order: 29.5, group: 'bookings', action: 'bookings.technicians' },
  { path: '/admin/booking-settings', label: 'إعدادات الحجوزات', icon: '🗝️', section: 'admin', order: 87, group: 'bookings', action: 'bookings.settings' },
  { path: '/admin/quotations', label: 'عروض الأسعار', icon: '🧾', section: 'admin', order: 29.7, group: 'bookings', action: 'quotations.create' },
  { path: '/admin/quotation-settings', label: 'إعدادات العروض', icon: '📝', section: 'admin', order: 88, group: 'bookings', action: 'quotations.settings' },
  { path: '/admin/tools', label: 'العُدد', icon: '🔧', section: 'admin', order: 45, group: 'materials', action: 'tools.kits' },
  { path: '/admin/tool-store', label: 'مخزن الأدوات', icon: '🏬', section: 'admin', order: 46, group: 'materials', action: 'tools.store' },
  { path: '/admin/stock', label: 'المخزن', icon: '📦', section: 'admin', order: 47, group: 'materials', action: 'stock.view' },
  { path: '/admin/purchasing', label: 'المشتريات', icon: '🛒', section: 'admin', order: 48, group: 'materials', action: 'purchasing.handle' },
  { path: '/admin/suppliers', label: 'موردين الشركة', icon: '🏭', section: 'admin', order: 49, group: 'materials', action: 'purchasing.suppliers_company' },
  { path: '/admin/tech-suppliers', label: 'موردين التقنيين', icon: '🛠️', section: 'admin', order: 51, group: 'materials', action: 'purchasing.suppliers_tech' },
  { path: '/admin/purchase-monitor', label: 'رقابة المشتريات', icon: '🔎', section: 'admin', order: 52, group: 'materials', action: 'purchasing.monitor' },
  { path: '/admin/purchase-report', label: 'تقرير المشتريات', icon: '📊', section: 'admin', order: 53, group: 'materials', action: 'purchasing.reports' },
  { path: '/admin/projects', label: 'المشاريع', icon: '🏗️', section: 'admin', order: 54, group: 'projects', action: 'projects.own' },
  { path: '/admin/project-payments', label: 'فلوس المشاريع', icon: '💰', section: 'admin', order: 55, group: 'projects', action: 'projects.confirm_payments' },
  { path: '/admin/project-stats', label: 'إحصائيات المشاريع', icon: '📊', section: 'admin', order: 55.5, group: 'projects', action: 'projects.confirm_payments' },
  { path: '/admin/project-visits', label: 'كادر المشاريع', icon: '👷', section: 'admin', order: 56, group: 'projects', action: 'projects.crew' },
  { path: '/admin/project-settings', label: 'إعدادات المشاريع', icon: '⏱️', section: 'admin', order: 57.5, group: 'projects', action: 'projects.settings' },
  { path: '/admin/project-followup', label: 'متابعة المشاريع', icon: '🔭', section: 'admin', order: 57, group: 'projects', action: 'projects.monitor' },
  { path: '/admin/finance-audit', label: 'تدقيق الحسابات', icon: '📊', section: 'admin', order: 58, group: 'money', action: 'finance.audit' },
  { path: '/admin/leader-invoices', label: 'فواتير الليدر', icon: '🧾', section: 'admin', order: 58.5, group: 'money', action: 'finance.audit' },
  { path: '/admin/gps-install-costs', label: 'تكاليف الشد', icon: '🔧', section: 'admin', order: 58.8, group: 'money', action: 'gps.install_costs' },
  { path: '/admin/cost-calc', label: 'حساب الكلفة', icon: '🧮', section: 'admin', order: 58.7, group: 'money', action: 'costcalc.use' },
  { path: '/admin/credits', label: 'الآجل', icon: '⏳', section: 'admin', order: 59, group: 'money', action: 'finance.audit' },
  { path: '/admin/finance-monitor', label: 'بلاغات التدقيق', icon: '🚩', section: 'admin', order: 61, group: 'money', action: 'finance.monitor' },
  { path: '/admin/revenue', label: 'الإيراد', icon: '📈', section: 'admin', order: 62, group: 'money', action: 'finance.revenue' },
  { path: '/admin/expenses', label: 'إدارة المصاريف', icon: '💸', section: 'admin', order: 63, group: 'money', action: 'finance.audit' },
  { path: '/admin/petty', label: 'الصناديق الدوّارة', icon: '👛', section: 'admin', order: 64, group: 'money', action: 'finance.petty' },
  { path: '/admin/vouchers', label: 'سندات الصرف', icon: '📤', section: 'admin', order: 65, group: 'money', action: 'finance.vouchers' },
  { path: '/admin/number-checks', label: 'فحص الأرقام', icon: '🔎', section: 'admin', order: 66, group: 'money', action: 'finance.checks' },
  { path: '/admin/finance-settings', label: 'إعدادات الأموال', icon: '⚙️', section: 'admin', order: 67, group: 'money', action: 'finance.settings' },
  { path: '/admin/payroll', label: 'الرواتب', icon: '💵', section: 'admin', order: 68, group: 'money', action: 'payroll.manage' },
  { path: '/admin/payroll-totals', label: 'مجموع الرواتب', icon: '🧮', section: 'admin', order: 69, group: 'money', action: 'payroll.totals' },
  { path: '/admin/eval-team', label: 'تقييم فريقي', icon: '⭐', section: 'admin', order: 70, group: 'eval', action: 'evaluation.team' },
  { path: '/admin/eval-confirm', label: 'تنتظر تأكيدك', icon: '⚖️', section: 'admin', order: 71, group: 'eval', action: 'evaluation.confirm' },
  { path: '/admin/eval-monitor', label: 'تقييم المراقب', icon: '👁️', section: 'admin', order: 72, group: 'eval', action: 'evaluation.monitor' },
  { path: '/admin/standard-times', label: 'الأوقات القياسية', icon: '⏱️', section: 'admin', order: 73, group: 'eval', action: 'evaluation.standard_times' },
  { path: '/admin/eval-results', label: 'التقييمات', icon: '📊', section: 'admin', order: 74, group: 'eval', action: 'evaluation.view' },
  { path: '/admin/eval-weights', label: 'بنود التقييم', icon: '⚖️', section: 'admin', order: 75, group: 'eval', action: 'evaluation.weights' },
  { path: '/admin/system-map', label: 'خريطة النظام', icon: '🗺️', section: 'admin', order: 1, group: 'system', action: 'system.map' },
  { path: '/admin/ear', label: 'قاموس الأذن', icon: '👂', section: 'admin', order: 2.5, group: 'system', action: 'ear.manage' },
  { path: '/admin/ai', label: 'الذكاء', icon: '🧠', section: 'admin', order: 2, group: 'system', action: 'agents.view' },
  { path: '/admin/legacy-import', label: 'استيراد البيانات', icon: '📥', section: 'admin', order: 90, group: 'system', action: 'legacy.import' },
  { path: '/admin/customers', label: 'الزبائن', icon: '👥', section: 'admin', order: 30, group: 'bookings', action: 'customers.view' },
  { path: '/admin/requests', label: 'طلبات الموظفين', icon: '📬', section: 'admin', order: 2, group: 'inbox', action: 'requests.inbox' },
  { path: '/admin/ideas', label: 'أفكار الموظفين', icon: '💡', section: 'admin', order: 2.1, group: 'inbox', action: 'ideas.review' },
  { path: '/admin/letters', label: 'الكتب الرسمية', icon: '📄', section: 'admin', order: 2.2, group: 'inbox', action: 'letters.decide' },
  { path: '/admin/orgdesk', label: 'مكتب الإدارة', icon: '🏛️', section: 'admin', order: 2.24, group: 'inbox', action: 'orgdesk.view' },
  { path: '/admin/devplans', label: 'تطوير الوحدة', icon: '🏛️', section: 'admin', order: 2.25, group: 'inbox', action: 'devplans.write' },
  { path: '/admin/devplans-review', label: 'اعتماد خطط الوحدات', icon: '🏛️', section: 'admin', order: 2.26, group: 'inbox', action: 'devplans.review' },
  { path: '/admin/announcements', label: 'الإعلانات', icon: '📢', section: 'admin', order: 2.3, group: 'inbox', action: 'announcements.manage' },
  { path: '/admin/regulations', label: 'إدارة لائحة العمل', icon: '📜', section: 'admin', order: 2.4, group: 'inbox', action: 'regulations.manage' },
  { path: '/admin/complaints', label: 'الشكاوى', icon: '📣', section: 'admin', order: 31, group: 'bookings', action: 'quality.view' },
  { path: '/admin/followups', label: 'متابعة الزبائن', icon: '📞', section: 'admin', order: 31.1, group: 'bookings', action: 'quality.view' },
  { path: '/admin/contracts', label: 'عقود الصيانة', icon: '🔄', section: 'admin', order: 31.15, group: 'bookings', action: 'contracts.view' },
  { path: '/admin/repairs', label: 'صيانة الأجهزة', icon: '🔧', section: 'admin', order: 31.17, group: 'bookings', action: 'repairs.manage' },
  { path: '/admin/design', label: 'صيت التصاميم', icon: '📐', section: 'admin', order: 31.2, group: 'lines', action: 'design.manage' },
  { path: '/admin/design-review', label: 'مراجعة التصاميم', icon: '🔍', section: 'admin', order: 31.21, group: 'lines', action: 'design.review' },
  { path: '/admin/media', label: 'الإعلام (التصوير)', icon: '📸', section: 'admin', order: 31.22, group: 'lines', action: 'media.manage' },
  { path: '/admin/training', label: 'الماتشينغ (التدريب)', icon: '🎯', section: 'admin', order: 31.25, group: 'people', action: 'training.manage' },
  { path: '/admin/it', label: 'أجهزة تقنية المعلومات', icon: '🖥️', section: 'admin', order: 31.3, group: 'materials', action: 'itassets.manage' },
  { path: '/admin/solar', label: 'استفسارات الطاقة الشمسية', icon: '☀️', section: 'admin', order: 31.7, group: 'lines', action: 'solar.tech' },
  { path: '/admin/solar-verify', label: 'تأكيد استفسارات الطاقة الشمسية', icon: '⭐', section: 'admin', order: 31.75, group: 'lines', action: 'solar.verify' },
  { path: '/admin/solar-settings', label: 'إعدادات الطاقة الشمسية', icon: '⚙️', section: 'admin', order: 31.8, group: 'lines', action: 'solar.settings' },
  { path: '/admin/gps', label: 'الـGPS', icon: '📡', section: 'admin', order: 31.2, group: 'lines', action: 'gps.manage' },
  { path: '/admin/gps-followup', label: 'متابعة الـGPS المنتهي', icon: '☎️', section: 'admin', order: 31.4, group: 'lines', action: 'gps.followup' },
  { path: '/admin/gps-prices', label: 'أسعار اشتراك الـGPS', icon: '🏷️', section: 'admin', order: 31.6, group: 'lines', action: 'gps.prices' },
  { path: '/admin/fleet', label: 'السيارات', icon: '🚗', section: 'admin', order: 33.5, group: 'materials', action: 'fleet.monitor' },
  { path: '/admin/services', label: 'الخدمات وأسعارها', icon: '🛠️', section: 'admin', order: 32, group: 'bookings', action: 'services.manage' },
  { path: '/admin/attendance', label: 'الدوام', icon: '🕘', section: 'admin', order: 40, group: 'people', action: 'attendance.view' },
  { path: '/admin/attendance-calendar', label: 'العطل وشبكة الشركة', icon: '📅', section: 'admin', order: 41, group: 'people', action: 'attendance.manage_calendar' },
  { path: '/admin/leaves', label: 'الإجازات', icon: '🏖️', section: 'admin', order: 42, group: 'people', action: 'leaves.view' },
  { path: '/admin/employment', label: 'عقود الموظفين', icon: '📅', section: 'admin', order: 42.5, group: 'people', action: 'employment.manage' },
  { path: '/admin/leave-settings', label: 'إعدادات الإجازات', icon: '🗂️', section: 'admin', order: 43, group: 'people', action: 'leaves.manage' },
  { path: '/admin/remote', label: 'ساعات البيت', icon: '🏠', section: 'admin', order: 44, group: 'people', action: 'remotehours.manage' },
]

export const pagesFor = (can: (a: string) => boolean, isOwner = false) => PAGES.filter((p) => can(p.action) && !(isOwner && p.staffOnly))

// adminGroups صفحات الإدارة المسموحة مقسّمة بأقسامها الثابتة — القسم الفاضي ما يطلع.
export function adminGroups(list: PageDef[]): { key: AdminGroup; label: string; pages: PageDef[] }[] {
  return ADMIN_GROUPS.map((g) => ({ ...g, pages: list.filter((p) => p.group === g.key).sort((a, b) => a.order - b.order) })).filter((g) => g.pages.length > 0)
}
