package oldui

import (
	"context"
	"net/http"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ بطاقات الرئيسية والطلبات اللي بكل صفحة (بروفة 12-10) ═══
// الأرقام من جداول v2 نفسها (قراءة بس)، وكل بطاقة بصلاحيتها: البلا صلاحية = 404 والبطاقة تختفي مثل القديم.
// اللي ما إله وجود بـv2 (مفاتيح الميزات، سياسة الخصوصية، المراسل، اختبار التدريب، التبريرات) يرجع حالته الصادقة: فاضي.

// can صاحب الطلب عنده واحد من الأفعال (المالك عنده الكل).
func (s *Service) can(ctx context.Context, acts ...string) bool {
	a := core.ActorFrom(ctx)
	if a.IsOwner {
		return true
	}
	caps, err := s.Engine.Capabilities(ctx, a)
	if err != nil {
		return false
	}
	for _, c := range caps {
		for _, x := range acts {
			if c.Action == x {
				return true
			}
		}
	}
	return false
}

func (s *Service) mountHome2() {
	// وسم الملفات: ملفات v2 تنفتح بالكوكي نفسه، فما يحتاج وسم
	s.handle("GET /api/v1/old/files/token", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]string{"token": ""})
	})
	// مفاتيح الميزات: v2 ما بيه مفاتيح تطفي ميزة (الصلاحية هي اللي تخفي)
	s.handle("GET /api/v1/old/system/switches", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]bool{})
	})
	// أسماء الوكلاء (مو سرية — نفس القديم): من فريق v2
	s.handle("GET /api/v1/old/ai/agent-names", ActMe, func(w http.ResponseWriter, r *http.Request) {
		out := map[string]string{}
		rows, err := s.DB.QueryContext(r.Context(), `SELECT code, name_ar FROM agent_profiles`)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		old := map[string]string{"gm": "MATRIX", "kamal": "IRIS", "quality": "QUALITY", "customer_service": "BOOKING"}
		for rows.Next() {
			var c, n string
			if err := rows.Scan(&c, &n); err != nil {
				httpx.Fail(w, err)
				return
			}
			if k := old[c]; k != "" {
				out[k] = n
			}
		}
		httpx.JSON(w, 200, out)
	})
	// سياسة الخصوصية القديمة ما انتقلت (اللوائح بـv2 بتوقيعها) — ماكو شي ينتظر موافقته هنا
	s.handle("GET /api/v1/old/privacy-policy/status", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"needsAcceptance": false, "points": []any{}, "acceptedAt": nil})
	})
	s.handle("GET /api/v1/old/privacy-policy", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"points": []any{}, "updatedAt": nil})
	})
	s.handle("GET /api/v1/old/justifications/mine", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, []any{})
	})
	s.handle("GET /api/v1/old/matrix-courier/state", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"now": time.Now(), "outgoing": []any{}, "incoming": []any{}, "badges": map[string]int{}})
	})
	s.handle("GET /api/v1/old/training-center/my-exam", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"exam": nil})
	})

	// هدفي من الفلوس ← /me/target بـv2. اللي مو «يدخّل فلوس» = بلا هدف (البطاقة تختفي مثل القديم).
	// الراتب بـv2 ثابت (ماكو راتب حسب الشغل ولا خصم أخطاء) فالمتوقع = الراتب.
	s.handle("GET /api/v1/old/me/money-target", ActMe, func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Earner  bool     `json:"earner"`
			TeamPct *float64 `json:"teamPct"`
			Rank    int      `json:"rank"`
			Of      int      `json:"of"`
			Mine    *struct {
				Target, Daily, Hourly, Brought, Remaining, Forecast, DailyNeeded, Overhead int64
				Pct                                                                        float64
				Salary                                                                     *int64
			} `json:"mine"`
		}
		if !s.get(w, r, "GET", "/api/v1/me/target", nil, &v) {
			return
		}
		if !v.Earner || v.Mine == nil {
			httpx.JSON(w, 200, map[string]any{"target": nil, "team": nil})
			return
		}
		m := v.Mine
		var sal int64
		if m.Salary != nil {
			sal = *m.Salary
		}
		httpx.JSON(w, 200, map[string]any{"target": map[string]any{"overhead": m.Overhead, "target": m.Target, "daily": m.Daily, "hourly": m.Hourly,
			"brought": m.Brought, "remaining": m.Remaining, "forecast": m.Forecast, "pct": m.Pct, "salary": sal, "baseSalary": sal,
			"expectedNow": sal, "expectedSalary": sal, "dailyNeeded": m.DailyNeeded, "errors": 0, "fixes": 0, "rank": v.Rank}, "team": nil})
	})

	// ملخص اللوحة: نفس عدّ القديم (الحجوزات بلا الملغي)، لصاحب عرض الحجوزات أو الزبائن
	s.handle("GET /api/v1/old/dashboard/summary", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.can(r.Context(), "bookings.view", "customers.view") {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		var e, c, b, g int
		if err := s.DB.QueryRowContext(r.Context(), `SELECT
			(SELECT count(*) FROM accounts WHERE kind = 'staff' AND active),
			(SELECT count(*) FROM customers),
			(SELECT count(*) FROM bookings WHERE status <> 'cancelled'),
			(SELECT count(*) FROM gps_devices WHERE status <> 'cancelled')`).Scan(&e, &c, &b, &g); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]int{"employeeCount": e, "customerCount": c, "bookingCount": b, "gpsDeviceCount": g})
	})

	// نبض اليوم: من الحجوزات والشكاوى. «المهام الميدانية» ما إلها وجود بـv2 فما تنرجع (البطاقة تختفي).
	s.handle("GET /api/v1/old/dashboard/today-pulse", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.can(r.Context(), "bookings.view") {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		day := clock.Day(time.Now())
		var today, yest, coord, field, compl int
		if err := s.DB.QueryRowContext(r.Context(), `SELECT
			(SELECT count(*) FROM bookings WHERE appointment = $1 AND status <> 'cancelled'),
			(SELECT count(*) FROM bookings WHERE appointment = $2 AND status <> 'cancelled'),
			(SELECT count(*) FROM bookings b WHERE b.status = 'confirmed' AND (b.appointment IS NULL OR NOT EXISTS
				(SELECT 1 FROM booking_crew c WHERE c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL))),
			(SELECT count(DISTINCT c.account_id) FROM bookings b JOIN booking_crew c ON c.booking_id = b.id AND c.role = 'leader' AND c.removed_at IS NULL WHERE b.status = 'in_progress'),
			(SELECT count(*) FROM complaints WHERE status = 'new')`, day, day.AddDate(0, 0, -1)).Scan(&today, &yest, &coord, &field, &compl); err != nil {
			httpx.Fail(w, err)
			return
		}
		out := map[string]any{"todayBookings": today, "yesterdayBookings": yest, "needsCoordination": coord, "crewInField": field}
		if s.can(r.Context(), "quality.view") {
			out["newComplaints"] = compl
		}
		httpx.JSON(w, 200, out)
	})

	// لوحة المحاسب والمراقب: المحصّل = اللي دخل فعلاً بالتدقيق (v2 ما يسجل مبلغ قبل التدقيق)،
	// و«بانتظار التدقيق» = قيمة بنود الحجوزات المنجزة اللي ما تدققت.
	s.handle("GET /api/v1/old/dashboard/finance-summary", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.can(r.Context(), "finance.audit", "finance.monitor") {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		day := clock.Day(time.Now())
		var f struct {
			done, unv, ver, todayDone, todayNew, pend, conf, prog, crew         int
			collected, unvAmt, quoted, mats, projects, expPend, expOK, expTotal int64
		}
		err := s.DB.QueryRowContext(r.Context(), `SELECT
			count(*) FILTER (WHERE b.status IN ('done','closed')),
			count(*) FILTER (WHERE b.status IN ('done','closed') AND a.booking_id IS NULL),
			count(*) FILTER (WHERE b.status IN ('done','closed') AND a.booking_id IS NOT NULL),
			count(*) FILTER (WHERE b.status IN ('done','closed') AND (b.done_at AT TIME ZONE 'Asia/Baghdad')::date = $1),
			count(*) FILTER (WHERE (b.created_at AT TIME ZONE 'Asia/Baghdad')::date = $1),
			count(*) FILTER (WHERE b.status IN ('new','waiting')),
			count(*) FILTER (WHERE b.status = 'confirmed'),
			count(*) FILTER (WHERE b.status = 'in_progress'),
			COALESCE(sum(a.received), 0),
			COALESCE(sum(b.total) FILTER (WHERE b.status IN ('done','closed') AND a.booking_id IS NULL), 0),
			COALESCE(sum(b.total) FILTER (WHERE b.status IN ('done','closed')), 0)
			FROM bookings b LEFT JOIN booking_audits a ON a.booking_id = b.id WHERE b.status <> 'cancelled'`, day).
			Scan(&f.done, &f.unv, &f.ver, &f.todayDone, &f.todayNew, &f.pend, &f.conf, &f.prog, &f.collected, &f.unvAmt, &f.quoted)
		if err == nil {
			err = s.DB.QueryRowContext(r.Context(), `SELECT
				(SELECT count(DISTINCT c.account_id) FROM bookings b JOIN booking_crew c ON c.booking_id = b.id AND c.removed_at IS NULL WHERE b.status = 'in_progress'),
				(SELECT COALESCE(sum(materials_total), 0) FROM oldui_leader_statements WHERE active),
				(SELECT COALESCE(sum(amount), 0) FROM project_payments WHERE status = 'confirmed'),
				(SELECT count(*) FROM expenses WHERE status IN ('submitted','approval')),
				(SELECT count(*) FROM expenses WHERE status = 'approved'),
				(SELECT COALESCE(sum(amount), 0) FROM expenses WHERE status = 'approved')`).
				Scan(&f.crew, &f.mats, &f.projects, &f.expPend, &f.expOK, &f.expTotal)
		}
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{
			"completedCount": f.done, "unverifiedCount": f.unv, "verifiedCount": f.ver, "todayCompleted": f.todayDone, "todayCreated": f.todayNew,
			"pendingCount": f.pend, "confirmedCount": f.conf, "inProgressCount": f.prog, "activeCrewCount": f.crew,
			"totalCollected": f.collected + f.projects, "bookingsCollected": f.collected, "projectsCollected": f.projects,
			"unverifiedAmount": f.unvAmt, "verifiedAmount": f.collected, "totalQuoted": f.quoted, "totalCartValue": f.mats,
			"pendingExpenses": f.expPend, "approvedExpenses": f.expOK, "totalExpenseValue": f.expTotal,
		})
	})

	// تقارير العمل (تقرير الليدر بعد كل حجز) ← booking_reports بـv2. «التدقيق» على التقرير ما إله حالة بـv2، فكلها «تنتظر».
	s.handle("GET /api/v1/old/work-reports", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.can(r.Context(), "bookings.view") {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		if r.URL.Query().Get("review") == "DONE" {
			httpx.JSON(w, 200, []any{})
			return
		}
		args := []any{}
		where := ""
		if e := r.URL.Query().Get("employeeId"); e != "" {
			where = " AND rp.by_id::text = $1"
			args = append(args, e)
		}
		rows, err := s.DB.QueryContext(r.Context(), `SELECT rp.id, b.id, b.code, rp.by_id, a.display_name, rp.outcome, rp.problems, rp.extra_requests,
			rp.site_cleaned, rp.customer_informed, rp.stop_reason, rp.at, COALESCE(c.name, ''),
			(SELECT la.display_name FROM booking_crew lc JOIN accounts la ON la.id = lc.account_id WHERE lc.booking_id = b.id AND lc.role = 'leader' AND lc.removed_at IS NULL LIMIT 1)
			FROM booking_reports rp JOIN bookings b ON b.id = rp.booking_id JOIN accounts a ON a.id = rp.by_id LEFT JOIN customers c ON c.id = b.customer_id
			WHERE true`+where+` ORDER BY rp.at DESC LIMIT 200`, args...)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var bid, code, by, name, outcome, cust string
			var problems, extra, stop, leader *string
			var cleaned, informed bool
			var at time.Time
			if err := rows.Scan(&id, &bid, &code, &by, &name, &outcome, &problems, &extra, &cleaned, &informed, &stop, &at, &cust, &leader); err != nil {
				httpx.Fail(w, err)
				return
			}
			st := "COMPLETED"
			if outcome == "stopped" {
				st = "STOPPED"
			}
			out = append(out, map[string]any{"id": id, "bookingId": bid, "employeeId": by, "workStatus": st, "events": problems, "extraRequests": extra,
				"cleanedSite": cleaned, "gaveInfo": informed, "tookPhotos": false, "stopReason": stop, "notes": nil, "createdAt": at,
				"reviewedAt": nil, "reviewNote": nil, "reviewedByName": nil,
				"employee": map[string]any{"id": by, "name": name},
				"booking":  map[string]any{"id": bid, "code": code, "customerName": cust, "leaderName": leader}})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/work-reports/counts", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.can(r.Context(), "bookings.view") {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		var n int
		if err := s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM booking_reports`).Scan(&n); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]int{"pending": n, "done": 0})
	})

	// «واجباتك اليوم» ← «شنو عليّ اليوم» بـv2 (/me/today). v2 ما يحكم على اليوم (خوش/ما سوّى)، فالحكم «للمتابعة».
	today := func(w http.ResponseWriter, r *http.Request) ([]struct {
		Key    string `json:"key"`
		Label  string `json:"label"`
		Count  int    `json:"count"`
		Urgent bool   `json:"urgent"`
	}, bool) {
		var v struct {
			List []struct {
				Key    string `json:"key"`
				Label  string `json:"label"`
				Count  int    `json:"count"`
				Urgent bool   `json:"urgent"`
			} `json:"list"`
		}
		ok := s.get(w, r, "GET", "/api/v1/me/today", nil, &v)
		return v.List, ok
	}
	s.handle("GET /api/v1/old/duties/me", ActMe, func(w http.ResponseWriter, r *http.Request) {
		l, ok := today(w, r)
		if !ok {
			return
		}
		ds := []map[string]any{}
		for _, x := range l {
			ds = append(ds, map[string]any{"key": "v2:" + x.Key, "label": x.Label, "hint": "", "done": 0, "pending": x.Count, "status": "INFO"})
		}
		pos := ""
		if a := core.ActorFrom(r.Context()); a.ID != "" {
			_ = s.DB.QueryRowContext(r.Context(), `SELECT COALESCE(string_agg(DISTINCT p.name_ar, '، '), '') FROM org_effective_assignments((now() AT TIME ZONE 'Asia/Baghdad')::date) ea
				JOIN org_positions p ON p.id = ea.position_id WHERE ea.account_id = $1`, a.ID).Scan(&pos)
		}
		httpx.JSON(w, 200, map[string]any{"employeeId": core.ActorFrom(r.Context()).ID, "position": pos, "duties": ds, "doneCount": 0, "total": len(ds), "verdict": "OFF", "verdictAr": "للمتابعة"})
	})
	// عين ماتركس: نفس «شنو عليّ اليوم» — المستعجل ينبّه، وغيره هادي. ماكو مراقبة شخصية بـv2.
	s.handle("GET /api/v1/old/ai/my-watch", ActMe, func(w http.ResponseWriter, r *http.Request) {
		l, ok := today(w, r)
		if !ok {
			return
		}
		items := []map[string]any{}
		level, mood := "CALM", "CALM"
		for _, x := range l {
			items = append(items, map[string]any{"summary": x.Label, "kind": x.Key, "label": x.Label, "escalated": x.Urgent, "since": ""})
			if x.Urgent {
				level, mood = "ALERT", "ALERT"
			}
		}
		httpx.JSON(w, 200, map[string]any{"level": level, "mood": mood, "group": "", "workload": []any{}, "open": len(items), "items": items})
	})
	// صوت الموظفين الأسبوعي ما إله مقابل بـv2 (الأفكار والطلبات والمشاكل لها شاشاتها) — مسكّر
	s.handle("GET /api/v1/old/peer/me", ActMe, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"open": false, "week": "", "checkin": nil, "notes": []any{}, "colleagues": []any{}, "followups": []any{}})
	})
	// إحصاءات الـGPS بالرئيسية: لمسؤول الـGPS
	s.handle("GET /api/v1/old/gps/stats", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.can(r.Context(), "gps.manage") {
			httpx.Error(w, 404, "مو موجود")
			return
		}
		var c, t, a, u int
		if err := s.DB.QueryRowContext(r.Context(), `SELECT
			(SELECT count(DISTINCT customer_id) FROM gps_devices WHERE status <> 'cancelled'),
			(SELECT count(*) FROM gps_sims WHERE status <> 'burned'),
			(SELECT count(*) FROM gps_sims WHERE status = 'available'),
			(SELECT count(*) FROM gps_sims WHERE status = 'in_use')`).Scan(&c, &t, &a, &u); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]int{"totalCustomers": c, "totalSims": t, "availableSims": a, "inUseSims": u})
	})
}
