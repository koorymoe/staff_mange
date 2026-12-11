package handler

// ═══ 📐 مركز القيادة ← سجل المخططات ومراجعاتها وكتب الإرسال (الموجة الثانية ٣٠) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Drawings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Drawings(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.drawings", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddDrawing(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmDrawingInput](w, r); ok {
		id, err := h.svc.AddDrawing(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.drawing.add", id, err)
	}
}

func (h *PmHandler) AddDrawingRev(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmDrawingRevInput](w, r); ok {
		pmDone(w, "pm.drawing.rev", h.svc.AddDrawingRev(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) RetireDrawing(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.drawing.retire", h.svc.RetireDrawing(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) VoidDrawingRev(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.drawing.rev_void", h.svc.VoidDrawingRev(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddTransmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTransmittalInput](w, r); ok {
		id, err := h.svc.AddTransmittal(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.transmittal.add", id, err)
	}
}

func (h *PmHandler) AckTransmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTransmittalAck](w, r); ok {
		pmDone(w, "pm.transmittal.ack", h.svc.AckTransmittal(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) VoidTransmittal(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.transmittal.void", h.svc.VoidTransmittal(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
