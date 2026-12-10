package handler

// ═══ 🏢 مركز القيادة ← إدارة عقارات الغير — المعالجات ═══
// قراءة الطلب ← الخدمة ← الرد. الحارس (توكن مركز القيادة بس) بالراوتر.

import (
	"net/http"

	"staffmange-api/internal/service"
)

type ReHandler struct{ svc *service.ReService }

func NewReHandler(svc *service.ReService) *ReHandler { return &ReHandler{svc: svc} }

func reJSON(w http.ResponseWriter, where string, out any, err error) {
	if err != nil {
		pmFail(w, where, err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *ReHandler) Overview(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Overview()
	reJSON(w, "re.overview", out, err)
}

func (h *ReHandler) Customers(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Customers(r.URL.Query().Get("q"))
	reJSON(w, "re.customers", out, err)
}

func (h *ReHandler) Get(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Get(r.PathValue("id"))
	reJSON(w, "re.get", out, err)
}

func (h *ReHandler) Statement(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Statement(r.PathValue("id"), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	reJSON(w, "re.statement", out, err)
}

func (h *ReHandler) CreateProperty(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.RePropertyInput](w, r); ok {
		id, err := h.svc.CreateProperty(pmMe(r), in)
		pmCreated(w, "re.property.create", id, err)
	}
}

func (h *ReHandler) UpdateProperty(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.RePropertyInput](w, r); ok {
		pmDone(w, "re.property.update", h.svc.UpdateProperty(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *ReHandler) ArchiveProperty(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.property.archive", h.svc.ArchiveProperty(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *ReHandler) AddUnit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReUnitInput](w, r); ok {
		id, err := h.svc.AddUnit(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.unit.add", id, err)
	}
}

func (h *ReHandler) UpdateUnit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReUnitInput](w, r); ok {
		pmDone(w, "re.unit.update", h.svc.UpdateUnit(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *ReHandler) ArchiveUnit(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.unit.archive", h.svc.ArchiveUnit(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *ReHandler) AddLease(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReLeaseInput](w, r); ok {
		id, err := h.svc.AddLease(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.lease.add", id, err)
	}
}

func (h *ReHandler) EndLease(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReLeaseEnd](w, r); ok {
		pmDone(w, "re.lease.end", h.svc.EndLease(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *ReHandler) AddCharge(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReChargeInput](w, r); ok {
		id, err := h.svc.AddCharge(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.charge.add", id, err)
	}
}

func (h *ReHandler) VoidCharge(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.charge.void", h.svc.VoidCharge(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *ReHandler) PayCharge(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.RePayInput](w, r); ok {
		id, err := h.svc.PayCharge(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.payment.add", id, err)
	}
}

func (h *ReHandler) VoidPayment(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.payment.void", h.svc.VoidPayment(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *ReHandler) AddExpense(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.ReExpenseInput](w, r); ok {
		id, err := h.svc.AddExpense(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.expense.add", id, err)
	}
}

func (h *ReHandler) VoidExpense(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.expense.void", h.svc.VoidExpense(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *ReHandler) AddPayout(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.RePayInput](w, r); ok {
		id, err := h.svc.AddPayout(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "re.payout.add", id, err)
	}
}

func (h *ReHandler) VoidPayout(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "re.payout.void", h.svc.VoidPayout(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
