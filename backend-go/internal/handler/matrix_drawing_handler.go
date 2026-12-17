package handler

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ 📐 رسومات ماتركس (ع 12-17) — العرض والتنزيل ═══
// الرسمة لصاحبها (والمالك والمدير). الغريب «مو موجود» (404) — نفس قاعدة الحجب بالنظام.

type MatrixDrawingHandler struct {
	svc *service.MatrixDrawingService
}

func NewMatrixDrawingHandler(svc *service.MatrixDrawingService) *MatrixDrawingHandler {
	return &MatrixDrawingHandler{svc: svc}
}

// GET /api/matrix/drawings — رسوماتي
func (h *MatrixDrawingHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.List(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الرسومات")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/matrix/drawings/{id} — الرسمة بأوراقها
func (h *MatrixDrawingHandler) Get(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Get(middleware.EmployeeIDFromContext(r), isTopRole(r), r.PathValue("id"))
	if errors.Is(err, service.ErrDrawingHidden) {
		WriteError(w, http.StatusNotFound, "الرسمة غير موجودة")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الرسمة")
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

var unsafeFileChars = regexp.MustCompile(`[^\p{L}\p{N}\-_ ]+`)

// GET /api/matrix/drawings/{id}/dxf — ملف الأوتوكاد
func (h *MatrixDrawingHandler) DXF(w http.ResponseWriter, r *http.Request) {
	dxf, title, err := h.svc.DXF(middleware.EmployeeIDFromContext(r), isTopRole(r), r.PathValue("id"))
	if errors.Is(err, service.ErrDrawingHidden) {
		WriteError(w, http.StatusNotFound, "الرسمة غير موجودة")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر تجهيز الملف")
		return
	}
	name := strings.TrimSpace(unsafeFileChars.ReplaceAllString(title, " "))
	if name == "" {
		name = "drawing"
	}
	w.Header().Set("Content-Type", "application/dxf")
	w.Header().Set("Content-Disposition", `attachment; filename="drawing.dxf"; filename*=UTF-8''`+url.PathEscape(name)+".dxf")
	_, _ = w.Write([]byte(dxf))
}
