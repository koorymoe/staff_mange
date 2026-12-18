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
	h.serve(w, r, "dxf")
}

// GET /api/matrix/drawings/{id}/export/{format} — صيغ برامج التصميم (ع 12-18):
// dxf (أوتوكاد) · ifc (ريفت/أرشيكاد/سكتشاب) · obj (ثري دي ماكس/بلندر) · drawio (draw.io/Visio)
func (h *MatrixDrawingHandler) Export(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, strings.ToLower(r.PathValue("format")))
}

func (h *MatrixDrawingHandler) serve(w http.ResponseWriter, r *http.Request, format string) {
	f, err := h.svc.Export(middleware.EmployeeIDFromContext(r), isTopRole(r), r.PathValue("id"), format)
	if errors.Is(err, service.ErrDrawingHidden) {
		WriteError(w, http.StatusNotFound, "الرسمة غير موجودة")
		return
	}
	if errors.Is(err, service.ErrDrawingFormat) {
		WriteError(w, http.StatusNotFound, "الصيغة غير متوفرة لهالرسمة")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر تجهيز الملف")
		return
	}
	name := strings.TrimSpace(unsafeFileChars.ReplaceAllString(f.Title, " "))
	if name == "" {
		name = "drawing"
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", `attachment; filename="drawing.`+f.Ext+`"; filename*=UTF-8''`+url.PathEscape(name)+"."+f.Ext)
	_, _ = w.Write(f.Data)
}
