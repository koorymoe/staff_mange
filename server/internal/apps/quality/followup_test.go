package quality_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/quality"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// قواعد الزبائن ٩ (بعد الحجوزات): متابعة ما بعد الحجز، الصيانة الوقائية، حجز الشكوى.
func TestFollowupsAndPreventive(t *testing.T) {
	now := time.Now()
	var qs *quality.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		qs = quality.New(e.DB)
		qs.Now = func() time.Time { return now }
		cs := customers.New(e.DB, wf)
		cs.Open = qs
		customers.Mount(rt, cs)
		quality.Mount(rt, qs)
	})
	O := e.Owner
	ctx := context.Background()

	u := e.Unit("quality", "bookings")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	qHead := pos(u["quality"], "unit_manager", "q_head", 60, false)
	qMember := pos(u["quality"], "employee", "q_member", 10, true)
	bTech := pos(u["bookings"], "technician", "b_tech", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	team := role("q_team", "quality.view", "quality.handle")
	lead := role("q_lead", "quality.reassign", "quality.manage_settings")
	for _, p := range []string{qHead, qMember} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": team, "scope": "unit"})
	}
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": qHead, "roleId": lead, "scope": "unit"})
	hana, hanaTok := e.Staff("hana", "هناء")
	sami, samiTok := e.Staff("sami", "سامي")
	omar, omarTok := e.Staff("omar", "عمر")
	for acc, p := range map[string]string{hana: qHead, sami: qMember, omar: bTech} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	e.Must(hanaTok, 200, "PUT", "/api/v1/quality/settings", map[string]any{"unitId": u["quality"], "contactHours": 2, "resolveDays": 3, "vipHours": 24, "followupHours": 24})
	toks := map[string]string{hana: hanaTok, sami: samiTok}

	cust := func(name, phone string) string {
		return e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": name, "phone": phone})["id"].(string)
	}
	cs := map[string]string{}
	for i, n := range []string{"أ", "ب", "ج", "د", "هـ", "و", "ز", "ح"} {
		cs[n] = cust("زبون "+n+" علي حسين", "0770100000"+string(rune('0'+i)))
	}
	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)
	// الحجوزات كبيانات جاهزة — دورتها (الكادر، المراحل، التقرير) مختبرة بتطبيق الحجوزات
	e.DB.Exec(`ALTER TABLE bookings DISABLE TRIGGER USER`)
	bk := func(customer, status string, doneAgo time.Duration) (string, string) {
		t.Helper()
		var id, code string
		var done any
		if status == "done" || status == "closed" {
			done = now.Add(-doneAgo)
		}
		if err := e.DB.QueryRow(`INSERT INTO bookings (kind_id, customer_id, status, appointment, shift, start_min, duration_minutes, done_at, created_by)
			VALUES ($5, $1, $2, CASE WHEN $2 IN ('new','cancelled') THEN NULL ELSE current_date END, CASE WHEN $2 IN ('new','cancelled') THEN NULL ELSE 'morning' END,
			CASE WHEN $2 IN ('new','cancelled') THEN NULL ELSE 480 END, CASE WHEN $2 IN ('new','cancelled') THEN NULL ELSE 60 END, $3, $4) RETURNING id, code`,
			customer, status, done, omar, kind).Scan(&id, &code); err != nil {
			t.Fatal(err)
		}
		return id, code
	}
	e.DB.Exec(`UPDATE quality_settings SET followup_since = $1`, now.Add(-10*24*time.Hour))
	_, codeA := bk(cs["أ"], "done", 2*time.Hour)
	_, codeB := bk(cs["ب"], "done", 30*time.Hour) // فاتت مهلته (يوم)
	bk(cs["ج"], "done", 20*24*time.Hour)          // قبل تشغيل المتابعة
	bk(cs["د"], "in_progress", 0)                 // مو منجز
	e.DB.Exec(`ALTER TABLE bookings ENABLE TRIGGER USER`)

	sweep := func() int {
		t.Helper()
		n, err := qs.Sweep(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	list := func(tok, q string) []any {
		t.Helper()
		return e.Must(tok, 200, "GET", "/api/v1/quality/followups"+q, nil)["list"].([]any)
	}
	find := func(rows []any, code string) map[string]any {
		for _, r := range rows {
			if m := r.(map[string]any); m["bookingCode"] == code {
				return m
			}
		}
		return nil
	}
	lateNotes := func() int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE category = 'followup'`).Scan(&n)
		return n
	}

	// ── ٩ تنخلق تلقائياً للمنجز من يوم التشغيل، وتتوزع، والمتأخر ينبلغ مرة ──
	sweep()
	rows := list(hanaTok, "")
	fa, fb := find(rows, codeA), find(rows, codeB)
	if len(rows) != 2 || fa == nil || fb == nil {
		t.Fatalf("TestRule_9_FollowupAuto: المتوقع متابعتين (أ، ب) بس — %d", len(rows))
	}
	if fa["assigneeId"] == fb["assigneeId"] || fa["assigneeId"] == nil {
		t.Errorf("TestRule_9_FollowupSpread: لازم تتوزع على الوحدة: %v %v", fa["assigneeId"], fb["assigneeId"])
	}
	if fa["overdue"] != false || fb["overdue"] != true {
		t.Errorf("TestRule_6_4_FollowupDue: مهلة يوم — أ مو متأخر، ب متأخر: %v %v", fa["overdue"], fb["overdue"])
	}
	n1 := lateNotes()
	sweep()
	if len(list(hanaTok, "")) != 2 || lateNotes() != n1 || n1 == 0 {
		t.Errorf("TestRule_9_FollowupOnce: ما تتكرر، والمتأخر ينبلغ مرة (%d ← %d)", n1, lateNotes())
	}
	e.Expect(omarTok, 404, "GET", "/api/v1/quality/followups", nil, "فني يشوف المتابعات")

	// ── النتيجة: المكلّف بس ──
	aID, aWho := fa["id"].(string), fa["assigneeId"].(string)
	other := map[string]string{hana: sami, sami: hana}[aWho]
	e.Expect(toks[other], 404, "POST", "/api/v1/quality/followups/"+aID+"/act", map[string]any{"result": "ok"}, "غير المكلّف")
	e.Expect(toks[aWho], 400, "POST", "/api/v1/quality/followups/"+aID+"/act", map[string]any{"result": "maybe"}, "نتيجة مو معروفة")
	e.Must(toks[aWho], 200, "POST", "/api/v1/quality/followups/"+aID+"/act", map[string]any{"result": "ok", "note": "راضي"})
	e.Expect(toks[aWho], 404, "POST", "/api/v1/quality/followups/"+aID+"/act", map[string]any{"result": "ok"}, "المحسومة ما تتغير")
	if _, err := e.DB.Exec(`UPDATE quality_followups SET note = 'x' WHERE id = $1`, aID); err == nil {
		t.Error("TestRule_9_FollowupFinal: المحسومة تتعدل بالقاعدة")
	}

	// ── ما يرد: ٣ محاولات وتتسكّر ──
	bID, bWho := fb["id"].(string), fb["assigneeId"].(string)
	for i := 0; i < 3; i++ {
		e.Must(toks[bWho], 200, "POST", "/api/v1/quality/followups/"+bID+"/act", map[string]any{"result": "no_answer"})
	}
	if d := find(list(hanaTok, "?status=done"), codeB); d == nil || d["status"] != "no_answer" || d["attempts"].(float64) != 3 {
		t.Errorf("TestRule_9_FollowupNoAnswer: %v", d)
	}

	// ── مشكلة ← شكوى مربوطة بالحجز، على نفس المتصل ──
	e.DB.Exec(`ALTER TABLE bookings DISABLE TRIGGER USER`)
	_, codeE := bk(cs["هـ"], "done", time.Hour)
	e.DB.Exec(`ALTER TABLE bookings ENABLE TRIGGER USER`)
	sweep()
	fe := find(list(hanaTok, ""), codeE)
	eID, eWho := fe["id"].(string), fe["assigneeId"].(string)
	e.Expect(toks[eWho], 400, "POST", "/api/v1/quality/followups/"+eID+"/act", map[string]any{"result": "problem", "note": "لا"}, "مشكلة بلا وصف")
	// مراجعة الليل: الزبون اندمج بعد الحجز ← الشكوى على الأصلي (چانت ترجع 400)
	if _, err := e.DB.Exec(`UPDATE customers SET merged_into = $2 WHERE id = $1`, cs["هـ"], cs["ز"]); err != nil {
		t.Fatal(err)
	}
	out := e.Must(toks[eWho], 200, "POST", "/api/v1/quality/followups/"+eID+"/act", map[string]any{"result": "problem", "note": "الكاميرا الثانية ما تسجل بالليل"})
	cmp := e.Must(hanaTok, 200, "GET", "/api/v1/complaints/"+out["complaintId"].(string), nil)
	if cmp["bookingRef"] != codeE || cmp["assigneeId"] != eWho || cmp["customerId"] != cs["ز"] {
		t.Errorf("TestRule_9_FollowupProblem: الشكوى لازم على الحجز ونفس المتصل: %v", cmp)
	}
	if d := find(list(hanaTok, "?status=done"), codeE); d["status"] != "problem" || d["complaint"] != cmp["code"] {
		t.Errorf("TestRule_9_FollowupProblemLinked: %v", d)
	}

	// ── بند التقييم «الاتصال بالزبون خلال يوم» (ت٥١): أ وهـ بوقتهن، ب انتصل بعد المهلة ──
	var n, d float64
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE first_call_at <= done_at + interval '24 hours'), count(*) FROM quality_followups`).Scan(&n, &d)
	if n != 2 || d != 3 {
		t.Errorf("TestRule_51_CustomerCall: %v من %v (المتوقع 2 من 3)", n, d)
	}

	// ── ٩ حجز الشكوى: ربطه يخليها «قيد المعالجة» ──
	e.DB.Exec(`ALTER TABLE bookings DISABLE TRIGGER USER`)
	_, fixCode := bk(cs["و"], "new", 0)
	_, otherCode := bk(cs["ز"], "new", 0)
	_, cancelled := bk(cs["و"], "new", 0)
	e.DB.Exec(`UPDATE bookings SET status = 'cancelled', cancel_reason = 'تجربة' WHERE code = $1`, cancelled)
	e.DB.Exec(`ALTER TABLE bookings ENABLE TRIGGER USER`)
	k := e.Must(omarTok, 201, "POST", "/api/v1/me/complaints", map[string]any{"customerId": cs["و"], "description": "الإنترنت يقطع كل ساعة"})["id"].(string)
	kc := e.Must(hanaTok, 200, "GET", "/api/v1/complaints/"+k, nil)
	kWho := kc["assigneeId"].(string)
	e.Expect(toks[kWho], 400, "POST", "/api/v1/complaints/"+k+"/booking", map[string]any{"bookingCode": otherCode}, "حجز زبون ثاني")
	e.Expect(toks[kWho], 400, "POST", "/api/v1/complaints/"+k+"/booking", map[string]any{"bookingCode": cancelled}, "حجز ملغي")
	e.Expect(toks[map[string]string{hana: sami, sami: hana}[kWho]], 404, "POST", "/api/v1/complaints/"+k+"/booking", map[string]any{"bookingCode": fixCode}, "غير المكلّف")
	e.Must(toks[kWho], 200, "POST", "/api/v1/complaints/"+k+"/booking", map[string]any{"bookingCode": fixCode})
	if kc = e.Must(hanaTok, 200, "GET", "/api/v1/complaints/"+k, nil); kc["status"] != "in_progress" || kc["fixBooking"] != fixCode {
		t.Errorf("TestRule_9_ComplaintBooking: %v %v", kc["status"], kc["fixBooking"])
	}

	// ── ٩ الصيانة الوقائية ──
	e.DB.Exec(`ALTER TABLE bookings DISABLE TRIGGER USER`)
	bk(cs["ح"], "done", 8*30*24*time.Hour) // فات ٦ أشهر ← يطلع
	bk(cs["ج"], "done", 9*30*24*time.Hour) // ج: آخر شغل إله قبل 20 يوم ← ما يطلع
	_, old := bk(cs["د"], "done", 9*30*24*time.Hour)
	_ = old // د عنده حجز مفتوح (بالشغل) ← ما يطلع
	e.DB.Exec(`ALTER TABLE bookings ENABLE TRIGGER USER`)
	// شكوتين بسنة ← يطلع حتى لو شغله جديد (أ)
	e.Must(omarTok, 201, "POST", "/api/v1/me/complaints", map[string]any{"customerId": cs["أ"], "description": "الجهاز يطفي وحده"})
	e.Must(omarTok, 201, "POST", "/api/v1/me/complaints", map[string]any{"customerId": cs["أ"], "description": "الصوت ما يشتغل"})
	prev := func() map[string]map[string]any {
		t.Helper()
		out := e.Must(hanaTok, 200, "GET", "/api/v1/quality/preventive", nil)["list"].([]any)
		m := map[string]map[string]any{}
		for _, r := range out {
			x := r.(map[string]any)
			m[x["customerId"].(string)] = x
		}
		return m
	}
	p := prev()
	if p[cs["ح"]] == nil || p[cs["ح"]]["kind"] != "late" || p[cs["أ"]] == nil || p[cs["أ"]]["kind"] != "complaints" {
		t.Errorf("TestRule_9_PreventiveList: ح (فات ٦ أشهر) وأ (شكوتين) لازم يطلعون: %v", p)
	}
	if p[cs["ج"]] != nil || p[cs["د"]] != nil {
		t.Errorf("TestRule_9_PreventiveExcluded: ج (شغل جديد) ود (حجز مفتوح) ما يطلعون")
	}
	e.Expect(samiTok, 400, "POST", "/api/v1/quality/preventive/"+cs["ح"]+"/decide", map[string]any{"decision": "whatever"}, "قرار مو معروف")
	e.Expect(omarTok, 404, "POST", "/api/v1/quality/preventive/"+cs["ح"]+"/decide", map[string]any{"decision": "no_answer"}, "فني يقرر")
	e.Must(samiTok, 200, "POST", "/api/v1/quality/preventive/"+cs["ح"]+"/decide", map[string]any{"decision": "no_answer"})
	if prev()[cs["ح"]] != nil {
		t.Error("TestRule_9_PreventiveDecision: القرار لازم يخفيه")
	}
	now = now.Add(8 * 24 * time.Hour) // «ما رد» يخفيه أسبوع بس
	if prev()[cs["ح"]] == nil {
		t.Error("TestRule_9_PreventiveReturns: بعد أسبوع لازم يرجع")
	}
}
