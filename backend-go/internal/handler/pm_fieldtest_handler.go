package handler

// ═══ 🔬 مركز القيادة ← سجل الاختبارات والقياسات (الموجة الثانية ٣٤) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

// Tests سجل اختبارات المشروع، أو كل المشاريع لما ماكو {id} بالمسار.
func (h *PmHandler) Tests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Tests(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.tests", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddTests(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTestInput](w, r); ok {
		ids, err := h.svc.AddTests(pmMe(r), r.PathValue("id"), in)
		if err != nil {
			pmFail(w, "pm.tests.add", err)
			return
		}
		WriteJSON(w, http.StatusCreated, map[string]any{"ids": ids})
	}
}

func (h *PmHandler) VoidTest(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.tests.void", h.svc.VoidTest(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
