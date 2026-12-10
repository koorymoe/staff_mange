package gps_test

import (
	"context"
	"testing"
	"time"

	_ "alamani/internal/apps/bookings" // جدول الحجوزات (ربط حجز التنصيب)
	_ "alamani/internal/apps/customers"
	"alamani/internal/apps/gps"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/profile"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestGPS(t *testing.T) {
	now := time.Now()
	var svc *gps.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = gps.New(e.DB)
		svc.Now = func() time.Time { return now }
		gps.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	today := clock.Day(now)
	day := func(off int) string { return clock.Format(today.AddDate(0, 0, off)) }

	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day(0), "reason": "اختبار الـGPS"})
	}
	seller, sellerTok := e.Staff("seller", "بياع")
	admin, adminTok := e.Staff("gpsadmin", "مسؤول الجي بي اس")
	qual, qualTok := e.Staff("qual", "مهندس الجودة")
	_, nobodyTok := e.Staff("nobody", "موظف بلا صلاحية")
	grant(seller, role("gps_sell", "gps.request"))
	grant(admin, role("gps_adm", "gps.manage", "gps.request"))
	grant(qual, role("gps_q", "gps.followup"))

	var cust, cust2 string
	if err := e.DB.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'أحمد علي حسين كاظم', '07701112233') RETURNING id`).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	e.DB.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'زيد علي حسين كاظم', '07701112244') RETURNING id`).Scan(&cust2)

	// ── ٦ الصلاحيات: بلاها = 404 ──
	e.Expect(nobodyTok, 404, "POST", "/api/v1/gps/requests/devices", map[string]any{"customerId": cust, "kind": "device_sim", "plan": "y1"}, "TestRule_6_NoPermission404")
	e.Expect(sellerTok, 404, "GET", "/api/v1/gps/devices", nil, "TestRule_6_SellerNotManager")
	e.Expect(adminTok, 404, "POST", "/api/v1/gps/prices", map[string]any{"plan": "y1", "amount": 1, "validFrom": day(0), "reason": "سعر"}, "TestRule_6_PricesNotForManager")

	// ── ٣.١ الأسعار بتاريخ سريان ──
	price := func(want int, plan string, amount int64, from, why string) {
		t.Helper()
		e.Expect(O, want, "POST", "/api/v1/gps/prices", map[string]any{"plan": plan, "amount": amount, "validFrom": from, "reason": "سعر الموسم"}, why)
	}
	price(400, "y1", 150000, day(-1), "TestRule_3_1_NoBackdatedPrice")
	price(201, "y1", 150000, day(0), "سعر السنوي")
	price(400, "y1", 160000, day(0), "TestRule_3_1_NoOverlap (نفس اليوم)")
	price(201, "y1", 170000, day(30), "سعر جديد بعد شهر")
	ps := e.Must(sellerTok, 200, "GET", "/api/v1/gps/prices", nil)["list"].([]any)
	if len(ps) != 2 || ps[1].(map[string]any)["validTo"] == nil {
		t.Errorf("TestRule_3_1_NewClosesOld: %v", ps)
	}
	if _, err := e.DB.Exec(`UPDATE gps_prices SET amount = 1`); err == nil {
		t.Error("TestRule_3_1_PriceImmutable")
	}

	// ── ٢.١ البيع باسم اللي سجّله ──
	reqDev := func(tok string, want int, body map[string]any, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/gps/requests/devices", body)
		if code != want {
			t.Fatalf("%s: %d %v", why, code, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	reqDev(sellerTok, 400, map[string]any{"customerId": "00000000-0000-0000-0000-000000000000", "kind": "device_sim", "plan": "y1"}, "زبون مو موجود")
	reqDev(sellerTok, 400, map[string]any{"customerId": cust, "kind": "x", "plan": "y1"}, "نوع شراء غلط")
	reqDev(sellerTok, 400, map[string]any{"customerId": cust, "kind": "device_sim", "plan": "y1", "soldBy": admin}, "TestRule_2_1_NoPickingSeller (حقل البايع مرفوض)")
	d1 := reqDev(sellerTok, 201, map[string]any{"customerId": cust, "kind": "device_sim", "plan": "y1"}, "بيع")
	d2 := reqDev(sellerTok, 201, map[string]any{"customerId": cust2, "kind": "device_sim", "plan": "m3"}, "بيع ثاني")
	d3 := reqDev(sellerTok, 201, map[string]any{"customerId": cust2, "kind": "device_only", "plan": "m6"}, "جهاز بس")
	var soldBy string
	e.DB.QueryRow(`SELECT sold_by FROM gps_devices WHERE id = $1`, d1).Scan(&soldBy)
	if soldBy != seller {
		t.Errorf("TestRule_2_1_SoldByRequester: %s", soldBy)
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'طلب جهاز GPS%'`, admin).Scan(&n)
	if n != 3 {
		t.Errorf("المسؤول يتبلّغ بالطلب: %d", n)
	}

	// ── ٤.٣ الشرائح ──
	sim := func(num string) string {
		return e.Must(adminTok, 201, "POST", "/api/v1/gps/sims", map[string]any{"number": num, "operator": "zain"})["id"].(string)
	}
	s1, s2 := sim("07801000001"), sim("07801000002")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/sims", map[string]any{"number": "07801000001", "operator": "zain"}, "رقم مكرر")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/sims", map[string]any{"number": "123", "operator": "zain"}, "رقم غلط")

	// ── ٢.٢ فحص ← تفعيل ← تسليم ──
	adv := func(id string, want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(adminTok, want, "POST", "/api/v1/gps/devices/"+id+"/advance", body, why)
	}
	adv(d1, 400, map[string]any{"to": "activated", "deviceNo": "IMEI-1", "simId": s1}, "TestRule_2_2_StepsInOrder (تفعيل قبل الفحص)")
	adv(d1, 200, map[string]any{"to": "checked"}, "فحص")
	adv(d1, 400, map[string]any{"to": "activated", "simId": s1}, "التفعيل بلا رقم جهاز")
	adv(d1, 400, map[string]any{"to": "activated", "deviceNo": "IMEI-1"}, "جهاز ويا شريحة بلا شريحة")
	adv(d1, 200, map[string]any{"to": "activated", "deviceNo": "IMEI-1", "simId": s1}, "تفعيل")
	adv(d2, 200, map[string]any{"to": "checked"}, "فحص الثاني")
	adv(d2, 400, map[string]any{"to": "activated", "deviceNo": "IMEI-2", "simId": s1}, "TestRule_2_3_SimAvailableOnly (مستعملة)")
	adv(d2, 400, map[string]any{"to": "activated", "deviceNo": "imei-1 ", "simId": s2}, "رقم جهاز مكرر")
	adv(d2, 200, map[string]any{"to": "activated", "deviceNo": "IMEI-2", "simId": s2}, "تفعيل الثاني")
	adv(d1, 200, map[string]any{"to": "delivered"}, "تسليم")
	d, _ := svc.DeviceByID(ctx, d1)
	if d.SubStart == nil || !d.SubStart.Equal(today) || !d.SubEnd.Equal(today.AddDate(0, 0, 365)) {
		t.Errorf("TestRule_2_2_SubscriptionFromDelivery: %v %v", d.SubStart, d.SubEnd)
	}
	// الإلغاء: الشريحة ترجع متوفرة، والمسلّم ما ينلغي
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/devices/"+d1+"/cancel", map[string]any{"reason": "غلط"}, "المسلّم ما ينلغي")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/devices/"+d2+"/cancel", map[string]any{}, "إلغاء بلا سبب")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/devices/"+d2+"/cancel", map[string]any{"reason": "الزبون تراجع"})
	var st string
	e.DB.QueryRow(`SELECT status FROM gps_sims WHERE id = $1`, s2).Scan(&st)
	if st != "available" {
		t.Errorf("TestRule_2_3_CancelFreesSim: %s", st)
	}
	adv(d3, 200, map[string]any{"to": "checked"}, "")
	adv(d3, 200, map[string]any{"to": "activated", "deviceNo": "IMEI-3"}, "جهاز بس بلا شريحة")
	adv(d3, 200, map[string]any{"to": "delivered"}, "")

	// ── تكاليف الشد (12-10): بعد التفعيل بس، موظف فعّال، كلفة مو سالبة، مو بالمستقبل؛ التصحيح يبدّل؛ التقرير شهر × كادر ──
	inst := func(id string, want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(adminTok, want, "POST", "/api/v1/gps/devices/"+id+"/install", body, why)
	}
	iday := apptest.Day(0)
	inst(d2, 400, map[string]any{"installerId": admin, "installedOn": iday, "cost": 5000}, "TestFix_Install_AfterActivation (الملغي)")
	inst(d1, 400, map[string]any{"installerId": admin, "installedOn": iday, "cost": -1}, "TestFix_Install_CostPositive")
	inst(d1, 400, map[string]any{"installerId": admin, "installedOn": apptest.Day(3), "cost": 5000}, "TestFix_Install_NotFuture")
	inst(d1, 400, map[string]any{"installerId": "00000000-0000-0000-0000-000000000000", "installedOn": iday, "cost": 5000}, "TestFix_Install_Staff")
	e.Expect(sellerTok, 404, "POST", "/api/v1/gps/devices/"+d1+"/install", map[string]any{"installerId": admin, "installedOn": iday, "cost": 5000}, "TestFix_Install_ManageOnly")
	inst(d1, 200, map[string]any{"installerId": admin, "installedOn": iday, "cost": 4000}, "")
	inst(d1, 200, map[string]any{"installerId": admin, "installedOn": iday, "cost": 5000}, "تصحيح")
	inst(d3, 200, map[string]any{"installerId": seller, "installedOn": iday, "cost": 7000, "note": "طريق بعيد"}, "")
	if dv, _ := svc.DeviceByID(ctx, d1); dv.Install == nil || dv.Install.Cost != 5000 {
		t.Errorf("TestFix_Install_Corrected: %+v", dv.Install)
	}
	e.Expect(adminTok, 404, "GET", "/api/v1/gps/install-costs", nil, "TestFix_InstallCosts_Finance")
	sum := e.Must(e.Owner, 200, "GET", "/api/v1/gps/install-costs", nil)
	if sum["grandTotal"].(float64) != 12000 || sum["totalInstalls"].(float64) != 2 || len(sum["byEmployee"].([]any)) != 2 || sum["monthCount"].(float64) != 1 {
		t.Errorf("TestFix_InstallCosts_Report: %v", sum)
	}
	if _, err := e.DB.Exec(`DELETE FROM gps_installs`); err == nil {
		t.Error("TestFix_Install_NoDelete")
	}

	// ── ٣.٢–٣.٣ التجديد ──
	renew := func(tok string, want int, dev, plan, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/gps/requests/renewals", map[string]any{"deviceId": dev, "plan": plan})
		if code != want {
			t.Fatalf("%s: %d %v", why, code, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	renew(sellerTok, 400, d2, "y1", "تجديد جهاز ملغي")
	r1 := renew(sellerTok, 201, d1, "m6", "تجديد")
	renew(sellerTok, 400, d1, "y1", "TestRule_3_2_OneOpenRenewal")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/renewals/"+r1+"/decide", map[string]any{"approve": true}, "TestRule_3_2_NeedsPrice (ماكو سعر 6 أشهر)")
	price(201, "m6", 90000, day(0), "سعر 6 أشهر")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/renewals/"+r1+"/decide", map[string]any{"approve": true})
	d, _ = svc.DeviceByID(ctx, d1)
	if want := today.AddDate(0, 0, 365+180); !d.SubEnd.Equal(want) || d.Plan != "m6" {
		t.Errorf("TestRule_3_2_ExtendsFromLaterEnd: %v (المتوقع %v)", d.SubEnd, want)
	}
	var paid int64
	e.DB.QueryRow(`SELECT price FROM gps_renewals WHERE id = $1`, r1).Scan(&paid)
	if paid != 90000 {
		t.Errorf("TestRule_3_3_PriceFixedAtApproval: %d", paid)
	}
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/renewals/"+r1+"/decide", map[string]any{"approve": false, "reason": "غلط"}, "محسوم")
	r2 := renew(sellerTok, 201, d1, "m3", "تجديد ثاني")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/renewals/"+r2+"/decide", map[string]any{"approve": false}, "رفض بلا سبب")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/renewals/"+r2+"/decide", map[string]any{"approve": false, "reason": "الزبون ما دفع"})
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'ان%تجديد%'`, seller).Scan(&n)
	if n != 2 {
		t.Errorf("البايع يتبلّغ بالقرار: %d", n)
	}
	if m := e.Must(sellerTok, 200, "GET", "/api/v1/gps/requests/mine", nil); len(m["devices"].([]any)) != 3 || len(m["renewals"].([]any)) != 2 {
		t.Errorf("طلباتي: %v", m)
	}
	if l := e.Must(sellerTok, 200, "GET", "/api/v1/gps/requests/lookup?q=07701112233", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("البحث بهاتف الزبون: %v", l)
	}
	if l := e.Must(sellerTok, 200, "GET", "/api/v1/gps/requests/lookup?q=GPS-00001", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_LookupPhoneOnly (الكود متسلسل وينحزر): %v", l)
	}

	// ── ٥ الصيانة ──
	mt := e.Must(sellerTok, 201, "POST", "/api/v1/gps/requests/maintenance", map[string]any{"deviceId": d1, "description": "الجهاز ما يرسل موقع"})["id"].(string)
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/maintenance/"+mt, map[string]any{"status": "done"}, "تم بلا شرح")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/maintenance/"+mt, map[string]any{"status": "done", "note": "تمام"}, "TestRule_5_1_InProgressFirst")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/maintenance/"+mt, map[string]any{"status": "in_progress"})
	e.Must(adminTok, 200, "POST", "/api/v1/gps/maintenance/"+mt, map[string]any{"status": "done", "note": "بدلنا الهوائي"})
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/maintenance/"+mt, map[string]any{"status": "in_progress"}, "المنجزة ما ترجع")

	// ── ٤ متابعة المنتهي: 40 يوم سماح ← اتصال ← رفض ← 40 يوم ← حرق ──
	// d1 (ويا شريحة s1) ينتهي قبل 10 أيام، وd3 (بلا شريحة) قبل 45 يوم
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.Exec(`UPDATE gps_devices SET sub_start = $2, sub_end = $3 WHERE id = $1`, d1, today.AddDate(-1, 0, -10), today.AddDate(0, 0, -10))
	tx.Exec(`UPDATE gps_devices SET sub_start = $2, sub_end = $3 WHERE id = $1`, d3, today.AddDate(0, -8, 0), today.AddDate(0, 0, -45))
	tx.Commit()
	stages := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range e.Must(qualTok, 200, "GET", "/api/v1/gps/followup?stage=all", nil)["list"].([]any) {
			out[x.(map[string]any)["id"].(string)] = x.(map[string]any)
		}
		return out
	}
	sg := stages()
	if sg[d1]["stage"] != "grace" || sg[d1]["nextIn"].(float64) != 30 || sg[d3]["stage"] != "call_due" {
		t.Errorf("TestRule_4_1_GraceThenCallDue: %v / %v", sg[d1], sg[d3])
	}
	if r, err := svc.Sweep(ctx); err != nil || r.CallDue != 1 || r.BurnDue != 0 {
		t.Errorf("TestRule_4_4_SweepCallDue: %v %v", r, err)
	}
	svc.Sweep(ctx)
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'اشتراك%اتصل بيه'`, qual).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_4_4_NotifyOnce: %d", n)
	}
	e.Expect(qualTok, 400, "POST", "/api/v1/gps/followup/"+d1, map[string]any{"outcome": "maybe"}, "نتيجة غلط")
	e.Expect(adminTok, 404, "POST", "/api/v1/gps/followup/"+d1, map[string]any{"outcome": "refused"}, "الاتصال للجودة")
	e.Expect(qualTok, 400, "POST", "/api/v1/gps/followup/"+d1, map[string]any{"outcome": "refused"}, "TestRule_4_1_NoCallInGrace")
	// d1 يعبر السماح (منتهي من 45 يوم)
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.Exec(`UPDATE gps_devices SET sub_start = $2, sub_end = $3 WHERE id = $1`, d1, today.AddDate(-1, 0, -45), today.AddDate(0, 0, -45))
	tx.Commit()
	e.Must(qualTok, 201, "POST", "/api/v1/gps/followup/"+d1, map[string]any{"outcome": "refused", "note": "ما يحتاجه"})
	e.Must(qualTok, 201, "POST", "/api/v1/gps/followup/"+d1, map[string]any{"outcome": "no_answer"})
	e.Must(qualTok, 201, "POST", "/api/v1/gps/followup/"+d3, map[string]any{"outcome": "refused"})
	sg = stages()
	if sg[d1]["stage"] != "waiting" || sg[d1]["nextIn"].(float64) != 40 || sg[d3]["stage"] != "resolved" {
		t.Errorf("TestRule_4_2_RefusedWaits (و«ما رد» بعده ما يمحيه، والجهاز بلا شريحة محسوم): %v / %v", sg[d1]["stage"], sg[d3]["stage"])
	}
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/sims/"+s1+"/burn", nil, "TestRule_4_2_NoEarlyBurn")
	now = now.AddDate(0, 0, 40)
	if r, _ := svc.Sweep(ctx); r.BurnDue != 1 {
		t.Errorf("TestRule_4_2_BurnDueAfter40: %v", r)
	}
	e.DB.QueryRow(`SELECT status FROM gps_sims WHERE id = $1`, s1).Scan(&st)
	if st != "needs_burn" {
		t.Errorf("TestRule_4_3_NeedsBurn: %s", st)
	}
	// مراجعة 12-04: الزبون جدد بعد التأشير ← الشريحة ترجع مستعملة وما تنحرق
	rs := renew(sellerTok, 201, d1, "m6", "تجديد بعد التأشير")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/renewals/"+rs+"/decide", map[string]any{"approve": true})
	e.DB.QueryRow(`SELECT status FROM gps_sims WHERE id = $1`, s1).Scan(&st)
	if st != "in_use" {
		t.Errorf("TestRule_4_2_RenewalSavesSim: %s", st)
	}
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/sims/"+s1+"/burn", nil, "الشريحة المتجددة ما تنحرق")
	// ينتهي من جديد ويرفض قبل 41 يوم ← تنأشر وتنحرق
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	if _, err := tx.Exec(`UPDATE gps_devices SET sub_start = $2, sub_end = $3 WHERE id = $1`, d1, clock.Day(now).AddDate(-1, 0, -90), clock.Day(now).AddDate(0, 0, -90)); err != nil {
		t.Fatal(err)
	}
	tx.Exec(`INSERT INTO gps_followups (device_id, outcome, sub_end, by_id, at) VALUES ($1, 'refused', $2, $3, $4)`, d1, clock.Day(now).AddDate(0, 0, -90), qual, now.AddDate(0, 0, -41))
	tx.Commit()
	burnN := func() (n int) {
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE title LIKE '%تحتاج حرق%'`).Scan(&n)
		return
	}
	burnBefore := burnN()
	if r, _ := svc.Sweep(ctx); r.BurnDue != 1 {
		t.Errorf("التأشير الثاني: %v", r)
	}
	if burnN() <= burnBefore { // مراجعة 12-04 (ثانية): المفتاح چان بالشريحة بس فالتنبيه الثاني ينبلع
		t.Errorf("TestRule_4_4_SecondBurnNotifies: %d → %d", burnBefore, burnN())
	}
	e.Must(adminTok, 200, "POST", "/api/v1/gps/sims/"+s1+"/burn", nil)
	if _, err := e.DB.Exec(`UPDATE gps_sims SET status = 'available' WHERE id = $1`, s1); err == nil {
		t.Error("TestRule_4_3_BurnedFinal")
	}
	if sg = stages(); sg[d1]["stage"] != "resolved" {
		t.Errorf("المحروقة = محسوم: %v", sg[d1]["stage"])
	}

	// تجديد المنتهي (d3 منتهي من 85 يوم): يبدي من اليوم مو من النهاية القديمة، وبسعر اليوم (السعر الجديد بعد شهر)
	r3 := renew(sellerTok, 201, d3, "y1", "تجديد المنتهي")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/renewals/"+r3+"/decide", map[string]any{"approve": true})
	d, _ = svc.DeviceByID(ctx, d3)
	if want := clock.Day(now).AddDate(0, 0, 365); !d.SubEnd.Equal(want) {
		t.Errorf("TestRule_3_2_ExpiredRenewsFromToday: %v (المتوقع %v)", d.SubEnd, want)
	}
	e.DB.QueryRow(`SELECT price FROM gps_renewals WHERE id = $1`, r3).Scan(&paid)
	if paid != 170000 {
		t.Errorf("TestRule_3_1_PriceByDate (سعر يوم الموافقة): %d", paid)
	}

	// المحروقة ما تتجدد
	rb := renew(sellerTok, 201, d1, "y1", "تجديد جهاز شريحته محروقة")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/renewals/"+rb+"/decide", map[string]any{"approve": true}, "TestRule_4_3_BurnedNoRenewal")
	e.Must(adminTok, 200, "POST", "/api/v1/gps/renewals/"+rb+"/decide", map[string]any{"approve": false, "reason": "يحتاج شريحة جديدة"})
	// مراجعة 12-04: إرجاع شريحة جهاز منتهي (چانت الـCHECK تمنعه)
	d4 := reqDev(sellerTok, 201, map[string]any{"customerId": cust, "kind": "device_sim", "plan": "m3"}, "جهاز رابع")
	adv(d4, 200, map[string]any{"to": "checked"}, "")
	adv(d4, 200, map[string]any{"to": "activated", "deviceNo": "IMEI-4", "simId": s2}, "")
	adv(d4, 200, map[string]any{"to": "delivered"}, "")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/sims/"+s2+"/release", map[string]any{"reason": "نرجعها"}, "جهازها شغّال")
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	if _, err := tx.Exec(`UPDATE gps_devices SET sub_start = $2, sub_end = $3 WHERE id = $1`, d4, clock.Day(now).AddDate(0, 0, -95), clock.Day(now).AddDate(0, 0, -5)); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	e.Must(adminTok, 200, "POST", "/api/v1/gps/sims/"+s2+"/release", map[string]any{"reason": "الزبون ما جدد"})
	e.DB.QueryRow(`SELECT status FROM gps_sims WHERE id = $1`, s2).Scan(&st)
	if st != "available" {
		t.Errorf("TestRule_4_3_ReleaseFromExpired: %s", st)
	}
	// مراجعة 12-04 (ثانية): جهاز «ويا شريحة» انفكت شريحته ما يتجدد بفلوس بلا شريحة
	r4 := renew(sellerTok, 201, d4, "y1", "تجديد جهاز بلا شريحة")
	e.Expect(adminTok, 400, "POST", "/api/v1/gps/renewals/"+r4+"/decide", map[string]any{"approve": true}, "TestRule_2_1_NoRenewalWithoutSim")

	// ── «شغلي اليوم»: البطاقة = المفتوح بالصفحات نفسها ──
	card := func(key string) (int, bool) {
		for _, it := range profile.TodayItems() {
			if it.Key == key {
				n, late, err := it.Count(ctx, e.DB, core.Actor{}, core.Scope{All: true})
				if err != nil {
					t.Fatal(err)
				}
				return n, late
			}
		}
		t.Fatalf("ماكو بطاقة %s", key)
		return 0, false
	}
	openDev, _ := svc.Devices(ctx, "open", "")
	pend, _ := svc.Renewals(ctx, "pending")
	var maint int
	e.DB.QueryRow(`SELECT count(*) FROM gps_maintenance WHERE status <> 'done'`).Scan(&maint)
	if n, _ := card("gps_open"); n != len(openDev)+len(pend)+maint || n == 0 {
		t.Errorf("TestToday_GPSOpen: %d ≠ %d+%d+%d", n, len(openDev), len(pend), maint)
	}
	exp, _ := svc.Expired(ctx, "")
	want, burn := 0, false
	for _, x := range exp {
		if x.Stage == gps.StageCallDue || x.Stage == gps.StageBurnDue {
			want++
		}
		burn = burn || x.Stage == gps.StageBurnDue
	}
	if n, late := card("gps_followup"); n != want || late != burn {
		t.Errorf("TestToday_GPSFollowup: %d/%v ≠ %d/%v", n, late, want, burn)
	}

	// ── عدد أجهزة كل زبون (قائمة الزبائن): المسلّمة بس ──
	var someCust string
	var want2 int
	e.DB.QueryRow(`SELECT customer_id, count(*) FILTER (WHERE status = 'delivered') FROM gps_devices GROUP BY customer_id ORDER BY count(*) DESC LIMIT 1`).Scan(&someCust, &want2)
	if got, err := svc.DeviceCounts(ctx, []string{someCust}); err != nil || got[someCust] != want2 {
		t.Errorf("TestDeviceCounts: %v ≠ %d (%v)", got, want2, err)
	}

	// المكرر المدموج: أجهزته تنحسب للأصلي
	var other string
	var otherN int
	if e.DB.QueryRow(`SELECT customer_id, count(*) FROM gps_devices WHERE status = 'delivered' AND customer_id <> $1 GROUP BY customer_id LIMIT 1`, someCust).Scan(&other, &otherN) == nil {
		if _, err := e.DB.Exec(`UPDATE customers SET merged_into = $1 WHERE id = $2`, someCust, other); err != nil {
			t.Fatal(err)
		}
		if got, _ := svc.DeviceCounts(ctx, []string{someCust}); got[someCust] != want2+otherN {
			t.Errorf("TestDeviceCounts_Merged: %v ≠ %d", got, want2+otherN)
		}
	} else {
		t.Log("ماكو زبون ثاني بجهاز — فحص الدمج انتخطى")
	}

	// ── ماكو حذف ──
	for _, q := range []string{`DELETE FROM gps_devices`, `DELETE FROM gps_sims`, `DELETE FROM gps_prices`, `UPDATE gps_followups SET note = 'x'`, `DELETE FROM gps_renewals`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_NoDelete: %s", q)
		}
	}
	var audits int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'gps.%'`).Scan(&audits)
	if audits < 15 {
		t.Errorf("كل تغيير ينسجل: %d", audits)
	}
}
