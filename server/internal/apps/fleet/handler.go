package fleet

import (
	"net/http"
	"strconv"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	MountB(rt, s) // المرحلة ب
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
	type endIn struct {
		EndKm int `json:"endKm"`
	}
	// fuel: multipart (الوصل إجباري — ٣.٢)
	fuel := func(act core.Action) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
			f, hdr, err := r.FormFile("receipt")
			if err != nil {
				httpx.Error(w, 400, "صورة وصل التعبئة إجبارية (receipt)")
				return
			}
			defer f.Close()
			in := LogIn{VehicleID: r.FormValue("vehicleId"), Kind: "fuel", Station: r.FormValue("station"), ReceiptNo: r.FormValue("receiptNo"), Note: r.FormValue("note")}
			// مراجعة 12-04: قراءة صارمة — «40,000» چانت تنقرا 40 بصمت
			c, err1 := strconv.ParseInt(r.FormValue("cost"), 10, 64)
			l, err2 := strconv.ParseFloat(r.FormValue("liters"), 64)
			if err1 != nil || err2 != nil {
				httpx.Error(w, 400, "المبلغ واللترات أرقام (بلا فواصل)")
				return
			}
			in.Cost, in.Liters = c, l
			if v := r.FormValue("odometer"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil {
					httpx.Error(w, 400, "العداد رقم")
					return
				}
				in.Odometer = &n
			}
			id, err := s.AddLog(r.Context(), actor(r), act, in, hdr.Filename, f)
			reply(w, err, 201, map[string]string{"id": id})
		}
	}

	// ── الموظف (fleet.use): مشاويره ووقوده ──
	rt.Handle("GET /api/v1/fleet/available", ActUse, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Vehicles(r.Context(), false)
		if err == nil { // للموظف: الاسم والرقم والعداد وإذا مشغولة/صيانتها فايتة بس — مو منو سايقها
			busy := "مشغولة"
			for i := range v {
				v[i].Alerts, v[i].Rated, v[i].Replace = nil, nil, nil // الكلف (اقتراح الاستبدال) للمسؤول بس
				if v[i].OnTrip != nil {
					v[i].OnTrip = &busy
				}
			}
		}
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/me/trips", ActUse, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyTrips(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/me/trips", ActUse, func(w http.ResponseWriter, r *http.Request) {
		var in TripIn
		if decode(w, r, &in) {
			id, err := s.StartTrip(r.Context(), actor(r), in, false)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/me/trips/{id}/end", ActUse, func(w http.ResponseWriter, r *http.Request) {
		var in endIn
		if decode(w, r, &in) {
			reply(w, s.EndTrip(r.Context(), actor(r), r.PathValue("id"), in.EndKm, false), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/fuel", ActUse, fuel(ActUse))
	rt.Handle("GET /api/v1/me/fuel/{id}/receipt", ActUse, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.ReceiptOf(r.Context(), r.PathValue("id"), actor(r).ID)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "fleet")
	})

	// ── إداري السيارات (fleet.manage) ──
	rt.Handle("POST /api/v1/fleet/vehicles", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in VehicleIn
		if decode(w, r, &in) {
			id, err := s.AddVehicle(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/fleet/vehicles/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in VehicleIn
		if decode(w, r, &in) {
			reply(w, s.EditVehicle(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/vehicles/{id}/deactivate", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.DeactivateVehicle(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/vehicles/{id}/documents", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in DocIn
		if decode(w, r, &in) {
			reply(w, s.AddDocument(r.Context(), actor(r), r.PathValue("id"), in), 201, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/trips", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in TripIn
		if decode(w, r, &in) {
			id, err := s.StartTrip(r.Context(), actor(r), in, true)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/fleet/drivers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Drivers(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/fleet/authorized", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in DriverIn
		if decode(w, r, &in) {
			id, err := s.SetDriver(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/fleet/trips/{id}/cancel", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelTrip(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/vehicles/{id}/odometer", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Odometer int    `json:"odometer"`
			Reason   string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetOdometer(r.Context(), actor(r), r.PathValue("id"), in.Odometer, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/trips/{id}/end", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in endIn
		if decode(w, r, &in) {
			reply(w, s.EndTrip(r.Context(), actor(r), r.PathValue("id"), in.EndKm, true), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/logs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in LogIn
		if decode(w, r, &in) {
			if in.Kind == "fuel" {
				httpx.Error(w, 400, "الوقود من «مشاويري» ويا صورة الوصل")
				return
			}
			id, err := s.AddLog(r.Context(), actor(r), ActManage, in, "", nil)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/fleet/logs/{id}/void", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.VoidLog(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/fleet/ratings/{vehicle}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in RateIn
		if decode(w, r, &in) {
			reply(w, s.Rate(r.Context(), actor(r), r.PathValue("vehicle"), in), 200, ok)
		}
	})

	// ── القراءة (fleet.monitor — المراقب، وإداري السيارات ياخذها ويا دوره) ──
	rt.Handle("GET /api/v1/fleet/vehicles", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Vehicles(r.Context(), r.URL.Query().Get("all") == "1")
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/fleet/trips", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Trips(r.Context(), r.URL.Query().Get("open") == "1", r.URL.Query().Get("vehicle"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/fleet/authorized", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.AuthorizedDrivers(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/fleet/logs", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Logs(r.Context(), r.URL.Query().Get("vehicle"), r.URL.Query().Get("kind"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/fleet/logs/{id}/receipt", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.ReceiptOf(r.Context(), r.PathValue("id"), "")
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "fleet")
	})
	rt.Handle("GET /api/v1/fleet/ratings", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Ratings(r.Context(), r.URL.Query().Get("day"))
		reply(w, err, 200, map[string]any{"list": v, "items": Items})
	})
}
