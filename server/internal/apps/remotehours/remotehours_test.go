package remotehours_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/remotehours"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestRemoteHours(t *testing.T) {
	y, m, _ := time.Now().In(clock.Baghdad).Date()
	first := time.Date(y, m, 1, 0, 0, 0, 0, clock.Baghdad)
	now := first.AddDate(0, 0, 1).Add(10 * time.Hour) // يوم 2 الساعة 10
	month := first.Format("2006-01")
	var svc *remotehours.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = remotehours.New(e.DB)
		svc.Now = func() time.Time { return now }
		remotehours.Mount(rt, svc)
	})
	O := e.Owner
	u := e.Unit("cam")
	p := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["cam"], "kindCode": "technician", "code": "tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	omar, omarTok := e.Staff("omar", "عمر")
	_, zaidTok := e.Staff("zaid", "زيد")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": p, "startDate": apptest.Day(0)})
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "remote", "nameAr": "من البيت", "actions": []string{"remotehours.track"}})["id"].(string)

	// ٧.١ ما تنعطى بالمنصب: دور المنصب ما يفتحها
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": role, "scope": "self"})
	e.Expect(omarTok, 404, "GET", "/api/v1/me/remote", nil, "من المنصب — لازم ما تفتح")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": omar, "roleId": role, "scope": "self", "startDate": apptest.Day(0), "reason": "يشتغل من البيت"})
	e.Expect(zaidTok, 404, "GET", "/api/v1/me/remote", nil, "زيد بلا منحة")
	e.Expect(omarTok, 404, "GET", "/api/v1/remote", nil, "عمر يشوف الكل (للمالك بس)")

	mine := func() map[string]any { return e.Must(omarTok, 200, "GET", "/api/v1/me/remote?month="+month, nil) }
	sum := func() map[string]any { return mine()["summary"].(map[string]any) }
	if v := mine(); v["plan"] != nil || v["running"] != nil {
		t.Fatalf("البداية: %v", v)
	}

	// ── العدّاد ──
	e.Expect(omarTok, 400, "POST", "/api/v1/me/remote/stop", map[string]string{}, "إيقاف وهو مو شغال")
	e.Must(omarTok, 200, "POST", "/api/v1/me/remote/start", map[string]string{"note": "تقارير"})
	e.Expect(omarTok, 400, "POST", "/api/v1/me/remote/start", map[string]string{}, "تشغيل مرتين")
	now = now.Add(90 * time.Minute)
	if r := mine()["running"]; r == nil || r.(map[string]any)["hours"].(float64) != 1.5 {
		t.Errorf("الشغال يمشي لحظياً: %v", r)
	}
	now = now.Add(time.Hour)
	e.Must(omarTok, 200, "POST", "/api/v1/me/remote/stop", map[string]string{})
	if s := sum(); s["worked"].(float64) != 2.5 || s["pay"].(float64) != 0 {
		t.Errorf("ساعتين ونص بلا خطة: %v", s)
	}

	// ── الخطة (المالك بس — فلوس) ──
	plan := func(want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(O, want, "POST", "/api/v1/remote/accounts/"+omar+"/plan", body, why)
	}
	e.Expect(omarTok, 404, "POST", "/api/v1/remote/accounts/"+omar+"/plan", map[string]any{}, "عمر يحط خطته")
	plan(400, map[string]any{"requiredHours": 100, "hourlyRate": 5000, "from": first.AddDate(0, -1, 0).Format("2006-01"), "reason": "قديم"}, "خطة لشهر فات")
	plan(400, map[string]any{"requiredHours": 0, "hourlyRate": 5000, "from": month, "reason": "صفر"}, "ساعات صفر")
	plan(400, map[string]any{"requiredHours": 100, "hourlyRate": 5000, "from": month}, "بلا سبب")
	plan(201, map[string]any{"requiredHours": 100, "hourlyRate": 5000, "from": month, "reason": "اتفاق الشهر"}, "خطة")
	plan(400, map[string]any{"requiredHours": 80, "hourlyRate": 5000, "from": month, "reason": "مرة ثانية"}, "خطتين لنفس الشهر")
	if s := sum(); s["pay"].(float64) != 12500 || s["remaining"].(float64) != 97.5 || s["required"].(float64) != 100 {
		t.Errorf("بعد الخطة: %v", s)
	}

	// ── ٧.٣ السكّة: الجلسة اللي تعبر موعد السكّة تنحسب لحده بس ──
	last := first.AddDate(0, 1, -1).Add(22 * time.Hour) // آخر يوم بالشهر الساعة 10 بالليل
	now = last
	e.Must(omarTok, 200, "POST", "/api/v1/me/remote/start", map[string]string{})
	now = first.AddDate(0, 1, 0).Add(5 * time.Hour) // الشهر الجاي الساعة 5 الصبح (السكّة الافتراضية: يوم 1 الساعة 0)
	e.Must(omarTok, 200, "POST", "/api/v1/me/remote/stop", map[string]string{})
	v := mine()
	if v["summary"].(map[string]any)["worked"].(float64) != 4.5 || v["closed"] != true {
		t.Errorf("ساعتين لحد السكّة بس (المجموع 4.5): %v", v["summary"])
	}
	sessions := v["sessions"].([]any)
	if len(sessions) != 2 || sessions[1].(map[string]any)["endNote"] == nil {
		t.Errorf("الجلسة المسكّرة لازم بيها ملاحظة السكّة: %v", sessions)
	}

	// ── المالك يلغي جلسة (بسبب) ──
	sid := sessions[0].(map[string]any)["id"].(string)
	closedAt := now
	now = last.Add(time.Hour) // قبل السكّة
	e.Expect(O, 400, "POST", "/api/v1/remote/sessions/"+sid+"/void", map[string]string{}, "إلغاء بلا سبب")
	e.Must(O, 200, "POST", "/api/v1/remote/sessions/"+sid+"/void", map[string]string{"reason": "نسى العدّاد"})
	e.Expect(O, 404, "POST", "/api/v1/remote/sessions/"+sid+"/void", map[string]string{"reason": "مرة ثانية"}, "إلغاء الملغية")
	now = closedAt // مراجعة 12-04 (ثانية): بعد السكّة الكشف انحسب — ما تنلغي
	e.Expect(O, 400, "POST", "/api/v1/remote/sessions/"+sessions[1].(map[string]any)["id"].(string)+"/void", map[string]string{"reason": "بعد السكّة"}, "TestRule_7_3_NoVoidAfterClose")
	if s := sum(); s["worked"].(float64) != 2 || s["pay"].(float64) != 10000 {
		t.Errorf("بعد الإلغاء: %v", s)
	}
	ov := e.Must(O, 200, "GET", "/api/v1/remote?month="+month, nil)["list"].([]any)
	if len(ov) != 1 || ov[0].(map[string]any)["accountId"] != omar {
		t.Errorf("نظرة المالك: %v", ov)
	}
	if code, _ := e.Call(O, "GET", "/api/v1/remote/export?month="+month, nil); code != 200 {
		t.Errorf("الإكسل: %d", code)
	}
	if sh, err := svc.Export(context.Background(), month); err != nil || len(sh[1].Rows) != 2 {
		t.Errorf("ورقة الجلسات: %v %v", sh, err)
	}

	// ── موعد السكّة ──
	e.Expect(O, 400, "PUT", "/api/v1/remote/config", map[string]int{"closeDay": 30, "closeHour": 0}, "يوم 30")
	e.Must(O, 200, "PUT", "/api/v1/remote/config", map[string]int{"closeDay": 5, "closeHour": 23})

	// ── القاعدة ──
	for _, q := range []string{
		`DELETE FROM remote_sessions`,
		`UPDATE remote_sessions SET started_at = now() - interval '9 hours'`,
		`UPDATE remote_sessions SET ended_at = now() WHERE voided_at IS NULL`,
		`DELETE FROM remote_plans`,
		`UPDATE remote_plans SET hourly_rate = 1`,
		`DELETE FROM remote_config`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
}
