import { apiRequest } from './api'

// ═══ ✅ محرّك الموافقات العام (المرحلة ٧ب — 12-12) ═══
// الطلب يمشي بسلسلة الهيكل: رئيس الوحدة ← مدير الإدارة ← الإدارة الأعلى ← المالك.
// الكرسي الشاغر أو الي يمسكه صاحب الطلب يُعبَر ويُسجَّل السبب.

export type ApprovalStatus = 'pending' | 'approved' | 'rejected' | 'withdrawn'
export type ApprovalEvent = 'opened' | 'assigned' | 'skipped' | 'raised' | 'approved' | 'rejected' | 'withdrawn'
export type ApprovalStep = { stepNo: number; event: ApprovalEvent; chair: string; actor: string | null; note: string | null; at: string }
export type ApprovalRequest = {
  id: string; flow: string; flowLabel: string; amountLabel?: string
  subjectType: string; subjectId: string; title: string; link: string | null; amount: number | null
  requestedById: string; requester: string; status: ApprovalStatus; stepNo: number; chair: string
  createdAt: string; decidedAt: string | null; steps: ApprovalStep[]
}
export type ApprovalDecision = 'approve' | 'reject' | 'raise'

export const APPROVAL_STATUS_LABELS: Record<ApprovalStatus, string> = {
  pending: '⏳ بانتظار القرار',
  approved: '✅ مقبول',
  rejected: '❌ مرفوض',
  withdrawn: '↩️ مسحوب',
}
export const APPROVAL_EVENT_LABELS: Record<ApprovalEvent, string> = {
  opened: 'فُتح الطلب',
  assigned: 'وصل إلى',
  skipped: 'عُبر',
  raised: 'رُفع للأعلى',
  approved: 'قُبل',
  rejected: 'رُفض',
  withdrawn: 'سُحب',
}

const post = (body: unknown) => ({ method: 'POST', body: JSON.stringify(body) })

export const approvalsApi = {
  tasks: () => apiRequest<ApprovalRequest[]>('/approvals/tasks'),
  mine: () => apiRequest<ApprovalRequest[]>('/approvals/mine'),
  all: (status = '') => apiRequest<ApprovalRequest[]>('/approvals' + (status ? `?status=${status}` : '')),
  flows: () => apiRequest<{ code: string; label: string }[]>('/approvals/flows'),
  decide: (id: string, decision: ApprovalDecision, note = '') => apiRequest<{ ok: boolean }>(`/approvals/${id}/decide`, post({ decision, note })),
  withdraw: (id: string, note = '') => apiRequest<{ ok: boolean }>(`/approvals/${id}/withdraw`, post({ note })),
}
