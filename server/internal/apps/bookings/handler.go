package bookings

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"alamani/internal/apps/audit"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	mountHistory(rt, s)
	limit := newLimiter(10, time.Minute) // ٢.٦ حد 10 بالدقيقة لكل IP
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
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	// ── القراءة ──
	rt.Handle("GET /api/v1/bookings", ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		off, _ := strconv.Atoi(q.Get("offset"))
		list, err := s.List(r.Context(), Filter{Status: q.Get("status"), Q: q.Get("q"), Offset: off})
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/bookings/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		b, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, b)
	})

	// ── التسجيل والبنود (٢) ──
	rt.Handle("POST /api/v1/bookings", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			c, err := s.Create(r.Context(), actor(r), in)
			status := 201
			if c.Existing {
				status = 200
			}
			reply(w, err, status, c)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/lines", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ServiceLines
		if decode(w, r, &in) {
			reply(w, s.AddLines(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/lines/{id}/remove", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.RemoveLine(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/return", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Of string `json:"of"` // فاضي = مو رجعة
		}
		if decode(w, r, &in) {
			reply(w, s.DecideReturn(r.Context(), actor(r), r.PathValue("id"), in.Of), 200, ok)
		}
	})

	// ── الحالة (١.٦، ٦) ──
	rt.Handle("POST /api/v1/bookings/{id}/wait", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Wait(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/replied", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Replied(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/cancel", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Cancel(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/duplicate", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Original string `json:"original"`
			Reason   string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.RequestDuplicate(r.Context(), actor(r), r.PathValue("id"), in.Original, in.Reason)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})

	// ── المرحلة ب: الورق، إعادة الفتح، الموقع، الصور (٥) ──
	rt.Handle("POST /api/v1/bookings/{id}/paperwork", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			InvoiceNo string `json:"invoiceNo"`
		}
		if decode(w, r, &in) {
			reply(w, s.Paperwork(r.Context(), actor(r), r.PathValue("id"), in.InvoiceNo), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/reopen", ActReopen, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Reopen(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/location", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in LocationIn
		if decode(w, r, &in) {
			reply(w, s.SetLocation(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/bookings/{id}/photos/{file}", ActView, func(w http.ResponseWriter, r *http.Request) {
		if err := s.PhotoOf(r.Context(), r.PathValue("id"), r.PathValue("file")); err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, r.PathValue("file"), "bookings")
	})

	// ── الكادر (٤، ٨.٢): حجوزاته بس ──
	rt.Handle("GET /api/v1/me/bookings", ActMine, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Mine(r.Context(), actor(r).ID)
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/me/bookings/{id}", ActMine, func(w http.ResponseWriter, r *http.Request) {
		b, err := s.MineOne(r.Context(), actor(r).ID, r.PathValue("id"))
		reply(w, err, 200, b)
	})
	rt.Handle("GET /api/v1/me/bookings/{id}/photos/{file}", ActMine, func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.MineOne(r.Context(), actor(r).ID, r.PathValue("id")); err != nil {
			httpx.Fail(w, err)
			return
		}
		if err := s.PhotoOf(r.Context(), r.PathValue("id"), r.PathValue("file")); err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, r.PathValue("file"), "bookings")
	})
	rt.Handle("POST /api/v1/me/bookings/{id}/stages", ActField, func(w http.ResponseWriter, r *http.Request) {
		if OtherAccount(r.URL.Query().Get("as"), actor(r)) { // C31
			httpx.Error(w, http.StatusPreconditionFailed, OtherAccountMsg)
			return
		}
		var in StageIn
		if decode(w, r, &in) {
			reply(w, s.Stage(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/bookings/{id}/report", ActField, func(w http.ResponseWriter, r *http.Request) {
		if OtherAccount(r.URL.Query().Get("as"), actor(r)) { // C31
			httpx.Error(w, http.StatusPreconditionFailed, OtherAccountMsg)
			return
		}
		var in ReportIn
		if decode(w, r, &in) {
			reply(w, s.Report(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/bookings/{id}/photos", ActField, func(w http.ResponseWriter, r *http.Request) {
		if OtherAccount(r.URL.Query().Get("as"), actor(r)) { // C31
			httpx.Error(w, http.StatusPreconditionFailed, OtherAccountMsg)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		f, hdr, err := r.FormFile("photo")
		if err != nil {
			httpx.Error(w, 400, "الصورة ناقصة (photo)")
			return
		}
		defer f.Close()
		id, err := s.Photo(r.Context(), actor(r), r.PathValue("id"), hdr.Filename, r.FormValue("takenAt"), f)
		reply(w, err, 201, map[string]string{"id": id})
	})

	// ── المرحلة ج: قوائم المتابعة (٧.١–٧.٢) والترحيل للتقنيين (٧.٣) ──
	rt.Handle("GET /api/v1/bookings/follow/{list}", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Follow(r.Context(), r.PathValue("list"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/bookings/{id}/transfer", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			To     string `json:"to"` // technicians (الافتراضي) · projects
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Transfer(r.Context(), actor(r), r.PathValue("id"), in.To, in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/bookings/technicians", ActTechnicians, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Follow(r.Context(), "technicians")
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/bookings/technicians/{id}", ActTechnicians, func(w http.ResponseWriter, r *http.Request) {
		b, err := s.Get(r.Context(), r.PathValue("id"))
		if err == nil && b.Holder != "technicians" {
			httpx.Fail(w, httpx.NotFound{Msg: "الحجز مو مرحّل للتقنيين"})
			return
		}
		reply(w, err, 200, b)
	})
	rt.Handle("POST /api/v1/bookings/{id}/tech", ActTechnicians, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Decision string `json:"decision"`
			Note     string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.TechDecide(r.Context(), actor(r), r.PathValue("id"), in.Decision, in.Note), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/me/bookings/route", ActMine, func(w http.ResponseWriter, r *http.Request) {
		route, err := s.MyRoute(r.Context(), actor(r).ID, r.URL.Query().Get("date"))
		reply(w, err, 200, route)
	})

	// ── الإعدادات ومفاتيح الشركاء ──
	rt.Handle("GET /api/v1/bookings/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Config(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		keys, err := s.Keys(r.Context())
		reply(w, err, 200, map[string]any{"config": c, "keys": keys})
	})
	rt.Handle("PUT /api/v1/bookings/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in Config
		if decode(w, r, &in) {
			reply(w, s.SetConfig(r.Context(), actor(r), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/partner-keys", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		if decode(w, r, &in) {
			id, key, err := s.CreateKey(r.Context(), actor(r), in.Name)
			reply(w, err, 201, map[string]string{"id": id, "key": key})
		}
	})
	rt.Handle("POST /api/v1/bookings/partner-keys/{id}/stop", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.StopKey(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── طلبات البروشور (٢.٦): عضو الحجوزات يحوّلها أو يرفضها ──
	rt.Handle("GET /api/v1/bookings/leads", ActManage, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Leads(r.Context(), r.URL.Query().Get("status"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/bookings/leads/{id}/convert", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			c, err := s.ConvertLead(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 201, c)
		}
	})
	rt.Handle("POST /api/v1/bookings/leads/{id}/dismiss", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.DismissLead(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── واجهة الشريك: بلا دخول، بمفتاح ──
	partner := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		if !limit.allow(audit.ClientIP(r), time.Now()) {
			httpx.Error(w, 429, "طلبات كثيرة — حاول بعد دقيقة")
			return "", false
		}
		id, _, err := s.partnerOf(r.Context(), r.Header.Get("X-Partner-Key"))
		if errors.Is(err, errUnauthorized) {
			httpx.Error(w, 401, "مفتاح الشريك غلط أو موقوف")
			return "", false
		}
		if err != nil {
			httpx.Fail(w, err)
			return "", false
		}
		return id, true
	}
	rt.Handle("GET /api/v1/partner/services", ActPartner, func(w http.ResponseWriter, r *http.Request) {
		if _, ok := partner(w, r); ok {
			list, err := s.PartnerServices(r.Context())
			reply(w, err, 200, list)
		}
	})
	rt.Handle("GET /api/v1/partner/governorates", ActPartner, func(w http.ResponseWriter, r *http.Request) {
		if _, ok := partner(w, r); ok {
			list, err := s.PartnerGovernorates(r.Context())
			reply(w, err, 200, list)
		}
	})
	rt.Handle("POST /api/v1/partner/bookings", ActPartner, func(w http.ResponseWriter, r *http.Request) {
		id, ok := partner(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var in LeadIn
		if decode(w, r, &in) {
			code, err := s.Intake(r.Context(), id, audit.ClientIP(r), in)
			reply(w, err, 201, map[string]string{"code": code})
		}
	})

	// ── التنسيق (٣) ──
	rt.Handle("GET /api/v1/bookings/crew-options", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		dur, _ := strconv.Atoi(r.URL.Query().Get("duration"))
		list, err := s.CrewOptions(r.Context(), r.URL.Query().Get("date"), r.URL.Query().Get("start"), dur, r.URL.Query().Get("booking"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/bookings/{id}/confirm", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		var in ConfirmIn
		if decode(w, r, &in) {
			reply(w, s.Confirm(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/bookings/{id}/crew", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Crew
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.ChangeCrew(r.Context(), actor(r), r.PathValue("id"), in.Crew, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/postpone", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		var in PostponeIn
		if decode(w, r, &in) {
			res, err := s.Postpone(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, map[string]string{"result": res})
		}
	})
}
