package fleet

import (
	"net/http"
	"strconv"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// المرحلة ب: الحجز المسبق، تقييم المشوار، الأعطال والحوادث (FLEET.md ٢.١، ٢.٧، ٤.٣).
func MountB(rt *core.Router, s *Service) {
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

	// ── الحجز (٢.١–٢.٢) ──
	rt.Handle("POST /api/v1/me/fleet/reservations", ActUse, func(w http.ResponseWriter, r *http.Request) {
		var in ReserveIn
		if decode(w, r, &in) {
			id, err := s.Reserve(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/me/fleet/reservations", ActUse, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyReservations(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/me/fleet/reservations/{id}/cancel", ActUse, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelReservation(r.Context(), actor(r), r.PathValue("id"), in.Reason, false), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/fleet/reservations", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Reservations(r.Context(), r.URL.Query().Get("vehicle"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/fleet/reservations/{id}/decide", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Approve bool   `json:"approve"`
			Reason  string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideReservation(r.Context(), actor(r), r.PathValue("id"), in.Approve, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/fleet/reservations/{id}/cancel", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelReservation(r.Context(), actor(r), r.PathValue("id"), in.Reason, true), 200, ok)
		}
	})

	// ── تقييم المشوار (٢.٧) ──
	rt.Handle("POST /api/v1/fleet/trips/{id}/rate", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in TripRateIn
		if decode(w, r, &in) {
			reply(w, s.RateTrip(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})

	// ── الأعطال والحوادث (٤.٣): multipart — الحقول + صور (photos) لحد 5 ──
	report := func(act core.Action) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 40<<20)
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				httpx.Error(w, 400, "الطلب لازم multipart (الحقول والصور)")
				return
			}
			in := IncidentIn{VehicleID: r.FormValue("vehicleId"), Kind: r.FormValue("kind"), Description: r.FormValue("description"), Place: r.FormValue("place"),
				DriverID: r.FormValue("driverId"), Witnesses: r.FormValue("witnesses"), PoliceReport: r.FormValue("policeReport")}
			var photos []Photo
			for _, h := range r.MultipartForm.File["photos"] {
				f, err := h.Open()
				if err != nil {
					httpx.Error(w, 400, "صورة ما تنقرا")
					return
				}
				defer f.Close()
				photos = append(photos, Photo{Name: h.Filename, Body: f})
			}
			id, err := s.ReportIncident(r.Context(), actor(r), act, in, photos)
			reply(w, err, 201, map[string]string{"id": id})
		}
	}
	rt.Handle("POST /api/v1/me/fleet/incidents", ActUse, report(ActUse))
	rt.Handle("POST /api/v1/fleet/incidents", ActManage, report(ActManage))
	rt.Handle("GET /api/v1/me/fleet/incidents", ActUse, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyIncidents(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/me/fleet/incidents/{id}/photos/{file}", ActUse, func(w http.ResponseWriter, r *http.Request) {
		if err := s.IncidentPhoto(r.Context(), r.PathValue("id"), r.PathValue("file"), actor(r).ID); err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, r.PathValue("file"), "fleet")
	})
	rt.Handle("GET /api/v1/fleet/incidents", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Incidents(r.Context(), r.URL.Query().Get("vehicle"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/fleet/incidents/{id}/photos/{file}", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		if err := s.IncidentPhoto(r.Context(), r.PathValue("id"), r.PathValue("file"), ""); err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, r.PathValue("file"), "fleet")
	})
	rt.Handle("POST /api/v1/fleet/incidents/{id}/resolve", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Cost       string `json:"cost"`
			Resolution string `json:"resolution"`
		}
		if decode(w, r, &in) {
			c, err := strconv.ParseInt(in.Cost, 10, 64)
			if err != nil {
				httpx.Error(w, 400, "الكلفة رقم (بلا فواصل)")
				return
			}
			reply(w, s.ResolveIncident(r.Context(), actor(r), r.PathValue("id"), c, in.Resolution), 200, ok)
		}
	})

	// ── القطع (٤.٢) ──
	rt.Handle("GET /api/v1/fleet/parts", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Parts(r.Context(), r.URL.Query().Get("vehicle"), r.URL.Query().Get("all") == "1")
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/fleet/parts", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in PartIn
		if decode(w, r, &in) {
			id, err := s.AddPart(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})

	// ── الغسل (٥.٤) ──
	rt.Handle("GET /api/v1/fleet/wash", ActWash, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.WashToday(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/fleet/wash/{vehicle}", ActWash, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Wash(r.Context(), actor(r), r.PathValue("vehicle"), false), 200, ok)
	})
	rt.Handle("POST /api/v1/fleet/wash/{vehicle}/undo", ActWash, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Wash(r.Context(), actor(r), r.PathValue("vehicle"), true), 200, ok)
	})
}
