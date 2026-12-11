package handler

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ المخزن بالرصيد (المرحلة ٧ — 12-11، INVENTORY ٢ بـv2) ═══
type StockHandler struct {
	db  *sqlx.DB
	svc *service.StockService
}

func NewStockHandler(db *sqlx.DB, svc *service.StockService) *StockHandler {
	return &StockHandler{db: db, svc: svc}
}

func stockList[T any](w http.ResponseWriter, rows T, err error, what string) {
	if err != nil {
		log.Printf("stock %s: %v", what, err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب "+what)
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/stock/locations
func (h *StockHandler) Locations(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Locations()
	stockList(w, rows, err, "المواقع")
}

// GET /api/stock/balances
func (h *StockHandler) Balances(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Balances()
	stockList(w, rows, err, "الرصيد")
}

// GET /api/stock/moves?productId=&locationId=
func (h *StockHandler) Moves(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := h.svc.Moves(q.Get("productId"), q.Get("locationId"))
	stockList(w, rows, err, "الحركات")
}

// GET /api/stock/products — قائمة خفيفة للاختيار (بلا صور).
func (h *StockHandler) Products(w http.ResponseWriter, r *http.Request) {
	rows := []struct {
		ID    string  `db:"id" json:"id"`
		Name  string  `db:"name" json:"name"`
		Model *string `db:"modelName" json:"model"`
		Unit  *string `db:"unit" json:"unit"`
	}{}
	err := h.db.Select(&rows, `SELECT id, name, "modelName", unit FROM "Product" ORDER BY name LIMIT 5000`)
	stockList(w, rows, err, "المواد")
}

// GET /api/stock/people — الموظفون النشطون (للصرف لموظف).
func (h *StockHandler) People(w http.ResponseWriter, r *http.Request) {
	rows := []struct {
		ID   string `db:"id" json:"id"`
		Name string `db:"name" json:"name"`
	}{}
	err := h.db.Select(&rows, `SELECT id, name FROM "Employee" WHERE status::text = 'ACTIVE' AND role::text <> 'OWNER' ORDER BY name`)
	stockList(w, rows, err, "الموظفين")
}

// POST /api/stock/moves
func (h *StockHandler) Move(w http.ResponseWriter, r *http.Request) {
	var in service.StockMoveInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	id, err := h.svc.Move(in, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// POST /api/stock/locations
func (h *StockHandler) CreateLocation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	id, err := h.svc.CreateLocation(in.Name, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PUT /api/stock/locations/{id}
func (h *StockHandler) RenameLocation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.RenameLocation(r.PathValue("id"), in.Name); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/stock/locations/{id}/active
func (h *StockHandler) SetLocationActive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active bool   `json:"active"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.SetLocationActive(r.PathValue("id"), in.Active, in.Reason); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /api/stock/minimums/{productId}
func (h *StockHandler) SetMinimum(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MinQty float64 `json:"minQty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.SetMinimum(r.PathValue("productId"), in.MinQty, middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
