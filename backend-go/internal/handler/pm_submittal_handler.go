package handler

// ═══ 📨 مركز القيادة ← التقديمات واعتماد المواد — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Submittals(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Submittals(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.submittals", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddSubmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSubmittalInput](w, r); ok {
		id, err := h.svc.AddSubmittal(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.submittal.add", id, err)
	}
}

func (h *PmHandler) ReplySubmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSubmittalReply](w, r); ok {
		pmDone(w, "pm.submittal.reply", h.svc.ReplySubmittal(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ResubmitSubmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[struct {
		SubmittedOn string  `json:"submittedOn"`
		DueDate     *string `json:"dueDate"`
	}](w, r); ok {
		id, err := h.svc.ResubmitSubmittal(pmMe(r), r.PathValue("id"), in.SubmittedOn, in.DueDate)
		pmCreated(w, "pm.submittal.resubmit", id, err)
	}
}

func (h *PmHandler) CancelSubmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.submittal.cancel", h.svc.CancelSubmittal(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
