package handler

// ═══ 📦 مركز القيادة ← ملف التسليم والضمانات (الموجة الثانية ٢٤) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) HandoverDocs(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.HandoverDocs(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.handover_docs", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddHandoverDoc(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmHandoverDocInput](w, r); ok {
		id, err := h.svc.AddHandoverDoc(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.handover_doc.add", id, err)
	}
}

func (h *PmHandler) AddHandoverStarter(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.AddHandoverStarter(pmMe(r), r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.handover_doc.starter", err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]int{"added": n})
}

func (h *PmHandler) ReceiveHandoverDoc(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmHandoverReceive](w, r); ok {
		pmDone(w, "pm.handover_doc.receive", h.svc.ReceiveHandoverDoc(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) DeliverHandoverDoc(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmHandoverDeliver](w, r); ok {
		pmDone(w, "pm.handover_doc.deliver", h.svc.DeliverHandoverDoc(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) WaiveHandoverDoc(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.handover_doc.waive", h.svc.WaiveHandoverDoc(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) VoidHandoverDoc(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.handover_doc.void", h.svc.VoidHandoverDoc(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
