import { api, download } from "./api.ts";

export type Unit = { id: number; name_ar: string };
export type Hall = {
  id: number; code: string; name_ar: string; name_en: string; number: string; capacity: number | null;
  organisation_unit: Unit; workflow_code: string; teaching_workflow_code?: string; manager_position?: { id: number; name_ar: string } | null;
  notes: string; is_active: boolean; can_book: boolean; can_manage: boolean;
  location?: string; status?: HallStatus; status_label?: string; status_reason?: string; status_from?: string | null; status_until?: string | null;
  closed_today?: boolean; photos?: HallPhoto[]; can_edit_photos?: boolean;
};
export type HallStatus = "ACTIVE" | "UNAVAILABLE" | "PAUSED" | "MAINTENANCE";
export type HallPhoto = { id: number; url: string; order: number };
export type StatusInput = { status: HallStatus; status_reason: string; status_from: string | null; status_until: string | null };
export type BookingStatus = "PENDING" | "APPROVED" | "REJECTED" | "CANCELLED";
export type Booking = {
  id: number; hall: { id: number; name_ar: string; number: string }; requester: string; organisation_unit: Unit;
  purpose: string; notes: string; date: string; start_time: string; end_time: string; repeat_weekly: boolean;
  repeat_until: string | null; occurrences: number; status: BookingStatus; now_at: string | null; can_cancel: boolean;
  status_label?: string; created_at?: string; run?: number | null; decided_at?: string | null;
  decision_note?: string; task?: number | null; can_act?: boolean;
  my_decision?: "APPROVE" | "REJECT"; my_decision_at?: string;
};
export type CalendarSlot = Slot & { hall: { id: number; name_ar: string; number: string }; organisation_unit: string };
export type RunEvent = {
  id: number; event_type: string; action: string | null; comment: string; created_at: string;
  from_step: { name_ar: string | null; name_en: string; step_type: string } | null;
  to_step: { name_ar: string | null; name_en: string; step_type: string } | null;
  actor: { id: number; display_name: string } | null;
};
type Counts = { approved: number; pending: number; rejected: number; cancelled: number };
export type HallReport = {
  from: string; to: string;
  months: ({ month: string; bookings: number } & Counts)[];
  halls: { id: number; name_ar: string; number: string; bookings: number; booked_hours: number; available_hours: number; occupancy: number }[];
  units: { id: number; name_ar: string; bookings: number }[];
  totals: { bookings: number } & Counts;
  workday: { hours: number; days: number[] };
};
export type Slot = { booking: number; starts_at: string; ends_at: string; day: string; from: string; to: string; purpose: string; requester: string; status: BookingStatus };
export type Flow = { code: string; name_ar: string; name_en: string };
export type BookingInput = {
  hall: number; organisation_unit: number; purpose: string; notes: string; date: string; start_time: string; end_time: string;
  repeat_weekly: boolean; repeat_until: string | null;
};
export type HallInput = Partial<Omit<Hall, "id" | "organisation_unit" | "manager_position" | "can_book" | "can_manage">> & {
  organisation_unit?: number; manager_position?: number | null;
};
export type SeatChoice = { id: number; name_ar: string; unit: string };

export const HALL_CODES = { manage: "halls.manage_hall", book: "halls.book_hall", view: "halls.view_booking", reports: "halls.view_reports" } as const;

const BASE = "/api/halls";

// كل قرار (من يحجز، التعارض، الموافقة) في الخادم؛ هذه استدعاءات فقط.
export const hallsApi = {
  halls: (all = false) => api.get<Hall[]>(BASE, all ? { all: "true" } : undefined),
  // القاعات التي يديرها المستخدم فقط (مع غير النشطة)، يصفّيها الخادم.
  managed: () => api.get<Hall[]>(BASE, { all: "true", manage: "1" }),
  addHall: (values: HallInput) => api.post<Hall>(BASE, values),
  editHall: (id: number, values: HallInput) => api.patch<Hall>(`${BASE}/${id}`, values),
  flows: () => api.get<Flow[]>(`${BASE}/workflows`),
  positions: () => api.get<SeatChoice[]>(`${BASE}/positions`),
  units: (forHall = false) => api.get<Unit[]>(`${BASE}/units`, forHall ? { for: "hall" } : undefined),
  mine: () => api.get<Booking[]>(`${BASE}/bookings`),
  booking: (id: number) => api.get<Booking>(`${BASE}/bookings/${id}`),
  schedule: (hall: number) => api.get<Slot[]>(`${BASE}/bookings`, { hall }),
  book: (values: BookingInput) => api.post<Booking>(`${BASE}/bookings`, values),
  cancel: (id: number) => api.post<Booking>(`${BASE}/bookings/${id}/cancel`, {}),
  hall: (id: number) => api.get<Hall>(`${BASE}/${id}`),
  setStatus: (id: number, values: StatusInput) => api.post<{ hall: Hall; affected_bookings: Booking[] }>(`${BASE}/${id}/status`, values),
  addPhoto: (id: number, image: File) => {
    const form = new FormData();
    form.append("image", image);
    return api.post<Hall>(`${BASE}/${id}/photos`, form);
  },
  deletePhoto: (id: number, photo: number) => api.delete(`${BASE}/${id}/photos/${photo}`),
  // رابط الصورة يحتاج التوكن، فتُجلب كملف ثم تُعرض برابط محلي.
  photo: (url: string) => download(url),
  calendar: (from: string, to: string, filters: { hall?: number; status?: string } = {}) =>
    api.get<CalendarSlot[]>(`${BASE}/calendar`, { from, to, ...(filters.hall ? { hall: filters.hall } : {}), ...(filters.status ? { status: filters.status } : {}) }),
  decided: (status?: "APPROVED" | "REJECTED") => api.get<Booking[]>(`${BASE}/bookings`, { decided_by: "me", ...(status ? { status } : {}) }),
  history: (run: number) => api.get<RunEvent[]>(`/api/workflow/runs/${run}/history`),
  reports: (from: string, to: string) => api.get<HallReport>(`${BASE}/reports`, { from, to }),
  exportReports: (from: string, to: string) => download(`${BASE}/reports/export`, { from, to }),
};
