package handler

// ═══ 📋 مركز القيادة ← التقرير اليومي الكامل (الموجة الثانية ١٦) ═══

import "net/http"

import "staffmange-api/internal/service"

func (h *PmHandler) DailyReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.DailyReport(r.PathValue("id"), q.Get("from"), q.Get("to"))
	if err != nil {
		pmFail(w, "pm.daily", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddLogLine(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmLogLineInput](w, r); ok {
		id, err := h.svc.AddLogLine(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.logline.add", id, err)
	}
}

func (h *PmHandler) VoidLogLine(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.logline.void", h.svc.VoidLogLine(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
