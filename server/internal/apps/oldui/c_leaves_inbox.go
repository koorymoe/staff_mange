package oldui

import (
	"net/http"
	"time"

	"alamani/internal/apps/leaves"
	"alamani/internal/apps/workflow"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// صندوق الإجازات (للي يوافق) ← «بانتظار قراري» بمحرك الموافقات (القاعدة ١٣).
// القرار يروح لمسار القرار نفسه بـv2 — فالموافقة تمشي بسلسلة الكراسي والحدود مثل أي طلب.
// الفرق: الصندوق يعرض اللي ينتظر قرارك بس (السجل القديم بالسلسلة بـv2).

type v2Task struct {
	ID        string `json:"id"`
	Flow      string `json:"flow"`
	SubjectID string `json:"subjectId"`
}

func (s *Service) leaveTasks(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	var ts []v2Task
	if !s.get(w, r, "GET", "/api/v1/me/approvals/tasks", nil, &ts) {
		return nil, false
	}
	out := map[string]string{} // id الإجازة ← id المهمة
	for _, t := range ts {
		if t.Flow == leaves.Flow {
			out[t.SubjectID] = t.ID
		}
	}
	return out, true
}

func (s *Service) leaveRows(r *http.Request, ids []string) ([]map[string]any, error) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT l.id, l.account_id, a.display_name, l.start_date::text, l.end_date::text, l.amount::float8, l.reason, t.name_ar, l.status, l.created_at, l.decided_at
		FROM leave_requests l JOIN accounts a ON a.id = l.account_id JOIN leave_types t ON t.id = l.type_id WHERE l.id = ANY($1::uuid[]) ORDER BY l.created_at`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statusAr := map[string][2]string{"pending": {"PENDING", "بانتظار الموافقة"}, "approved": {"APPROVED", "موافق عليها"},
		"rejected": {"REJECTED", "مرفوضة"}, "withdrawn": {"CANCELLED", "ملغية"}}
	out := []map[string]any{}
	for rows.Next() {
		var id, acc, name, start, end, typ, st string
		var days float64
		var reason *string
		var created time.Time
		var decided *time.Time
		if err := rows.Scan(&id, &acc, &name, &start, &end, &days, &reason, &typ, &st, &created, &decided); err != nil {
			return nil, err
		}
		s2 := statusAr[st]
		out = append(out, map[string]any{"id": id, "employeeId": acc, "employeeName": name, "employeeRole": "", "startDate": start, "endDate": end,
			"days": days, "reason": reason, "route": "MORNING", "routeLabel": "", "kind": "REGULAR", "kindLabel": typ,
			"status": s2[0], "statusLabel": s2[1], "decidedAt": decided, "createdAt": created})
	}
	return out, rows.Err()
}

func (s *Service) mountLeavesInbox() {
	s.handle("GET /api/v1/old/leaves/pending-count", workflow.ActDecide, func(w http.ResponseWriter, r *http.Request) {
		m, ok := s.leaveTasks(w, r)
		if ok {
			httpx.JSON(w, 200, map[string]any{"count": len(m), "canApprove": len(m) > 0})
		}
	})
	s.handle("GET /api/v1/old/leaves/inbox", workflow.ActDecide, func(w http.ResponseWriter, r *http.Request) {
		m, ok := s.leaveTasks(w, r)
		if !ok {
			return
		}
		if st := r.URL.Query().Get("status"); st != "" && st != "OPEN" && st != "PENDING" {
			httpx.JSON(w, 200, []any{})
			return
		}
		ids := make([]string, 0, len(m))
		for id := range m {
			ids = append(ids, id)
		}
		list, err := s.leaveRows(r, ids)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, list)
	})
	s.handle("PUT /api/v1/old/leaves/{id}/decide", workflow.ActDecide, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		m, ok := s.leaveTasks(w, r)
		if !ok {
			return
		}
		task, has := m[r.PathValue("id")]
		if !has {
			httpx.Error(w, 404, "الطلب مو بانتظار قرارك")
			return
		}
		d := "reject"
		if a, _ := in["approve"].(bool); a {
			d = "approve"
		}
		note, _ := in["note"].(string)
		if !s.get(w, r, "POST", "/api/v1/me/approvals/tasks/"+task+"/decide", map[string]any{"decision": d, "note": note}, nil) {
			return
		}
		list, err := s.leaveRows(r, []string{r.PathValue("id")})
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if len(list) == 0 {
			httpx.JSON(w, 200, map[string]any{"ok": true})
			return
		}
		httpx.JSON(w, 200, list[0])
	})
}
