package handler

// ═══ 🧮 مركز القيادة ← تحليل سعر بند جدول الكميات — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) BoqAnalysis(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.BoqAnalysis(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.boq.analysis", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddBoqRate(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmRateInput](w, r); ok {
		id, err := h.svc.AddBoqRate(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.boq.rate.add", id, err)
	}
}

func (h *PmHandler) ArchiveBoqRate(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.boq.rate.archive", h.svc.ArchiveBoqRate(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) SetBoqMarkup(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMarkupInput](w, r); ok {
		pmDone(w, "pm.boq.markup", h.svc.SetBoqMarkup(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ApplyBoqAnalysis(w http.ResponseWriter, r *http.Request) {
	if _, ok := pmDecode[struct{}](w, r); ok {
		pmDone(w, "pm.boq.rate.apply", h.svc.ApplyBoqAnalysis(pmMe(r), r.PathValue("id")))
	}
}
