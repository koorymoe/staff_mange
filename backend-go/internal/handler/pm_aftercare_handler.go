package handler

// ═══ 🛡 مركز القيادة ← ما بعد التسليم (الموجة الثانية ٢٦) — قراءة فقط ═══

import "net/http"

func (h *PmHandler) Aftercare(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Aftercare()
	if err != nil {
		pmFail(w, "pm.aftercare", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
