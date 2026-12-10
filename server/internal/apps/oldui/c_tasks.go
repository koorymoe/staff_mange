package oldui

import (
	"encoding/json"
	"net/http"
	"time"

	"alamani/internal/apps/evaluation"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ «المهام الإضافية» القديمة ← مهام التقييم بـv2 (eval_tasks، القاعدة ٥.٣) ═══
// المسؤول يكلّف ← الموظف «خلصت» ← المسؤول يأكد. بـv2 ماكو «شافها» ولا «بدا» ولا «مستعجلة» ولا تمديد:
// الشوف والبدء يرجعون المهمة مثل ما هي، والمستعجل ما يطلع (كلها عادية).

type evTask struct {
	ID         string     `json:"id"`
	AssigneeID string     `json:"assigneeId"`
	Assignee   string     `json:"assignee"`
	By         string     `json:"by"`
	Title      string     `json:"title"`
	Details    *string    `json:"details"`
	DueOn      string     `json:"dueOn"`
	Status     string     `json:"status"`
	ClaimedAt  *time.Time `json:"claimedAt"`
	ClaimNote  *string    `json:"claimNote"`
	DoneAt     *time.Time `json:"doneAt"`
	Cancel     *string    `json:"cancelReason"`
}

func oldTask(t evTask) map[string]any {
	st := map[string]string{"open": "NEW", "claimed": "IN_PROGRESS", "done": "DONE", "cancelled": "CANCELLED"}[t.Status]
	overdue := false
	if d, err := clock.ParseDay(t.DueOn); err == nil && (t.Status == "open") && d.Before(clock.Day(time.Now())) {
		overdue = true
	}
	desc := ""
	if t.Details != nil {
		desc = *t.Details
	}
	return map[string]any{"id": t.ID, "title": t.Title, "description": desc, "assignedToId": t.AssigneeID, "assignedToName": t.Assignee,
		"assignedByName": t.By, "priority": "NORMAL", "dueAt": t.DueOn, "status": st, "startedAt": t.ClaimedAt, "doneAt": t.DoneAt,
		"doneNote": t.ClaimNote, "cancelReason": t.Cancel, "createdAt": nil, "overdue": overdue}
}

func (s *Service) mountTasks() {
	mine := func(w http.ResponseWriter, r *http.Request) ([]evTask, bool) {
		var v struct {
			Tasks []evTask `json:"tasks"`
		}
		if !s.get(w, r, "GET", "/api/v1/me/evaluation", nil, &v) {
			return nil, false
		}
		return v.Tasks, true
	}
	s.handle("GET /api/v1/old/extra-tasks/mine", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		l, ok := mine(w, r)
		if !ok {
			return
		}
		all := r.URL.Query().Get("includeDone") != ""
		out := []map[string]any{}
		for _, t := range l {
			if all || t.Status == "open" || t.Status == "claimed" {
				out = append(out, oldTask(t))
			}
		}
		httpx.JSON(w, 200, out)
	})
	// قائمة المسؤول: مهام فريقه بنطاقه (v2 يفلتر)، والبلا مسؤولية = مهامه هو (حتى شاشة السكرتير ما تطيح)
	s.handle("GET /api/v1/old/extra-tasks", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var l []evTask
		if c, b := s.fwd(r, "GET", "/api/v1/evaluation/team/tasks", nil); c == 200 {
			var wrap struct {
				List []evTask `json:"list"`
			}
			if json.Unmarshal(b, &wrap) != nil {
				_ = json.Unmarshal(b, &l)
			} else {
				l = wrap.List
			}
		} else {
			var ok bool
			if l, ok = mine(w, r); !ok {
				return
			}
		}
		out := []map[string]any{}
		for _, t := range l {
			out = append(out, oldTask(t))
		}
		httpx.JSON(w, 200, out)
	})
	same := func(w http.ResponseWriter, r *http.Request) {
		l, ok := mine(w, r)
		if !ok {
			return
		}
		for _, t := range l {
			if t.ID == r.PathValue("id") {
				httpx.JSON(w, 200, oldTask(t))
				return
			}
		}
		httpx.Error(w, 404, "مو موجود")
	}
	s.handle("PUT /api/v1/old/extra-tasks/{id}/seen", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	s.handle("PUT /api/v1/old/extra-tasks/{id}/start", evaluation.ActMine, same)
	s.handle("PUT /api/v1/old/extra-tasks/{id}/complete", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		b := readBody(r)
		if s.get(w, r, "POST", "/api/v1/me/evaluation/tasks/"+r.PathValue("id")+"/claim", map[string]any{"note": str(b, "doneNote")}, nil) {
			same(w, r)
		}
	})
	s.handle("PUT /api/v1/old/extra-tasks/{id}/cancel", evaluation.ActTeam, func(w http.ResponseWriter, r *http.Request) {
		b := readBody(r)
		s.pass(w, r, "POST", "/api/v1/evaluation/team/tasks/"+r.PathValue("id")+"/cancel", map[string]any{"reason": str(b, "reason")})
	})
	s.handle("POST /api/v1/old/extra-tasks", evaluation.ActTeam, func(w http.ResponseWriter, r *http.Request) {
		b := readBody(r)
		due := str(b, "dueAt")
		if len(due) >= 10 {
			due = due[:10]
		}
		s.pass(w, r, "POST", "/api/v1/evaluation/team/tasks", map[string]any{"assigneeId": str(b, "assignedToId"), "title": str(b, "title"), "details": str(b, "description"), "dueOn": due})
	})
}
