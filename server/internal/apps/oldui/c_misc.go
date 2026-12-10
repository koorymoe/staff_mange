package oldui

import (
	"net/http"

	"alamani/internal/apps/services"
	"alamani/internal/platform/httpx"
)

// mountMisc مراجع صغيرة تطلبها أغلب الشاشات القديمة.
func mountMisc(s *Service) {
	// الخدمات: [{id, name, category, division, skills, requiresDeviceInfo, slaHours, minPhotos}]
	s.handle("GET /api/v1/old/services", services.ActView, func(w http.ResponseWriter, r *http.Request) {
		var list []map[string]any
		if !s.get(w, r, "GET", "/api/v1/services", nil, &list) {
			return
		}
		out := make([]map[string]any, 0, len(list))
		for _, x := range list {
			skills := []map[string]any{}
			if sk, ok := x["skills"].([]any); ok {
				for _, k := range sk {
					if km, ok := k.(map[string]any); ok {
						skills = append(skills, map[string]any{"id": km["id"], "name": km["nameAr"]})
					}
				}
			}
			out = append(out, map[string]any{"id": x["id"], "name": x["nameAr"], "category": x["category"], "division": "ENGINEERING",
				"skills": skills, "requiresDeviceInfo": x["requiresDevices"], "slaHours": x["slaHours"], "minPhotos": x["minPhotos"],
				"serviceKind": nil, "managerHandlesPaperwork": false})
		}
		httpx.JSON(w, 200, out)
	})
}
