package handler

import (
	"errors"
	"log"
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ 📸 الكادر بالموقع + الحجوزات الكبيرة (ع 12-16) ═══
// كل المسارات بصلاحية «تنبيهات الميدان» (site_photo_alerts) — والمالك والمدير يعبرون.

type SiteAlertHandler struct{ s *service.SiteAlertService }

func NewSiteAlertHandler(s *service.SiteAlertService) *SiteAlertHandler {
	return &SiteAlertHandler{s: s}
}

// GET /api/site-alerts?day=YYYY-MM-DD
func (h *SiteAlertHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.s.ListDay(r.URL.Query().Get("day"))
	if err != nil {
		if errors.Is(err, service.ErrSiteAlertBadDay) {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("[site-alerts] list: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب التنبيهات")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/site-alerts/live — التنبيه البارز (يتحدّث كل نص دقيقة بالواجهة)
func (h *SiteAlertHandler) Live(w http.ResponseWriter, r *http.Request) {
	rows, err := h.s.Live()
	if err != nil {
		log.Printf("[site-alerts] live: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب التنبيهات")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// POST /api/site-alerts/{id}/handled — «تواصلت وطلبت الصور»
func (h *SiteAlertHandler) Handled(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note string `json:"note"`
	}
	_ = DecodeJSON(r, &body)
	err := h.s.Handle(r.PathValue("id"), middleware.EmployeeIDFromContext(r), body.Note)
	switch {
	case err == nil:
		WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
	case errors.Is(err, service.ErrSiteAlertNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrSiteAlertHandled):
		WriteError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("[site-alerts] handle: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر الحفظ")
	}
}

// GET /api/site-alerts/big-bookings?scope=active|recent
func (h *SiteAlertHandler) BigBookings(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if scope != "recent" {
		scope = "active"
	}
	rows, kws, err := h.s.BigBookings(scope)
	if err != nil {
		log.Printf("[site-alerts] big: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الحجوزات")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"bookings": rows, "keywords": kws})
}

// GET /api/site-alerts/keywords
func (h *SiteAlertHandler) Keywords(w http.ResponseWriter, r *http.Request) {
	kws, err := h.s.Keywords()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الكلمات")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"keywords": kws})
}

// PUT /api/site-alerts/keywords — القائمة كاملة
func (h *SiteAlertHandler) SetKeywords(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keywords []string `json:"keywords"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	kws, err := h.s.SetKeywords(body.Keywords, middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"keywords": kws})
}

// OnAlertBooking يفتح صور الشغل (معالجات WorkPhotoHandler نفسها) لصاحب الصلاحية — بس على حجز
// عليه تنبيه، مو أي حجز بالنظام.
func (h *SiteAlertHandler) OnAlertBooking(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.s.HasAlertFor(r.PathValue("id")) {
			WriteError(w, http.StatusNotFound, "الحجز ما عليه تنبيه")
			return
		}
		next(w, r)
	}
}
