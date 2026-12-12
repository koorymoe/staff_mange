package handler

// ═══ 🗓️ مركز القيادة ← التقرير الأسبوعي للزبون (الموجة الثانية ٣٧) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

// Weekly ?week=YYYY-MM-DD (أي يوم بالأسبوع؛ الافتراضي هذا الأسبوع)
func (h *PmHandler) Weekly(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Weekly(r.PathValue("id"), r.URL.Query().Get("week"))
	if err != nil {
		pmFail(w, "pm.weekly", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) IssueWeekly(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmWeeklyInput](w, r); ok {
		id, err := h.svc.IssueWeekly(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.weekly.issue", id, err)
	}
}

func (h *PmHandler) WeeklyReport(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.WeeklyReport(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.weekly.get", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) VoidWeekly(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.weekly.void", h.svc.VoidWeekly(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
