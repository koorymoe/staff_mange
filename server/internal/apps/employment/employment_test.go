package employment_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/employment"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/EMPLOYMENT.md — عقود الموظفين.
func TestEmploymentContracts(t *testing.T) {
	now := time.Now()
	var svc *employment.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = employment.New(e.DB)
		svc.Now = func() time.Time { return now }
		employment.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	hr, hrTok := e.Staff("emphr", "إداري الكوادر")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "emp", "nameAr": "العقود", "actions": []string{"employment.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": hr, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	u := e.Unit("u1")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	uh, uhTok := e.Staff("empunit", "منحة بنطاق وحدة")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": uh, "roleId": role, "scope": "unit", "unitId": u["u1"], "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	a, aTok := e.Staff("empa", "موظف أ")
	b, _ := e.Staff("empb", "موظف ب")
	c, _ := e.Staff("empc", "موظف ج")
	d, _ := e.Staff("empd", "موظف د")
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)
	status := func() map[string]string {
		out := map[string]string{}
		for _, x := range e.Must(hrTok, 200, "GET", "/api/v1/employment", nil)["list"].([]any) {
			m := x.(map[string]any)
			out[m["accountId"].(string)] = m["status"].(string)
		}
		return out
	}
	add := func(acc string, code int, kind, st, en, label string) string {
		body := map[string]any{"kind": kind, "startsOn": st, "endsOn": en}
		if code != 201 {
			e.Expect(hrTok, code, "POST", "/api/v1/employment/"+acc, body, label)
			return ""
		}
		return e.Must(hrTok, 201, "POST", "/api/v1/employment/"+acc, body)["id"].(string)
	}

	// ── ٤ الصلاحية: 404، والمالك مو بالقائمة ──
	e.Expect(aTok, 404, "GET", "/api/v1/employment", nil, "TestRule_4_NoAction404")
	e.Expect(uhTok, 404, "GET", "/api/v1/employment", nil, "TestRule_4_GlobalOnly")
	if _, in := status()[owner]; in {
		t.Error("TestRule_2_OwnerExcluded")
	}
	if s := status(); s[a] != "none" || s[hr] != "none" || s[uh] != "none" {
		t.Errorf("TestRule_2_None: %v", s)
	}
	add(owner, 404, "open", apptest.Day(-100), "", "TestRule_1_NoOwnerContract")

	// ── ١ التسجيل والتحقق ──
	add(a, 400, "fixed", apptest.Day(-300), "", "TestRule_1_FixedNeedsEnd")
	add(a, 400, "open", apptest.Day(-300), apptest.Day(10), "TestRule_1_OpenNoEnd")
	add(a, 400, "fixed", apptest.Day(0), apptest.Day(-1), "TestRule_1_EndAfterStart")
	add(a, 400, "salary", apptest.Day(0), apptest.Day(10), "TestRule_1_Kind")
	add(a, 400, "fixed", "1900-01-01", "9999-12-31", "TestFix_L55_StartTooOld")
	add(a, 400, "fixed", apptest.Day(0), "9999-12-31", "TestFix_L55_FixedTooLong")
	add(a, 400, "open", apptest.Day(500), "", "TestFix_L55_StartTooFar")
	c1 := add(a, 201, "fixed", apptest.Day(-340), apptest.Day(20), "")
	add(a, 400, "fixed", apptest.Day(20), apptest.Day(380), "TestRule_1_2_NoOverlap")
	add(b, 201, "probation", apptest.Day(-80), apptest.Day(-1), "")
	add(c, 201, "open", apptest.Day(-30), "", "")
	add(d, 201, "fixed", apptest.Day(-100), apptest.Day(5), "")
	if s := status(); s[a] != "expiring" || s[b] != "expired" || s[c] != "active" {
		t.Errorf("TestRule_2_Status: %v", s)
	}

	// ── ٣ التنبيه: مرة لكل تاريخ نهاية، للكوادر والمالك ──
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'employment'`, acc).Scan(&n)
		return n
	}
	ex, miss, err := svc.Sweep(ctx)
	if err != nil || ex != 2 || miss != 3 { // أ ود ينتهون؛ ب خلص + الكوادر واللي بنطاق وحدة بلا عقد
		t.Fatalf("TestRule_3_Sweep: %d %d %v", ex, miss, err)
	}
	h0, o0, a0 := notes(hr), notes(owner), notes(a)
	if h0 != 3 || o0 != 3 || a0 != 0 || notes(uh) != 0 {
		t.Errorf("TestRule_3_Recipients: الكوادر %d، المالك %d، الموظف %d، بنطاق وحدة %d", h0, o0, a0, notes(uh))
	}
	var hiD, hiA string
	e.DB.QueryRow(`SELECT priority FROM notifications WHERE account_id = $1 AND event_key LIKE 'employment:expiring:'||$2||':%'`, hr, d).Scan(&hiD)
	e.DB.QueryRow(`SELECT priority FROM notifications WHERE account_id = $1 AND event_key LIKE 'employment:expiring:'||$2||':%'`, hr, a).Scan(&hiA)
	if hiD != "high" || hiA != "normal" {
		t.Errorf("TestRule_3_WeekHigh: %q %q", hiD, hiA)
	}
	svc.Sweep(ctx)
	if notes(hr) != h0 {
		t.Error("TestRule_3_Once")
	}

	// ٣.١ بآخر أسبوع تنبيه «مهم» ثاني (مرة)
	svc.Now = func() time.Time { return now.AddDate(0, 0, 14) }
	svc.Sweep(ctx)
	svc.Sweep(ctx)
	var weekA int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND priority = 'high' AND event_key LIKE 'employment:expiring:'||$2||':%'`, hr, a).Scan(&weekA)
	if weekA != 1 {
		t.Errorf("TestRule_3_1_WeekAlert: %d", weekA)
	}
	svc.Now = func() time.Time { return now }

	// ── ١.٢ التجديد يبدي اليوم اللي بعده ← ساري ──
	add(a, 201, "fixed", apptest.Day(21), apptest.Day(385), "")
	if s := status(); s[a] != "active" {
		t.Errorf("TestRule_1_2_Renewed: %v", s[a])
	}

	// ── ١.٣ الإلغاء بسبب، ويبقى بالسجل ──
	e.Expect(hrTok, 400, "POST", "/api/v1/employment/contracts/"+c1+"/void", map[string]any{"reason": "غلط"}, "TestRule_1_3_ReasonRequired")
	e.Must(hrTok, 200, "POST", "/api/v1/employment/contracts/"+c1+"/void", map[string]any{"reason": "التاريخ انكتب غلط"})
	e.Expect(hrTok, 404, "POST", "/api/v1/employment/contracts/"+c1+"/void", map[string]any{"reason": "مرة ثانية"}, "TestRule_1_3_Once")
	if s := status(); s[a] != "upcoming" {
		t.Errorf("TestRule_2_Upcoming: %v", s[a])
	}
	h := e.Must(hrTok, 200, "GET", "/api/v1/employment/"+a, nil)["list"].([]any)
	if len(h) != 2 || h[1].(map[string]any)["voidReason"] != "التاريخ انكتب غلط" {
		t.Errorf("TestRule_1_3_History: %v", h)
	}
	add(a, 201, "fixed", apptest.Day(-340), apptest.Day(20), "") // بعد الإلغاء ينسجل الصح

	// ── ٢ عقد خلص وتجديده يبدي بعد فجوة = «خلص» مو «يبدي بعدين» ──
	add(b, 201, "fixed", apptest.Day(10), apptest.Day(200), "")
	if s := status(); s[b] != "expired" {
		t.Errorf("TestRule_2_GapIsExpired: %v", s[b])
	}

	// ── السجل ──
	if _, err := e.DB.Exec(`DELETE FROM employment_contracts WHERE id = $1`, c1); err == nil {
		t.Error("TestRule_NoDelete")
	}
	if _, err := e.DB.Exec(`UPDATE employment_contracts SET starts_on = starts_on - 1 WHERE account_id = $1 AND voided_at IS NULL`, c); err == nil {
		t.Error("TestRule_1_3_NoEdit")
	}
}
