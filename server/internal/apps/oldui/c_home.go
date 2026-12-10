package oldui

import (
	"net/http"
	"net/url"
	"time"

	"alamani/internal/apps/announcements"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/orgdesk"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// mountHome اللي تطلبه الواجهة القديمة أول ما تفتح: التبليغات، والإعلانات، والتوجيهات.
func mountHome(s *Service) {
	me := func(r *http.Request) string { return core.ActorFrom(r.Context()).ID }

	// ═══ التبليغات ═══ القديم: {notifications:[{id,employeeId,type,message,read,createdAt}], unreadCount}
	s.handle("GET /api/v1/old/notifications", notifications.ActInbox, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			List []struct {
				ID        string     `json:"id"`
				Category  string     `json:"category"`
				Title     string     `json:"title"`
				Body      string     `json:"body"`
				CreatedAt time.Time  `json:"createdAt"`
				ReadAt    *time.Time `json:"readAt"`
			} `json:"list"`
			Unread int `json:"unread"`
		}
		if !s.get(w, r, "GET", "/api/v1/me/notifications", nil, &in) {
			return
		}
		out := make([]map[string]any, 0, len(in.List))
		for _, n := range in.List {
			msg := n.Title
			if n.Body != "" {
				msg += " — " + n.Body
			}
			out = append(out, map[string]any{"id": n.ID, "employeeId": me(r), "type": n.Category, "message": msg, "read": n.ReadAt != nil, "createdAt": n.CreatedAt})
		}
		httpx.JSON(w, 200, map[string]any{"notifications": out, "unreadCount": in.Unread})
	})
	s.handle("POST /api/v1/old/notifications/read-all", notifications.ActRead, func(w http.ResponseWriter, r *http.Request) {
		if s.get(w, r, "POST", "/api/v1/me/notifications/read-all", nil, nil) {
			httpx.JSON(w, 200, map[string]bool{"success": true})
		}
	})
	s.handle("POST /api/v1/old/notifications/{id}/read", notifications.ActRead, func(w http.ResponseWriter, r *http.Request) {
		if s.get(w, r, "POST", "/api/v1/me/notifications/"+url.PathEscape(r.PathValue("id"))+"/read", nil, nil) {
			httpx.JSON(w, 200, map[string]bool{"success": true})
		}
	})

	// ═══ الإعلانات ═══ القديم: [{id, body, active, createdAt, createdByName}] — ?all=1 للإدارة
	s.handle("GET /api/v1/old/announcements", announcements.ActView, func(w http.ResponseWriter, r *http.Request) {
		path := "/api/v1/me/announcements"
		if r.URL.Query().Get("all") == "1" {
			path = "/api/v1/announcements"
		}
		var in struct {
			List []struct {
				ID        string    `json:"id"`
				Body      string    `json:"body"`
				Active    bool      `json:"active"`
				CreatedAt time.Time `json:"createdAt"`
				By        string    `json:"by"`
			} `json:"list"`
		}
		if !s.get(w, r, "GET", path, nil, &in) {
			return
		}
		out := make([]map[string]any, 0, len(in.List))
		for _, a := range in.List {
			out = append(out, map[string]any{"id": a.ID, "body": a.Body, "active": a.Active, "createdAt": a.CreatedAt, "createdByName": a.By})
		}
		httpx.JSON(w, 200, out)
	})

	// ═══ التوجيهات ═══ نفس الشكل تقريباً: الشركة/الوحدة بدل الإدارة/الوحدة
	s.handle("GET /api/v1/old/org/directives/mine", orgdesk.ActMyDirectives, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			List []map[string]any `json:"list"`
		}
		code, b := s.fwd(r, "GET", "/api/v1/me/directives", nil)
		if code != 200 {
			s.pass(w, r, "GET", "/api/v1/me/directives", nil)
			return
		}
		var arr []map[string]any
		if jsonUnmarshal(b, &in) == nil && in.List != nil {
			arr = in.List
		} else {
			_ = jsonUnmarshal(b, &arr)
		}
		for _, d := range arr {
			d["scope"], d["divisionId"], d["clauseCode"] = "COMPANY", nil, nil
			if d["unitId"] != nil {
				d["scope"] = "UNIT"
			}
			if c, ok := d["clause"].(string); ok {
				d["clauseCode"], d["clause"] = c, nil
			}
		}
		if arr == nil {
			arr = []map[string]any{}
		}
		httpx.JSON(w, 200, arr)
	})
	s.handle("POST /api/v1/old/org/directives/{id}/ack", orgdesk.ActMyDirectives, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", "/api/v1/me/directives/"+url.PathEscape(r.PathValue("id"))+"/ack", nil)
	})
}
