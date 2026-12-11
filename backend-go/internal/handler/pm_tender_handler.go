package handler

// ═══ 📨 مركز القيادة ← المناقصات والتسعير (الموجة الثانية ١٩) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Tenders(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Tenders()
	if err != nil {
		pmFail(w, "pm.tenders", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) Tender(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Tender(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.tender", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) SaveTender(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTenderInput](w, r); ok {
		pmDone(w, "pm.tender.save", h.svc.SaveTender(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) DecideTender(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Decision string  `json:"decision"`
		Note     *string `json:"note"`
	}](w, r)
	if ok {
		pmDone(w, "pm.tender.decide", h.svc.DecideTender(pmMe(r), r.PathValue("id"), in.Decision, in.Note))
	}
}

func (h *PmHandler) SubmitTender(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Price float64 `json:"price"`
	}](w, r)
	if ok {
		pmDone(w, "pm.tender.submit", h.svc.SubmitTender(pmMe(r), r.PathValue("id"), in.Price))
	}
}

func (h *PmHandler) AddTenderBid(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTenderBidInput](w, r); ok {
		id, err := h.svc.AddTenderBid(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.tender.bid", id, err)
	}
}

func (h *PmHandler) VoidTenderBid(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.tender.bid.void", h.svc.VoidTenderBid(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) SetTenderOutcome(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTenderOutcomeInput](w, r); ok {
		pmDone(w, "pm.tender.outcome", h.svc.SetTenderOutcome(pmMe(r), r.PathValue("id"), in))
	}
}
