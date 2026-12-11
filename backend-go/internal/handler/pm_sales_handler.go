package handler

// ═══ 🏘️ مركز القيادة ← بيع الوحدات بالأقساط — المعالجات ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Sales(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Sales(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.sales", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) SalesOverview(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SalesOverview()
	if err != nil {
		pmFail(w, "pm.sales.overview", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddSaleUnit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSaleUnitInput](w, r); ok {
		id, err := h.svc.AddSaleUnit(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.unit.add", id, err)
	}
}

func (h *PmHandler) UpdateSaleUnit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSaleUnitInput](w, r); ok {
		pmDone(w, "pm.unit.update", h.svc.UpdateSaleUnit(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ArchiveSaleUnit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.unit.archive", h.svc.ArchiveSaleUnit(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) Reserve(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmReserveInput](w, r); ok {
		id, err := h.svc.Reserve(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.reservation.add", id, err)
	}
}

func (h *PmHandler) CancelReservation(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.reservation.cancel", h.svc.CancelReservation(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) CreateSale(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmSaleInput](w, r); ok {
		id, err := h.svc.CreateSale(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.sale.add", id, err)
	}
}

func (h *PmHandler) PayInstallment(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmReceiptInput](w, r); ok {
		id, err := h.svc.PayInstallment(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.receipt.add", id, err)
	}
}

func (h *PmHandler) VoidReceipt(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.receipt.void", h.svc.VoidReceipt(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) DeliverSale(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		On   string `json:"on"`
		Note string `json:"note"`
	}](w, r)
	if ok {
		pmDone(w, "pm.sale.deliver", h.svc.DeliverSale(pmMe(r), r.PathValue("id"), in.On, in.Note))
	}
}

func (h *PmHandler) CancelSale(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.sale.cancel", h.svc.CancelSale(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) PayCommission(w http.ResponseWriter, r *http.Request) {
	if _, ok := pmDecode[struct{}](w, r); ok {
		pmDone(w, "pm.sale.commission", h.svc.PayCommission(pmMe(r), r.PathValue("id")))
	}
}

func (h *PmHandler) TransferSale(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTransferInput](w, r); ok {
		pmDone(w, "pm.sale.transfer", h.svc.TransferSale(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) SalesDue(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SalesDue()
	if err != nil {
		pmFail(w, "pm.sales.due", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}
