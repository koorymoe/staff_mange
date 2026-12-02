import { api } from "./api.ts";

export type StepRef = { id: number; code: string; name_en: string; name_ar: string | null; step_type: string };
export type Seat = {
  strategy: string;
  unit: number | null;
  unit_name: string;
  position: number | null;
  position_name: string;
  assignee: number | null;
};
export type TaskSubject = {
  title?: string;
  requester?: string;
  request_type?: { code: string; name_en: string; name_ar: string | null };
  organisation_unit?: number;
};
export type TaskRow = {
  id: number;
  run: { id: number; subject_type: string; subject_id: number; status: string; definition: { code: string; name_en: string; name_ar: string | null } };
  step: StepRef;
  status: "OPEN" | "BLOCKED" | string;
  blocked_reason: string;
  seat: Seat;
  opened_at: string;
  due_at: string | null;
  closed_at: string | null;
  subject: TaskSubject;
};
export type OfferedAction = { action: string; label: string; requires_comment: boolean; to_step: StepRef };
export type TaskDetail = Omit<TaskRow, "subject"> & {
  can_act: boolean;
  available_actions: OfferedAction[];
  can_reassign: boolean;
  can_cancel: boolean;
};
export type Page<T> = { count: number; next: string | null; previous: string | null; results: T[] };
export type InboxStats = { total: number; overdue: number; blocked: number };

const BASE = "/api/workflow";
export const REQUEST_SUBJECT = "requests.administrativerequest";

// القرار كله في الخادم (المقعد، الصلاحية، منع المعالجة الذاتية)؛ هذه استدعاءات فقط.
export const tasksApi = {
  inbox: (page = 1, subjectType?: string) => api.get<Page<TaskRow> & { stats: InboxStats }>(`${BASE}/tasks`, { inbox: "true", page, ...(subjectType ? { subject_type: subjectType } : {}) }),
  get: (id: number) => api.get<TaskDetail>(`${BASE}/tasks/${id}`),
  act: (id: number, action: string, comment: string) => api.post(`${BASE}/tasks/${id}/act`, { action, comment }),
  retry: (id: number) => api.post(`${BASE}/tasks/${id}/retry`),
  reassign: (id: number, values: { reason: string; unit: number | null; position: number | null }) =>
    api.post(`${BASE}/tasks/${id}/reassign`, values),
  cancelRun: (runId: number, reason: string) => api.post(`${BASE}/runs/${runId}/cancel`, { reason }),
};

export function isOverdue(task: Pick<TaskRow, "due_at">, now = new Date()) {
  return task.due_at !== null && new Date(task.due_at).getTime() < now.getTime();
}

// يُرسل فقط إن كان التعليق مطلوباً أو مكتوباً؛ الخادم يرفض الإجراء الذي يتطلبه دون تعليق.
export function actionProblem(action: Pick<OfferedAction, "requires_comment">, comment: string): "comment_required" | null {
  return action.requires_comment && !comment.trim() ? "comment_required" : null;
}

// صفحة الطلب للمهام التي موضوعها طلب إداري (النص والسجل هناك).
export function requestIdOf(task: Pick<TaskRow, "run">) {
  return task.run.subject_type === REQUEST_SUBJECT ? task.run.subject_id : null;
}
