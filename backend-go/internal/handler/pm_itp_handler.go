package handler

// ═══ ✅ مركز القيادة ← قوائم فحص الجودة (ITP) لكل اختصاص (الموجة الثانية ١٨) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Checklists(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Checklists()
	if err != nil {
		pmFail(w, "pm.checklists", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddChecklist(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmChecklistNew](w, r); ok {
		id, err := h.svc.AddChecklist(pmMe(r), in)
		pmCreated(w, "pm.checklist.add", id, err)
	}
}

func (h *PmHandler) UpdateChecklist(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmChecklistInput](w, r); ok {
		pmDone(w, "pm.checklist.update", h.svc.UpdateChecklist(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) RetireChecklist(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.checklist.retire", h.svc.RetireChecklist(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddChecklistItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmChecklistItemInput](w, r); ok {
		id, err := h.svc.AddChecklistItem(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.checklist.item.add", id, err)
	}
}

func (h *PmHandler) UpdateChecklistItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmChecklistItemInput](w, r); ok {
		pmDone(w, "pm.checklist.item.update", h.svc.UpdateChecklistItem(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) RetireChecklistItem(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.checklist.item.retire", h.svc.RetireChecklistItem(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) ImportStarterChecklists(w http.ResponseWriter, r *http.Request) {
	if _, ok := pmDecode[struct{}](w, r); ok {
		n, err := h.svc.ImportStarterChecklists(pmMe(r))
		if err != nil {
			pmFail(w, "pm.checklist.starter", err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "added": n})
	}
}

func (h *PmHandler) InspectionChecks(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.InspectionChecks(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.site.checks", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) ApplyChecklist(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		ChecklistID string `json:"checklistId"`
	}](w, r)
	if ok {
		pmDone(w, "pm.site.itp", h.svc.ApplyChecklist(pmMe(r), r.PathValue("id"), in.ChecklistID))
	}
}

func (h *PmHandler) SaveChecks(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCheckMarks](w, r); ok {
		pmDone(w, "pm.site.check", h.svc.SaveChecks(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) Quality(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Quality(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.quality", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
