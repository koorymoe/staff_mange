package handler

// ═══ 👷 مركز القيادة ← الفرق وتوزيعها على المواقع (الموجة الثانية ٣٦) ═══

import (
	"net/http"
	"strconv"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Crews(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Crews()
	if err != nil {
		pmFail(w, "pm.crews", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddCrew(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCrewInput](w, r); ok {
		id, err := h.svc.AddCrew(pmMe(r), in)
		pmCreated(w, "pm.crews.add", id, err)
	}
}

func (h *PmHandler) RetireCrew(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.crews.retire", h.svc.RetireCrew(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

// CrewPlan ?from=YYYY-MM-DD&days=14&projectId=
func (h *PmHandler) CrewPlan(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	out, err := h.svc.CrewPlan(q.Get("from"), days, q.Get("projectId"))
	if err != nil {
		pmFail(w, "pm.crews.plan", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AssignCrew(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCrewAssignInput](w, r); ok {
		n, err := h.svc.AssignCrew(pmMe(r), r.PathValue("id"), in)
		if err != nil {
			pmFail(w, "pm.crews.assign", err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]int{"days": n})
	}
}

func (h *PmHandler) CancelCrewSlots(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCrewCancel](w, r); ok {
		n, err := h.svc.CancelCrewSlots(pmMe(r), in)
		if err != nil {
			pmFail(w, "pm.crews.cancel", err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]int{"cancelled": n})
	}
}
