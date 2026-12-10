package oldui

import (
	"net/http"
	"strings"
	"time"

	"alamani/internal/apps/evaluation"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// «شغلي» (my-work): تقرير الإنجاز اليومي وتقييمات الكادر ← evaluation بـv2.
//   - work-gate: v2 ما يقفل الشاشات (البوابة ترجع بلا قفل)، بس «كتبت تقرير اليوم؟» من v2 نفسه.
//   - تقرير الإنجاز: v2 = تقرير واحد باليوم (ما يتعدل). الإنجاز القديم ينكتب تقرير اليوم، ويا رمز الحجز إذا موجود.
//   - التقييمات: «عليك تقيّم» = حجوزات v2 المنجزة اللي بعدك ما قيّمت كادرها (خلال 14 يوم).

type v2Eval struct {
	ToRate []struct {
		BookingID string `json:"bookingId"`
		Code      string `json:"code"`
		Targets   []struct {
			AccountID string `json:"accountId"`
			Name      string `json:"name"`
			Role      string `json:"role"`
			Source    string `json:"source"`
		} `json:"targets"`
	} `json:"toRate"`
	Report *struct {
		At time.Time `json:"at"`
	} `json:"todayReport"`
}

var stageLabels = map[string]string{"crew": "تقييم فنيّك بالحجز", "leader": "تقييم ليدر الحجز"}

func (s *Service) mountWork() {
	today := func() string { return time.Now().In(baghdad).Format("2006-01-02") }
	s.handle("GET /api/v1/old/me/work-gate", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		var ev v2Eval
		if !s.get(w, r, "GET", "/api/v1/me/evaluation", nil, &ev) {
			return
		}
		var at any
		if ev.Report != nil {
			at = ev.Report.At
		}
		httpx.JSON(w, 200, map[string]any{"survey": false, "missingDay": nil, "todayDone": ev.Report != nil, "todayAt": at, "jobTitle": "", "ratingDuty": nil})
	})
	s.handle("GET /api/v1/old/me/rating-duty", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		var ev v2Eval
		if !s.get(w, r, "GET", "/api/v1/me/evaluation", nil, &ev) {
			return
		}
		items := []map[string]any{}
		for _, b := range ev.ToRate {
			for _, t := range b.Targets {
				items = append(items, map[string]any{"stage": t.Source, "bookingId": b.BookingID, "code": b.Code, "rateeId": t.AccountID, "rateeName": t.Name, "hint": ""})
			}
		}
		httpx.JSON(w, 200, map[string]any{"day": today(), "items": items, "labels": stageLabels})
	})
	s.handle("POST /api/v1/old/me/rating-duty", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		rs, _ := in["ratings"].([]any)
		for _, x := range rs {
			m, _ := x.(map[string]any)
			b, _ := m["bookingId"].(string)
			score, _ := m["score"].(float64)
			note, _ := m["note"].(string)
			if !s.get(w, r, "POST", "/api/v1/me/evaluation/bookings/"+b+"/rate", map[string]any{"subjectId": m["rateeId"], "stars": int(score), "reason": note}, nil) {
				return
			}
		}
		httpx.JSON(w, 200, map[string]any{"ok": true})
	})
	reports := func(r *http.Request) ([]map[string]any, error) {
		rows, err := s.DB.QueryContext(r.Context(), `SELECT id, day::text, body, created_at FROM eval_reports WHERE account_id = $1 ORDER BY day DESC LIMIT 60`, core.ActorFrom(r.Context()).ID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, day, body string
			var at time.Time
			if err := rows.Scan(&id, &day, &body, &at); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{"id": id, "day": day, "body": body, "late": false, "createdAt": at, "matchStatus": nil, "matchVerdict": nil, "matchReview": nil})
		}
		return out, rows.Err()
	}
	s.handle("GET /api/v1/old/me/daily-reports", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		l, err := reports(r)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, l)
	})
	// الإنجازات القديمة صارت «تقرير اليوم» — القائمة تطلع بـdaily-reports (حتى ما تتكرر)
	s.handle("GET /api/v1/old/achievements/mine", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, []any{})
	})
	s.handle("POST /api/v1/old/achievements", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		text, _ := in["reportText"].(string)
		if code, _ := in["bookingId"].(string); strings.TrimSpace(code) != "" {
			text = "[" + strings.TrimSpace(code) + "] " + text
		}
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", "/api/v1/me/evaluation/report", map[string]any{"body": text}, &res) {
			return
		}
		a := core.ActorFrom(r.Context())
		httpx.JSON(w, 201, map[string]any{"id": res.ID, "employeeId": a.ID, "role": "", "bookingId": nil, "reportText": text, "reviewStatus": "PENDING",
			"reviewNote": nil, "reviewedById": nil, "reviewedAt": nil, "createdAt": time.Now().UTC()})
	})
	s.handle("POST /api/v1/old/me/daily-report", evaluation.ActMine, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		if d, _ := in["day"].(string); d != "" && d != today() {
			httpx.Error(w, 400, "تقرير الإنجاز ينكتب ليومه بس")
			return
		}
		s.pass(w, r, "POST", "/api/v1/me/evaluation/report", map[string]any{"body": in["body"]})
	})
}
