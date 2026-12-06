package projects_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/projects"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/stock"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestProjectsPhaseB(t *testing.T) {
	var ps *projects.Service
	var bk *bookings.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		fs := files.New(e.DB, t.TempDir())
		bk = bookings.New(e.DB, wf, fs)
		ps = projects.New(e.DB, wf, e.Eng, fs)
		ps.Bookings = bk
		projects.Mount(rt, ps)
		stock.Mount(rt, stock.New(e.DB, fs))
		purchasing.Mount(rt, purchasing.New(e.DB, wf))
	})
	O, ctx := e.Owner, context.Background()

	u := e.Unit("eng", "eng_projects", "ops_staff", "admin_monitoring", "field")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	engPos, headPos, memPos := pos(u["eng"], "unit_manager", "eng_head", 70), pos(u["eng_projects"], "unit_manager", "prj_head", 60), pos(u["eng_projects"], "employee", "prj_member", 10)
	crewPos, monPos, techPos := pos(u["ops_staff"], "employee", "staffer", 10), pos(u["admin_monitoring"], "employee", "monitor", 10), pos(u["field"], "technician", "tech", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{headPos: role("all", "projects.own", "projects.all"), memPos: role("own", "projects.own"),
		crewPos: role("crew", "projects.crew"), monPos: role("mon", "projects.monitor")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	engHead, _ := e.Staff("eng", "مدير الهندسية")
	head, _ := e.Staff("head", "رئيس المشاريع")
	ali, aliTok := e.Staff("ali", "علي مشاريع")
	sara, saraTok := e.Staff("sara", "سارة مشاريع")
	_, crewTok := e.Staff("crew", "إدارة الكوادر")
	mon, monTok := e.Staff("mon", "مراقب")
	t1, _ := e.Staff("tech1", "فني ١")
	t2, _ := e.Staff("tech2", "فني ٢")
	zaid, zaidTok := e.Staff("zaid", "زيد")
	for acc, p := range map[string]string{engHead: engPos, head: headPos, ali: memPos, sara: memPos, mon: monPos, t1: techPos, t2: techPos} {
		assign(acc, p)
	}
	var crewID string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE username = 'crew'`).Scan(&crewID)
	assign(crewID, crewPos)

	var cust, kind string
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	tx.Commit()
	newProject := func(tok, name string) (string, string) {
		r := e.Must(tok, 201, "POST", "/api/v1/projects", map[string]any{"nameAr": name, "customerId": cust})
		return r["id"].(string), r["code"].(string)
	}
	p1, code1 := newProject(aliTok, "كاميرات معمل")
	p2, _ := newProject(aliTok, "طاقة شمسية")
	p3, _ := newProject(saraTok, "مخزن")

	// ── ٥.١ زيارات الكادر بفحص التعارض ──
	tomorrow := apptest.Day(1)
	visit := func(tok, p, start string, dur int, want int, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/projects/"+p+"/visits", map[string]any{"date": tomorrow, "start": start, "durationMinutes": dur, "suggested": []string{t1}, "notes": "تركيب"})
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	visit(saraTok, p1, "10:00", 60, 404, "مشروع غيرك")
	visit(aliTok, p1, "10:00", 5, 400, "مدة قصيرة")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/visits", map[string]any{"date": apptest.Day(-1), "start": "10:00", "durationMinutes": 60}, "بالماضي")
	v1 := visit(aliTok, p1, "10:00", 60, 201, "زيارة ١")
	v2 := visit(aliTok, p2, "10:30", 60, 201, "زيارة ٢ تتداخل")
	e.Expect(aliTok, 404, "GET", "/api/v1/projects/visits", nil, "الطلبات لإدارة الكوادر")
	if l := e.Must(crewTok, 200, "GET", "/api/v1/projects/visits", nil)["list"].([]any); len(l) != 2 || l[0].(map[string]any)["suggested"].([]any)[0] != "فني ١" {
		t.Fatalf("الطلبات المعلّقة ويا المقترحين: %v", l)
	}
	decide := func(v string, want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(crewTok, want, "POST", "/api/v1/projects/visits/"+v+"/decide", body, why)
	}
	decide(v1, 400, map[string]any{"approve": true}, "بلا فني")
	decide(v1, 200, map[string]any{"approve": true, "crew": []string{t1}}, "موافقة")
	code, out := e.Call(crewTok, "POST", "/api/v1/projects/visits/"+v2+"/decide", map[string]any{"approve": true, "crew": []string{t1}})
	if code != 400 || !strings.Contains(out["error"].(string), "زيارة مشروع "+code1) {
		t.Errorf("TestRule_5_1_VisitVsVisit: %d %v", code, out)
	}
	// الحجوزات تشوف الزيارة (نفس المحرك بالاتجاهين)
	opts, err := bk.CrewOptions(ctx, tomorrow, "10:15", 30, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range opts {
		if o.ID == t1 && (o.Busy == nil || !strings.Contains(*o.Busy, code1)) {
			t.Errorf("TestRule_5_1_BookingSeesVisit (خيارات الكادر): %v", o.Busy)
		}
	}
	day, _ := clock.ParseDay(tomorrow)
	btx, _ := e.DB.BeginTx(ctx, nil)
	err = bookings.CheckFree(ctx, btx, []string{t1}, bookings.Slot{Day: day, Start: 10*60 + 15, Dur: 30}, "")
	btx.Rollback()
	if err == nil || !strings.Contains(err.Error(), "زيارة مشروع") {
		t.Errorf("TestRule_5_1_BookingSeesVisit (فحص الحجز): %v", err)
	}
	// والزيارة تشوف الحجز
	var bkID, bkCode string
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes) VALUES ($1, $2, 'confirmed', $3, 'evening', 840, 60) RETURNING id, code`, cust, kind, tomorrow).Scan(&bkID, &bkCode); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, bkID, t2, e.OwnerActor().ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	v3 := visit(aliTok, p3, "14:30", 60, 404, "مشروع سارة")
	_ = v3
	v3 = visit(saraTok, p3, "14:30", 60, 201, "زيارة ٣")
	code, out = e.Call(crewTok, "POST", "/api/v1/projects/visits/"+v3+"/decide", map[string]any{"approve": true, "crew": []string{t2}})
	if code != 400 || !strings.Contains(out["error"].(string), bkCode) {
		t.Errorf("TestRule_5_1_VisitSeesBooking: %d %v", code, out)
	}
	decide(v3, 400, map[string]any{"approve": false}, "الرفض بسبب")
	decide(v3, 200, map[string]any{"approve": false, "reason": "ماكو فنيين فاضيين"}, "رفض")
	decide(v3, 400, map[string]any{"approve": true, "crew": []string{t1}}, "المحسوم ما ينعاد")
	// الإلغاء يفك الوقت
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/visits/"+v2+"/done", map[string]any{}, "تمت التلبية للموافق عليها بس")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/visits/"+v1+"/cancel", map[string]any{}, "الإلغاء بسبب")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/visits/"+v1+"/cancel", map[string]any{"reason": "الزبون أجّل"})
	decide(v2, 200, map[string]any{"approve": true, "crew": []string{t1}}, "TestRule_5_1_CancelFrees")
	// C47: «تمت التلبية» قبل موعد الزيارة ينرفض — والوقت يبقى محجوز
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/visits/"+v2+"/done", map[string]any{}, "TestFix_C47_DoneNotBeforeStart")
	btx, _ = e.DB.BeginTx(ctx, nil)
	err = bookings.CheckFree(ctx, btx, []string{t1}, bookings.Slot{Day: day, Start: 10*60 + 45, Dur: 30}, "")
	btx.Rollback()
	if err == nil {
		t.Error("TestFix_C47_DoneNotBeforeStart: الفني صار فاضي بوقت زيارة ما صارت")
	}
	ps.Now = func() time.Time { return time.Now().AddDate(0, 0, 2) } // بعد الموعد
	e.Must(aliTok, 200, "POST", "/api/v1/projects/visits/"+v2+"/done", map[string]any{})
	ps.Now = time.Now
	var crewNote int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'عندك زيارة مشروع%'`, t1).Scan(&crewNote)
	if crewNote != 2 {
		t.Errorf("الفني يتبلّغ بالزيارة: %d", crewNote)
	}
	if vs := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p2, nil)["visits"].([]any); len(vs) != 1 || vs[0].(map[string]any)["statusAr"] != "تمت التلبية" {
		t.Errorf("الزيارات بالمشروع: %v", vs)
	}

	// ── ٥.٢ المواد: من المخزن للمشروع برقمه، والناقص طلب مواد بدورة المشتريات، والكلفة مقابل العقد ──
	var prod, loc, sup string
	e.DB.QueryRow(`INSERT INTO stock_products (code, name_ar) VALUES ('CAM1', 'كاميرا') RETURNING id`).Scan(&prod)
	e.DB.QueryRow(`SELECT id FROM stock_locations WHERE code = 'main'`).Scan(&loc)
	e.DB.QueryRow(`INSERT INTO suppliers (kind, name_ar, status, created_by) VALUES ('company', 'مورد', 'active', $1) RETURNING id`, e.OwnerActor().ID).Scan(&sup)
	e.Must(O, 201, "POST", "/api/v1/stock/moves", map[string]any{"kind": "receive", "productId": prod, "locationId": loc, "qty": 10, "unitCost": 1000})
	e.Expect(O, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": prod, "locationId": loc, "qty": 1, "target": "project", "ref": "مشروع المعمل"}, "TestRule_5_2_ProjectByNumber (نص بلا رقم)")
	e.Expect(O, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": prod, "locationId": loc, "qty": 1, "target": "project", "projectCode": "PRJ-1999-0001"}, "مشروع مو موجود")
	e.Must(O, 201, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": prod, "locationId": loc, "qty": 3, "target": "project", "projectCode": strings.ToLower(code1)})
	pbody := map[string]any{"kind": "project", "projectCode": code1, "lines": []any{map[string]any{"description": "كيبل", "qty": 1}}}
	e.Expect(zaidTok, 400, "POST", "/api/v1/me/purchasing", pbody, "TestRule_2_2_ProjectRequestNeedsAccess (مراجعة 12-04)")
	if _, err := e.DB.Exec(`INSERT INTO project_viewers (project_id, account_id, by_id) SELECT id, $2, $3 FROM projects WHERE code = $1`, code1, zaid, e.OwnerActor().ID); err != nil {
		t.Fatal(err)
	}
	r := e.Must(zaidTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "project", "projectCode": code1,
		"lines": []any{map[string]any{"productId": prod, "qty": 2}, map[string]any{"description": "كيبل شبكة", "qty": 1}}})
	e.Expect(zaidTok, 400, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "project", "projectCode": "PRJ-1999-0001", "lines": []any{map[string]any{"description": "كيبل", "qty": 1}}}, "طلب لمشروع مو موجود")
	mr := r["id"].(string)
	d := e.Must(O, 200, "GET", "/api/v1/purchasing/requests/"+mr, nil)
	if d["project"] != code1 {
		t.Errorf("TestRule_5_2_RequestLinkedToProject: %v", d["project"])
	}
	items := d["items"].([]any)
	l1, l2 := items[0].(map[string]any)["id"].(string), items[1].(map[string]any)["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/purchasing/requests/"+mr+"/price", map[string]any{"lines": []any{map[string]any{"lineId": l1, "supplierId": sup, "unitPrice": 1500}, map[string]any{"lineId": l2, "supplierId": sup, "unitPrice": 4000}}})
	rate := map[string]any{"price": 3, "quality": 3, "speed": 3, "commitment": 3, "dealing": 3}
	e.Must(O, 200, "POST", "/api/v1/purchasing/requests/"+mr+"/lines/"+l1+"/done", map[string]any{"qty": 2, "unitPrice": 1500, "locationId": loc, "rating": rate})
	if m := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1+"/materials", nil); len(m["openRequests"].([]any)) != 1 {
		t.Errorf("طلب المواد المفتوح يطلع بالمشروع: %v", m["openRequests"])
	}
	e.Must(O, 200, "POST", "/api/v1/purchasing/requests/"+mr+"/lines/"+l2+"/done", map[string]any{"qty": 1, "unitPrice": 4000})
	var onHand float64
	e.DB.QueryRow(`SELECT sum(qty) FROM stock_moves WHERE product_id = $1`, prod).Scan(&onHand)
	if onHand != 7 {
		t.Errorf("TestRule_5_2_PurchasedIssuedToProject (المخزن: 10 − 3 + 2 − 2): %v", onHand)
	}
	m := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1+"/materials", nil)
	// 3 × 1,000 (من المخزن) + 2 × 1,500 (اشتريناه وانصرف) + 1 × 4,000 (نص حر) = 10,000
	if m["cost"].(float64) != 10000 || len(m["lines"].([]any)) != 3 || m["margin"] != nil || len(m["openRequests"].([]any)) != 0 {
		t.Errorf("TestRule_5_2_MaterialCost: %v", m)
	}
	q := "QT-2026-9001"
	var qid string
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO quotations (code, customer_id, owner_id, status, decided_at) VALUES ($1, $2, $3, 'accepted', now()) RETURNING id`, q, cust, ali).Scan(&qid) // عرض علي (C46: عرض غيره ما ينربط)
	tx.Exec(`INSERT INTO quotation_versions (quotation_id, number, state, subtotal, total, priced_on, valid_until, issued_at, created_by) VALUES ($1, 1, 'issued', 50000, 50000, current_date, current_date + 15, now(), $2)`, qid, e.OwnerActor().ID)
	tx.Commit()
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/quotation", map[string]any{"quotationId": qid})
	if m := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1+"/materials", nil); m["margin"].(float64) != 40000 {
		t.Errorf("TestRule_5_2_CostVsContract: %v", m["margin"])
	}
	e.Expect(saraTok, 404, "GET", "/api/v1/me/projects/"+p1+"/materials", nil, "مواد مشروع غيرك")

	// ── ٦.١ الواكف: 14 يوم بلا حركة ← رئيس المشاريع وصاحبه، مرة لكل وقفة. بانتظار الزبون ما ينحسب ──
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p2+"/hold", map[string]any{"reason": "الزبون مسافر"})
	age := func(id string, days int) {
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		tx.Exec(`UPDATE projects SET last_move_at = now() - make_interval(days => $2) WHERE id = $1`, id, days)
		tx.Commit()
	}
	age(p1, 15)
	age(p2, 30)
	age(p3, 10)
	st, _, err := ps.StallSweep(ctx)
	if err != nil || st != 1 {
		t.Errorf("TestRule_6_1_Stalled (بس p1 — p2 بانتظار الزبون، p3 عشرة أيام): %d %v", st, err)
	}
	ps.StallSweep(ctx)
	stallNote := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE '%واكف%'`, acc).Scan(&n)
		return n
	}
	if stallNote(head) != 1 || stallNote(ali) != 1 {
		t.Errorf("TestRule_6_1_OncePerStall: رئيس %d صاحبه %d", stallNote(head), stallNote(ali))
	}
	e.Expect(aliTok, 404, "GET", "/api/v1/projects/followup", nil, "المتابعة للمراقبة")
	fl := e.Must(monTok, 200, "GET", "/api/v1/projects/followup?stalled=1", nil)["list"].([]any)
	if len(fl) != 1 || fl[0].(map[string]any)["id"] != p1 || fl[0].(map[string]any)["idleDays"].(float64) < 14 {
		t.Errorf("قائمة الواكف: %v", fl)
	}
	// حركة (تقرير) تصفّر العداد، ووقفة جديدة بعدها تنبّه من جديد
	e.Must(aliTok, 201, "POST", "/api/v1/me/projects/"+p1+"/reports", map[string]any{"kind": "note", "body": "اتصلت بالزبون"})
	if st, _, _ := ps.StallSweep(ctx); st != 0 {
		t.Errorf("TestRule_6_1_MoveResets: %d", st)
	}
	age(p1, 20)
	ps.StallSweep(ctx)
	if stallNote(head) != 2 {
		t.Errorf("TestRule_6_1_NewStallNewAlert: %d", stallNote(head))
	}

	// ── ٦.٢ المراقبة: مهلة وتصعيد ومتابع — بلا نقاط ──
	e.Expect(aliTok, 404, "POST", "/api/v1/projects/"+p1+"/deadline", map[string]any{"due": apptest.Day(2), "note": "حدّث المشروع"}, "المهلة للمراقبة")
	e.Expect(monTok, 400, "POST", "/api/v1/projects/"+p1+"/deadline", map[string]any{"due": apptest.Day(-1), "note": "حدّث المشروع"}, "مهلة بالماضي")
	e.Must(monTok, 200, "POST", "/api/v1/projects/"+p1+"/deadline", map[string]any{"due": apptest.Day(2), "note": "حدّث المرحلة"})
	e.Must(monTok, 200, "POST", "/api/v1/projects/"+p3+"/deadline", map[string]any{"due": apptest.Day(2), "note": "ارفع صور"})
	e.Expect(monTok, 400, "POST", "/api/v1/projects/"+p1+"/deadline", map[string]any{"due": apptest.Day(3), "note": "مرة ثانية"}, "مهلة وحدة مفتوحة")
	if g := e.Must(monTok, 200, "GET", "/api/v1/me/projects/"+p1, nil); g["manage"] != false || g["deadline"] == nil {
		t.Errorf("المراقبة تشوف (بلا إدارة) والمهلة بالمشروع: %v %v", g["manage"], g["deadline"])
	}
	e.Expect(monTok, 404, "POST", "/api/v1/me/projects/"+p1+"/reports", map[string]any{"kind": "note", "body": "المراقب يكتب"}, "TestRule_6_2_MonitorReadOnly (مراجعة 12-04)")
	e.Must(saraTok, 201, "POST", "/api/v1/me/projects/"+p3+"/reports", map[string]any{"kind": "note", "body": "رفعت الصور"}) // p3 تحرّك بعد المهلة
	ps.Now = func() time.Time { return time.Now().AddDate(0, 0, 3) }
	_, missed, err := ps.StallSweep(ctx)
	ps.Now = time.Now
	var p1dl, p3dl string
	e.DB.QueryRow(`SELECT status FROM project_deadlines WHERE project_id = $1`, p1).Scan(&p1dl)
	e.DB.QueryRow(`SELECT status FROM project_deadlines WHERE project_id = $1`, p3).Scan(&p3dl)
	if err != nil || missed != 1 || p1dl != "missed" || p3dl != "met" {
		t.Errorf("TestRule_6_2_Deadline: %d %s %s %v", missed, p1dl, p3dl, err)
	}
	var missedNote int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE title LIKE 'فاتت مهلة%' AND account_id IN ($1, $2)`, ali, mon).Scan(&missedNote)
	if missedNote != 2 {
		t.Errorf("TestRule_6_2_MissedNotifies (صاحبه واللي حطها): %d", missedNote)
	}
	e.Expect(monTok, 400, "POST", "/api/v1/projects/"+p1+"/escalate", map[string]any{}, "التصعيد بسبب")
	e.Must(monTok, 200, "POST", "/api/v1/projects/"+p1+"/escalate", map[string]any{"reason": "واكف وما يرد"})
	var escTo int
	e.DB.QueryRow(`SELECT count(DISTINCT account_id) FROM notifications WHERE title LIKE '📌 تصعيد%' AND account_id IN ($1, $2, (SELECT id FROM accounts WHERE is_owner LIMIT 1))`, engHead, ali).Scan(&escTo)
	if escTo != 3 {
		t.Errorf("TestRule_6_2_EscalateToEngHeadAndOwner: %d", escTo)
	}
	e.Must(monTok, 200, "POST", "/api/v1/projects/"+p1+"/watch", map[string]any{"on": true})
	if g := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil); g["watched"] != true {
		t.Error("👁️ المراقب متابع")
	}
	for _, q := range []string{`DELETE FROM project_visits`, `UPDATE project_escalations SET note = 'x'`, `UPDATE project_visits SET day = day + 1`, `DELETE FROM project_deadlines`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_6_2_Guards: %s", q)
		}
	}
}
