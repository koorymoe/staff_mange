package oldui

import (
	"net/http"
	"net/url"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/fleet"
	"alamani/internal/platform/httpx"
)

// شاشة التنسيق القديمة: الفنيين المتاحين، السيارات، «ما رد / بانتظار قرار الزبون».
func mountCoordExtra(s *Service) {
	// الفنيين للتكليف: من خيارات كادر v2 (كل الموظفين الفعّالين) — اللي ناقصه مهارة الخدمة ينزل آخر القائمة
	s.handle("GET /api/v1/old/employees/match", bookings.ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		day := time.Now().In(baghdad).Format("2006-01-02")
		var opts []struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			OnLeave bool     `json:"onLeave"`
			Missing []string `json:"missing"`
		}
		if !s.get(w, r, "GET", "/api/v1/bookings/crew-options?date="+day+"&start=08:00&duration=60", nil, &opts) {
			return
		}
		fit, rest := []map[string]any{}, []map[string]any{}
		for _, o := range opts {
			e := map[string]any{"id": o.ID, "name": o.Name, "role": "TECHNICIAN", "status": "ACTIVE", "isLeader": false, "skills": []any{},
				"hasRequiredSkill": len(o.Missing) == 0, "onLeave": o.OnLeave}
			if len(o.Missing) == 0 {
				fit = append(fit, e)
			} else {
				rest = append(rest, e)
			}
		}
		httpx.JSON(w, 200, append(fit, rest...))
	})
	s.handle("GET /api/v1/old/vehicles/options", fleet.ActUse, func(w http.ResponseWriter, r *http.Request) {
		var vs []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Plate  string `json:"plate"`
			Active bool   `json:"active"`
		}
		if !s.get(w, r, "GET", "/api/v1/fleet/available", nil, &vs) {
			return
		}
		out := []map[string]any{}
		for _, v := range vs {
			if v.Active {
				out = append(out, map[string]any{"id": v.ID, "name": v.Name, "plateNumber": v.Plate, "color": nil})
			}
		}
		httpx.JSON(w, 200, out)
	})
	// «ما رد» و«بانتظار قرار الزبون» = انتظار v2 (السبب يحمل النوع)
	s.handle("PUT /api/v1/old/bookings/{id}/waiting", bookings.ActManage, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		note, _ := in["note"].(string)
		reason := "اتصلنا وما رد"
		if k, _ := in["kind"].(string); k == "CUSTOMER_DECISION" {
			reason = "بانتظار قرار الزبون"
		}
		if note != "" {
			reason += ": " + note
		}
		id := r.PathValue("id")
		if !s.get(w, r, "POST", "/api/v1/bookings/"+url.PathEscape(id)+"/wait", map[string]any{"reason": reason}, nil) {
			return
		}
		if ob, ok := s.oneOld(r, id); ok {
			httpx.JSON(w, 200, ob)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}
