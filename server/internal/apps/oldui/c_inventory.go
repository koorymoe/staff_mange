package oldui

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/tools"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// «الجرد» للفني (my-inventory) ← عدته وجرده وطلباته بتطبيق tools.
//   - أدواته = العدة القياسية لكرسيه + أدواته الخاصة (v2)، كل أداة سطر واحد بعددها.
//   - الجرد القديم يرسل أسماء الناقص؛ نحوّلها لسطور v2 (الناقص = 0، الباقي = عدده كامل) — النقص يفتح بـv2 نفسه.
//   - عدة السيارة: v2 ما بيه عدة سيارة بالأدوات، فترجع فاضية (مو أرقام مخترعة).

var reasonV2 = map[string]string{"DAMAGED": "damaged", "LOST": "lost", "WORN": "consumed", "STOLEN": "stolen", "NEVER_HAD": "none", "EXTRA": "extra", "OTHER": "other"}

var reqStatus = map[string]string{"pending": "PENDING", "approved": "APPROVED", "issued": "APPROVED", "to_purchase": "APPROVED", "rejected": "REJECTED", "withdrawn": "REJECTED"}

func (s *Service) mine(w http.ResponseWriter, r *http.Request) (tools.Mine, bool) {
	var m tools.Mine
	ok := s.get(w, r, "GET", "/api/v1/me/tools", nil, &m)
	return m, ok
}

// selfOnly: ?employeeId لغيره = 404 (شاشة الغير تجي ويا المخزن)
func selfOnly(w http.ResponseWriter, r *http.Request) bool {
	if e := r.URL.Query().Get("employeeId"); e != "" && e != core.ActorFrom(r.Context()).ID {
		httpx.Error(w, 404, "مو موجود")
		return false
	}
	return true
}

func toolName(e tools.Expected) string {
	if e.Qty > 1 {
		return e.Tool + " ×" + strconv.Itoa(e.Qty)
	}
	return e.Tool
}

func (s *Service) mountInventory() {
	me := func(r *http.Request) string { return core.ActorFrom(r.Context()).ID }
	s.handle("GET /api/v1/old/inventory/personal", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		if !selfOnly(w, r) {
			return
		}
		m, ok := s.mine(w, r)
		if !ok {
			return
		}
		out := []map[string]any{}
		for _, e := range m.Expected {
			out = append(out, map[string]any{"id": e.ToolID, "employeeId": me(r), "name": toolName(e), "barcode": "", "status": "AVAILABLE", "checkedOut": false})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/inventory/vehicle", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, []any{})
	})
	s.handle("GET /api/v1/old/inventory/ondemand", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		m, ok := s.mine(w, r)
		if !ok {
			return
		}
		out := []map[string]any{}
		for _, t := range m.StoreTools {
			st := "AVAILABLE"
			if t.InStore <= 0 {
				st = "CHECKED_OUT"
			}
			out = append(out, map[string]any{"id": t.ID, "name": t.NameAr, "barcode": "", "totalQuantity": t.InStore + t.Out, "availableQuantity": t.InStore, "status": st})
		}
		httpx.JSON(w, 200, out)
	})
	reqOld := func(q tools.Request) map[string]any {
		st := reqStatus[q.Status]
		if st == "" {
			st = "PENDING"
		}
		reason := ""
		for k, v := range reasonV2 {
			if v == q.ReasonCode {
				reason = k
			}
		}
		return map[string]any{"id": q.ID, "employeeId": q.AccountID, "employee": map[string]any{"id": q.AccountID, "name": q.Account}, "toolId": q.ToolID,
			"tool":   map[string]any{"id": q.ToolID, "name": q.Tool, "barcode": "", "totalQuantity": 0, "availableQuantity": q.InStore, "status": "AVAILABLE"},
			"status": st, "reason": reason, "reasonLabel": q.Reason, "description": q.ReasonText, "purchasePrice": nil, "procurementRequestId": nil,
			"approvedById": nil, "requestedAt": q.CreatedAt, "approvedAt": q.DoneAt}
	}
	s.handle("GET /api/v1/old/inventory/requests", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		if !selfOnly(w, r) {
			return
		}
		m, ok := s.mine(w, r)
		if !ok {
			return
		}
		out := []map[string]any{}
		for _, q := range m.Requests {
			out = append(out, reqOld(q))
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/inventory/requests", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		if e, _ := in["employeeId"].(string); e != "" && e != me(r) {
			httpx.Error(w, 400, "الطلب ينسجل باسمك بس")
			return
		}
		reason, _ := in["reason"].(string)
		desc, _ := in["description"].(string)
		tool, _ := in["toolId"].(string)
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", "/api/v1/me/tools/requests", map[string]any{"toolId": tool, "qty": 1, "reasonCode": reasonV2[reason], "reasonText": desc}, &res) {
			return
		}
		m, ok := s.mine(w, r)
		if !ok {
			return
		}
		for _, q := range m.Requests {
			if q.ID == res.ID {
				httpx.JSON(w, 201, reqOld(q))
				return
			}
		}
		httpx.JSON(w, 201, map[string]any{"id": res.ID})
	})
	s.handle("POST /api/v1/old/inventory/checks", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		m, ok := s.mine(w, r)
		if !ok {
			return
		}
		missing := map[string]bool{}
		if txt, _ := in["missingItems"].(string); txt != "" {
			for _, n := range strings.Split(txt, "، ") {
				missing[strings.TrimSpace(n)] = true
			}
		}
		lines := []tools.CheckLine{}
		for _, e := range m.Expected {
			p := e.Qty
			if missing[toolName(e)] {
				p = 0
			}
			lines = append(lines, tools.CheckLine{ToolID: e.ToolID, Present: p})
		}
		if !s.get(w, r, "POST", "/api/v1/me/tools/check", map[string]any{"lines": lines}, nil) {
			return
		}
		var mi any
		if len(missing) > 0 {
			mi = in["missingItems"]
		}
		httpx.JSON(w, 201, map[string]any{"id": "", "employeeId": me(r), "complete": len(missing) == 0, "missingItems": mi, "checkedAt": time.Now().UTC(),
			"bookingId": in["bookingId"], "resolved": false, "resolvedById": nil, "resolvedAt": nil, "employee": nil, "resolvedBy": nil})
	})
	s.handle("GET /api/v1/old/inventory/checks/mine", tools.ActMine, func(w http.ResponseWriter, r *http.Request) {
		m, ok := s.mine(w, r)
		if !ok {
			return
		}
		if m.CheckedAt == nil {
			httpx.JSON(w, 200, nil)
			return
		}
		names := []string{}
		for _, sh := range m.Shortages {
			names = append(names, sh.Tool)
		}
		var mi any
		if len(names) > 0 {
			mi = strings.Join(names, "، ")
		}
		httpx.JSON(w, 200, map[string]any{"id": "", "employeeId": me(r), "complete": len(names) == 0, "missingItems": mi, "checkedAt": m.CheckedAt,
			"bookingId": nil, "resolved": false, "resolvedById": nil, "resolvedAt": nil, "employee": nil, "resolvedBy": nil})
	})
}
