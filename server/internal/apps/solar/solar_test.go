package solar_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/solar"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/SOLAR.md — المرحلة أ: الاستفسار.
func TestSolarInquiries(t *testing.T) {
	now := time.Now()
	var svc *solar.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = solar.New(e.DB)
		svc.Now = func() time.Time { return now }
		solar.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	day := clock.Format(clock.Day(now))
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day, "reason": "اختبار الشمسية"})
	}
	sales, salesTok := e.Staff("sales", "مبيعات")
	sales2, sales2Tok := e.Staff("sales2", "مبيعات ثاني")
	tech, techTok := e.Staff("tech", "تقني")
	tech2, tech2Tok := e.Staff("tech2", "تقني ثاني")
	q, qTok := e.Staff("quality", "أبو الجودة")
	_, nobodyTok := e.Staff("nobody", "بلا صلاحية")
	intake := role("sol_in", "solar.inquiry")
	grant(sales, intake)
	grant(sales2, intake)
	techR := role("sol_tech", "solar.tech")
	grant(tech, techR)
	grant(tech2, techR)
	grant(q, role("sol_q", "solar.verify"))
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'solar'`, acc).Scan(&n)
		return n
	}

	// ── ٤ الإعدادات: المالك بس (GlobalOnly)، والأرقام صحيحة ──
	e.Expect(techTok, 404, "PUT", "/api/v1/solar/settings", map[string]any{}, "TestRule_5_SettingsOnly")
	e.Expect(O, 400, "PUT", "/api/v1/solar/settings", map[string]any{"appliances": []any{map[string]any{"name": "مكيف", "minKw": 3, "maxKw": 1}}}, "الأقل أكثر من الأكثر")
	e.Must(O, 200, "PUT", "/api/v1/solar/settings", map[string]any{
		"appliances": []any{map[string]any{"name": "مكيف", "minKw": 1.5, "maxKw": 2}, map[string]any{"name": "ثلاجة", "minKw": 0.2, "maxKw": 0.4}},
		"bands":      []any{map[string]any{"kw": 5, "economy": 4000000, "mid": 5000000, "high": 6500000}, map[string]any{"kw": 3, "economy": 2500000, "mid": 3000000, "high": 4000000}, map[string]any{"kw": 10, "economy": 8000000, "mid": 9500000, "high": 12000000}},
	})

	// ── ١.٢ التقدير بالسيرفر: 2 مكيف + 1 ثلاجة = 3.2–4.4 كيلو واط ← حجم 5 (أقرب أكبر) ──
	est := e.Must(salesTok, 200, "POST", "/api/v1/me/solar/estimate", map[string]any{"appliances": []any{map[string]any{"type": "مكيف", "count": 2}, map[string]any{"type": "ثلاجة", "count": 1}}})
	if est["minKw"] != 3.2 || est["maxKw"] != 4.4 {
		t.Errorf("TestRule_1_2_SizeFromAppliances: %v–%v", est["minKw"], est["maxKw"])
	}
	tiers := est["tiers"].([]any)
	if len(tiers) != 3 || tiers[0].(map[string]any)["min"] != 4000000.0 || tiers[2].(map[string]any)["max"] != 6500000.0 {
		t.Errorf("TestRule_1_2_TiersNearestBigger: %v", tiers)
	}
	e.Expect(nobodyTok, 404, "POST", "/api/v1/me/solar/estimate", map[string]any{}, "TestRule_5_NoPermission404")

	// ── ١.١ / ١.٣ التسجيل ووين يروح ──
	create := func(tok string, want int, body map[string]any, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/solar/inquiries", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	create(salesTok, 400, map[string]any{"customerName": "علي", "phone": "123"}, "رقم غلط")
	create(salesTok, 400, map[string]any{"customerName": "علي", "phone": "07701234567", "intake": map[string]any{"usage": "sometimes"}}, "استعمال مو معروف")
	t0 := notes(tech)
	a := create(salesTok, 201, map[string]any{"customerName": "زبون أول", "phone": "+964 770 123 4567", "intake": map[string]any{"usage": "day_night", "appliances": []any{map[string]any{"type": "مكيف", "count": 2}}}}, "عادي ← التقنيين")
	if notes(tech) != t0+1 || notes(q) != 0 {
		t.Errorf("TestRule_1_3_DefaultToTechs: تقني %d جودة %d", notes(tech)-t0, notes(q))
	}
	q0 := notes(q)
	b := create(sales2Tok, 201, map[string]any{"customerName": "زبون ثاني", "phone": "07801234567", "answered": true}, "جاوبه ← الجودة")
	if notes(q) != q0+1 {
		t.Error("TestRule_1_3_AnsweredToQuality")
	}
	create(salesTok, 400, map[string]any{"customerName": "زبون", "phone": "07701234567", "siteVisitAt": now.Add(-3 * time.Hour).Format(time.RFC3339)}, "كشف بوقت فات")
	c := create(salesTok, 201, map[string]any{"customerName": "زبون ثالث", "phone": "07701112222", "siteVisitAt": now.Add(48 * time.Hour).Format(time.RFC3339)}, "كشف ← التقنيين")

	// ١.٤ المسجّل يشوف اللي سجّلها بس، والتقدير محفوظ
	mine := e.Must(salesTok, 200, "GET", "/api/v1/me/solar/inquiries", nil)["list"].([]any)
	if len(mine) != 2 {
		t.Errorf("TestRule_1_4_OwnOnly: %d", len(mine))
	}
	for _, x := range mine {
		if m := x.(map[string]any); m["id"] == a && (m["phone"] != "07701234567" || m["estMaxKw"] != 4.0) {
			t.Errorf("الرقم يتوحّد والتقدير ينحفظ: %v %v", m["phone"], m["estMaxKw"])
		}
	}
	e.Expect(salesTok, 404, "GET", "/api/v1/solar/inquiries", nil, "المسجّل يشوف الكل")

	// ── ٢ التقني: يستلم، وغيره ما ياخذه، والنتيجة ──
	e.Must(techTok, 200, "POST", "/api/v1/solar/inquiries/"+a+"/claim", nil)
	e.Expect(tech2Tok, 400, "POST", "/api/v1/solar/inquiries/"+a+"/claim", nil, "TestRule_2_1_ClaimOnce")
	e.Expect(tech2Tok, 404, "POST", "/api/v1/solar/inquiries/"+a+"/contact", map[string]any{"outcome": "no_answer"}, "تقني ثاني يسجّل")
	e.Expect(techTok, 400, "POST", "/api/v1/solar/inquiries/"+a+"/contact", map[string]any{"outcome": "wants_install", "note": "اي"}, "بلا شنو حچيتوا")
	q1 := notes(q)
	e.Must(techTok, 200, "POST", "/api/v1/solar/inquiries/"+a+"/contact", map[string]any{"outcome": "wants_install", "note": "يريد 5 كيلو للبيت", "quoteGiven": true, "quoteAmount": 5200000})
	if notes(q) != q1+1 {
		t.Error("TestRule_2_1_TechToQuality")
	}
	e.Expect(techTok, 404, "POST", "/api/v1/solar/inquiries/"+a+"/contact", map[string]any{"outcome": "no_answer"}, "نتيجة مرتين")

	// ── ٢.٢ المتأخر: 24 ساعة بلا تقني — بلا «جاوبه» و«كشف» — مرة وحدة ──
	d := create(salesTok, 201, map[string]any{"customerName": "زبون رابع", "phone": "07709998888"}, "عادي")
	now = now.Add(25 * time.Hour)
	if n, _ := svc.Sweep(ctx); n != 1 {
		t.Errorf("TestRule_2_2_Overdue: %d (المتوقع 1 — د بس؛ ب جاوبه، ج كشف، أ انتصل بيه)", n)
	}
	if n, _ := svc.Sweep(ctx); n != 0 {
		t.Error("TestRule_2_2_OverdueOnce")
	}
	_ = d

	// ── ٣ أبو الجودة: يسكّر، والمفارقة تنبّه المالك ──
	var ownerID string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&ownerID)
	o0 := notes(ownerID)
	e.Expect(qTok, 400, "POST", "/api/v1/solar/inquiries/"+a+"/verify", map[string]any{"reached": true, "techCalled": "no"}, "أسئلة ناقصة")
	e.Must(qTok, 200, "POST", "/api/v1/solar/inquiries/"+a+"/verify", map[string]any{"reached": true, "techCalled": "no", "intent": "wants_install", "gotQuote": "no", "quoteFair": "unsure"})
	if notes(ownerID) != o0+1 {
		t.Error("TestRule_3_2_MismatchToOwner")
	}
	e.Expect(qTok, 404, "POST", "/api/v1/solar/inquiries/"+a+"/verify", map[string]any{"reached": false}, "TestRule_3_1_ClosedFinal")
	e.Must(qTok, 200, "POST", "/api/v1/solar/inquiries/"+b+"/verify", map[string]any{"reached": false, "note": "ما رد"}) // قبل التقني
	e.Expect(techTok, 404, "POST", "/api/v1/solar/inquiries/"+b+"/contact", map[string]any{"outcome": "no_answer"}, "التقني بعد ما تسكّر")
	all := e.Must(qTok, 200, "GET", "/api/v1/solar/verify", nil)["list"].([]any)
	stage := map[string]any{}
	for _, x := range all {
		m := x.(map[string]any)
		stage[m["id"].(string)] = m["stage"]
		if m["id"] == a && m["mismatch"] != true {
			t.Error("المفارقة لازم تبين بالقائمة")
		}
	}
	if stage[a] != "closed" || stage[c] != "new" || stage[d] != "new" {
		t.Errorf("المراحل: %v", stage)
	}
	if _, err := e.DB.Exec(`UPDATE solar_inquiries SET q_note = 'x' WHERE id = $1`, a); err == nil {
		t.Error("TestRule_3_1_ClosedFinal (القاعدة)")
	}
	if _, err := e.DB.Exec(`DELETE FROM solar_inquiries WHERE id = $1`, c); err == nil {
		t.Error("ماكو حذف")
	}
}
