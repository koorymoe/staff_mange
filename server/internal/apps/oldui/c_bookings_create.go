package oldui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"alamani/internal/apps/bookings"
	"alamani/internal/platform/httpx"
)

// حجز جديد من الشاشة القديمة ← تسجيل v2 (bookings.manage). الفروق:
//   - النوع: عادي/طاقة/داخلي = «تنصيب جديد»، صيانة = «صيانة» (قائمة booking_kinds).
//   - العنوان: v2 يحتاج عنوان مقسّم (محافظة/قضاء/منطقة)؛ إذا القديم ما بعث غير نص، الحجز ياخذ عنوان الزبون المسجّل
//     والنص ينكتب بالملاحظات حتى ما يضيع (ما نخمّن رمز منطقة من نص).
//   - الخدمات: كل خدمة بلا بنود — البنود والسعر يكملها المنسّق (نفس v2).
func mountBookingCreate(s *Service) {
	s.handle("POST /api/v1/old/bookings", bookings.ActManage, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		kindCode := "install"
		if t, _ := in["bookingType"].(string); t == "MAINTENANCE" {
			kindCode = "maint"
		}
		var kindID string
		if err := s.DB.QueryRowContext(r.Context(), `SELECT id FROM settings_items WHERE kind = 'booking_kinds' AND code = $1 AND active`, kindCode).Scan(&kindID); err != nil {
			httpx.Error(w, 400, "نوع الحجز مو موجود بالإعدادات")
			return
		}
		var svcIDs []string
		if l, ok := in["serviceIds"].([]any); ok {
			for _, x := range l {
				if v, _ := x.(string); v != "" {
					svcIDs = append(svcIDs, v)
				}
			}
		}
		if v, _ := in["serviceId"].(string); v != "" && len(svcIDs) == 0 {
			svcIDs = []string{v}
		}
		// البند: الخدمة اللي إلها بند واحد فعّال ياخذه (الكمية = عدد الأجهزة أو ١). أكثر من بند = v2 يطلب تحديده (ما نختار عن المنسّق).
		var catalog []struct {
			ID    string `json:"id"`
			Items []struct {
				Code   string `json:"code"`
				Active bool   `json:"active"`
			} `json:"items"`
		}
		if !s.get(w, r, "GET", "/api/v1/services", nil, &catalog) {
			return
		}
		qty := 1.0
		if dc, ok := in["deviceCount"].(float64); ok && dc > 0 {
			qty = dc
		}
		picked, _ := in["v2Lines"].(map[string]any) // اللي اختاره الموظف لخدمة بيها أكثر من بند
		lines := []map[string]any{}
		for _, id := range svcIDs {
			if pl, ok := picked[id].([]any); ok && len(pl) > 0 {
				items := []map[string]any{}
				for _, x := range pl {
					if m, ok := x.(map[string]any); ok {
						items = append(items, map[string]any{"item": m["item"], "qty": m["qty"]})
					}
				}
				lines = append(lines, map[string]any{"serviceId": id, "lines": items})
				continue
			}
			var items []map[string]any
			for _, c := range catalog {
				if c.ID != id {
					continue
				}
				for _, it := range c.Items {
					if it.Active {
						items = append(items, map[string]any{"item": it.Code, "qty": qty})
					}
				}
			}
			if len(items) != 1 {
				items = []map[string]any{}
			}
			lines = append(lines, map[string]any{"serviceId": id, "lines": items})
		}
		notes, _ := in["notes"].(string)
		var extra []string
		if a, _ := in["address"].(string); strings.TrimSpace(a) != "" {
			extra = append(extra, "العنوان: "+strings.TrimSpace(a))
		}
		if u, _ := in["locationUrl"].(string); strings.TrimSpace(u) != "" {
			extra = append(extra, "الموقع: "+strings.TrimSpace(u))
		}
		if t, _ := in["bookingType"].(string); t == "INTERNAL" || t == "SOLAR" {
			extra = append(extra, map[string]string{"INTERNAL": "(شغل داخل الشركة)", "SOLAR": "(طاقة شمسية)"}[t])
		}
		if len(extra) > 0 {
			notes = strings.TrimSpace(notes + "\n" + strings.Join(extra, " · "))
		}
		body := map[string]any{"customerId": in["customerId"], "kindId": kindID, "urgent": in["priority"] == "URGENT", "notes": notes, "services": lines}
		if dc, ok := in["deviceCount"].(float64); ok {
			body["deviceCount"] = int(dc)
		}
		if vt, _ := in["vehicleType"].(string); vt != "" {
			body["vehicleType"] = vt
		}
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", "/api/v1/bookings", body, &res) {
			return
		}
		var d map[string]any
		if c, b := s.fwd(r, "GET", "/api/v1/bookings/"+url.PathEscape(res.ID), nil); c == 200 && json.Unmarshal(b, &d) == nil {
			httpx.JSON(w, 201, oldBooking(d))
			return
		}
		httpx.JSON(w, 201, map[string]string{"id": res.ID})
	})
}
