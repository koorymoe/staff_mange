package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"staffmange-api/internal/authz"
	"staffmange-api/internal/repository"
	"time"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ تقييم الموظفين: ماتركس ٦٠٪ + البشر ٤٠٪ (قرار (ع) 10-05) ═══
// المدير/المالك: الكل. المراقب: الكل عدا نفسه. الموظف: تقييمه هو بس.
type StaffScoreHandler struct{ svc *service.MatrixScoreService }

func NewStaffScoreHandler(svc *service.MatrixScoreService) *StaffScoreHandler {
	return &StaffScoreHandler{svc: svc}
}

// GET /api/staff-score?month=
func (h *StaffScoreHandler) Board(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.Board(r.URL.Query().Get("month"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر حساب التقييم")
		return
	}
	if !authz.SeeAll(r, nil, authz.StaffScores) { // (11-04) محرك الصلاحيات
		b = boardWithout(b, middleware.EmployeeIDFromContext(r))
	}
	WriteJSON(w, http.StatusOK, b)
}

// boardWithout نسخة من اللوحة بلا صاحب الطلب. اللوحة الأصلية محفوظة ومشتركة،
// فالتعديل عليها چان يمسحه من لوحة الباقين.
func boardWithout(b *service.StaffScoreBoard, me string) *service.StaffScoreBoard {
	own := *b
	own.Staff = make([]service.StaffScore, 0, len(b.Staff))
	for _, s := range b.Staff {
		if s.ID != me {
			own.Staff = append(own.Staff, s)
		}
	}
	return &own
}

// GET /api/staff-score/{id}
func (h *StaffScoreHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !authz.SeeAll(r, nil, authz.StaffScores) && id == middleware.EmployeeIDFromContext(r) {
		WriteError(w, http.StatusNotFound, "تقييمك تشوفه من «تقييمي»")
		return
	}
	// (دازاي 11-16) ?view=prev: تقييمه بدوره القديم إذا تغيّر دوره هالشهر
	d, err := h.svc.DetailView(id, r.URL.Query().Get("month"), r.URL.Query().Get("view"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, d)
}

// GET /api/staff-score/peers — قرار (ع) 10-08: كل موظف يشوف تقييم ماتركس
// لزملائه بالترتيب (الاسم والرقم بس، بلا التفاصيل).
func (h *StaffScoreHandler) Peers(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.Board("")
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر حساب التقييم")
		return
	}
	type peer struct {
		ID    string   `json:"id"`
		Final *float64 `json:"final"`
	}
	out := make([]peer, 0, len(b.Staff))
	for _, s := range b.Staff {
		out = append(out, peer{ID: s.ID, Final: s.Final})
	}
	WriteJSON(w, http.StatusOK, out)
}

// GET /api/staff-score/me
func (h *StaffScoreHandler) Mine(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Detail(middleware.EmployeeIDFromContext(r), r.URL.Query().Get("month"))
	if errors.Is(err, service.ErrNotScorable) {
		WriteJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil { // چان يرجع فاضي، فالموظف يشوف «ماكو تقييم» وهو الحساب فشل
		errlog.Err(err)
		WriteError(w, http.StatusInternalServerError, "تعذر حساب التقييم")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"score": d, "on": h.svc.On()})
}

// POST /api/matrix-score/{id}/cancel — المدير يلغي نقطة غلط.
func (h *StaffScoreHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if len([]rune(in.Note)) < 3 {
		WriteError(w, http.StatusBadRequest, "اكتب لماذا تلغيها")
		return
	}
	defer service.InvalidateBoard()
	if err := h.svc.Repo().Cancel(r.PathValue("id"), middleware.EmployeeIDFromContext(r), in.Note); err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/staff-score/run — احسب هسه (المدير).
func (h *StaffScoreHandler) Run(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.Run(time.Now())
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"added": n})
}

type rateIn struct {
	BookingID string  `json:"bookingId"`
	RateeID   string  `json:"rateeId"`
	Score     int     `json:"score"`
	Note      *string `json:"note"`
}

// POST /api/staff-ratings/{stage} — COORD_LEADER | AUDIT | QUALITY_CALL | MONITOR_PERIODIC
// (كل محطة بحارسها بالمسار).
func (h *StaffScoreHandler) rate(stage string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in rateIn
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
			return
		}
		me := middleware.EmployeeIDFromContext(r)
		var err error
		if stage == "MONITOR_PERIODIC" {
			err = h.svc.RatePeriodic(me, middleware.RoleFromContext(r), in.RateeID, in.Score, in.Note)
		} else {
			err = h.svc.RateOnBooking(stage, me, in.BookingID, in.RateeID, in.Score, in.Note)
		}
		if errors.Is(err, repository.ErrAIOnlyRatee) {
			WriteError(w, http.StatusNotFound, "غير موجود")
			return
		}
		if err != nil {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func (h *StaffScoreHandler) RateCoord() http.HandlerFunc    { return h.rate("COORD_LEADER") }
func (h *StaffScoreHandler) RateAudit() http.HandlerFunc    { return h.rate("AUDIT") }
func (h *StaffScoreHandler) RateQuality() http.HandlerFunc  { return h.rate("QUALITY_CALL") }
func (h *StaffScoreHandler) RatePeriodic() http.HandlerFunc { return h.rate("MONITOR_PERIODIC") }

// GET /api/staff-ratings/booking/{id}?stage=
func (h *StaffScoreHandler) BookingState(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.BookingRatings(r.URL.Query().Get("stage"), middleware.EmployeeIDFromContext(r), r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// GET /api/staff-ratings/coord-pending — حجوزات رجعت وتنتظر تقييم الليدر.
func (h *StaffScoreHandler) CoordPending(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Repo().PendingCoordLeader(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/staff-ratings/periodic
func (h *StaffScoreHandler) PeriodicState(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Periodic(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// GET /api/staff-ratings/audit-pending — حجوزات تنتظر تقييم المراقب.
func (h *StaffScoreHandler) AuditPending(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Repo().PendingAudit(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/staff-score/explain (دازاي 11-18) — كل موظف: مجموعته، قواعده، مقيّميه، الفلوس، وليش.
// بس لمن يشوف تقييم الكل (نفس محرك الصلاحيات)؛ غيره 404.
func (h *StaffScoreHandler) Explain(w http.ResponseWriter, r *http.Request) {
	if !authz.SeeAll(r, nil, authz.StaffScores) {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	rows, err := h.svc.ExplainScores()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذّر")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// ServiceTimes GET /api/staff-score/service-times — الوقت القياسي لكل خدمة (المتعلَّم + تعديل المالك).
func (h *StaffScoreHandler) ServiceTimes(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Repo().ServiceStandards()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذّر")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": rows, "graceOk": service.TimeGraceOK, "gracePartial": service.TimeGracePartial})
}

// SetServiceTime PUT /api/staff-score/service-times/{id} {minutes|null} — المالك ومدير النظام بس.
func (h *StaffScoreHandler) SetServiceTime(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Minutes *int `json:"minutes"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if in.Minutes != nil && (*in.Minutes < 5 || *in.Minutes > 1440) {
		WriteError(w, http.StatusBadRequest, "الوقت بين ٥ دقائق و٢٤ ساعة")
		return
	}
	if err := h.svc.Repo().SetServiceStandard(r.PathValue("id"), in.Minutes, middleware.EmployeeIDFromContext(r)); err != nil {
		WriteError(w, http.StatusNotFound, "غير موجود")
		return
	}
	service.InvalidateBoard()
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
