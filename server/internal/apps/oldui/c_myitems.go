package oldui

import (
	"net/http"
	"time"

	"alamani/internal/platform/httpx"

	"alamani/internal/core"
)

// «بنودي» (org/my-items) ← بنود خطط تطوير الوحدات (devplans) اللي هو مسؤول عنها. قراءة لسجلاته هو.
// التقدّم بـv2 يكتبه مدير الوحدة (devplans.write)، فالبند هنا للعرض (بلا زر تعديل للموظف).
func (s *Service) mountMyItems() {
	s.handle("GET /api/v1/old/org/my-items", ActMe, func(w http.ResponseWriter, r *http.Request) {
		me := core.ActorFrom(r.Context()).ID
		rows, err := s.DB.QueryContext(r.Context(), `SELECT i.id, i.kind, i.title, i.progress, i.done_at, i.due_date::text, a.display_name, u.name_ar, to_char(p.month, 'YYYY-MM'), p.status
			FROM dev_plan_items i JOIN dev_plans p ON p.id = i.plan_id JOIN org_units u ON u.id = p.unit_id JOIN accounts a ON a.id = i.owner_id
			WHERE i.owner_id = $1 AND i.removed_at IS NULL AND p.status <> 'draft' ORDER BY i.done_at IS NOT NULL, i.due_date`, me)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		today := time.Now().In(baghdad).Format("2006-01-02")
		out := []map[string]any{}
		for rows.Next() {
			var id, kind, title, due, owner, unit, month, status string
			var prog int
			var done *time.Time
			if err := rows.Scan(&id, &kind, &title, &prog, &done, &due, &owner, &unit, &month, &status); err != nil {
				httpx.Fail(w, err)
				return
			}
			k := map[string]string{"problem": "PROBLEM", "development": "DEVELOPMENT"}[kind]
			out = append(out, map[string]any{"id": id, "kind": k, "title": title, "issueId": nil, "metric": nil, "baseline": nil, "target": nil, "current": nil,
				"progress": prog, "byMatrix": false, "manualProgress": prog, "doneAt": done, "dueDate": due, "ownerId": nil, "ownerName": owner,
				"overdue": done == nil && due < today, "divisionName": unit, "unitName": nil, "period": month, "planTitle": "خطة " + unit + " " + month, "planStatus": status})
		}
		if err := rows.Err(); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, out)
	})
}
