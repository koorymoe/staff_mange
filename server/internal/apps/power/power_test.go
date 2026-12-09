package power_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/power"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// TestPower قواعد docs/rules/POWER.md — كل قاعدة إلها سطر يطيّح الاختبار إذا انكسرت.
func TestPower(t *testing.T) {
	base := clock.Day(time.Now())
	now := time.Date(base.Year(), base.Month(), base.Day(), 8, 0, 0, 0, clock.Baghdad)
	var svc *power.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = power.New(e.DB, files.New(e.DB, t.TempDir()))
		svc.Now = func() time.Time { return now }
		power.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": clock.Format(base.AddDate(0, 0, -1)), "reason": "اختبار المولدات"})
	}
	supID, supTok := e.Staff("pwsup", "مشرف المولدات")
	t1ID, t1Tok := e.Staff("pwtech1", "فني أول")
	t2ID, _ := e.Staff("pwtech2", "فني ثاني")
	elID, _ := e.Staff("pwelec", "كهربائي")
	_, nobodyTok := e.Staff("pwnobody", "بلا صلاحية")
	grant(supID, role("pw_sup", "power.view", "power.manage", "power.dispatch", "power.supply"))
	field := role("pw_field", "power.field")
	for _, id := range []string{t1ID, t2ID, elID} {
		grant(id, field)
	}
	sup := core.Actor{Kind: core.Staff, ID: supID}
	t1 := core.Actor{Kind: core.Staff, ID: t1ID}
	t2 := core.Actor{Kind: core.Staff, ID: t2ID}
	el := core.Actor{Kind: core.Staff, ID: elID}

	// ── ١٠ الصلاحيات: بلاها = 404، والفني ما يدير ──
	e.Expect(nobodyTok, 404, "GET", "/api/v1/power/overview", nil, "TestRule_10_NoPermission404")
	e.Expect(t1Tok, 404, "POST", "/api/v1/power/sites", map[string]any{"name": "x", "kind": "other"}, "TestRule_10_FieldCantManage")
	e.Expect(t1Tok, 404, "GET", "/api/v1/power/reports", nil, "TestRule_10_FieldCantSeeAllReports")
	e.Expect(supTok, 200, "GET", "/api/v1/power/overview", nil, "TestRule_10_ViewOK")

	// ── ١ الأجهزة ──
	e.Expect(supTok, 400, "POST", "/api/v1/power/sites", map[string]any{"name": "موقع", "kind": "station", "contactPhone": "12345"}, "TestRule_1_PhoneFormat")
	e.Expect(supTok, 400, "POST", "/api/v1/power/sites", map[string]any{"name": "موقع", "kind": "station", "zzz": 1}, "TestRule_StrictJSON")
	site := e.Must(supTok, 201, "POST", "/api/v1/power/sites", map[string]any{"name": "محطة الاختبار", "kind": "neighborhood", "lat": 32.61, "lng": 44.03})["id"].(string)
	gen := e.Must(supTok, 201, "POST", "/api/v1/power/generators", map[string]any{"siteId": site, "name": "مولدة ١", "brand": "Perkins", "kva": 500, "fuel": "diesel", "phases": 3,
		"tankL": 2000, "ratedLph": 80, "oilIntervalH": 250, "runHours": 1000, "serial": "SER-1"})["id"].(string)
	e.Expect(supTok, 400, "POST", "/api/v1/power/generators", map[string]any{"siteId": site, "name": "مولدة مكررة", "kva": 100, "fuel": "diesel", "phases": 3, "serial": "SER-1"}, "TestRule_1_SerialOnce")
	if _, err := e.DB.Exec(`DELETE FROM power_generators WHERE id = $1`, gen); err == nil {
		t.Error("TestRule_1_NoDelete")
	}
	panel, err := svc.SavePanel(ctx, sup, "", power.PanelIn{SiteID: site, Name: "لوحة التوزيع", Kind: "smdb"})
	if err != nil {
		t.Fatal(err)
	}
	brk, err := svc.SaveBreaker(ctx, sup, "", power.BreakerIn{PanelID: panel, Label: "خط شارع ١", Kind: "mccb", RatingA: 250, Poles: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveBreaker(ctx, sup, "", power.BreakerIn{PanelID: panel, Label: "تفاضلي بلا حساسية", Kind: "rccb", RatingA: 40, Poles: 2}); err == nil {
		t.Error("TestRule_1_RCDNeedsTripMA")
	}
	for _, a := range []core.Actor{t1, t2} {
		if err := svc.SaveStaff(ctx, sup, power.StaffIn{AccountID: a.ID, Skills: []string{"generator"}, Level: 2, MaxOpen: 5, Available: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SaveStaff(ctx, sup, power.StaffIn{AccountID: el.ID, Skills: []string{"electric"}, Level: 3, MaxOpen: 5, Available: true}); err != nil {
		t.Fatal(err)
	}

	// ── ٤ القراءات: العداد ما يرجع، والخارج عن المدى ينبّه ──
	f := func(v float64) *float64 { return &v }
	ip := func(v int) *int { return &v }
	if _, _, err := svc.AddReading(ctx, t1, power.ActField, power.ReadingIn{GeneratorID: gen, RunHours: 1010, FuelPct: ip(70), Status: "running"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AddReading(ctx, t1, power.ActField, power.ReadingIn{GeneratorID: gen, RunHours: 1005}); err == nil {
		t.Error("TestRule_4_1_RunHoursMonotonic")
	}
	now = now.Add(time.Hour)
	_, flags, err := svc.AddReading(ctx, t1, power.ActField, power.ReadingIn{GeneratorID: gen, RunHours: 1011, CoolantC: ip(104), OilBar: f(1.1), LoadPct: ip(60)})
	if err != nil || len(flags) != 2 {
		t.Errorf("TestRule_4_2_ReadingFlags (حرارة + ضغط): %v %v", flags, err)
	}
	var alerts int
	e.DB.QueryRow(`SELECT count(*) FROM power_ai_log WHERE kind = 'alert' AND target_type = 'generator'`).Scan(&alerts)
	if alerts != 1 {
		t.Errorf("TestRule_4_2_AlertLogged: %d", alerts)
	}
	if _, err := e.DB.Exec(`UPDATE power_readings SET run_hours = 1 WHERE generator_id = $1`, gen); err == nil {
		t.Error("TestRule_4_3_ReadingsAppendOnly")
	}

	// ── ٥ الوقود: الاستهلاك أكثر من 1.3× المصنع = تنبيه ──
	h := func(v float64) *float64 { return &v }
	if _, a, err := svc.AddFuel(ctx, t1, power.ActField, power.FuelIn{GeneratorID: gen, Kind: "fuel", Liters: 800, Cost: 720000, RunHours: h(1011)}); err != nil || a != "" {
		t.Fatalf("أول تعبئة: %v %q", err, a)
	}
	if _, a, err := svc.AddFuel(ctx, t1, power.ActField, power.FuelIn{GeneratorID: gen, Kind: "fuel", Liters: 650, Cost: 585000, RunHours: h(1021)}); err != nil || a != "" {
		t.Errorf("TestRule_5_3_NormalConsumption (65 ل/س < 104): %v %q", err, a)
	}
	if _, a, err := svc.AddFuel(ctx, t1, power.ActField, power.FuelIn{GeneratorID: gen, Kind: "fuel", Liters: 1200, Cost: 1080000, RunHours: h(1031)}); err != nil || a == "" {
		t.Errorf("TestRule_5_3_Anomaly (120 ل/س > 1.3×80): %v %q", err, a)
	}
	if _, _, err := svc.AddFuel(ctx, t1, power.ActField, power.FuelIn{GeneratorID: gen, Kind: "oil_change", Liters: 40}); err == nil {
		t.Error("TestRule_5_2_OilChangeNeedsHours")
	}

	// ── ٨/٩ الخطة ← مهمة (مرة بالدورة) ← الذكاء يوزّع ويكتب ليش ──
	cls, _ := svc.Checklists(ctx, "")
	cl := map[string]power.Checklist{}
	for _, c := range cls {
		cl[c.Code] = c
	}
	if len(cl["gen_daily"].Items) == 0 || cl["gen_daily"].Items[0].Method == "" {
		t.Fatal("TestRule_3_SeedChecklistsWithMethod")
	}
	one := 1
	if _, err := svc.AddPlan(ctx, sup, power.PlanIn{Title: "فحص يومي", ChecklistID: cl["gen_daily"].ID, TargetType: "generator", TargetID: gen, EveryDays: &one, Priority: "normal"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddPlan(ctx, sup, power.PlanIn{Title: "خطة على قاطع بقائمة مولدة", ChecklistID: cl["gen_daily"].ID, TargetType: "breaker", TargetID: brk, EveryDays: &one}); err == nil {
		t.Error("TestRule_3_ChecklistTargetMatches")
	}
	r1, err := svc.Sweep(ctx)
	if err != nil || r1.Planned != 1 || r1.Assigned < 1 {
		t.Fatalf("TestRule_9_1_PlanToTaskAssigned: %+v %v", r1, err)
	}
	if r2, _ := svc.Sweep(ctx); r2.Planned != 0 {
		t.Errorf("TestRule_9_1_OncePerCycle: %+v", r2)
	}
	var task, who string
	var why []byte
	e.DB.QueryRow(`SELECT id, assigned_to, ai_reason FROM power_tasks WHERE plan_id IS NOT NULL`).Scan(&task, &who, &why)
	if who != t1ID && who != t2ID {
		t.Errorf("TestRule_9_2_SkillMatch (مو الكهربائي): %s", who)
	}
	if len(why) < 20 || !strings.Contains(string(why), "rule") {
		t.Errorf("TestRule_9_2_WhyRecorded: %s", why)
	}
	tech, other := t1, t2
	if who == t2ID {
		tech, other = t2, t1
	}

	// ٨.٤ الاعتذار يرجّعها للتوزيع لغيره
	if err := svc.Step(ctx, tech, task, "decline", nil, nil, ""); err == nil {
		t.Error("TestRule_8_4_DeclineNeedsReason")
	}
	if err := svc.Step(ctx, tech, task, "decline", nil, nil, "عندي مهمة بعيدة"); err != nil {
		t.Fatal(err)
	}
	e.DB.QueryRow(`SELECT assigned_to FROM power_tasks WHERE id = $1`, task).Scan(&who)
	if who != other.ID {
		t.Errorf("TestRule_8_4_RedispatchToOther: %s", who)
	}
	tech = other
	if err := svc.Step(ctx, el, task, "accept", nil, nil, ""); err == nil {
		t.Error("TestRule_8_NotYourTask")
	}

	// ── ٩.٣ التقرير: الكامل ياخذ ممتاز، والناقص ينكشف ──
	if err := svc.Step(ctx, tech, task, "accept", nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.Step(ctx, tech, task, "arrive", f(32.6101), f(44.0302), ""); err != nil {
		t.Fatal(err)
	}
	now = now.Add(3 * time.Minute) // 3 دقايق بس (المطلوب 10)
	yes, no := true, false
	ans := map[string]power.Answer{}
	for i, it := range cl["gen_daily"].Items {
		switch it.Type {
		case "check":
			if i < 3 {
				ans[it.Code] = power.Answer{OK: &yes}
			}
		case "number":
			v := 50.0
			if it.Code == "run_hours" {
				v = 1031
			} else if it.Code == "battery_v" {
				v = 12.6
			}
			ans[it.Code] = power.Answer{Value: &v}
		}
	}
	_, ev, err := svc.SubmitReport(ctx, tech, task, power.ReportIn{Answers: ans, RunHours: h(1031), Lat: f(32.64), Lng: f(44.03)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fl := strings.Join(ev.Flags, "|")
	for _, want := range []string{"بنود ناقصة", "صور ناقصة", "سريع بشكل غير طبيعي", "بعيد عن الموقع"} {
		if !strings.Contains(fl, want) {
			t.Errorf("TestRule_9_3_Evaluation يكشف «%s»: %v", want, ev.Flags)
		}
	}
	if ev.Score >= 70 {
		t.Errorf("TestRule_9_3_SloppyScoresLow: %d", ev.Score)
	}
	var rep string
	e.DB.QueryRow(`SELECT id FROM power_reports WHERE task_id = $1`, task).Scan(&rep)
	if err := svc.Review(ctx, sup, rep, power.ReviewIn{Decision: "returned"}); err == nil {
		t.Error("TestRule_9_5_ReturnNeedsReason")
	}
	if err := svc.Review(ctx, sup, rep, power.ReviewIn{Decision: "returned", Note: "كمّل البنود وصوّر"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec(`UPDATE power_reports SET ai_score = 100 WHERE id = $1`, rep); err == nil {
		t.Error("TestRule_9_5_DecidedReportImmutable")
	}

	// الإرجاع ← يرفع كامل (بالـHTTP: multipart ويا صورة على البند) ← بند حرج فاشل يفتح عطل
	now = now.Add(20 * time.Minute)
	for _, it := range cl["gen_daily"].Items {
		if it.Type == "check" {
			ok := &yes
			if it.Code == "leaks" { // بند حرج
				ok = &no
			}
			ans[it.Code] = power.Answer{OK: ok, Note: "نضح كاز من وصلة الفلتر"}
		}
	}
	data, _ := json.Marshal(map[string]any{"answers": ans, "runHours": 1031, "lat": 32.6101, "lng": 44.0302, "notes": "صححت"})
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("data", string(data))
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 200)...)
	fw, _ := mw.CreateFormFile("photo:leaks", "leak.jpg")
	fw.Write(jpeg)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/me/power/tasks/"+task+"/report", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	tok := e.Login("pwtech1", "Secret-pass-1")
	if tech.ID == t2ID {
		tok = e.Login("pwtech2", "Secret-pass-1")
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("رفع التقرير بالـHTTP: %d %s", w.Code, w.Body.String())
	}
	var faults int
	e.DB.QueryRow(`SELECT count(*) FROM power_faults WHERE source = 'report' AND generator_id = $1 AND status = 'open'`, gen).Scan(&faults)
	if faults != 1 {
		t.Errorf("TestRule_7_2_CriticalItemOpensFault: %d", faults)
	}
	var repairs int
	e.DB.QueryRow(`SELECT count(*) FROM power_tasks WHERE kind = 'repair' AND generator_id = $1`, gen).Scan(&repairs)
	if repairs != 1 {
		t.Errorf("TestRule_7_4_FaultOpensRepairTask: %d", repairs)
	}

	// ── ٦ القواطع: LOTO يمنع التشغيل، وثلاث فصلات بأسبوع = عطل من الذكاء ──
	if _, err := svc.BreakerEvent(ctx, el, power.ActField, power.BreakerEventIn{BreakerID: brk, Kind: "reset"}); err == nil {
		t.Error("TestRule_6_ResetOnlyAfterTrip")
	}
	if _, err := svc.BreakerEvent(ctx, el, power.ActField, power.BreakerEventIn{BreakerID: brk, Kind: "lockout", Note: "صيانة"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BreakerEvent(ctx, el, power.ActField, power.BreakerEventIn{BreakerID: brk, Kind: "on"}); err == nil {
		t.Error("TestRule_6_2_LOTOBlocksOn")
	}
	if _, err := svc.BreakerEvent(ctx, el, power.ActField, power.BreakerEventIn{BreakerID: brk, Kind: "unlock"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		now = now.Add(time.Hour)
		if _, err := svc.BreakerEvent(ctx, el, power.ActField, power.BreakerEventIn{BreakerID: brk, Kind: "trip", Cause: "overload", LoadA: f(262)}); err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			if _, err := svc.BreakerEvent(ctx, el, power.ActField, power.BreakerEventIn{BreakerID: brk, Kind: "reset"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	var aiFault int
	e.DB.QueryRow(`SELECT count(*) FROM power_faults WHERE breaker_id = $1 AND source = 'breaker' AND reported_by IS NULL`, brk).Scan(&aiFault)
	if aiFault != 1 {
		t.Errorf("TestRule_6_4_RepeatTripsOpenFault: %d", aiFault)
	}

	// ── ٩.٦ المراقبة: ما استلم ← تذكير بعد ساعتين ← نقل بعد 6 ← تصعيد بعد نقلتين ──
	t3, err := svc.CreateTask(ctx, sup, power.TaskIn{Kind: "inspection", Title: "فحص إضافي", SiteID: site, GeneratorID: gen, ChecklistID: cl["gen_weekly"].ID, Priority: "normal",
		DueAt: now.Add(8 * time.Hour).Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2*time.Hour + time.Minute)
	if r, _ := svc.Sweep(ctx); r.Reminded < 1 {
		t.Errorf("TestRule_9_6_Remind: %+v", r)
	}
	for i := 0; i < 3; i++ {
		now = now.Add(6*time.Hour + time.Minute)
		svc.Sweep(ctx)
	}
	var moves, esc int
	e.DB.QueryRow(`SELECT count(*) FROM power_ai_log WHERE kind = 'reassign' AND target_id::text = $1`, t3).Scan(&moves)
	e.DB.QueryRow(`SELECT count(*) FROM power_ai_log WHERE kind = 'escalate' AND target_id::text = $1 AND event_key LIKE 'reassign-max:%'`, t3).Scan(&esc)
	if moves != 2 || esc != 1 {
		t.Errorf("TestRule_9_6_ReassignTwiceThenEscalate: moves=%d esc=%d", moves, esc)
	}

	// ── ٨.٥ التوريد: الاستلام يزيد المخزن، والصرف ما ينزل تحت الصفر ──
	part, err := svc.SavePart(ctx, sup, "", power.PartIn{Name: "فلتر دهن", Category: "filter", Unit: "قطعة", MinQty: 2})
	if err != nil {
		t.Fatal(err)
	}
	supp, err := svc.SaveSupplier(ctx, sup, "", power.SupplierIn{Kind: "parts", Name: "مورد الاختبار", Phone: "07801234567"})
	if err != nil {
		t.Fatal(err)
	}
	ord, err := svc.AddOrder(ctx, sup, power.OrderIn{SupplierID: supp, Kind: "parts", Title: "فلاتر", Lines: []power.OrderLine{{PartID: part, Qty: 3, UnitCost: 18000}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.OrderStep(ctx, sup, ord, power.OrderStepIn{Step: "ordered"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.OrderStep(ctx, sup, ord, power.OrderStepIn{Step: "received", Quality: ip(9)}); err == nil {
		t.Error("TestRule_8_5_QualityOneToFive")
	}
	if err := svc.OrderStep(ctx, sup, ord, power.OrderStepIn{Step: "received", Quality: ip(5)}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UsePart(ctx, t1, power.ActField, power.UsePartIn{PartID: part, Qty: 4, GeneratorID: gen}); err == nil {
		t.Error("TestRule_8_5_NoNegativeStock")
	}
	if err := svc.UsePart(ctx, t1, power.ActField, power.UsePartIn{PartID: part, Qty: 2, GeneratorID: gen}); err != nil {
		t.Fatal(err)
	}
	ps, _ := svc.Parts(ctx)
	for _, p := range ps {
		if p.ID == part && (p.Qty != 1 || !p.Low) {
			t.Errorf("TestRule_8_5_StockAndLow: %+v", p)
		}
	}

	// ── ١٠ اللوحة والكلف تشتغل على هالبيانات ──
	ov := e.Must(supTok, 200, "GET", "/api/v1/power/overview", nil)
	if ov["fuelLiters30"] == nil || ov["tasks"] == nil {
		t.Errorf("TestRule_10_Overview: %v", ov["tasks"])
	}
	e.Must(supTok, 200, "GET", "/api/v1/power/costs", nil)
	e.Must(supTok, 200, "GET", "/api/v1/power/staff", nil)
	e.Must(t1Tok, 200, "GET", "/api/v1/me/power/score", nil)
}
