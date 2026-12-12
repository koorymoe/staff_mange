package handler

// ═══ 🦺 مركز القيادة ← سجل السلامة بالموقع (الموجة الثانية ٣٣) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

// Safety سجل سلامة المشروع، أو كل المشاريع لما ماكو {id} بالمسار.
func (h *PmHandler) Safety(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Safety(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.safety", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddSafetyEvent(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSafetyEventInput](w, r); ok {
		id, err := h.svc.AddSafetyEvent(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.safety.event", id, err)
	}
}

func (h *PmHandler) AddSafetyAction(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSafetyActionInput](w, r); ok {
		pmDone(w, "pm.safety.action", h.svc.AddSafetyAction(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) CloseSafetyEvent(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSafetyClose](w, r); ok {
		pmDone(w, "pm.safety.close", h.svc.CloseSafetyEvent(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) VoidSafetyEvent(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.safety.void", h.svc.VoidSafetyEvent(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) DoneSafetyAction(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSafetyDone](w, r); ok {
		pmDone(w, "pm.safety.action_done", h.svc.DoneSafetyAction(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) VoidSafetyAction(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.safety.action_void", h.svc.VoidSafetyAction(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddSafetyTalk(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSafetyTalkInput](w, r); ok {
		id, err := h.svc.AddSafetyTalk(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.safety.talk", id, err)
	}
}

func (h *PmHandler) VoidSafetyTalk(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.safety.talk_void", h.svc.VoidSafetyTalk(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
