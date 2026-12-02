package attendance

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
)

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	ok := map[string]bool{"ok": true}
	stopIn := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return "", false
		}
		return in.Reason, true
	}

	// ── الموظف نفسه ──
	rt.Handle("GET /api/v1/me/attendance", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Month(r.Context(), actor(r).ID, r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/me/attendance/check-in", ActCheckIn, func(w http.ResponseWriter, r *http.Request) {
		res, err := s.CheckIn(r.Context(), actor(r), audit.ClientIP(r))
		reply(w, err, 200, res)
	})

	rt.Handle("GET /api/v1/me/attendance/shift-changes", ActShiftChange, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.ShiftChanges(r.Context(), actor(r).ID)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/me/attendance/shift-changes", ActShiftChange, func(w http.ResponseWriter, r *http.Request) {
		var in ShiftChangeIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.RequestShiftChange(r.Context(), actor(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	})

	// ── المدير بنطاقه ──
	rt.Handle("GET /api/v1/attendance/team", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Team(r.Context(), core.ScopeOf(r), r.URL.Query().Get("month"))
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/attendance/export", ActView, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		month := r.URL.Query().Get("month")
		sheets, err := s.Export(r.Context(), actor(r), sc, month, r.URL.Query().Get("account"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if month == "" {
			month = clock.Day(time.Now()).Format("2006-01")
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="attendance-`+month+`.xlsx"`)
		w.Header().Set("Cache-Control", "private, no-store")
		if err := xlsx.Write(w, sheets...); err != nil {
			log.Printf("attendance: export: %v", err)
		}
	})
	rt.Handle("GET /api/v1/attendance/accounts/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.AccountMonth(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/attendance/accounts/{id}/schedules", ActSchedules, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Schedules(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/attendance/accounts/{id}/schedules", ActSchedules, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in NewSchedule
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.SetSchedule(r.Context(), actor(r), sc, r.PathValue("id"), in)
		reply(w, err, 201, map[string]string{"id": id})
	})

	// ── العطل الرسمية وشبكة الشركة (الشركة كلها) ──
	rt.Handle("GET /api/v1/attendance/holidays", ActCalendar, func(w http.ResponseWriter, r *http.Request) {
		year, err := strconv.Atoi(r.URL.Query().Get("year"))
		if err != nil {
			year = clock.Day(time.Now()).Year()
		}
		list, err := s.Holidays(r.Context(), year)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/attendance/holidays", ActCalendar, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Day    string `json:"day"`
			NameAr string `json:"nameAr"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.AddHoliday(r.Context(), actor(r), in.Day, in.NameAr)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/attendance/holidays/{id}/stop", ActCalendar, func(w http.ResponseWriter, r *http.Request) {
		if reason, okIn := stopIn(w, r); okIn {
			reply(w, s.Stop(r.Context(), actor(r), "attendance_holidays", r.PathValue("id"), reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/attendance/networks", ActCalendar, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Networks(r.Context())
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/attendance/networks", ActCalendar, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			CIDR  string `json:"cidr"`
			Label string `json:"label"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.AddNetwork(r.Context(), actor(r), in.CIDR, in.Label)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/attendance/networks/{id}/stop", ActCalendar, func(w http.ResponseWriter, r *http.Request) {
		if reason, okIn := stopIn(w, r); okIn {
			reply(w, s.Stop(r.Context(), actor(r), "attendance_networks", r.PathValue("id"), reason), 200, ok)
		}
	})
}
