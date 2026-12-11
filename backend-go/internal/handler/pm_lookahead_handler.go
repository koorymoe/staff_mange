package handler

// ═══ 📅 مركز القيادة ← خطة الأسابيع الثلاثة القادمة (الموجة الثانية ٢٧) — قراءة فقط ═══

import "net/http"

func (h *PmHandler) Lookahead(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Lookahead(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.lookahead", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
