package handler

// ═══ 🧾 مركز القيادة ← أوامر الشراء من الموردين (الموجة الثانية ٣٢) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

// PurchaseOrders أوامر الشراء: كلها، أو لمشروع إذا المسار بيه {id}.
func (h *PmHandler) PurchaseOrders(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PurchaseOrders(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.purchase_orders", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddPurchaseOrder(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPurchaseOrderInput](w, r); ok {
		id, err := h.svc.AddPurchaseOrder(pmMe(r), in)
		pmCreated(w, "pm.purchase.order", id, err)
	}
}

func (h *PmHandler) ReceivePurchase(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmPOReceiveInput](w, r); ok {
		id, err := h.svc.ReceivePurchase(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.purchase.receive", id, err)
	}
}

func (h *PmHandler) CancelPurchaseOrder(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.purchase.cancel", h.svc.CancelPurchaseOrder(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) ClosePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.purchase.close", h.svc.ClosePurchaseOrder(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) VoidPurchaseReceipt(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.purchase.receive_void", h.svc.VoidPurchaseReceipt(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
