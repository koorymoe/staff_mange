package quality

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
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
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}

	// ── أي موظف (٥.١) ──
	rt.Handle("POST /api/v1/me/complaints", ActReport, func(w http.ResponseWriter, r *http.Request) {
		var in ReportIn
		if decode(w, r, &in) {
			id, err := s.Report(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/me/complaints", ActReport, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Reported(r.Context(), actor(r))
		reply(w, err, 200, list)
	})

	// ٥.٥ الشكاوى اللي انربطت بيّه، والاعتراض عليها
	rt.Handle("GET /api/v1/me/complaints/on-me", ActReport, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.OnMe(r.Context(), actor(r))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/me/complaints/{id}/object", ActReport, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Object(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/me/complaints/customers", ActReport, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.FindCustomer(r.Context(), r.URL.Query().Get("q"))
		reply(w, err, 200, list)
	})

	// ── الجودة ──
	rt.Handle("GET /api/v1/quality/staff", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Staff(r.Context())
		reply(w, err, 200, list)
	})
	// رئيس الجودة اللي عنده «التبديل» بلا «المعالجة» يحتاج نفس القائمة (مراجعة 12-04 الليل)
	rt.Handle("GET /api/v1/quality/assignees", ActReassign, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Assignees(r.Context())
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/quality/units", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Units(r.Context())
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/complaints", ActView, func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		list, err := s.List(r.Context(), actor(r), Filter{Status: qs.Get("status"), VIP: qs.Get("vip") == "1", Overdue: qs.Get("overdue") == "1",
			Mine: qs.Get("mine") == "1", Customer: qs.Get("customer"), Text: qs.Get("q"),
			Category: qs.Get("category"), Employee: qs.Get("employee"), From: qs.Get("from"), To: qs.Get("to")})
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/complaints-filters", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.FilterOptions(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/complaints/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, c)
	})
	rt.Handle("POST /api/v1/complaints/{id}/act", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Step Step   `json:"step"`
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Act(r.Context(), actor(r), r.PathValue("id"), in.Step, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/complaints/{id}/employee", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			EmployeeID string `json:"employeeId"`
			Confirmed  bool   `json:"confirmed"`
			Note       string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.LinkEmployee(r.Context(), actor(r), r.PathValue("id"), in.EmployeeID, in.Confirmed, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/complaints/{id}/objections/{objection}", ActReassign, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Accept bool   `json:"accept"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideObjection(r.Context(), actor(r), r.PathValue("id"), r.PathValue("objection"), in.Accept, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/complaints/{id}/assign", ActReassign, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			To     string `json:"to"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Reassign(r.Context(), actor(r), r.PathValue("id"), in.To, in.Reason), 200, ok)
		}
	})
	// ── ٩ متابعة ما بعد الحجز، الصيانة الوقائية، حجز الشكوى ──
	rt.Handle("GET /api/v1/quality/followups", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Followups(r.Context(), actor(r), r.URL.Query().Get("status"), r.URL.Query().Get("mine") == "1")
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/quality/followups/{id}/act", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in FollowupIn
		if decode(w, r, &in) {
			c, err := s.Followup(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, map[string]string{"complaintId": c})
		}
	})
	rt.Handle("POST /api/v1/quality/followups/{id}/assign", ActReassign, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			To     string `json:"to"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.AssignFollowup(r.Context(), actor(r), r.PathValue("id"), in.To, in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/quality/preventive", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Preventive(r.Context())
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/quality/preventive/{customer}/decide", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Decision string `json:"decision"`
			Note     string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecidePreventive(r.Context(), actor(r), r.PathValue("customer"), in.Decision, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/complaints/{id}/booking", ActHandle, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			BookingCode string `json:"bookingCode"`
		}
		if decode(w, r, &in) {
			reply(w, s.LinkBooking(r.Context(), actor(r), r.PathValue("id"), in.BookingCode), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/quality/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		st, err := s.Settings(r.Context())
		reply(w, err, 200, st)
	})
	rt.Handle("PUT /api/v1/quality/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in Settings
		if decode(w, r, &in) {
			reply(w, s.SetSettings(r.Context(), actor(r), in), 200, ok)
		}
	})
}
