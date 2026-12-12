package handler

// ═══ 🏁 مركز القيادة ← جاهزية التسليم (الموجة الثانية ٣٥) — قراءة فقط ═══

import "net/http"

func (h *PmHandler) Readiness(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Readiness(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.readiness", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) ReadinessBoard(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ReadinessBoard()
	if err != nil {
		pmFail(w, "pm.readiness.all", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
