package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// PublicHolidayHandler (المرحلة ٦ب — 12-11) العطل الرسمية: القراءة للجميع، والإضافة والإيقاف للمالك.
type PublicHolidayHandler struct{ svc *service.PublicHolidayService }

func NewPublicHolidayHandler(svc *service.PublicHolidayService) *PublicHolidayHandler {
	return &PublicHolidayHandler{svc: svc}
}

// List GET /api/attendance/holidays?year=2026
func (h *PublicHolidayHandler) List(w http.ResponseWriter, r *http.Request) {
	year := time.Now().Year()
	if y, err := strconv.Atoi(r.URL.Query().Get("year")); err == nil && y >= 2020 && y <= 2100 {
		year = y
	}
	list, err := h.svc.List(year)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب العطل")
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

// Add POST /api/attendance/holidays {day, name}
func (h *PublicHolidayHandler) Add(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Day  string `json:"day"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	x, err := h.svc.Add(middleware.EmployeeIDFromContext(r), in.Day, in.Name)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, x)
}

// Stop POST /api/attendance/holidays/{id}/stop {reason}
func (h *PublicHolidayHandler) Stop(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if err := h.svc.Stop(middleware.EmployeeIDFromContext(r), r.PathValue("id"), in.Reason); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
