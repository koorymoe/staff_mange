package handler

// ═══ 📜 مركز القيادة ← سجل الرخص والموافقات الرسمية (الموجة الثانية ٢٣) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Permits(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Permits(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.permits", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AllPermits(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.AllPermits()
	if err != nil {
		pmFail(w, "pm.permits.all", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddPermit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPermitInput](w, r); ok {
		id, err := h.svc.AddPermit(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.permit.add", id, err)
	}
}

func (h *PmHandler) SubmitPermit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPermitSubmit](w, r); ok {
		pmDone(w, "pm.permit.submit", h.svc.SubmitPermit(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) DecidePermit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPermitDecision](w, r); ok {
		pmDone(w, "pm.permit.decide", h.svc.DecidePermit(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) VoidPermit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.permit.void", h.svc.VoidPermit(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
