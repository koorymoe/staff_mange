package handler

// ═══ 💵 مركز القيادة ← التدفق النقدي (الموجة الثانية ٢٥) — قراءة فقط ═══

import "net/http"

func (h *PmHandler) CashFlow(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CashFlow(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.cashflow", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
