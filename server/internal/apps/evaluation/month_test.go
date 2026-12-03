package evaluation_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/evaluation"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestEvaluationMonth(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	cur := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC)
	m := cur.AddDate(0, -1, 0)
	M := m.Format("2006-01")
	bg := func(d time.Time, day, hour int) time.Time {
		return time.Date(d.Year(), d.Month(), day, hour, 0, 0, 0, clock.Baghdad)
	}
	now := bg(m, 20, 12)
	var svc *evaluation.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = evaluation.New(e.DB, e.Eng)
		svc.Now = func() time.Time { return now }
		notifications.Mount(rt, notifications.NewService(e.DB))
		evaluation.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	u := e.Unit("field")
	pos := func(kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["field"], "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	techPos, mgrPos := pos("technician", "tech", 10), pos("unit_manager", "head", 60)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "conf", "nameAr": "تأكيد", "actions": []string{"evaluation.confirm"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgrPos, "roleId": role, "scope": "unit"})
	tech, techTok := e.Staff("tech", "فني")
	mgr, mgrTok := e.Staff("head", "رئيس")
	lead, _ := e.Staff("lead", "ليدر")
	for a, p := range map[string]string{tech: techPos, mgr: mgrPos} { // من أول الشهر اللي فات (الساعة ترجع إله)
		if _, err := e.DB.Exec(`INSERT INTO org_position_assignments (account_id, position_id, start_date, single_holder) VALUES ($1, $2, $3, false)`, a, p, m); err != nil {
			t.Fatal(err)
		}
	}
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var b string
	tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'done', $1, 'morning', 600, 60, $2) RETURNING id`, m.AddDate(0, 0, 4), bg(m, 5, 12)).Scan(&b)
	if _, err := tx.Exec(`INSERT INTO eval_ratings (subject_id, rater_id, source, booking_id, stars, status, created_at) VALUES ($1, $2, 'crew', $3, 5, 'counted', $4)`, tech, lead, b, bg(m, 5, 13)); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO eval_tasks (assignee_id, assigned_by, title, due_on) VALUES ($1, $2, 'جرد', $3)`, tech, mgr, m.AddDate(0, 0, 9)); err != nil { // فات موعدها = صفر
		t.Fatal(err)
	}
	tx.Commit()
	final := func() float64 {
		t.Helper()
		for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
			if x := x.(map[string]any); x["accountId"] == tech {
				return x["final"].(float64)
			}
		}
		t.Fatal("الفني بالنتائج")
		return 0
	}
	object := func(item string, want int, why string) string {
		t.Helper()
		code, out := e.Call(techTok, "POST", "/api/v1/me/evaluation/objections", map[string]any{"month": M, "item": item, "reason": "المهمة انلغت شفهياً"})
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}

	// البنود: تقييم الليدر 100 (وزن 30) والمهام 0 (وزن 10) ← 75، والملاحظات 80 (المهام تحت 80) ← 76
	if f := final(); f != 76 {
		t.Fatalf("قبل الاعتراض: %v", f)
	}
	object("tasks", 400, "TestRule_0_6_NotBeforeMonthEnd")

	// ── أول الشهر: ينفتح للاعتراض والموظف يتبلّغ ──
	now = bg(cur, 1, 9)
	if op, lk, err := svc.MonthSweep(ctx); err != nil || !op || lk {
		t.Fatalf("TestRule_0_6_OpensForObjections: %v %v %v", op, lk, err)
	}
	if n := len(e.Must(techTok, 200, "GET", "/api/v1/me/notifications", nil)["list"].([]any)); n != 1 {
		t.Errorf("الموظف يتبلّغ برقمه: %d", n)
	}
	ob := object("tasks", 201, "اعتراض")
	object("tasks", 400, "مرة لكل بند")
	object("nope", 400, "بند مو معروف")
	o2 := object("rating_leader", 201, "اعتراض ثاني")
	e.Expect(techTok, 404, "POST", "/api/v1/evaluation/confirm/objections/"+ob, map[string]any{"accept": true}, "الموظف ما يحسم")
	if q := e.Must(mgrTok, 200, "GET", "/api/v1/evaluation/confirm", nil)["objections"].([]any); len(q) != 2 {
		t.Errorf("الاعتراضات بصندوق المدير: %d", len(q))
	}
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/objections/"+o2, map[string]any{"accept": false}, "الرفض بسبب")
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/objections/"+o2, map[string]any{"accept": false, "note": "التقييم صحيح"})
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/objections/"+ob, map[string]any{"accept": true})
	if f := final(); f != 100 {
		t.Errorf("TestRule_ت24_AcceptedItemOut (المهام طلعت ← تقييم الليدر بس): %v", f)
	}

	// ── المهلة ثلاث أيام، والقفل بس إذا انحسم كلشي ──
	if _, lk, _ := svc.MonthSweep(ctx); lk {
		t.Error("قبل المهلة ما ينقفل")
	}
	pend := object("colleagues", 201, "اعتراض باليوم الثالث")
	now = bg(cur, 4, 0).Add(time.Minute)
	object("monitor", 400, "TestRule_0_6_ObjectionWindow3Days")
	if _, lk, _ := svc.MonthSweep(ctx); lk {
		t.Error("TestRule_ت25_WaitsForPending")
	}
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/objections/"+pend, map[string]any{"accept": false, "note": "ماكو مشاكل أصلاً"})
	if _, lk, err := svc.MonthSweep(ctx); err != nil || !lk {
		t.Fatalf("TestRule_0_6_Locks: %v %v", lk, err)
	}

	// ── المقفول ما يتغير ──
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var b2 string // تقييم ليدر جديد (1 نجمة مأكدة) بالشهر المقفول — لو ينحسب من جديد ينزل الرقم
	tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'done', $1, 'morning', 600, 60, $2) RETURNING id`, m.AddDate(0, 0, 24), bg(m, 25, 12)).Scan(&b2)
	if _, err := tx.Exec(`INSERT INTO eval_ratings (subject_id, rater_id, source, booking_id, stars, reason, status, decided_by, decided_at, created_at) VALUES ($1, $2, 'crew', $3, 1, 'سيء', 'confirmed', $4, now(), $5)`, tech, lead, b2, mgr, bg(m, 25, 12)); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	if f := final(); f != 100 {
		t.Errorf("TestRule_0_6_LockedSnapshot (بيانات جديدة ما تغيّر المقفول): %v", f)
	}
	if my := e.Must(techTok, 200, "GET", "/api/v1/me/evaluation/score?month="+M, nil); my["final"].(float64) != 100 {
		t.Errorf("الموظف يشوف المقفول: %v", my["final"])
	}
	if _, err := e.DB.Exec(`UPDATE eval_snapshots SET final = 1`); err == nil {
		t.Error("المخزون ما يتعدل")
	}
	if _, err := e.DB.Exec(`UPDATE eval_months SET status = 'objections'`); err == nil {
		t.Error("المقفول ما ينفتح")
	}
	if mi := e.Must(techTok, 200, "GET", "/api/v1/me/evaluation/month?month="+M, nil); mi["status"] != "locked" {
		t.Errorf("حالة الشهر: %v", mi)
	}

	// مراجعة 12-04: شهر أقدم بقى مفتوح (اعتراض معلّق لحد ما فات الشهر اللي بعده) ينقفل بعدين — مو يبقى للأبد
	old := m.AddDate(0, -1, 0)
	if _, err := e.DB.Exec(`INSERT INTO eval_months (month, deadline) VALUES ($1, $3), ($2, $3)`, old, old.AddDate(0, -1, 0), bg(m, 4, 0)); err != nil {
		t.Fatal(err)
	}
	if _, lk, err := svc.MonthSweep(ctx); err != nil || !lk {
		t.Errorf("TestRule_ت25_OlderMonthLocks: %v %v", lk, err)
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM eval_months WHERE month < $1 AND status = 'locked'`, m).Scan(&n)
	if n != 2 {
		t.Errorf("TestRule_ت25_OlderMonthLocks (الشهرين الأقدم سوة): %d", n)
	}
}
