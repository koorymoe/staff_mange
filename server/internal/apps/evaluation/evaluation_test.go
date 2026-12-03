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

func TestEvaluationInputs(t *testing.T) {
	var svc *evaluation.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = evaluation.New(e.DB, e.Eng)
		notifications.Mount(rt, notifications.NewService(e.DB))
		evaluation.Mount(rt, svc)
	})
	O, ctx, me := e.Owner, context.Background(), e.OwnerActor().ID
	u := e.Unit("ops", "sales")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	mgrPos, techPos, salesPos := pos(u["ops"], "unit_manager", "ops_head", 60), pos(u["ops"], "technician", "tech", 10), pos(u["sales"], "employee", "seller", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "evalmgr", "nameAr": "مسؤول", "actions": []string{"evaluation.team", "evaluation.confirm"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgrPos, "roleId": role, "scope": "unit"})
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	mgr, mgrTok := e.Staff("mgr", "مسؤول العمليات")
	lead, leadTok := e.Staff("lead", "ليدر")
	tech, techTok := e.Staff("tech", "فني")
	coord, coordTok := e.Staff("coord", "منسق")
	seller, sellerTok := e.Staff("seller", "بياع")
	mon, monTok := e.Staff("mon", "مراقب")
	assign(mgr, mgrPos)
	assign(lead, techPos)
	assign(tech, techPos)
	assign(coord, techPos)
	assign(seller, salesPos)
	mr := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "mon", "nameAr": "مراقب", "actions": []string{"evaluation.monitor"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": mon, "roleId": mr, "scope": "global", "startDate": apptest.Day(0), "reason": "مراقب"})

	// ── حجوزات منجزة بكادر ومنسّق ──
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var cust, kind, svcID string
	if err := tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'eval_test', 'تجربة') RETURNING id`).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`INSERT INTO services (code, name_ar, category) VALUES ('cam_install', 'نصب كاميرات', 'cctv') RETURNING id`).Scan(&svcID); err != nil {
		t.Fatal(err)
	}
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	booking := func(done time.Time, crew map[string]string, minutes int) string {
		var b string
		if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES ($1, $2, 'done', current_date, 'morning', 600, 60, $3) RETURNING id`, cust, kind, done).Scan(&b); err != nil {
			t.Fatal(err)
		}
		for who, r := range crew {
			must(tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, $3, $4)`, b, who, r, me))
		}
		must(tx.Exec(`INSERT INTO booking_events (booking_id, kind, to_status, data, by_id) VALUES ($1, 'status', 'confirmed', '{"crew":[]}', $2)`, b, coord))
		if minutes > 0 {
			must(tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total) VALUES ($1, $2, 'cam', 'كاميرا', 1, gen_random_uuid(), 1000)`, b, svcID))
			st := done.Add(-time.Duration(minutes) * time.Minute)
			must(tx.Exec(`INSERT INTO booking_stages (booking_id, round, stage, at, crew, by_id) VALUES ($1, 1, 'started', $2, '{}', $4), ($1, 1, 'finished', $3, '{}', $4)`, b, st, done, lead))
		}
		return b
	}
	now := time.Now()
	b1 := booking(now.Add(-2*time.Hour), map[string]string{lead: "leader", tech: "helper"}, 60)
	old := booking(now.AddDate(0, 0, -20), map[string]string{lead: "leader", tech: "helper"}, 0)
	for _, m := range []int{50, 70, 80, 90} { // ٥ حجوزات بخدمة وحدة: 50 60 70 80 90 ← الوسيط 70
		booking(now.AddDate(0, 0, -3), map[string]string{lead: "leader"}, m)
	}
	var open string
	tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes) VALUES ($1, $2, 'confirmed', current_date, 'morning', 600, 60) RETURNING id`, cust, kind).Scan(&open)
	tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $4), ($1, $3, 'helper', $4)`, open, lead, tech, me)
	tx.Commit()

	// ── ٥.١ النجوم بعد الحجز ──
	tr := e.Must(leadTok, 200, "GET", "/api/v1/me/evaluation", nil)["toRate"].([]any)
	if len(tr) != 1 || tr[0].(map[string]any)["targets"].([]any)[0].(map[string]any)["accountId"] != tech {
		t.Fatalf("TestRule_5_1_ToRate (الليدر يقيّم فنيه بالحجز المنجز بس، خلال 14 يوم): %v", tr)
	}
	rate := func(tok, b, subject string, stars int, reason string, want int, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/me/evaluation/bookings/"+b+"/rate", map[string]any{"subjectId": subject, "stars": stars, "reason": reason}, why)
	}
	rate(techTok, b1, lead, 5, "", 404, "TestRule_5_1_OnlyLeaderRatesCrew (الفني ما يقيّم ليدره)")
	rate(leadTok, open, tech, 5, "", 400, "TestRule_5_1_AfterDone")
	rate(leadTok, old, tech, 5, "", 400, "TestRule_5_1_Window14Days")
	rate(leadTok, b1, tech, 2, "", 400, "TestRule_5_1_NegativeNeedsReason")
	rate(leadTok, b1, tech, 2, "ما جاب العدة كاملة", 201, "تقييم سيء")
	rate(leadTok, b1, tech, 4, "", 404, "مرة وحدة (المتقيّم يطلع من القائمة)")
	rate(coordTok, b1, tech, 5, "", 404, "المنسّق يقيّم الليدر بس")
	rate(coordTok, b1, lead, 5, "", 201, "TestRule_5_1_CoordinatorRatesLeader")
	rate(sellerTok, b1, lead, 5, "", 404, "غريب عن الحجز")

	// ── ٠.٥ السلبي ينتظر التأكيد ──
	var st string
	e.DB.QueryRow(`SELECT status FROM eval_ratings WHERE subject_id = $1 AND booking_id = $2`, tech, b1).Scan(&st)
	if st != "pending" {
		t.Errorf("TestRule_0_5_NegativePending: %s", st)
	}
	q := e.Must(mgrTok, 200, "GET", "/api/v1/evaluation/confirm", nil)
	rs := q["ratings"].([]any)
	if len(rs) != 1 {
		t.Fatalf("صندوق التأكيد: %v", q)
	}
	rid := rs[0].(map[string]any)["id"].(string)
	e.Expect(sellerTok, 404, "GET", "/api/v1/evaluation/confirm", nil, "بلا صلاحية")
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/ratings/"+rid, map[string]any{"confirm": false}, "TestRule_0_5_DismissNeedsNote")
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/ratings/"+rid, map[string]any{"confirm": false, "note": "العدة أخذها زميله"})
	if _, err := e.DB.Exec(`UPDATE eval_ratings SET status = 'confirmed' WHERE id = $1`, rid); err == nil {
		t.Error("TestRule_0_5_DecidedOnce")
	}
	if n := svcSweep(t, svc, ctx); n != 0 {
		t.Errorf("ماكو شي ينتظر ← بلا تذكير: %d", n)
	}

	// ── ٥.٢ التقييم الدوري ──
	teamRate := func(tok, subject string, stars int, reason string, want int, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/evaluation/team/ratings", map[string]any{"subjectId": subject, "stars": stars, "reason": reason}, why)
	}
	teamRate(mgrTok, tech, 4, "", 201, "المسؤول يقيّم موظف وحدته")
	teamRate(mgrTok, seller, 4, "", 404, "TestRule_5_2_ScopeOnly (موظف وحدة ثانية)")
	teamRate(mgrTok, mgr, 5, "", 400, "TestRule_5_2_NotSelf")
	e.Expect(monTok, 404, "POST", "/api/v1/evaluation/monitor/ratings", map[string]any{"subjectId": me, "stars": 5}, "TestRule_0_OwnerNeverEvaluated")
	teamRate(O, lead, 1, "تأخر على الزبون", 201, "المالك")
	e.DB.QueryRow(`SELECT source FROM eval_ratings WHERE subject_id = $1 AND rater_id = $2`, lead, me).Scan(&st)
	if st != "owner" {
		t.Errorf("مصدر تقييم المالك: %s", st)
	}
	e.Expect(monTok, 201, "POST", "/api/v1/evaluation/monitor/ratings", map[string]any{"subjectId": seller, "stars": 3}, "TestRule_5_2_MonitorAnyone")
	e.Expect(mgrTok, 404, "POST", "/api/v1/evaluation/monitor/ratings", map[string]any{"subjectId": seller, "stars": 3}, "المسؤول مو مراقب")
	if n := svcSweep(t, svc, ctx); n != 1 {
		t.Errorf("TestRule_5_8_DailyReminder (تقييم المالك السيء لليدر ينتظر المسؤول): %d", n)
	}
	if n := svcSweep(t, svc, ctx); n != 0 {
		t.Errorf("مرة باليوم: %d", n)
	}
	var ownerRating string
	e.DB.QueryRow(`SELECT id FROM eval_ratings WHERE subject_id = $1 AND rater_id = $2`, lead, me).Scan(&ownerRating)
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/ratings/"+ownerRating, map[string]any{"confirm": true}) // التأكيد بلا ملاحظة
	teamRate(mgrTok, tech, 2, "ما رد على التلفون", 201, "تقييم المسؤول السيء")
	var mine string
	e.DB.QueryRow(`SELECT id FROM eval_ratings WHERE subject_id = $1 AND rater_id = $2 AND status = 'pending'`, tech, mgr).Scan(&mine)
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/ratings/"+mine, map[string]any{"confirm": true}, "TestRule_0_5_NotOwnRating (اللي قيّم ما يأكد)")

	// ── ٥.٣ المهام ──
	task := func(assignee, due string, want int, why string) string {
		t.Helper()
		code, out := e.Call(mgrTok, "POST", "/api/v1/evaluation/team/tasks", map[string]any{"assigneeId": assignee, "title": "جرد المخزن", "dueOn": due})
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	task(mgr, apptest.Day(1), 400, "TestRule_5_3_NotSelf")
	task(seller, apptest.Day(1), 404, "برّا النطاق")
	task(tech, apptest.Day(-1), 400, "موعد فات")
	t1 := task(tech, apptest.Day(0), 201, "مهمة")
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/team/tasks/"+t1+"/confirm", nil, "التأكيد بعد «خلصت»")
	e.Expect(leadTok, 404, "POST", "/api/v1/me/evaluation/tasks/"+t1+"/claim", map[string]any{}, "مو مهمته")
	e.Must(techTok, 200, "POST", "/api/v1/me/evaluation/tasks/"+t1+"/claim", map[string]any{"note": "خلصت"})
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/team/tasks/"+t1+"/confirm", nil)
	my := e.Must(techTok, 200, "GET", "/api/v1/me/evaluation", nil)["tasks"].([]any)
	if my[0].(map[string]any)["score"].(float64) != 1 {
		t.Errorf("TestRule_5_3_OnTime: %v", my[0])
	}
	if _, err := e.DB.Exec(`UPDATE eval_tasks SET status = 'open' WHERE id = $1`, t1); err == nil {
		t.Error("TestRule_5_3_DoneImmutable")
	}
	due := clock.Day(now)
	for _, c := range []struct {
		late  int
		score float64
	}{{0, 1}, {1, 0.5}, {2, 0}} {
		if v := evaluation.TaskScore(due, due.AddDate(0, 0, c.late).Add(10*time.Hour)); v != c.score {
			t.Errorf("TestRule_5_3_TaskScore: تأخير %d = %v (المتوقع %v)", c.late, v, c.score)
		}
	}
	own := e.Must(O, 201, "POST", "/api/v1/evaluation/team/tasks", map[string]any{"assigneeId": mgr, "title": "تقرير الوحدة", "dueOn": apptest.Day(0)})["id"].(string)
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/team/tasks/"+own+"/cancel", map[string]any{"reason": "ما لحگت"}, "TestRule_5_3_NoSelfCancel (مهمته ما يلغيها)")
	t2 := task(tech, apptest.Day(3), 201, "مهمة ثانية")
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/team/tasks/"+t2+"/cancel", map[string]any{}, "الإلغاء بسبب")
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/team/tasks/"+t2+"/cancel", map[string]any{"reason": "انلغى الجرد"})

	// ── ٥.٤ مشاكل الزملاء ──
	e.Expect(techTok, 400, "POST", "/api/v1/me/evaluation/problems", map[string]any{"partyA": tech, "partyB": tech, "description": "مشكلة ويا نفسي"}, "بين اثنين")
	pid := e.Must(techTok, 201, "POST", "/api/v1/me/evaluation/problems", map[string]any{"partyA": tech, "partyB": lead, "description": "ما خلّاني أشتغل بالموقع"})["id"].(string)
	probs := e.Must(mgrTok, 200, "GET", "/api/v1/evaluation/confirm", nil)["problems"].([]any)
	if len(probs) != 1 {
		t.Fatalf("المشكلة بالصندوق: %v", probs)
	}
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/problems/"+pid, map[string]any{"atFault": seller, "note": "حكم"}, "TestRule_0_12_FaultIsAParty")
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/problems/"+pid, map[string]any{"atFault": lead, "note": "الليدر منعه بلا سبب"})
	var fault string
	e.DB.QueryRow(`SELECT at_fault FROM eval_problems WHERE id = $1`, pid).Scan(&fault)
	if fault != lead {
		t.Errorf("TestRule_0_12_OnlyAtFault: %s", fault)
	}
	p3 := e.Must(techTok, 201, "POST", "/api/v1/me/evaluation/problems", map[string]any{"partyA": tech, "partyB": seller, "description": "خلاف ويا البياع على الموعد"})["id"].(string)
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/problems/"+p3, map[string]any{"atFault": seller, "note": "البياع غلطان"}, "TestRule_0_12_JudgeOnlyInScope (البياع برّا وحدته)")
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/problems/"+p3, map[string]any{"atFault": "", "note": "ماحد غلطان"}, "«ماحد» يحتاج الطرفين بنطاقه")
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/confirm/problems/"+p3, map[string]any{"atFault": tech, "note": "الفني غلطان"})
	p2 := e.Must(techTok, 201, "POST", "/api/v1/me/evaluation/problems", map[string]any{"partyA": mgr, "partyB": lead, "description": "خلاف على توزيع الشغل"})["id"].(string)
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/confirm/problems/"+p2, map[string]any{"atFault": lead, "note": "حكم"}, "TestRule_0_12_PartyCannotJudge")

	// ── ٥.٥ التقرير اليومي ──
	rep := e.Must(techTok, 201, "POST", "/api/v1/me/evaluation/report", map[string]any{"body": "ركبت ثلاث كاميرات وفحصت الشبكة"})["id"].(string)
	e.Expect(techTok, 400, "POST", "/api/v1/me/evaluation/report", map[string]any{"body": "تقرير ثاني لنفس اليوم"}, "تقرير واحد باليوم")
	if n := len(e.Must(mgrTok, 200, "GET", "/api/v1/evaluation/team/reports", nil)["list"].([]any)); n != 1 {
		t.Errorf("تقارير الوحدة: %d", n)
	}
	e.Must(mgrTok, 201, "POST", "/api/v1/evaluation/team/reports/"+rep+"/rate", map[string]any{"stars": 5})
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/team/reports/"+rep+"/rate", map[string]any{"stars": 4}, "التقرير يتقيّم مرة")

	// ── عذر التأخير ──
	e.Expect(techTok, 400, "POST", "/api/v1/me/evaluation/excuses", map[string]any{"day": apptest.Day(-10), "reason": "زحمة"}, "خلال 7 أيام")
	ex := e.Must(techTok, 201, "POST", "/api/v1/me/evaluation/excuses", map[string]any{"day": apptest.Day(-1), "reason": "تصليح السيارة"})["id"].(string)
	e.Expect(mgrTok, 400, "POST", "/api/v1/evaluation/team/excuses/"+ex+"/decide", map[string]any{"accept": false}, "الرفض بسبب")
	e.Must(mgrTok, 200, "POST", "/api/v1/evaluation/team/excuses/"+ex+"/decide", map[string]any{"accept": true})
	e.Expect(mgrTok, 404, "POST", "/api/v1/evaluation/team/excuses/"+ex+"/decide", map[string]any{"accept": true}, "انحسم")

	// ── ٥.٧ الشغل الإضافي لحد +5 ──
	extra := func(points, want int, why string) {
		t.Helper()
		e.Expect(mgrTok, want, "POST", "/api/v1/evaluation/team/extra", map[string]any{"accountId": tech, "points": points, "reason": "ساعد بالجرد"}, why)
	}
	extra(6, 400, "من 1 لـ5")
	extra(3, 201, "+3")
	extra(3, 400, "TestRule_0_11_ExtraMax5 (3+3)")
	extra(2, 201, "+2 = 5")

	// ── ٥.٦ الوقت القياسي ──
	e.Expect(mgrTok, 404, "GET", "/api/v1/evaluation/standard-times", nil, "للمالك")
	std := func() map[string]any {
		for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/standard-times", nil)["list"].([]any) {
			if x.(map[string]any)["serviceId"] == svcID {
				return x.(map[string]any)
			}
		}
		t.Fatal("الخدمة")
		return nil
	}
	if x := std(); x["learned"] == nil || x["learned"].(float64) != 70 || x["samples"].(float64) != 5 || x["effective"].(float64) != 70 {
		t.Errorf("TestRule_5_6_LearnedMedian: %v", x)
	}
	e.Must(O, 200, "PUT", "/api/v1/evaluation/standard-times/"+svcID, map[string]any{"minutes": 45, "reason": "الخدمة أبسط"})
	if x := std(); x["effective"].(float64) != 45 {
		t.Errorf("TestRule_5_6_OverrideWins: %v", x)
	}
	e.Must(O, 200, "PUT", "/api/v1/evaluation/standard-times/"+svcID, map[string]any{"minutes": nil, "reason": "رجّعه"})
	if x := std(); x["effective"].(float64) != 70 {
		t.Errorf("TestRule_5_6_BackToLearned: %v", x)
	}

	// الموظف يشوف النجوم اللي جاته بلا اسم المقيّم
	for _, r := range e.Must(techTok, 200, "GET", "/api/v1/me/evaluation", nil)["received"].([]any) {
		if r.(map[string]any)["rater"] != "" {
			t.Errorf("بلا اسم المقيّم: %v", r)
		}
	}
	for _, q := range []string{`DELETE FROM eval_ratings`, `DELETE FROM eval_reports`, `UPDATE eval_reports SET body = 'x'`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("الحماية: %s", q)
		}
	}
	_, _ = coord, sellerTok
}

func svcSweep(t *testing.T, s *evaluation.Service, ctx context.Context) int {
	t.Helper()
	n, err := s.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
