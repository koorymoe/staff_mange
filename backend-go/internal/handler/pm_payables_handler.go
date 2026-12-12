package handler

// ═══ 🧾 مركز القيادة ← فواتير الموردين ودفعاتهم (الموجة الثانية ٣٨) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

// Payables ?partyId= — وعلى مسار المشروع يحصرها بمشروعه.
func (h *PmHandler) Payables(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	if pid == "" {
		pid = r.URL.Query().Get("projectId")
	}
	out, err := h.svc.Payables(pid, r.URL.Query().Get("partyId"))
	if err != nil {
		pmFail(w, "pm.payables", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddSupplierInvoice(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSupplierInvoiceInput](w, r); ok {
		id, err := h.svc.AddSupplierInvoice(pmMe(r), in)
		pmCreated(w, "pm.payables.add", id, err)
	}
}

func (h *PmHandler) PaySupplierInvoice(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSupplierPayInput](w, r); ok {
		id, err := h.svc.PaySupplierInvoice(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.payables.pay", id, err)
	}
}

func (h *PmHandler) VoidSupplierInvoice(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.payables.void", h.svc.VoidSupplierInvoice(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) VoidSupplierPayment(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.payables.pay_void", h.svc.VoidSupplierPayment(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

// Statement ?from=YYYY-MM-DD&to=YYYY-MM-DD
func (h *PmHandler) Statement(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.Statement(r.PathValue("id"), q.Get("from"), q.Get("to"))
	if err != nil {
		pmFail(w, "pm.payables.statement", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
