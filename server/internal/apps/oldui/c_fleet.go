package oldui

import (
	"net/http"
	"net/url"
	"time"

	"alamani/internal/apps/fleet"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// السيارات (fleet): القائمة، المشاوير، حجز السيارة، الغسل، والتنبيهات.
//   - الرؤية الكاملة (كل السيارات وكل المشاوير والحجوزات) لـ«يشوف السيارات» بـv2؛ غيره ياخذ مالته (المتاحة، مشاويره، حجوزاته).
//   - بدء مشوار لغيره = إداري السيارات بس (v2). الركّاب ما ينسجلون بـv2.
//   - «فحص أدوات السيارة» بعد البدء ما موجود بـv2 (requiresToolCheck=false).
//   - لوحة تكاليف الأسطول: ما متحولة بعد (ما نطلع أرقام صفر مو حقيقية).

type v2Vehicle struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Plate    string  `json:"plate"`
	Model    *string `json:"model"`
	Year     *int    `json:"year"`
	Fuel     *string `json:"fuel"`
	Odometer int     `json:"odometer"`
	Active   bool    `json:"active"`
	OnTrip   *string `json:"onTrip"`
	Alerts   []struct {
		Level string `json:"level"`
		What  string `json:"what"`
	} `json:"alerts"`
	Overdue bool `json:"maintenanceOverdue"`
}

func vehicleOld(v v2Vehicle) map[string]any {
	return map[string]any{"id": v.ID, "name": v.Name, "plateNumber": v.Plate, "color": nil, "type": nil, "model": v.Model, "year": v.Year,
		"chassisNumber": nil, "engineNumber": nil, "fuelType": v.Fuel, "currentOdometer": v.Odometer, "condition": nil, "isActive": v.Active, "createdAt": nil}
}

type v2Trip struct {
	ID          string     `json:"id"`
	VehicleID   string     `json:"vehicleId"`
	Vehicle     string     `json:"vehicle"`
	Plate       string     `json:"plate"`
	Driver      string     `json:"driver"`
	DriverID    string     `json:"driverId"`
	Purpose     string     `json:"purpose"`
	Destination string     `json:"destination"`
	StartKm     int        `json:"startKm"`
	EndKm       *int       `json:"endKm"`
	Distance    *int       `json:"distance"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"startedAt"`
	EndedAt     *time.Time `json:"endedAt"`
}

func tripOld(t v2Trip) map[string]any {
	st := "IN_PROGRESS"
	if t.EndedAt != nil {
		st = "COMPLETED"
	}
	return map[string]any{"id": t.ID, "vehicleId": t.VehicleID, "driverId": t.DriverID, "purpose": t.Purpose, "destination": t.Destination,
		"startedAt": t.StartedAt, "endedAt": t.EndedAt, "startOdometer": t.StartKm, "endOdometer": t.EndKm, "distanceKm": t.Distance, "notes": nil,
		"status": st, "createdAt": t.StartedAt, "vehicle": map[string]any{"id": t.VehicleID, "name": t.Vehicle, "plateNumber": t.Plate},
		"driver": map[string]any{"id": t.DriverID, "name": t.Driver}, "passengers": []any{}, "rating": nil}
}

// pick: المسار الكامل إذا الشخص يگدر عليه، وإلا مساره هو.
func (s *Service) pick(r *http.Request, full, mine string) string {
	if c, _ := s.fwd(r, "GET", full, nil); c == 200 {
		return full
	}
	return mine
}

func (s *Service) mountFleet() {
	s.handle("GET /api/v1/old/vehicles", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		var vs []v2Vehicle
		if !s.getList(w, r, s.pick(r, "/api/v1/fleet/vehicles", "/api/v1/fleet/available"), &vs) {
			return
		}
		out := []map[string]any{}
		for _, v := range vs {
			out = append(out, vehicleOld(v))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/vehicles/alerts", fleet.ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		var vs []v2Vehicle
		if !s.getList(w, r, "/api/v1/fleet/vehicles", &vs) {
			return
		}
		out := []map[string]any{}
		for _, v := range vs {
			for _, a := range v.Alerts {
				sev := "warning"
				if a.Level == "red" || a.Level == "danger" || a.Level == "urgent" {
					sev = "danger"
				}
				out = append(out, map[string]any{"vehicleId": v.ID, "vehicleName": v.Name, "alertType": "MAINTENANCE", "message": a.What, "severity": sev})
			}
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/vehicle-missions", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		var ts []v2Trip
		if !s.getList(w, r, s.pick(r, "/api/v1/fleet/trips", "/api/v1/me/trips"), &ts) {
			return
		}
		q := r.URL.Query()
		out := []map[string]any{}
		for _, t := range ts {
			o := tripOld(t)
			if (q.Get("vehicleId") != "" && t.VehicleID != q.Get("vehicleId")) || (q.Get("driverId") != "" && t.DriverID != q.Get("driverId")) ||
				(q.Get("status") != "" && o["status"] != q.Get("status")) {
				continue
			}
			out = append(out, o)
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/vehicle-missions", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		km, _ := in["startOdometer"].(float64)
		body := map[string]any{"vehicleId": in["vehicleId"], "purpose": in["purpose"], "destination": in["destination"], "startKm": int(km)}
		path := "/api/v1/me/trips"
		if d, _ := in["driverId"].(string); d != "" && d != core.ActorFrom(r.Context()).ID {
			body["driverId"], path = d, "/api/v1/fleet/trips"
		}
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", path, body, &res) {
			return
		}
		var ts []v2Trip
		if s.getList(w, r, s.pick(r, "/api/v1/fleet/trips", "/api/v1/me/trips"), &ts) {
			for _, t := range ts {
				if t.ID == res.ID {
					o := tripOld(t)
					o["requiresToolCheck"] = false
					httpx.JSON(w, 201, o)
					return
				}
			}
			httpx.JSON(w, 201, map[string]any{"id": res.ID, "status": "IN_PROGRESS", "requiresToolCheck": false})
		}
	})
	s.handle("PUT /api/v1/old/vehicle-missions/{id}/end", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		km, _ := in["endOdometer"].(float64)
		id := url.PathEscape(r.PathValue("id"))
		c, b := s.fwd(r, "POST", "/api/v1/me/trips/"+id+"/end", map[string]any{"endKm": int(km)})
		if c == 404 { // مو مشواره: إداري السيارات ينهيه
			c, b = s.fwd(r, "POST", "/api/v1/fleet/trips/"+id+"/end", map[string]any{"endKm": int(km)})
		}
		if c != 200 {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(c)
			w.Write(b)
			return
		}
		httpx.JSON(w, 200, map[string]any{"id": r.PathValue("id"), "status": "COMPLETED", "endOdometer": int(km)})
	})
	resvOld := func(x map[string]any) map[string]any {
		st := map[string]string{"pending": "PENDING", "approved": "APPROVED", "rejected": "REJECTED", "cancelled": "CANCELLED"}[str(x, "status")]
		if st == "" {
			st = "PENDING"
		}
		return map[string]any{"id": x["id"], "vehicleId": x["vehicleId"], "requestedById": x["requesterId"], "purpose": x["purpose"], "startAt": x["from"], "endAt": x["to"],
			"status": st, "approvedById": nil, "rejectionReason": x["reason"], "createdAt": x["createdAt"], "decidedAt": x["decidedAt"],
			"vehicle":     map[string]any{"id": x["vehicleId"], "name": x["vehicle"], "plateNumber": x["plate"]},
			"requestedBy": map[string]any{"id": x["requesterId"], "name": x["requester"]}, "approvedBy": nil}
	}
	s.handle("GET /api/v1/old/vehicle-bookings", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		var rs []map[string]any
		if !s.getList(w, r, s.pick(r, "/api/v1/fleet/reservations", "/api/v1/me/fleet/reservations"), &rs) {
			return
		}
		out := []map[string]any{}
		for _, x := range rs {
			out = append(out, resvOld(x))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/vehicle-bookings", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		var res struct {
			ID string `json:"id"`
		}
		if s.get(w, r, "POST", "/api/v1/me/fleet/reservations", map[string]any{"vehicleId": in["vehicleId"], "purpose": in["purpose"], "from": in["startAt"], "to": in["endAt"]}, &res) {
			httpx.JSON(w, 201, map[string]any{"id": res.ID, "status": "PENDING"})
		}
	})
	s.handle("PUT /api/v1/old/vehicle-bookings/{id}/decide", fleet.ActManage, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		reason, _ := in["rejectionReason"].(string)
		if s.get(w, r, "POST", "/api/v1/fleet/reservations/"+url.PathEscape(r.PathValue("id"))+"/decide", map[string]any{"approve": in["approve"], "reason": reason}, nil) {
			httpx.JSON(w, 200, map[string]any{"id": r.PathValue("id")})
		}
	})
	s.handle("PUT /api/v1/old/vehicle-bookings/{id}/cancel", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		if s.get(w, r, "POST", "/api/v1/me/fleet/reservations/"+url.PathEscape(r.PathValue("id"))+"/cancel", map[string]any{"reason": "ألغاه صاحبه"}, nil) {
			httpx.JSON(w, 200, map[string]any{"id": r.PathValue("id"), "status": "CANCELLED"})
		}
	})
	// الغسل
	s.handle("GET /api/v1/old/car-wash", fleet.ActWash, func(w http.ResponseWriter, r *http.Request) {
		if d := r.URL.Query().Get("date"); d != "" && d != time.Now().In(baghdad).Format("2006-01-02") {
			httpx.Error(w, 400, "الغسل يتأشّر لليوم بس")
			return
		}
		var ws []fleet.WashRow
		if !s.getList(w, r, "/api/v1/fleet/wash", &ws) {
			return
		}
		out := []map[string]any{}
		for _, x := range ws {
			var at any
			if x.Washed {
				at = time.Now().In(baghdad).Format("2006-01-02")
			}
			out = append(out, map[string]any{"vehicleId": x.VehicleID, "name": x.Vehicle, "plateNumber": x.Plate, "washedAt": at, "washedBy": x.By, "washedById": nil})
		}
		httpx.JSON(w, 200, map[string]any{"date": time.Now().In(baghdad).Format("2006-01-02"), "vehicles": out})
	})
	s.handle("POST /api/v1/old/car-wash/{vehicle}", fleet.ActWash, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", "/api/v1/fleet/wash/"+url.PathEscape(r.PathValue("vehicle")), nil)
	})
	s.handle("DELETE /api/v1/old/car-wash/{vehicle}", fleet.ActWash, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", "/api/v1/fleet/wash/"+url.PathEscape(r.PathValue("vehicle"))+"/undo", nil)
	})
}
