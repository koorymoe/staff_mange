import type { Employee } from '../api'

// نفس حراس الخادم لعروض الأسعار. توجيه المشروع وحده مو صلاحية.
type Who = Pick<Employee, 'role' | 'actualRole'> | null | undefined
const isTop = (e: Who) => e?.role === 'ADMIN' || e?.role === 'OWNER' || e?.actualRole === 'OWNER'

/** يفتح شاشات عرض السعر وأزرارها (requireQuotationAccess). */
export const canUseQuotations = (e: Who, permissions: string[]) => isTop(e)
  || ['quotation_create', 'quotation_edit_own', 'quotation_manage_all', 'quotation_system'].some((p) => permissions.includes(p))

/** يربط عرض موجود بمشروع (linkScope): «إنشاء» وحدها ما تكفي. */
export const canLinkQuotations = (e: Who, permissions: string[]) => isTop(e)
  || ['quotation_edit_own', 'quotation_manage_all', 'quotation_system'].some((p) => permissions.includes(p))
