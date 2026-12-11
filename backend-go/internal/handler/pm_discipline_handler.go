package handler

// ═══ 📚 مركز القيادة ← الاختصاصات ومكتبة القوالب — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Disciplines(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, h.svc.Disciplines())
}

func (h *PmHandler) SetDisciplines(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[struct {
		Disciplines []string `json:"disciplines"`
	}](w, r); ok {
		pmDone(w, "pm.project.disciplines", h.svc.SetDisciplines(pmMe(r), r.PathValue("id"), in.Disciplines))
	}
}

func (h *PmHandler) ApplyTemplate(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmApplyTemplateInput](w, r); ok {
		res, err := h.svc.ApplyTemplate(pmMe(r), r.PathValue("id"), in)
		if err != nil {
			pmFail(w, "pm.template.apply", err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}
