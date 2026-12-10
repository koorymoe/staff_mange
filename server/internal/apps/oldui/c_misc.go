package oldui

import (
	"net/http"

	"alamani/internal/apps/evaluation"
	"alamani/internal/apps/org"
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
			items := []map[string]any{}
			if its, ok := x["items"].([]any); ok {
				for _, it := range its {
					if im, ok := it.(map[string]any); ok && im["active"] == true {
						items = append(items, map[string]any{"code": im["code"], "name": im["nameAr"], "unit": im["unitLabel"]})
					}
				}
			}
			out = append(out, map[string]any{"id": x["id"], "name": x["nameAr"], "category": x["category"], "division": "ENGINEERING", "v2Items": items,
				"skills": skills, "requiresDeviceInfo": x["requiresDevices"], "slaHours": x["slaHours"], "minPhotos": x["minPhotos"],
				"serviceKind": nil, "managerHandlesPaperwork": false})
		}
		httpx.JSON(w, 200, out)
	})
}

// «مكاني بالهيكل» (org/me) ← كراسي الشخص بـv2. اسم الكرسي يطلع كما هو (v2 ما بيه مدير/نائب/عضو ثابتة).
func (s *Service) mountOrgMe() {
	type pos struct {
		ID           string  `json:"id"`
		AccountID    string  `json:"accountId"`
		DisplayName  string  `json:"displayName"`
		PositionName string  `json:"positionName"`
		UnitName     string  `json:"unitName"`
		Type         string  `json:"type"`
		StartDate    string  `json:"startDate"`
		Note         *string `json:"note"`
		Active       bool    `json:"active"`
	}
	s.handle("GET /api/v1/old/org/me", org.ActMine, func(w http.ResponseWriter, r *http.Request) {
		var ps []pos
		if !s.get(w, r, "GET", "/api/v1/me/positions", nil, &ps) {
			return
		}
		out := []map[string]any{}
		for _, p := range ps {
			if !p.Active {
				continue
			}
			out = append(out, map[string]any{"id": p.ID, "employeeId": p.AccountID, "employeeName": p.DisplayName, "divisionId": "", "unitId": nil,
				"position": p.PositionName, "allowanceIQD": 0, "acting": p.Type == "acting", "startedAt": p.StartDate, "note": p.Note, "divisionName": p.UnitName})
		}
		httpx.JSON(w, 200, out)
	})
}

// «تقييمي هالشهر» (staff-score/me): تقييم v2 بنموذج ثاني (بنود بأوزان) — ما نلبّسه شكل نقاط ماتركس القديمة
// حتى ما يطلع رقم غلط. نرجع «ماكو تقييم» (البطاقة تختفي) لحد ما تتحول شاشات التقييم.
func (s *Service) mountScore() {
	s.handle("GET /api/v1/old/staff-score/me", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, nil)
	})
}
