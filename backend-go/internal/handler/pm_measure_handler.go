package handler

// ═══ 📏 مركز القيادة ← كشوف الذرعة — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) MeasureSheet(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.MeasureSheet(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.measure.sheet", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddMeasure(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMeasureInput](w, r); ok {
		id, err := h.svc.AddMeasure(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.measure.add", id, err)
	}
}

type pmDecision struct {
	Approve bool    `json:"approve"`
	Note    *string `json:"note"`
}

func (h *PmHandler) DecideMeasure(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmDecision](w, r); ok {
		pmDone(w, "pm.measure.decide", h.svc.DecideMeasure(pmMe(r), r.PathValue("id"), in.Approve, in.Note))
	}
}

func (h *PmHandler) VoidMeasure(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.measure.void", h.svc.VoidMeasure(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
