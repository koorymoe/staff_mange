package handler

import (
	"net/http"
	"strconv"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// GET /api/v1/customers/gps
func (h *CustomerHandler) ListGps(w http.ResponseWriter, r *http.Request) {
	customers, err := h.service.ListGpsCustomers()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب قائمة زبائن الجي بي اس")
		return
	}
	WriteJSON(w, http.StatusOK, customers)
}

// PUT /api/v1/customers/{id}
func (h *CustomerHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req model.UpdateCustomerRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}

	customer, err := h.service.Update(id, req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if customer == nil {
		WriteError(w, http.StatusNotFound, "الزبون غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, customer)
}

type CustomerHandler struct {
	service *service.CustomerService
}

func NewCustomerHandler(s *service.CustomerService) *CustomerHandler {
	return &CustomerHandler{service: s}
}

// GET /api/v1/customers
func (h *CustomerHandler) List(w http.ResponseWriter, r *http.Request) {
	// بلا وسائط يرجّع كل الزبائن متل ما كان — أي مستدعي قديم ما ينكسر.
	search := r.URL.Query().Get("search")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	// ⚠️ الحد كان ٢٠٠٠، وعدد الزبائن الفعليين صار ٢٢٩٠+ — فأي طلب
	// بحد ٣٠٠٠ (شاشة الزبائن) كان يُقصّ عند ٢٠٠٠ بصمت وتضيع آخر ~٢٩٠
	// زبون من التصفّح والفلاتر بلا أي تنبيه. رفعناه لـ٥٠٠٠ (هامش
	// فوگ العدد الحالي، نفس منطق الحد بالواجهة).
	if limit > 5000 {
		limit = 5000
	}
	customers, err := h.service.Search(search, limit)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب قائمة العملاء")
		return
	}
	WriteJSON(w, http.StatusOK, customers)
}

// GET /api/customers/{id} — زبون واحد (بند ٧م)
func (h *CustomerHandler) Get(w http.ResponseWriter, r *http.Request) {
	c, err := h.service.Get(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "الزبون غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, c)
}

// GET /api/customers/page?q=&location=&kind=&claim=&gps=&page=&perPage= — بند ٧م
func (h *CustomerHandler) Page(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("perPage"))
	res, err := h.service.Page(repository.CustomerPageQuery{Search: q.Get("q"), Location: q.Get("location"),
		Kind: q.Get("kind"), Claim: q.Get("claim"), GPS: q.Get("gps") == "1", Page: page, PerPage: per})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب قائمة العملاء")
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// GET /api/v1/customers/lookup?phone=xxx
func (h *CustomerHandler) Lookup(w http.ResponseWriter, r *http.Request) {
	phone := r.URL.Query().Get("phone")
	if phone == "" {
		WriteError(w, http.StatusBadRequest, "رقم الهاتف مطلوب")
		return
	}

	customer, err := h.service.Lookup(phone)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر البحث عن العميل")
		return
	}
	if customer == nil {
		WriteError(w, http.StatusNotFound, "العميل غير موجود")
		return
	}
	WriteJSON(w, http.StatusOK, customer)
}

// POST /api/v1/customers
func (h *CustomerHandler) FindOrCreate(w http.ResponseWriter, r *http.Request) {
	var req model.CreateCustomerRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}

	customer, err := h.service.FindOrCreate(req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, customer)
}
