package handler

import (
	"net/http"
	"strconv"
	"time"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// SolarInquiryHandler استفسارات الطاقة الشمسية (دازاي 11-12). الصلاحيات بالخدمة؛ الرفض 404.
type SolarInquiryHandler struct{ svc *service.SolarInquiryService }

func NewSolarInquiryHandler(s *service.SolarInquiryService) *SolarInquiryHandler {
	return &SolarInquiryHandler{svc: s}
}

func (h *SolarInquiryHandler) reply(w http.ResponseWriter, x any, err error, created bool) {
	if err == service.ErrInquiryHidden {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	WriteJSON(w, code, x)
}

// GET /api/solar-inquiries
func (h *SolarInquiryHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, access, err := h.svc.List(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	h.reply(w, map[string]any{"items": rows, "access": access}, err, false)
}

// GET /api/solar-inquiries/price-ranges?minKw=&maxKw= — مدى الأسعار من المنظومات المسجّلة
func (h *SolarInquiryHandler) PriceRanges(w http.ResponseWriter, r *http.Request) {
	minKw, _ := strconv.ParseFloat(r.URL.Query().Get("minKw"), 64)
	maxKw, _ := strconv.ParseFloat(r.URL.Query().Get("maxKw"), 64)
	tiers, err := h.svc.PriceRanges(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), minKw, maxKw)
	h.reply(w, map[string]any{"tiers": tiers}, err, false)
}

// GET /api/solar-inquiries/config — استهلاك الأجهزة وأسعار الأحجام (دازاي 11-27)
func (h *SolarInquiryHandler) Config(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Config(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	h.reply(w, c, err, false)
}

// PUT /api/solar-inquiries/config — المدير والمالك
func (h *SolarInquiryHandler) SaveConfig(w http.ResponseWriter, r *http.Request) {
	var in service.SolarIntakeConfig
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	c, err := h.svc.SaveConfig(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), in)
	h.reply(w, c, err, false)
}

// POST /api/solar-inquiries {customerName, phone, area, note, intake, siteVisitAt}
func (h *SolarInquiryHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CustomerName string                 `json:"customerName"`
		Phone        string                 `json:"phone"`
		Area         string                 `json:"area"`
		Note         string                 `json:"note"`
		Intake       *service.InquiryIntake `json:"intake"`
		SiteVisitAt  *time.Time             `json:"siteVisitAt"`
		Answered     bool                   `json:"answered"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	x, err := h.svc.Create(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), in.CustomerName, in.Phone, in.Area, in.Note, in.Intake, in.SiteVisitAt, in.Answered)
	h.reply(w, x, err, true)
}

// POST /api/solar-inquiries/{id}/claim
func (h *SolarInquiryHandler) Claim(w http.ResponseWriter, r *http.Request) {
	x, err := h.svc.Claim(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), r.PathValue("id"))
	h.reply(w, x, err, false)
}

// POST /api/solar-inquiries/{id}/contact {outcome, note, quoteGiven, quoteAmount}
func (h *SolarInquiryHandler) Contact(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Outcome     string   `json:"outcome"`
		Note        string   `json:"note"`
		QuoteGiven  *bool    `json:"quoteGiven"`
		QuoteAmount *float64 `json:"quoteAmount"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	x, err := h.svc.TechContact(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), r.PathValue("id"), in.Outcome, in.Note, in.QuoteGiven, in.QuoteAmount)
	h.reply(w, x, err, false)
}

// POST /api/solar-inquiries/{id}/quality
func (h *SolarInquiryHandler) Quality(w http.ResponseWriter, r *http.Request) {
	var in service.QualityInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	x, err := h.svc.QualityCheck(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), r.PathValue("id"), in)
	h.reply(w, x, err, false)
}
