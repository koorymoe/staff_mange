package gps

import (
	"net/http"
	"strconv"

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
	list := func(v any) map[string]any { return map[string]any{"list": v} }
	type reasonIn struct {
		Reason string `json:"reason"`
	}
	// ١.٣ / ٢.٢ رفع ملف خاص (multipart: kind + file)
	upload := func(manager bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
			f, hdr, err := r.FormFile("file")
			if err != nil {
				httpx.Error(w, 400, "اختار الصورة (file)")
				return
			}
			defer f.Close()
			id, err := s.AddFile(r.Context(), actor(r), r.PathValue("id"), r.FormValue("kind"), manager, hdr.Filename, f)
			reply(w, err, 201, map[string]string{"id": id})
		}
	}

	// ── الموظف (gps.request): يسجّل باسمه ويتابع طلباته ──
	rt.Handle("POST /api/v1/gps/requests/devices", ActRequest, func(w http.ResponseWriter, r *http.Request) {
		var in DeviceIn
		if decode(w, r, &in) {
			id, err := s.RequestDevice(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/gps/requests/renewals", ActRequest, func(w http.ResponseWriter, r *http.Request) {
		var in RenewalIn
		if decode(w, r, &in) {
			id, err := s.RequestRenewal(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/gps/requests/maintenance", ActRequest, func(w http.ResponseWriter, r *http.Request) {
		var in MaintIn
		if decode(w, r, &in) {
			id, err := s.RequestMaintenance(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/gps/requests/devices/{id}/files", ActRequest, upload(false))
	rt.Handle("GET /api/v1/gps/requests/mine", ActRequest, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/gps/requests/lookup", ActRequest, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Lookup(r.Context(), r.URL.Query().Get("q"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/gps/prices", ActRequest, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Prices(r.Context())
		reply(w, err, 200, list(v))
	})

	// ── الأسعار (gps.prices) ──
	rt.Handle("GET /api/v1/gps/prices/all", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Prices(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/gps/prices", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		var in PriceIn
		if decode(w, r, &in) {
			reply(w, s.SetPrice(r.Context(), actor(r), in), 201, ok)
		}
	})

	// ── مسؤول الـGPS (gps.manage) ──
	rt.Handle("GET /api/v1/gps/devices", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Devices(r.Context(), r.URL.Query().Get("list"), r.URL.Query().Get("q"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/gps/devices/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.DeviceByID(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/gps/devices/{id}/advance", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in AdvanceIn
		if decode(w, r, &in) {
			reply(w, s.Advance(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/gps/devices/{id}/files", ActManage, upload(true))
	rt.Handle("GET /api/v1/gps/devices/{id}/files/{file}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.OpenFile(r.Context(), actor(r), r.PathValue("id"), r.PathValue("file"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "gps")
	})
	rt.Handle("POST /api/v1/gps/devices/{id}/cancel", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelDevice(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	// تكاليف الشد (نقل من القديم 12-10)
	rt.Handle("GET /api/v1/gps/installers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.Installers(r.Context())
		reply(w, err, 200, map[string]any{"list": l})
	})
	rt.Handle("POST /api/v1/gps/devices/{id}/install", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in InstallIn
		if decode(w, r, &in) {
			reply(w, s.RecordInstall(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/gps/install-costs", ActInstallCosts, func(w http.ResponseWriter, r *http.Request) {
		y, _ := strconv.Atoi(r.URL.Query().Get("year"))
		sum, err := s.InstallCosts(r.Context(), y)
		reply(w, err, 200, sum)
	})
	rt.Handle("GET /api/v1/gps/sims", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Sims(r.Context(), r.URL.Query().Get("status"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/gps/sims", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SimIn
		if decode(w, r, &in) {
			id, err := s.AddSim(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/gps/sims/{id}/release", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.ReleaseSim(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/gps/sims/{id}/burn", ActManage, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.BurnSim(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("GET /api/v1/gps/renewals", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Renewals(r.Context(), r.URL.Query().Get("status"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/gps/renewals/{id}/decide", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Approve bool   `json:"approve"`
			Reason  string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideRenewal(r.Context(), actor(r), r.PathValue("id"), in.Approve, in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/gps/maintenance", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Maintenance(r.Context(), r.URL.Query().Get("list") != "all")
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/gps/maintenance/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.UpdateMaintenance(r.Context(), actor(r), r.PathValue("id"), in.Status, in.Note), 200, ok)
		}
	})

	// ── متابعة المنتهي (gps.followup) ──
	rt.Handle("GET /api/v1/gps/followup", ActFollowup, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Expired(r.Context(), r.URL.Query().Get("stage"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/gps/followup/{id}", ActFollowup, func(w http.ResponseWriter, r *http.Request) {
		var in CallIn
		if decode(w, r, &in) {
			reply(w, s.LogCall(r.Context(), actor(r), r.PathValue("id"), in), 201, ok)
		}
	})
}
