// (دازاي 12-11) «اني انطي صلاحية دوامي، ومن انطي ساعتها يطلعله «أنا» ويشوف دوامي بداخلها».
// كل بند بقائمة «أنا» له صلاحية؛ يظهر إذا انمنحت صلاحيته وكانت شاشته مسموحة لدوره. المالك يرى الكل.
// «دوامي» و«تقييمي» (صارتا بالملف الشخصي 11-28) ترجعان للقائمة بالمنح.
// «أنا» نفسها تختفي إذا ما بقى بيها بند. الصلاحيات بالخادم: model.MeMenuPermissions (مجموعة «👤 أنا»).
// ⚠️ هذا للقائمة فقط: حارس الشاشة (isPathAllowed) والخادم لا يتغيّران — الشاشة المسموحة تبقى تنفتح من رابطها.
export const ME_MENU_PERMS: Record<string, string> = {
  '/my-tasks': 'me_field_tasks', // أنا: مهام الميدان
  '/my-handovers': 'me_handovers', // أنا: حجوزاتي المسلَّمة
  '/handover-invoices': 'me_handover_invoices', // أنا: فواتير حجوزاتي المرحَّلة
  '/my-paperwork': 'me_paperwork', // أنا: أوراق حجوزاتي السابقة
  '/leader-invoices/new?service=1': 'me_service_invoice', // أنا: فاتورة خدمة
  '/my-work': 'me_my_work', // أنا: مهامي وإنجازاتي
  '/work-reports': 'me_service_report', // أنا: تقرير خدمة
  '/tool-custody': 'me_tool_custody', // أنا: عهدة الأدوات
  '/my-inventory': 'me_my_inventory', // أنا: جرد عهدتي
  '/attendance': 'me_attendance', // أنا: دوامي
  '/leaves': 'me_leaves', // أنا: الإجازات
  '/remote-hours': 'me_remote_hours', // أنا: ساعات العمل من المنزل
  '/my-projects': 'me_assigned_projects', // أنا: المشاريع الموجَّهة إليّ
  '/tech-projects': 'me_tech_projects', // أنا: مشاريعي
  '/my-expenses': 'me_expenses', // أنا: مصاريفي
  '/my-org': 'me_my_position', // أنا: منصبي
  '/my-ranking': 'me_my_rating', // أنا: تقييمي
  '/manager-requests': 'me_manager_requests', // أنا: طلب إلى المدير
  '/gps/employee': 'me_gps_board', // أنا: لوحة الـGPS الخاصة بي
  '/car-wash': 'me_car_wash', // أنا: غسل السيارات
}

/** بند «أنا» بالقائمة: null = ليس من بنود «أنا» أو الشخص المالك (القاعدة القديمة تحسم)،
 *  false = صلاحيته غير ممنوحة (يُخفى)، true = ممنوحة (يظهر إذا كانت شاشته مسموحة لدوره). */
export function meMenuGrant(to: string, actualRole: string | null | undefined, permissions: string[]): boolean | null {
  const perm = ME_MENU_PERMS[to]
  if (!perm || actualRole === 'OWNER') return null
  return permissions.includes(perm)
}
