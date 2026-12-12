import { apiRequest } from './api'

// ═══ 📏 قواعد الخصم المرتّب (دازاي 12-12) ═══
// الخصم بقاعدة مكتوبة فقط، تبدأ مطفأة ويفعّلها المالك، ولا تحسب ما قبل تفعيلها.
// كل خصم بسبب ودليل، ثم موافقة، ثم تبليغ الموظف ومدة اعتراض، ثم نهائي — وسقف شهري لكل موظف.

export type DeductionTrigger = 'kpi_points' | 'late_unexcused' | 'absent_unexcused' | 'complaint_proven' | 'discipline_below' | 'manual'
export type DeductionApprover = 'monitor' | 'chain' | 'owner'
export type DeductionStatus = 'pending' | 'notified' | 'objected' | 'final' | 'rejected' | 'cancelled'
export type TriggerInfo = { code: DeductionTrigger; label: string; threshold: string; help: string }
export type DeductionRule = {
  id: string; title: string; trigger: DeductionTrigger; threshold: number | null
  amountKind: 'fixed' | 'salary_pct'; amount: number; approver: DeductionApprover
  active: boolean; activatedAt: string | null; note: string | null; createdAt: string; updatedAt: string; count: number
}
export type DeductionRuleInput = Pick<DeductionRule, 'title' | 'trigger' | 'threshold' | 'amountKind' | 'amount' | 'approver'> & { note: string }
export type DeductionSettings = { monthlyCapPct: number; monthlyCapIQD: number; objectionDays: number }
export type DeductionEvidence = { label: string; value?: string; at?: string }
export type Deduction = {
  id: string; ruleId: string; ruleTitle: string; trigger: DeductionTrigger; employeeId: string; employee: string
  month: string; amount: number; reason: string; evidence: DeductionEvidence[]; status: DeductionStatus; approver: DeductionApprover
  decidedBy: string | null; decidedAt: string | null; decisionNote: string | null
  objectionUntil: string | null; objectionText: string | null; objectedAt: string | null
  objectionDecidedBy: string | null; objectionNote: string | null; finalAt: string | null
  createdBy: string | null; createdAt: string; canDecide: boolean; canDecideObjection: boolean
}
export type DeductionSheetRow = { employeeId: string; employee: string; final: number; open: number; count: number }

export const DEDUCTION_STATUS_LABELS: Record<DeductionStatus, string> = {
  pending: '⏳ بانتظار الموافقة',
  notified: '📨 مبلَّغ — مدة الاعتراض جارية',
  objected: '✋ معترَض عليه',
  final: '✅ نهائي',
  rejected: '❌ مرفوض',
  cancelled: '↩️ ملغى',
}
export const DEDUCTION_APPROVER_LABELS: Record<DeductionApprover, string> = {
  monitor: 'المراقب',
  chain: 'مدير الموظف بالهيكل',
  owner: 'المالك',
}
export const fmtIQD = (n: number) => `${Math.round(n).toLocaleString('en-US')} د.ع`

const post = (body: unknown) => ({ method: 'POST', body: JSON.stringify(body) })
const put = (body: unknown) => ({ method: 'PUT', body: JSON.stringify(body) })

export const deductionsApi = {
  triggers: () => apiRequest<TriggerInfo[]>('/deductions/triggers'),
  rules: () => apiRequest<DeductionRule[]>('/deductions/rules'),
  createRule: (r: DeductionRuleInput) => apiRequest<{ id: string }>('/deductions/rules', post(r)),
  updateRule: (id: string, r: DeductionRuleInput) => apiRequest<{ ok: boolean }>(`/deductions/rules/${id}`, put(r)),
  setRuleActive: (id: string, active: boolean) => apiRequest<{ ok: boolean }>(`/deductions/rules/${id}/active`, post({ active })),
  settings: () => apiRequest<DeductionSettings>('/deductions/settings'),
  saveSettings: (s: DeductionSettings) => apiRequest<{ ok: boolean }>('/deductions/settings', put(s)),
  list: (status = '', month = '') => {
    const q = new URLSearchParams()
    if (status) q.set('status', status)
    if (month) q.set('month', month)
    const qs = q.toString()
    return apiRequest<Deduction[]>('/deductions' + (qs ? `?${qs}` : ''))
  },
  sheet: (month: string) => apiRequest<DeductionSheetRow[]>(`/deductions/sheet?month=${month}`),
  people: () => apiRequest<{ id: string; name: string }[]>('/deductions/people'),
  createManual: (b: { ruleId: string; employeeId: string; reason: string; evidence: DeductionEvidence[] }) => apiRequest<{ id: string }>('/deductions', post(b)),
  run: () => apiRequest<{ created: number; skipped: string[] }>('/deductions/run', post({})),
  decide: (id: string, approve: boolean, note = '') => apiRequest<{ ok: boolean }>(`/deductions/${id}/decide`, post({ approve, note })),
  decideObjection: (id: string, accept: boolean, note: string) => apiRequest<{ ok: boolean }>(`/deductions/${id}/objection-decide`, post({ accept, note })),
  cancel: (id: string, note: string) => apiRequest<{ ok: boolean }>(`/deductions/${id}/cancel`, post({ note })),
  mine: () => apiRequest<Deduction[]>('/deductions/mine'),
  object: (id: string, text: string) => apiRequest<{ ok: boolean }>(`/deductions/${id}/object`, post({ text })),
}
