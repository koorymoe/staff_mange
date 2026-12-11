package handler

// ═══ 🗓️ مركز القيادة ← محاضر الاجتماعات ومتابعة القرارات (الموجة الثانية ٢١) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Meetings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Meetings(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.meetings", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddMeeting(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMeetingInput](w, r); ok {
		id, err := h.svc.AddMeeting(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.meeting.add", id, err)
	}
}

func (h *PmHandler) AddMeetingAction(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMeetingActionInput](w, r); ok {
		id, err := h.svc.AddMeetingAction(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.meeting.action", id, err)
	}
}

func (h *PmHandler) VoidMeeting(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.meeting.void", h.svc.VoidMeeting(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) CloseMeetingAction(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Status string  `json:"status"`
		Note   *string `json:"note"`
	}](w, r)
	if ok {
		pmDone(w, "pm.meeting.action.close", h.svc.CloseMeetingAction(pmMe(r), r.PathValue("id"), in.Status, in.Note))
	}
}
