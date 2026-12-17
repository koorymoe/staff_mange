// ═══ 🔔 وجهة الإشعار — مصدر وحيد ═══
// انقلت من Layout (ع 12-17) حتى جرس ماتركس يفتح نفس الشاشة الي يفتحها جرس النظام.

// وجهة كل نوع إشعار: ضغطة على الإشعار توديك للشاشة الي تخصه بدل ما
// تدوّر عليها. نوع مو موجود بالخريطة = الإشعار يتأشر مقروء وبس.
export const notifTargets: Record<string, string> = {
  handover_invoice: '/handover-invoices',
  AI_WATCH: '/secretary',
  AI_REMINDER: '/secretary',
  leave_request: '/leaves',
  leave_preliminary: '/leaves',
  leave_decision: '/leaves',
  booking_delete_request: '/booking-delete-requests',
  booking_confirmed: '/bookings',
  booking_returned_to_crew: '/bookings',
  audit_issue: '/audit-issues',
  kpi_deduction: '/kpi',
  // (12-12) الموافقات وقواعد الخصم
  APPROVAL: '/approvals',
  DEDUCTION_REVIEW: '/deductions',
  DEDUCTION_NOTICE: '/my-deductions',
  FORMULA_ALERT: '/formulas',
  FORMULA_DRAFT: '/formulas',
  // (ع 12-16) 📸 ماتركس: الكادر بالموقع (اطلب صور) + حجز جهة كبيرة
  SITE_PHOTOS: '/site-photos',
  BIG_CLIENT: '/site-photos?tab=big',
  kpi_leaderboard: '/kpi',
  authz_violation: '/owner-security',
  job_duration_overrun: '/missions',
  // توقعات ماتركس واقتراحاته — صندوق القرارات بي منو وليش
  AI_DECISIONS: '/matrix/decisions',
  AI_SUGGESTION: '/ai-suggestions',
  ORG_DIRECTIVE: '/',
  // ═══ قرارات الطلبات ═══
  // الإشعار بلا وجهة يخلي الموظف يقرا «انوافق على طلبك» ويضغط عليه
  // وما يصير شي — فيضطر يدوّر على الشاشة بنفسه.
  tool_request_decision: '/my-inventory',
  procurement_decision: '/procurement',
  staff_request_decision: '/staff-requests',
  booking_delete_decision: '/bookings',
  employee_letter_decision: '/letters',
  extra_task: '/my-extra-tasks',
  extra_task_done: '/extra-tasks',
  extra_task_cancelled: '/my-extra-tasks',
  // ماتركس — يوصل للمالك ومدير النظام بس
  AI_WEEKLY_REPORT: '/weekly-report',
  // (دازاي 10-26) «يدوس على الإشعار ما يحوله على المشكلة» — كل نوع يرسله الخادم إله وجهة
  INVENTORY: '/inventory',
  inventory: '/inventory',
  AI_AUTOPILOT: '/inventory',
  AI_MISSION: '/matrix-missions',
  AI_WEEKLY_PRAISE: '/weekly-report',
  PRICE_SUGGESTION: '/leader-invoices',
  INVOICE_DELETE_REQUEST: '/leader-invoices',
  PAPERWORK_DONE: '/my-paperwork',
  achievement_review: '/achievements',
  audit_issue_closed: '/audit-issues',
  booking_handover: '/bookings',
  booking_partial: '/bookings',
  booking_tech_crew: '/bookings',
  booking_tech_visit: '/bookings',
  booking_unstarted: '/bookings',
  project_booking_ready: '/bookings',
  stage_reminder: '/my-tasks',
  waiting_callback_reminder: '/bookings',
  invoice_mismatch: '/leader-invoices',
  invoice_monitor: '/monitor-desk',
  invoice_returned: '/leader-invoices',
  monitor_flag: '/monitor-desk',
  monitor_notice: '/monitor-desk',
  review_flag: '/monitor-desk',
  monitor_justify_result: '/monitor-desk',
  monitor_justify: '/monitor-desk',
  it_assets: '/it-assets',
  vehicle_management: '/vehicles',
  employee_letter: '/letters',
}

/** (دازاي 10-26) وجهة الإشعار: كود حجز بالنص يفتح الحجز نفسه، وبعدها النوع، وبعدها
 *  كلمات النص — حتى ماكو إشعار ينضغط وما يسوي شي. */
export function notifTarget(n: { type: string; message: string }, canOpen: (path: string) => boolean = () => true): string | null {
  const code = n.message.match(/(?:^|[^A-Za-z0-9])(B\d{2,6})(?![0-9])/)?.[1]
  let byType: string | undefined = notifTargets[n.type]
  // (دازاي 10-31) إشعار المراقب يوصل للموظف نفسه هم (استفسار، تبرير، ملاحظة، حكم فاتورة للمحاسب):
  // الي ما يحقله مكتب المراقب ما ينفتحله «ما عندك صلاحية» — يروح لمكان يخصه.
  if (byType && !canOpen(byType)) {
    if (n.type === 'monitor_justify' || n.type === 'monitor_justify_result') return '/'
    if (n.type === 'invoice_monitor') return '/leader-invoices'
    byType = undefined
    if (!code && !/فاتورة|فاتوره|فواتير/.test(n.message)) return '/'
  }
  if (code && (!byType || byType === '/bookings' || byType === '/my-tasks')) return `/bookings?focus=${code}`
  if (byType) return byType
  const m = n.message
  if (/نقص|جرد|عدّة|العدة|أداة|اداة/.test(m)) return '/inventory'
  if (/فاتورة|فاتوره|فواتير/.test(m)) return '/leader-invoices'
  if (/إجازة|اجازة|إجازات/.test(m)) return '/leaves'
  if (/شكوى|شكاوى/.test(m)) return '/quality-desk'
  if (/مهمة|مهام/.test(m)) return '/my-extra-tasks'
  if (/حجز/.test(m)) return '/bookings'
  return null
}
