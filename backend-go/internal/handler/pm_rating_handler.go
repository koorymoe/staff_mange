package handler

// ═══ ⭐ مركز القيادة ← تقييم مقاولي الباطن والموردين (الموجة الثانية ٢٢) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) PartyProfile(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PartyProfile(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.party.ratings", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddPartyRating(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPartyRatingInput](w, r); ok {
		id, err := h.svc.AddPartyRating(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.party.rate", id, err)
	}
}

func (h *PmHandler) VoidPartyRating(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.party.rate.void", h.svc.VoidPartyRating(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
