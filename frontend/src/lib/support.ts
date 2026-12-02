import { api, download } from "./api.ts";

export type Choice = { value: string; label: string };
export type Options = { kinds: Choice[]; sections: Choice[]; priorities: Choice[]; statuses: Choice[]; can_view_all: boolean; can_manage: boolean };
export type TicketStatus = "NEW" | "IN_PROGRESS" | "RESOLVED" | "CLOSED";
export type TicketRow = {
  id: number; title: string; requester: string; kind: string; kind_label: string; section: string; section_label: string;
  priority: string; priority_label: string; status: TicketStatus; status_label: string; replies: number; created_at: string; updated_at: string;
};
export type ThreadItem = { id: number; author: string; is_requester: boolean; body: string; status_to: string; status_to_label: string; created_at: string };
export type Ticket = TicketRow & { body: string; page: string; is_mine: boolean; can_manage: boolean; images: string[]; thread: ThreadItem[] };

const BASE = "/api/support";

// كل قرار (من يرى، من يرد، من يغيّر الحالة) في الخادم؛ هذه استدعاءات فقط.
export const supportApi = {
  options: () => api.get<Options>(`${BASE}/options`),
  list: (scope: "mine" | "all", status = "") => api.get<TicketRow[]>(BASE, { scope, ...(status ? { status } : {}) }),
  submit: (form: FormData) => api.post<TicketRow>(BASE, form),
  ticket: (id: number) => api.get<Ticket>(`${BASE}/${id}`),
  reply: (id: number, body: string, statusTo = "") => api.post<Ticket>(`${BASE}/${id}/replies`, { body, status_to: statusTo }),
  image: (url: string) => download(url),
};
