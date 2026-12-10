package handler

// ═══ 🔧 مركز القيادة ← طلبات صيانة العقارات المُدارة — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *ReHandler) AddTicket(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReTicketInput](w, r); ok {
		id, err := h.svc.AddTicket(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.ticket.add", id, err)
	}
}

func (h *ReHandler) StartTicket(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Assignee *string `json:"assignee"`
	}](w, r)
	if ok {
		pmDone(w, "re.ticket.start", h.svc.StartTicket(pmMe(r), r.PathValue("id"), in.Assignee))
	}
}

func (h *ReHandler) CloseTicket(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReTicketClose](w, r); ok {
		pmDone(w, "re.ticket.close", h.svc.CloseTicket(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *ReHandler) CancelTicket(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.ticket.cancel", h.svc.CancelTicket(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
