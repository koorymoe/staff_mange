import { apiRequest } from '../api'

import { notify } from '../ui/notify'
/** (ع 10-16) طلب تفسير مباشر من خانة «المتأخر» — نفس مسار «التبريرات» */
export async function askJustification(employeeId: string, question: string) {
  await apiRequest('/justifications/direct', { method: 'POST', body: JSON.stringify({ employeeId, question }) })
  notify('طُلب التفسير — يظهر له حين يفتح النظام، ويصلك جوابه في «التبريرات» بالصندوق', 'success')
}
