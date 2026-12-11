package handler

// ═══ ✉️ مركز القيادة ← سجل المراسلات (الموجة الثانية ٢٠) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Letters(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Letters(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.letters", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddLetter(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmLetterInput](w, r); ok {
		id, err := h.svc.AddLetter(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.letter.add", id, err)
	}
}

func (h *PmHandler) CloseLetter(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.letter.close", h.svc.CloseLetter(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) VoidLetter(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.letter.void", h.svc.VoidLetter(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
