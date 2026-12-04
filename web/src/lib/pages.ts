// ═══ سجل الصفحات — المصدر الوحيد للقائمة والمسارات ═══
// كل صفحة: مسار، واسم، وقسم، و**ترتيب ثابت**، و**الفعل المطلوب** (من كتالوج السيرفر).
// القائمة تتولد من هنا: الصلاحية تخفي أو تظهر بس، وما تغيّر الترتيب أبداً.
// الصفحة اللي ما تملك فعلها = «مو موجودة» بالواجهة، والسيرفر يرفضها هم.

export type Section = 'me' | 'admin'
export const SECTIONS: { key: Section; label: string }[] = [
  { key: 'me', label: 'أنا' },
  { key: 'admin', label: 'لوحة الإدارة' },
]

export interface PageDef {
  path: string
  label: string
  icon: string
  section: Section
  order: number
  action: string
}

export const PAGES: PageDef[] = [
  { path: '/me', label: 'ملفي', icon: '👤', section: 'me', order: 10, action: 'profile.view_own' },
  { path: '/me/positions', label: 'مناصبي', icon: '🪪', section: 'me', order: 20, action: 'org.my_positions' },
  { path: '/me/bookings', label: 'حجوزاتي', icon: '🧰', section: 'me', order: 12, action: 'bookings.my' },
  { path: '/me/tools', label: 'عدتي', icon: '🧰', section: 'me', order: 13, action: 'tools.my' },
  { path: '/me/purchasing', label: 'طلباتي للمواد', icon: '🛒', section: 'me', order: 14, action: 'purchasing.my' },
  { path: '/me/projects', label: 'مشاريعي', icon: '🏗️', section: 'me', order: 17, action: 'projects.assigned' },
  { path: '/me/expenses', label: 'مصاريفي', icon: '🧾', section: 'me', order: 18, action: 'finance.my_expenses' },
  { path: '/me/petty', label: 'صندوقي الدوّار', icon: '👛', section: 'me', order: 19, action: 'finance.my_petty' },
  { path: '/me/salary', label: 'راتبي', icon: '💵', section: 'me', order: 21, action: 'payroll.my' },
  { path: '/me/target', label: 'هدفي والفريق', icon: '🎯', section: 'me', order: 22, action: 'payroll.my' },
  { path: '/me/evaluation', label: 'تقييماتي', icon: '⭐', section: 'me', order: 23, action: 'evaluation.my' },
  { path: '/me/score', label: 'تقييمي الشهري', icon: '📊', section: 'me', order: 24, action: 'evaluation.my' },
  { path: '/me/attendance', label: 'دوامي', icon: '🕘', section: 'me', order: 15, action: 'attendance.my' },
  { path: '/me/remote', label: 'ساعات البيت', icon: '🏠', section: 'me', order: 16, action: 'remotehours.track' },
  { path: '/me/notifications', label: 'إشعاراتي', icon: '🔔', section: 'me', order: 25, action: 'notifications.my_inbox' },
  { path: '/me/whats-new', label: 'شنو الجديد', icon: '✨', section: 'me', order: 99, action: 'system.whats_new' },
  { path: '/me/requests', label: 'طلب للمدير', icon: '📨', section: 'me', order: 27, action: 'requests.send' },
  { path: '/me/approvals', label: 'موافقاتي', icon: '✅', section: 'me', order: 26, action: 'workflow.my_requests' },
  { path: '/me/complaints', label: 'الشكاوى اللي سجلتها', icon: '📣', section: 'me', order: 35, action: 'quality.report' },
  { path: '/me/gps', label: 'طلبات الـGPS مالتي', icon: '📡', section: 'me', order: 37, action: 'gps.request' },
  { path: '/me/trips', label: 'مشاويري', icon: '🚗', section: 'me', order: 38, action: 'fleet.use' },
  { path: '/me/wash', label: 'غسل السيارات', icon: '🧽', section: 'me', order: 38.5, action: 'fleet.wash' },
  { path: '/me/solar', label: 'استفسار طاقة شمسية', icon: '☀️', section: 'me', order: 39, action: 'solar.inquiry' },
  { path: '/me/designs', label: 'تصاميمي', icon: '✏️', section: 'me', order: 40, action: 'design.work' },
  { path: '/me/training', label: 'تدريبي', icon: '🎓', section: 'me', order: 41, action: 'training.mine' },
  { path: '/me/capabilities', label: 'صلاحياتي', icon: '🛡️', section: 'me', order: 30, action: 'authz.my_capabilities' },
  { path: '/me/password', label: 'كلمة السر', icon: '🔑', section: 'me', order: 40, action: 'accounts.change_own_password' },

  { path: '/admin/people', label: 'الموظفين والحسابات', icon: '👥', section: 'admin', order: 10, action: 'accounts.list' },
  { path: '/admin/structure', label: 'الهيكل والمناصب', icon: '🏛️', section: 'admin', order: 20, action: 'org.view' },
  { path: '/admin/roles', label: 'الأدوار', icon: '🧩', section: 'admin', order: 30, action: 'authz.inspect' },
  { path: '/admin/position-roles', label: 'صلاحيات المناصب', icon: '🔗', section: 'admin', order: 40, action: 'authz.inspect' },
  { path: '/admin/grants', label: 'الاستثناءات', icon: '⚠️', section: 'admin', order: 50, action: 'authz.inspect' },
  { path: '/admin/preview', label: 'معاينة صلاحيات موظف', icon: '🔍', section: 'admin', order: 60, action: 'authz.inspect' },
  { path: '/admin/localities', label: 'المناطق', icon: '🗺️', section: 'admin', order: 70, action: 'geo.manage_localities' },
  { path: '/admin/settings', label: 'القوائم المرجعية', icon: '⚙️', section: 'admin', order: 80, action: 'settings.manage' },
  { path: '/admin/approvals', label: 'حدود القرار', icon: '⚖️', section: 'admin', order: 85, action: 'workflow.manage_limits' },
  { path: '/admin/paths', label: 'مسارات الموافقة', icon: '🧭', section: 'admin', order: 86, action: 'workflow.manage_paths' },
  { path: '/admin/bookings', label: 'الحجوزات', icon: '📅', section: 'admin', order: 29, action: 'bookings.view' },
  { path: '/admin/tech-bookings', label: 'حجوزات التقنيين', icon: '🛠', section: 'admin', order: 29.5, action: 'bookings.technicians' },
  { path: '/admin/booking-settings', label: 'إعدادات الحجوزات', icon: '🗝️', section: 'admin', order: 87, action: 'bookings.settings' },
  { path: '/admin/quotations', label: 'عروض الأسعار', icon: '🧾', section: 'admin', order: 29.7, action: 'quotations.create' },
  { path: '/admin/quotation-settings', label: 'إعدادات العروض', icon: '📝', section: 'admin', order: 88, action: 'quotations.settings' },
  { path: '/admin/tools', label: 'العُدد', icon: '🔧', section: 'admin', order: 45, action: 'tools.kits' },
  { path: '/admin/tool-store', label: 'مخزن الأدوات', icon: '🏬', section: 'admin', order: 46, action: 'tools.store' },
  { path: '/admin/stock', label: 'المخزن', icon: '📦', section: 'admin', order: 47, action: 'stock.view' },
  { path: '/admin/purchasing', label: 'المشتريات', icon: '🛒', section: 'admin', order: 48, action: 'purchasing.handle' },
  { path: '/admin/suppliers', label: 'موردين الشركة', icon: '🏭', section: 'admin', order: 49, action: 'purchasing.suppliers_company' },
  { path: '/admin/tech-suppliers', label: 'موردين التقنيين', icon: '🛠️', section: 'admin', order: 51, action: 'purchasing.suppliers_tech' },
  { path: '/admin/purchase-monitor', label: 'رقابة المشتريات', icon: '🔎', section: 'admin', order: 52, action: 'purchasing.monitor' },
  { path: '/admin/purchase-report', label: 'تقرير المشتريات', icon: '📊', section: 'admin', order: 53, action: 'purchasing.reports' },
  { path: '/admin/projects', label: 'المشاريع', icon: '🏗️', section: 'admin', order: 54, action: 'projects.own' },
  { path: '/admin/project-payments', label: 'دفعات المشاريع', icon: '💵', section: 'admin', order: 55, action: 'projects.confirm_payments' },
  { path: '/admin/project-visits', label: 'كادر المشاريع', icon: '👷', section: 'admin', order: 56, action: 'projects.crew' },
  { path: '/admin/project-followup', label: 'متابعة المشاريع', icon: '🔭', section: 'admin', order: 57, action: 'projects.monitor' },
  { path: '/admin/finance-audit', label: 'التدقيق اليومي', icon: '🧾', section: 'admin', order: 58, action: 'finance.audit' },
  { path: '/admin/credits', label: 'الآجل', icon: '⏳', section: 'admin', order: 59, action: 'finance.audit' },
  { path: '/admin/finance-monitor', label: 'بلاغات التدقيق', icon: '🚩', section: 'admin', order: 61, action: 'finance.monitor' },
  { path: '/admin/revenue', label: 'الإيراد', icon: '📈', section: 'admin', order: 62, action: 'finance.revenue' },
  { path: '/admin/expenses', label: 'تدقيق المصاريف', icon: '🧾', section: 'admin', order: 63, action: 'finance.audit' },
  { path: '/admin/petty', label: 'الصناديق الدوّارة', icon: '👛', section: 'admin', order: 64, action: 'finance.petty' },
  { path: '/admin/vouchers', label: 'سندات الصرف', icon: '📤', section: 'admin', order: 65, action: 'finance.vouchers' },
  { path: '/admin/number-checks', label: 'فحص الأرقام', icon: '🔎', section: 'admin', order: 66, action: 'finance.checks' },
  { path: '/admin/finance-settings', label: 'إعدادات الأموال', icon: '⚙️', section: 'admin', order: 67, action: 'finance.settings' },
  { path: '/admin/payroll', label: 'الرواتب', icon: '💵', section: 'admin', order: 68, action: 'payroll.manage' },
  { path: '/admin/payroll-totals', label: 'مجموع الرواتب', icon: '🧮', section: 'admin', order: 69, action: 'payroll.totals' },
  { path: '/admin/eval-team', label: 'تقييم فريقي', icon: '⭐', section: 'admin', order: 70, action: 'evaluation.team' },
  { path: '/admin/eval-confirm', label: 'تنتظر تأكيدك', icon: '⚖️', section: 'admin', order: 71, action: 'evaluation.confirm' },
  { path: '/admin/eval-monitor', label: 'تقييم المراقب', icon: '👁️', section: 'admin', order: 72, action: 'evaluation.monitor' },
  { path: '/admin/standard-times', label: 'الأوقات القياسية', icon: '⏱️', section: 'admin', order: 73, action: 'evaluation.standard_times' },
  { path: '/admin/eval-results', label: 'التقييمات', icon: '📊', section: 'admin', order: 74, action: 'evaluation.view' },
  { path: '/admin/eval-weights', label: 'بنود التقييم', icon: '⚖️', section: 'admin', order: 75, action: 'evaluation.weights' },
  { path: '/admin/system-map', label: 'خريطة النظام', icon: '🗺️', section: 'admin', order: 1, action: 'system.map' },
  { path: '/admin/customers', label: 'الزبائن', icon: '👥', section: 'admin', order: 30, action: 'customers.view' },
  { path: '/admin/requests', label: 'طلبات الموظفين', icon: '📬', section: 'admin', order: 2, action: 'requests.inbox' },
  { path: '/admin/complaints', label: 'الشكاوى', icon: '📣', section: 'admin', order: 31, action: 'quality.view' },
  { path: '/admin/followups', label: 'متابعة الزبائن', icon: '📞', section: 'admin', order: 31.1, action: 'quality.view' },
  { path: '/admin/contracts', label: 'عقود الصيانة', icon: '🔄', section: 'admin', order: 31.15, action: 'contracts.view' },
  { path: '/admin/design', label: 'صيت التصاميم', icon: '📐', section: 'admin', order: 31.2, action: 'design.manage' },
  { path: '/admin/design-review', label: 'مراجعة التصاميم', icon: '🔍', section: 'admin', order: 31.21, action: 'design.review' },
  { path: '/admin/training', label: 'الماتشينغ (التدريب)', icon: '🎯', section: 'admin', order: 31.25, action: 'training.manage' },
  { path: '/admin/solar', label: 'استفسارات الطاقة الشمسية', icon: '☀️', section: 'admin', order: 31.7, action: 'solar.tech' },
  { path: '/admin/solar-verify', label: 'تأكيد استفسارات الشمسية', icon: '⭐', section: 'admin', order: 31.75, action: 'solar.verify' },
  { path: '/admin/solar-settings', label: 'إعدادات الطاقة الشمسية', icon: '⚙️', section: 'admin', order: 31.8, action: 'solar.settings' },
  { path: '/admin/gps', label: 'الـGPS', icon: '📡', section: 'admin', order: 31.2, action: 'gps.manage' },
  { path: '/admin/gps-followup', label: 'متابعة الـGPS المنتهي', icon: '☎️', section: 'admin', order: 31.4, action: 'gps.followup' },
  { path: '/admin/gps-prices', label: 'أسعار الـGPS', icon: '🏷️', section: 'admin', order: 31.6, action: 'gps.prices' },
  { path: '/admin/fleet', label: 'السيارات', icon: '🚗', section: 'admin', order: 33.5, action: 'fleet.monitor' },
  { path: '/admin/services', label: 'الخدمات وأسعارها', icon: '🛠️', section: 'admin', order: 32, action: 'services.manage' },
  { path: '/admin/attendance', label: 'الدوام', icon: '🕘', section: 'admin', order: 40, action: 'attendance.view' },
  { path: '/admin/attendance-calendar', label: 'العطل وشبكة الشركة', icon: '📅', section: 'admin', order: 41, action: 'attendance.manage_calendar' },
  { path: '/admin/leaves', label: 'الإجازات', icon: '🏖️', section: 'admin', order: 42, action: 'leaves.view' },
  { path: '/admin/leave-settings', label: 'إعدادات الإجازات', icon: '🗂️', section: 'admin', order: 43, action: 'leaves.manage' },
  { path: '/admin/remote', label: 'ساعات البيت', icon: '🏠', section: 'admin', order: 44, action: 'remotehours.manage' },
]

export const pagesFor = (can: (a: string) => boolean) => PAGES.filter((p) => can(p.action))
