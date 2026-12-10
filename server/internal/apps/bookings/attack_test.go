package bookings_test

// مراجعة الهجوم (12-06) — الحجوزات: روابط التبليغ، المرحّل للمشاريع، الموقع الخربان، والتأجيل لورا.

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

type attackEnv struct {
	e                       *apptest.Env
	bk                      *bookings.Service
	omarTok, nourTok, t1Tok string
	t1, t2, t3, nour        string
	tokens                  map[string]string // رقم الحساب ← توكنه
	book                    func() string
}

func attackSetup(t *testing.T) *attackEnv {
	a := &attackEnv{tokens: map[string]string{}}
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		customers.Mount(rt, customers.New(e.DB, wf))
		a.bk = bookings.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		bookings.Mount(rt, a.bk)
	})
	a.e = e
	O, ctx := e.Owner, context.Background()
	u := e.Unit("bookings", "technicians", "audit")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	head, member, techPos, audPos := pos(u["bookings"], "unit_manager", "bk_head", 60), pos(u["bookings"], "coordinator", "bk_member", 10),
		pos(u["technicians"], "employee", "tech_member", 10), pos(u["audit"], "employee", "aud_member", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	bkRole := role("bk", "bookings.view", "bookings.manage", "bookings.coordinate")
	for p, r := range map[string]string{head: bkRole, member: bkRole, techPos: role("tech", "bookings.technicians"), audPos: role("aud", "bookings.view", "bookings.reopen")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	staff := func(user, name string) string {
		id, tok := e.Staff(user, name)
		a.tokens[id] = tok
		return id
	}
	ali, omar := staff("ali", "علي"), staff("omar", "عمر")
	a.nour = staff("nour", "نور")
	sami := staff("sami", "سامي")
	for acc, p := range map[string]string{ali: head, omar: member, a.nour: techPos, sami: audPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	a.omarTok, a.nourTok = a.tokens[omar], a.tokens[a.nour]
	a.t1, a.t2, a.t3 = staff("tech1", "ليدر"), staff("tech2", "مساعد"), staff("tech3", "فني ثالث")
	a.t1Tok = a.tokens[a.t1]

	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)
	sv, own := services.New(e.DB), e.OwnerActor()
	svc, _ := sv.Create(ctx, own, services.SvcIn{Code: "cctv", NameAr: "كاميرات", Category: "cctv"})
	item, _ := sv.AddItem(ctx, own, svc, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "fixed"})
	if _, err := sv.SetPrice(ctx, own, item, services.PriceIn{Params: services.Params{Amount: 50000}, From: apptest.Day(0), Reason: "سعر"}); err != nil {
		t.Fatal(err)
	}
	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567"})["id"].(string)
	n := 0
	a.book = func() string {
		n++
		return e.Must(a.omarTok, 201, "POST", "/api/v1/bookings", map[string]any{"customerId": cust, "kindId": kind, "address": map[string]string{"text": "بيت " + string(rune('0'+n))},
			"services": []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 1}}}}})["id"].(string)
	}
	return a
}

// pageAction الصفحة ← الفعل اللي يفتحها (نفس web/src/lib/pages.ts). «حجوزاتي» لكل موظف (bookings.my SelfOnly).
func pageAction(link string) string {
	path := strings.SplitN(link, "?", 2)[0]
	return map[string]string{"/admin/bookings": "bookings.view", "/admin/tech-bookings": "bookings.technicians", "/me/bookings": "bookings.my"}[path]
}

// TestFix_C3_C7_NotificationLinksOpenable (القاعدة الثابتة) كل تبليغ حجز: المستلم عنده فعل الصفحة اللي يوديها —
// الكادر ← حجوزاتي، التقنيين ← صفحتهم، المكتب ← الحجز نفسه.
func TestFix_C3_C7_NotificationLinksOpenable(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b1 := a.book() // حجز جديد ← المنسقين
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b1+"/confirm", map[string]any{"date": apptest.Day(1), "start": "09:00", "leader": a.t1, "helpers": []string{a.t2}})
	e.Must(a.omarTok, 200, "PUT", "/api/v1/bookings/"+b1+"/crew", map[string]any{"leader": a.t1, "helpers": []string{a.t3}, "reason": "المساعد تعبان"})
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b1+"/postpone", map[string]any{"date": apptest.Day(2), "start": "09:00", "reason": "الزبون مسافر"})
	b2 := a.book()
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b2+"/confirm", map[string]any{"date": apptest.Day(1), "start": "12:00", "leader": a.t2})
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b2+"/transfer", map[string]any{"reason": "يحتاج كشف تقني"}) // ← التقنيين
	e.Must(a.nourTok, 200, "POST", "/api/v1/bookings/"+b2+"/tech", map[string]any{"decision": "crew", "note": "يحتاج تبديل كيبل"})
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b1+"/cancel", map[string]any{"reason": "الزبون لغاه"})

	rows, err := e.DB.Query(`SELECT account_id, title, COALESCE(link, '') FROM notifications WHERE category = 'bookings'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	caps := map[string]map[string]bool{}
	kinds := map[string]int{}
	total := 0
	for rows.Next() {
		var acc, title, link string
		if err := rows.Scan(&acc, &title, &link); err != nil {
			t.Fatal(err)
		}
		total++
		if link == "" {
			continue
		}
		act := pageAction(link)
		if act == "" {
			t.Errorf("رابط مو معروف: %s (%s)", link, title)
			continue
		}
		kinds[act]++
		if caps[acc] == nil {
			caps[acc] = map[string]bool{}
			for _, c := range e.Must(a.tokens[acc], 200, "GET", "/api/v1/me/capabilities", nil)["list"].([]any) {
				caps[acc][c.(map[string]any)["action"].(string)] = true
			}
		}
		if !caps[acc][act] {
			t.Errorf("TestFix_C3_C7_NotificationLinksOpenable: «%s» يوصل لـ%s وهو ما عنده %s", title, link, act)
		}
	}
	// الحالات الثلاث صارت فعلاً (مو اختبار فاضي)
	if kinds["bookings.my"] < 4 || kinds["bookings.technicians"] < 1 || kinds["bookings.view"] < 2 || total < 8 {
		t.Errorf("التغطية: %v من %d", kinds, total)
	}
	// والصفحة تفتح الحجز فعلاً: الكادر من حجوزاتي، والتقني من صفحته
	e.Must(a.t1Tok, 200, "GET", "/api/v1/me/bookings", nil)
	var techLink string
	e.DB.QueryRow(`SELECT link FROM notifications WHERE account_id = $1 AND title LIKE 'انرحّل%'`, a.nour).Scan(&techLink)
	if techLink != "/admin/tech-bookings" {
		t.Errorf("TestFix_C3_TechTransferLink: %q", techLink)
	}
}

// TestFix_C5_ProjectsTransferFreezesBooking (المشاريع ٣.١) المرحّل للمشاريع طلع من دورة الحجز: الليدر ما يكمل مراحله
// (فما يوصل «منجز» ولا يتدقق — ما ينحسب مرتين)، والكادر يتحرر ويتبلّغ.
func TestFix_C5_ProjectsTransferFreezesBooking(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(1), "start": "11:00", "leader": a.t1})
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/transfer", map[string]any{"to": "projects", "reason": "منظومة كاملة لمعمل"})
	at := time.Now().UTC().Format(time.RFC3339)
	code, out := e.Call(a.t1Tok, "POST", "/api/v1/me/bookings/"+b+"/stages", map[string]any{"stage": "received", "at": at})
	if code != 400 || !strings.Contains(out["error"].(string), "المشاريع") {
		t.Errorf("TestFix_C5_NoFieldWorkAfterProjects: %d %v", code, out)
	}
	var stages int
	e.DB.QueryRow(`SELECT count(*) FROM booking_stages WHERE booking_id = $1`, b).Scan(&stages)
	if stages != 0 {
		t.Errorf("TestFix_C5_NoFieldWorkAfterProjects: %d مرحلة انسجلت", stages)
	}
	e.Expect(a.omarTok, 400, "PUT", "/api/v1/bookings/"+b+"/crew", map[string]any{"leader": a.t2, "reason": "تبديل"}, "TestFix_C5_NoCoordinationAfterProjects (تبديل الكادر)")
	e.Expect(a.omarTok, 400, "POST", "/api/v1/bookings/"+b+"/postpone", map[string]any{"date": apptest.Day(2), "start": "11:00", "reason": "تأجيل"}, "TestFix_C5_NoCoordinationAfterProjects (تأجيل)")
	for _, x := range e.Must(a.t1Tok, 200, "GET", "/api/v1/me/bookings", nil)["list"].([]any) {
		if x.(map[string]any)["id"] == b {
			t.Error("TestFix_C5_LeavesCrewList: المرحّل للمشاريع بعده بحجوزات الليدر")
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE '%انحوّل للمشاريع%' AND link = '/me/bookings'`, a.t1).Scan(&n)
	if n != 1 {
		t.Errorf("TestFix_C5_CrewNotified: %d", n)
	}
	// الكادر تحرر: نفس الوقت لحجز ثاني يمشي
	other := a.book()
	e.Expect(a.omarTok, 200, "POST", "/api/v1/bookings/"+other+"/confirm", map[string]any{"date": apptest.Day(1), "start": "11:00", "leader": a.t1}, "TestFix_C5_CrewFreed")
}

// TestFix_L34_BadLocationDropped موقع/دقة برّا الحدود ما تطيّح الضغطة (چانت 500) — الموقع ينشال والمرحلة تنسجل.
func TestFix_L34_BadLocationDropped(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(1), "start": "11:00", "leader": a.t1})
	ts := func(sec int) string {
		return time.Now().Add(time.Duration(sec) * time.Second).UTC().Format(time.RFC3339)
	}
	e.Expect(a.t1Tok, 200, "POST", "/api/v1/me/bookings/"+b+"/stages", map[string]any{"stage": "received", "at": ts(1), "lat": 91, "lng": 44.02}, "TestFix_L34_LatOutOfRange")
	e.Expect(a.t1Tok, 200, "POST", "/api/v1/me/bookings/"+b+"/stages", map[string]any{"stage": "materials", "at": ts(2), "lat": 32.61, "lng": 44.03, "accuracy": -5}, "TestFix_L34_NegativeAccuracy")
	rows, err := e.DB.Query(`SELECT stage, lat, accuracy_m FROM booking_stages WHERE booking_id = $1 ORDER BY id`, b)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string][2]any{}
	for rows.Next() {
		var st string
		var lat sql.NullFloat64
		var acc sql.NullInt64
		rows.Scan(&st, &lat, &acc)
		got[st] = [2]any{lat, acc}
	}
	if r := got["received"]; r[0].(sql.NullFloat64).Valid {
		t.Errorf("TestFix_L34_LatOutOfRange: الموقع الغلط انخزن %v", r)
	}
	if r := got["materials"]; !r[0].(sql.NullFloat64).Valid || r[1].(sql.NullInt64).Valid {
		t.Errorf("TestFix_L34_NegativeAccuracy: الموقع لازم يبقى والدقة السالبة تنشال %v", r)
	}
}

// TestFix_L35_PostponeNeverEarlier التأجيل لموعد بعد الحالي (اليوم + الساعة)، ولا لوقت فات اليوم.
func TestFix_L35_PostponeNeverEarlier(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(1), "start": "16:00", "leader": a.t1})
	post := func(id string, want int, day, start, why string) {
		t.Helper()
		e.Expect(a.omarTok, want, "POST", "/api/v1/bookings/"+id+"/postpone", map[string]any{"date": day, "start": start, "reason": "تغيير الموعد"}, why)
	}
	post(b, 400, apptest.Day(1), "08:00", "TestFix_L35_SameDayEarlierIsNotPostpone")
	post(b, 200, apptest.Day(1), "17:00", "نفس اليوم ساعة أخّر = تأجيل")

	// حجز اليوم الساعة 10:00 (انثبّت الصبح) والساعة هسه 12:00 (بغداد): التأجيل لـ11:00 فات
	b2 := a.book()
	back := atMorning(a.bk)
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b2+"/confirm", map[string]any{"date": apptest.Day(0), "start": "10:00", "leader": a.t2})
	back()
	y, m, d := clock.Day(time.Now()).Date()
	a.bk.Now = func() time.Time { return time.Date(y, m, d, 12, 0, 0, 0, clock.Baghdad) }
	defer func() { a.bk.Now = time.Now }()
	post(b2, 400, apptest.Day(0), "11:00", "TestFix_L35_NoPostponeToPassedTime")
	post(b2, 200, apptest.Day(0), "13:00", "تأجيل لوقت جاي اليوم")
}

// atMorning يخلي ساعة الخدمة 00:30 اليوم (بغداد) — «تثبيت اليوم» بساعة الاختبار ما يفوت مهما كان وقت التشغيل. يرجّع اللي يعيدها.
func atMorning(bk *bookings.Service) func() {
	y, m, d := clock.Day(time.Now()).Date()
	bk.Now = func() time.Time { return time.Date(y, m, d, 0, 30, 0, 0, clock.Baghdad) }
	return func() { bk.Now = time.Now }
}

// TestFix_L35_ConfirmNotInPassedHour (الجولة الثانية) التثبيت بساعة فاتت اليوم ينرفض (چان يتثبّت 14 ساعة بالماضي والليدر يطلع متأخر)،
// وساعة جاية اليوم أو باچر تمشي.
func TestFix_L35_ConfirmNotInPassedHour(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	y, m, d := clock.Day(time.Now()).Date()
	a.bk.Now = func() time.Time { return time.Date(y, m, d, 22, 1, 0, 0, clock.Baghdad) }
	defer func() { a.bk.Now = time.Now }()
	b := a.book()
	confirm := func(want int, day, start, why string) {
		t.Helper()
		e.Expect(a.omarTok, want, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": day, "start": start, "leader": a.t1}, why)
	}
	confirm(400, apptest.Day(0), "08:00", "TestFix_L35_ConfirmNotInPassedHour")
	confirm(400, apptest.Day(0), "22:00", "TestFix_L35_ConfirmNotInPassedHour (دقيقة فاتت)")
	confirm(200, apptest.Day(0), "22:30", "ساعة جاية اليوم")
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = 'confirmed'`, b).Scan(&n)
	if n != 1 {
		t.Errorf("التثبيت مرة وحدة: %d", n)
	}
}

// TestFix_C43_FinanceApprovalClosesPaperwork اعتماد الأموال برقم فاتورة يسكّر المنجز (يطلع من «الورق الناقص»)؛ بلا رقم ما يتغير.
func TestFix_C43_FinanceApprovalClosesPaperwork(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	ctx := context.Background()
	done := func() string {
		b := a.book()
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		if _, err := tx.Exec(`UPDATE bookings SET status = 'done', appointment = current_date, shift = 'morning', start_min = 600, duration_minutes = 60, done_at = now() WHERE id = $1`, b); err != nil {
			t.Fatal(err)
		}
		tx.Commit()
		return b
	}
	b1, b2 := done(), done()
	inList := func(id string) bool {
		for _, x := range e.Must(a.omarTok, 200, "GET", "/api/v1/bookings/follow/paperwork", nil)["list"].([]any) {
			if x.(map[string]any)["id"] == id {
				return true
			}
		}
		return false
	}
	if !inList(b1) || !inList(b2) {
		t.Fatal("المنجز بلا ورق لازم بالقائمة قبل الاعتماد")
	}
	by := e.OwnerActor().ID
	for b, inv := range map[string]string{b1: "INV-77", b2: ""} {
		tx, _ := e.DB.BeginTx(ctx, nil)
		if err := bookings.CloseFromAudit(ctx, tx, b, inv, by); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	var st, inv string
	e.DB.QueryRow(`SELECT status, COALESCE(invoice_no, '') FROM bookings WHERE id = $1`, b1).Scan(&st, &inv)
	if st != "closed" || inv != "INV-77" || inList(b1) {
		t.Errorf("TestFix_C43_ApprovedWithInvoiceCloses: %s %s", st, inv)
	}
	// الجولة الثانية: الآجل والمجاني (الأموال ١.٢ بلا رقم) — الاعتماد يسكّره «بالحسابات» بلا رقم مزيّف
	var res, ev string
	e.DB.QueryRow(`SELECT status, COALESCE(invoice_no, ''), COALESCE(resolution, '') FROM bookings WHERE id = $1`, b2).Scan(&st, &inv, &res)
	if st != "closed" || inv != "" || res != "finance" || inList(b2) {
		t.Errorf("TestFix_C43_CreditFreeApprovalCloses: %s %q %q بالقائمة=%v", st, inv, res, inList(b2))
	}
	e.DB.QueryRow(`SELECT data->>'resolution' FROM booking_events WHERE booking_id = $1 AND to_status = 'closed'`, b2).Scan(&ev)
	if ev != "finance" {
		t.Errorf("التسكير بالحسابات بقصة الحجز: %q", ev)
	}
}

// TestFix_C5_ProjectsBookingFullyFrozen (الجولة الثانية) المرحّل للمشاريع ما ينكتب عليه شي من الحجوزات (بنود، انتظار، إلغاء، موقع، رجعة)،
// ما يفتح من «حجوزاتي» للكادر القديم، طلب التأجيل المفتوح ينسحب، ويومه ما يبقى يوم دوام للكادر.
func TestFix_C5_ProjectsBookingFullyFrozen(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(1), "start": "11:00", "leader": a.t1})
	e.Must(a.t1Tok, 200, "GET", "/api/v1/me/bookings/"+b, nil)
	// تأجيل طويل (أكثر من 3 أيام) ← طلب موافقة مفتوح
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/postpone", map[string]any{"date": apptest.Day(6), "start": "11:00", "reason": "الزبون مسافر"})
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/transfer", map[string]any{"to": "projects", "reason": "منظومة كاملة لمعمل"})

	var svc string
	e.DB.QueryRow(`SELECT service_id FROM booking_lines WHERE booking_id = $1 LIMIT 1`, b).Scan(&svc)
	var line string
	e.DB.QueryRow(`SELECT id FROM booking_lines WHERE booking_id = $1 LIMIT 1`, b).Scan(&line)
	for why, c := range map[string][2]any{
		"بند جديد":       {"/api/v1/bookings/" + b + "/lines", map[string]any{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 1}}}},
		"شيل بند":        {"/api/v1/bookings/lines/" + line + "/remove", map[string]any{"reason": "زايد"}},
		"بانتظار الزبون": {"/api/v1/bookings/" + b + "/wait", map[string]any{"reason": "ما يرد"}},
		"إلغاء":          {"/api/v1/bookings/" + b + "/cancel", map[string]any{"reason": "الزبون لغاه"}},
		"الموقع":         {"/api/v1/bookings/" + b + "/location", map[string]any{"lat": 33.3, "lng": 44.4}},
		"رجعة":           {"/api/v1/bookings/" + b + "/return", map[string]any{}},
	} {
		code, out := e.Call(a.omarTok, "POST", c[0].(string), c[1])
		if code != 400 || !strings.Contains(out["error"].(string), "المشاريع") {
			t.Errorf("TestFix_C5_ProjectsBookingFullyFrozen (%s): %d %v", why, code, out)
		}
	}
	var st, holder string
	var lines int
	e.DB.QueryRow(`SELECT status, holder, (SELECT count(*) FROM booking_lines WHERE booking_id = b.id AND removed_at IS NULL) FROM bookings b WHERE id = $1`, b).Scan(&st, &holder, &lines)
	if st != "confirmed" || holder != "projects" || lines != 1 {
		t.Errorf("TestFix_C5_ProjectsBookingFullyFrozen: الحجز تغيّر %s %s بنود=%d", st, holder, lines)
	}
	e.Expect(a.t1Tok, 404, "GET", "/api/v1/me/bookings/"+b, nil, "TestFix_C5_OldCrewCannotOpen")
	var pending int
	e.DB.QueryRow(`SELECT count(*) FROM booking_requests WHERE booking_id = $1 AND status = 'pending'`, b).Scan(&pending)
	if pending != 0 {
		t.Errorf("TestFix_C5_OpenRequestWithdrawn: %d طلب بعده مفتوح", pending)
	}
	// الدوام ٢.٢: الليدر بلا جدول — يوم الحجز المرحّل مو «ينتظر حضوره»
	mv, err := attendance.New(e.DB, nil).Month(context.Background(), a.t1, apptest.Day(1)[:7])
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range mv.Days {
		if d.Date == apptest.Day(1) && d.Status != attendance.StNoSchedule {
			t.Errorf("TestFix_C5_NoAttendanceDayForProjects: %s", d.Status)
		}
	}
}

// TestFix_L34_HugeOrFractionalAccuracy دقة أكبر من العمود (3000000000) چانت 400 فطابور الميدان يشيل الضغطة —
// هسه تنشال والمرحلة تنسجل، والدقة بكسور (مثل ما يرجعها المتصفح) تتقرّب.
func TestFix_L34_HugeOrFractionalAccuracy(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	b := a.book()
	e.Must(a.omarTok, 200, "POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": apptest.Day(1), "start": "11:00", "leader": a.t1})
	ts := func(sec int) string {
		return time.Now().Add(time.Duration(sec) * time.Second).UTC().Format(time.RFC3339)
	}
	e.Expect(a.t1Tok, 200, "POST", "/api/v1/me/bookings/"+b+"/stages", map[string]any{"stage": "received", "at": ts(1), "lat": 32.61, "lng": 44.02, "accuracy": 3000000000}, "TestFix_L34_HugeAccuracy")
	e.Expect(a.t1Tok, 200, "POST", "/api/v1/me/bookings/"+b+"/stages", map[string]any{"stage": "materials", "at": ts(2), "lat": 32.61, "lng": 44.03, "accuracy": 12.6}, "TestFix_L34_FractionalAccuracy")
	got := map[string]sql.NullInt64{}
	rows, err := e.DB.Query(`SELECT stage, accuracy_m FROM booking_stages WHERE booking_id = $1`, b)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var acc sql.NullInt64
		rows.Scan(&st, &acc)
		got[st] = acc
	}
	if r, ok := got["received"]; !ok || r.Valid {
		t.Errorf("TestFix_L34_HugeAccuracy: %v %v", ok, r)
	}
	if r := got["materials"]; !r.Valid || r.Int64 != 13 {
		t.Errorf("TestFix_L34_FractionalAccuracy: %v", r)
	}
}

// مراجعة الهجوم L28: بحث الحجوزات — % و _ حرفية (چان ?q=% يرجع الكل).
func TestFix_L28_BookingsSearchLiteral(t *testing.T) {
	a := attackSetup(t)
	a.book()
	a.book()
	for q, want := range map[string]int{"%25": 0, "_": 0, "%D8%A3%D8%AD%D9%85%D8%AF": 2} { // «أحمد» = اسم الزبون
		if l := a.e.Must(a.omarTok, 200, "GET", "/api/v1/bookings?q="+q, nil)["list"].([]any); len(l) != want {
			t.Errorf("TestFix_L28_BookingsSearch %q: %d (المتوقع %d)", q, len(l), want)
		}
	}
}

// TestFix_C43_R4_FinanceClosedReopens (جولة ٤ — الحجوزات ٥.٤) المسكّر باعتماد الآجل/المجاني (resolution = finance) ينعاد فتحه
// مثل المسكّر بالفاتورة؛ المسكّر بالتلفون بس يترفض، والتفاصيل تبيّن طريقة التسكير حتى الواجهة تخفي الزر.
func TestFix_C43_R4_FinanceClosedReopens(t *testing.T) {
	a := attackSetup(t)
	e := a.e
	ctx := context.Background()
	b := a.book()
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	if _, err := tx.Exec(`UPDATE bookings SET status = 'done', appointment = current_date, shift = 'morning', start_min = 600, duration_minutes = 60, done_at = now() WHERE id = $1`, b); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	tx2, _ := e.DB.BeginTx(ctx, nil)
	if err := bookings.CloseFromAudit(ctx, tx2, b, "", e.OwnerActor().ID); err != nil {
		t.Fatal(err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatal(err)
	}
	if d := e.Must(e.Owner, 200, "GET", "/api/v1/bookings/"+b, nil); d["status"] != "closed" || d["resolution"] != "finance" {
		t.Errorf("TestFix_C43_R4_DetailShowsResolution: %v %v", d["status"], d["resolution"])
	}
	code, out := e.Call(e.Owner, "POST", "/api/v1/bookings/"+b+"/reopen", map[string]any{"reason": "الزبون رجع اشتكى"})
	if code != 200 {
		t.Fatalf("TestFix_C43_R4_FinanceClosedReopens: %d %v", code, out)
	}
	var st, res string
	var round int
	e.DB.QueryRow(`SELECT status, COALESCE(resolution, ''), round FROM bookings WHERE id = $1`, b).Scan(&st, &res, &round)
	if st != "in_progress" || res != "" || round != 2 {
		t.Errorf("TestRule_5_4_ReopenNewRound (المسكّر بالحسابات): %s %q %d", st, res, round)
	}
}
