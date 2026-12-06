// demo يعبّي نسخة تجربة فاضية ببيانات وهمية واقعية — من الـAPI نفسه (نفس الفحوص والقواعد اللي يمر بيها المستخدم).
// للتجربة بس (docs/TRY-LOCAL.md): الأسماء والأرقام كلها وهمية، وما يشتغل إذا البيانات موجودة.
//
//	BASE=http://localhost:8080 OWNER_USERNAME=owner OWNER_PASSWORD=… DEMO_PASSWORD=… demo
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type client struct {
	base string
	tok  string
}

func (c *client) call(method, path string, body any) (int, map[string]any) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.tok != "" {
		req.Header.Set("Authorization", "Bearer "+c.tok)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil { // السيرفر بعده ما قام — اللي يناديه يقرر (الدخول يعيد، must يوقف)
		return 0, map[string]any{"error": err.Error()}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		var list []any
		if json.Unmarshal(raw, &list) == nil {
			out["list"] = list
		}
	}
	return res.StatusCode, out
}

// must: الطلب لازم ينجح (2xx) وإلا نوقف ويا السبب.
func (c *client) must(method, path string, body any) map[string]any {
	code, out := c.call(method, path, body)
	if code < 200 || code > 299 {
		log.Fatalf("⛔ %s %s = %d %v", method, path, code, out)
	}
	return out
}

func id(m map[string]any) string { s, _ := m["id"].(string); return s }

func login(base, user, pass string) (*client, bool) {
	c := &client{base: base}
	code, out := c.call("POST", "/api/v1/auth/login", map[string]string{"username": user, "password": pass})
	if code != 200 {
		return c, false
	}
	c.tok, _ = out["token"].(string)
	return c, c.tok != ""
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	base := strings.TrimRight(env("BASE", "http://localhost:8080"), "/")
	pass := env("DEMO_PASSWORD", "Demo-try-123")
	// السيرفر يمكن بعده يقوم
	var o *client
	for i := 0; ; i++ {
		var ok bool
		if o, ok = login(base, env("OWNER_USERNAME", "owner"), os.Getenv("OWNER_PASSWORD")); ok {
			break
		}
		if i == 30 {
			log.Fatal("⛔ ما گدرت أدخل بحساب المالك — تأكد من OWNER_USERNAME و OWNER_PASSWORD والسيرفر شغال")
		}
		time.Sleep(2 * time.Second)
	}
	if _, ok := login(base, "demo.ops", pass); ok {
		fmt.Println("✅ بيانات التجربة موجودة من قبل — ما سويت شي.")
		return
	}
	today := time.Now().In(baghdad()).Format("2006-01-02")
	tomorrow := time.Now().In(baghdad()).AddDate(0, 0, 1).Format("2006-01-02")

	// ── ١) الهيكل الجديد (docs/STRUCTURE.md) + مناصب الكوادر ──
	fmt.Println("🏛️  الهيكل…")
	bp := o.must("POST", "/api/v1/org/versions/blueprint", map[string]string{"name": "الهيكل الجديد (تجربة)"})
	vid := id(bp["version"].(map[string]any))
	tree := o.must("GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)
	units, pos := map[string]string{}, map[string]string{}
	var walk func(u map[string]any)
	walk = func(u map[string]any) {
		units[u["code"].(string)] = u["id"].(string)
		for _, p := range asList(u["positions"]) {
			pm := p.(map[string]any)
			pos[pm["code"].(string)] = pm["id"].(string)
		}
		for _, ch := range asList(u["children"]) {
			walk(ch.(map[string]any))
		}
	}
	walk(tree)
	newPos := func(unit, kind, code, name string, rank int, reports string) string {
		p := o.must("POST", "/api/v1/org/positions", map[string]any{"unitId": units[unit], "kindCode": kind, "code": code, "nameAr": name,
			"authorityRank": rank, "allowsMultiple": true, "reportsTo": pos[reports]})
		pos[code] = id(p)
		return pos[code]
	}
	newPos("ops_staff", "team_leader", "ops_staff_leader", "ليدر", 30, "ops_staff_head")
	newPos("ops_staff", "technician", "ops_staff_tech", "فني", 15, "ops_staff_leader")
	newPos("ops_bookings", "coordinator", "ops_bookings_coord", "منسّق حجوزات", 25, "ops_bookings_head")
	newPos("admin_accounts", "accountant", "admin_accounts_acc", "محاسب", 25, "admin_accounts_head")
	o.must("POST", "/api/v1/org/versions/"+vid+"/activate", nil)

	// ── ٢) الأدوار (docs/ROLES-PROPOSAL.md) — اللي مو موجود بالكتالوج ينشال ──
	fmt.Println("🛡️  الأدوار…")
	known := map[string]bool{}
	for _, a := range asList(o.must("GET", "/api/v1/authz/actions", nil)["list"]) {
		known[a.(map[string]any)["code"].(string)] = true
	}
	role := func(code, name string, acts ...string) string {
		var ok []string
		for _, a := range acts {
			if known[a] {
				ok = append(ok, a)
			}
		}
		return id(o.must("POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": name, "actions": ok}))
	}
	rBase := role("demo_base", "أساسي لكل موظف", "services.view", "stock.catalog", "org.view")
	rLeader := role("demo_leader", "الليدر", "bookings.field")
	rCoord := role("demo_coord", "المنسّق", "bookings.coordinate", "bookings.manage", "bookings.view", "customers.view", "customers.manage", "customers.request_merge", "quotations.create")
	rAcc := role("demo_acc", "المحاسب", "finance.audit", "finance.vouchers", "projects.confirm_payments", "payroll.totals")
	rQual := role("demo_quality", "الجودة", "quality.handle", "quality.view", "bookings.view", "customers.view")
	rQualHead := role("demo_quality_head", "رئيس الجودة", "quality.reassign", "quality.manage_settings")
	rStore := role("demo_store", "المخازن", "tools.store", "tools.kits", "stock.view", "stock.move", "stock.products", "purchasing.handle")
	rBoss := role("demo_boss", "المسؤول المباشر", "attendance.view", "leaves.view", "leaves.request_for", "evaluation.team", "profile.view", "workflow.decide", "workflow.monitor")
	rDiv := role("demo_div", "مدير الإدارة", "attendance.manage_schedules", "evaluation.confirm", "evaluation.view", "org.view_history", "org.assign_position")
	rOps := role("demo_ops", "مدير العمليات", "bookings.reopen", "bookings.settings", "projects.all", "quotations.all", "customers.undo_merge")
	posRole := func(p, r, scope string) {
		o.must("POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos[p], "roleId": r, "scope": scope})
	}
	posRole("ops_staff_leader", rLeader, "unit")
	for _, p := range []string{"ops_manager", "ops_staff_head", "ops_bookings_head", "quality_followup_head", "admin_accounts_head", "supply_procurement_head"} {
		posRole(p, rBoss, "subtree")
	}
	posRole("ops_manager", rDiv, "subtree")

	// ── ٣) الموظفين (أسماء وهمية) ──
	fmt.Println("👥 الموظفين…")
	type person struct{ user, name, position string }
	people := []person{
		{"demo.ops", "مرتضى ناظم — مدير العمليات", "ops_manager"},
		{"demo.staffhead", "سيف حميد — رئيس الكوادر", "ops_staff_head"},
		{"demo.leader1", "كرار سالم — ليدر", "ops_staff_leader"},
		{"demo.leader2", "يوسف رعد — ليدر", "ops_staff_leader"},
		{"demo.tech1", "علي عماد — فني", "ops_staff_tech"},
		{"demo.tech2", "حسن فلاح — فني", "ops_staff_tech"},
		{"demo.tech3", "منتظر هادي — فني", "ops_staff_tech"},
		{"demo.coord", "نور الهدى — منسّقة حجوزات", "ops_bookings_coord"},
		{"demo.acc", "مريم صباح — محاسبة", "admin_accounts_acc"},
		{"demo.quality", "رسول عادل — رئيس الجودة", "quality_followup_head"},
		{"demo.store", "ضياء مهدي — المخازن", "supply_procurement_head"},
	}
	acc := map[string]string{}
	for _, p := range people {
		a := o.must("POST", "/api/v1/accounts", map[string]any{"username": p.user, "displayName": p.name, "password": pass})
		aid := id(a)
		if aid == "" {
			if m, ok := a["account"].(map[string]any); ok {
				aid = id(m)
			}
		}
		acc[p.user] = aid
		o.must("POST", "/api/v1/org/assignments", map[string]any{"accountId": aid, "positionId": pos[p.position], "startDate": today})
		o.must("POST", "/api/v1/attendance/accounts/"+aid+"/schedules", map[string]any{"kind": "fixed", "shift": "morning", "start": "08:00", "end": "16:00", "from": today, "reason": "دوام التجربة"})
		o.must("POST", "/api/v1/authz/grants", map[string]any{"accountId": aid, "roleId": rBase, "scope": "global", "startDate": today, "reason": "تجربة"})
	}
	grant := func(user, r string) {
		o.must("POST", "/api/v1/authz/grants", map[string]any{"accountId": acc[user], "roleId": r, "scope": "global", "startDate": today, "reason": "تجربة — نطاق الشركة (ROLES-PROPOSAL)"})
	}
	grant("demo.coord", rCoord)
	grant("demo.ops", rCoord)
	grant("demo.ops", rOps)
	grant("demo.acc", rAcc)
	grant("demo.quality", rQual)
	grant("demo.quality", rQualHead)
	grant("demo.store", rStore)

	// ── ٤) القوائم والخدمات والأسعار ──
	fmt.Println("🧾 الخدمات والأسعار…")
	kNew := id(o.must("POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "install", "nameAr": "تنصيب جديد"}))
	kFix := id(o.must("POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "maint", "nameAr": "صيانة"}))
	o.must("POST", "/api/v1/settings/manage/complaint_types", map[string]any{"code": "late", "nameAr": "تأخير الكادر"})
	o.must("POST", "/api/v1/settings/manage/complaint_types", map[string]any{"code": "quality", "nameAr": "جودة الشغل"})
	svc := func(code, name, cat string, dur int, items ...[4]any) (string, []string) {
		sid := id(o.must("POST", "/api/v1/services", map[string]any{"code": code, "nameAr": name, "category": cat, "durationMinutes": dur, "minPhotos": 1}))
		var codes []string
		for i, it := range items {
			iid := id(o.must("POST", "/api/v1/services/"+sid+"/items", map[string]any{"code": it[0], "nameAr": it[1], "unitLabel": it[2], "mode": "per_unit", "sortOrder": i}))
			o.must("POST", "/api/v1/services/items/"+iid+"/prices", map[string]any{"params": map[string]any{"amount": it[3]}, "from": today, "reason": "سعر التجربة"})
			codes = append(codes, it[0].(string))
		}
		return sid, codes
	}
	cam, _ := svc("cctv", "تنصيب كاميرات مراقبة", "cctv", 180, [4]any{"cam", "تنصيب كاميرا", "كاميرا", 25000}, [4]any{"cable", "تمديد كيبل", "متر", 1000})
	gps, _ := svc("gps", "تنصيب جهاز GPS", "gps", 60, [4]any{"device", "تنصيب جهاز", "جهاز", 75000})
	net, _ := svc("network", "شبكات", "network", 120, [4]any{"point", "نقطة شبكة", "نقطة", 15000})

	// ── ٥) الزبائن والحجوزات ──
	fmt.Println("📅 الزبائن والحجوزات…")
	names := [][2]string{{"person", "علي جاسم محمد حسن"}, {"org", "مدرسة النور الأهلية"}, {"org", "صيدلية الشفاء"}, {"person", "مصطفى كاظم عبد الله جواد"},
		{"org", "مطعم الضيافة"}, {"org", "معرض الريان للسيارات"}, {"org", "شركة دجلة للنقل"}, {"person", "حيدر عباس كريم ناصر"}}
	var cust []string
	for i, n := range names {
		cust = append(cust, id(o.must("POST", "/api/v1/customers", map[string]any{"kind": n[0], "name": n[1], "contactName": "المسؤول — تجربة", "phone": fmt.Sprintf("07801%06d", 234560+i), "address": map[string]string{"text": "كربلاء — عنوان تجربة"}})))
	}
	line := func(sid string, l ...[2]any) map[string]any {
		var ls []map[string]any
		for _, x := range l {
			ls = append(ls, map[string]any{"item": x[0], "qty": x[1]})
		}
		return map[string]any{"serviceId": sid, "lines": ls}
	}
	book := func(c, kind string, s ...map[string]any) string {
		return id(o.must("POST", "/api/v1/bookings", map[string]any{"customerId": c, "kindId": kind, "services": s, "notes": "حجز تجربة"}))
	}
	b1 := book(cust[0], kNew, line(cam, [2]any{"cam", 4}, [2]any{"cable", 60}))
	b2 := book(cust[1], kNew, line(cam, [2]any{"cam", 12}, [2]any{"cable", 200}), line(net, [2]any{"point", 6}))
	b3 := book(cust[2], kFix, line(cam, [2]any{"cam", 1}))
	b4 := book(cust[5], kNew, line(gps, [2]any{"device", 3}))
	book(cust[6], kNew, line(gps, [2]any{"device", 8}))
	book(cust[3], kFix, line(net, [2]any{"point", 2}))
	confirm := func(b, day, start, leader string, helpers ...string) {
		var hs []string
		for _, h := range helpers {
			hs = append(hs, acc[h])
		}
		o.must("POST", "/api/v1/bookings/"+b+"/confirm", map[string]any{"date": day, "start": start, "leader": acc[leader], "helpers": hs})
	}
	// حجوزات «اليوم» — إذا ساعتها فاتت (التثبيت ما يقبل ساعة فاتت، الحجوزات L35) تروح لعقب باچر بنفس الساعة
	todayAt := func(start string) string {
		now := time.Now().In(baghdad())
		if start > now.Format("15:04") {
			return today
		}
		return now.AddDate(0, 0, 2).Format("2006-01-02")
	}
	confirm(b1, todayAt("10:00"), "10:00", "demo.leader1", "demo.tech1")
	confirm(b2, tomorrow, "09:00", "demo.leader2", "demo.tech2", "demo.tech3")
	confirm(b3, todayAt("14:00"), "14:00", "demo.leader1")
	confirm(b4, tomorrow, "13:00", "demo.leader1", "demo.tech1")

	// ── ٦) عرض سعر وشكوى ──
	fmt.Println("📄 عرض سعر وشكوى…")
	o.must("POST", "/api/v1/quotations", map[string]any{"customerId": cust[4], "lines": []any{
		map[string]any{"kind": "service", "serviceId": cam, "item": "cam", "qty": 8},
		map[string]any{"kind": "service", "serviceId": cam, "item": "cable", "qty": 120},
		map[string]any{"kind": "manual", "description": "جهاز تسجيل NVR 16 قناة", "unitLabel": "جهاز", "qty": 1, "unitPrice": 320000},
	}, "notes": "مطعم بطابقين"})
	if q, ok := login(base, "demo.coord", pass); ok {
		q.must("POST", "/api/v1/me/complaints", map[string]any{"customerId": cust[7], "description": "الكادر تأخر ساعتين عن الموعد والزبون اتصل مرتين"})
	}

	fmt.Printf(`
✅ خلصت بيانات التجربة.
   افتح: %s
   المالك: %s
   وكل حسابات التجربة كلمة سرها: %s
     demo.ops        مدير العمليات
     demo.coord      منسّقة الحجوزات
     demo.leader1    ليدر (عنده حجزين اليوم)
     demo.tech1      فني
     demo.acc        محاسبة
     demo.quality    رئيس الجودة
     demo.store      المخازن
`, env("OPEN_URL", base), env("OWNER_USERNAME", "owner"), pass)
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func baghdad() *time.Location {
	if l, err := time.LoadLocation("Asia/Baghdad"); err == nil {
		return l
	}
	return time.FixedZone("Baghdad", 3*3600)
}
