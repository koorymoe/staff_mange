package authz_test

import (
	"testing"
	"time"

	"alamani/internal/apps/authz"
	"alamani/internal/apptest"
	"alamani/internal/platform/clock"
)

// at وقت بتوقيت بغداد بتاريخ اليوم (حتى المنح «من اليوم» تبقى سارية).
func at(h, m int) time.Time {
	y, mo, d := time.Now().In(clock.Baghdad).Date()
	return time.Date(y, mo, d, h, m, 0, 0, clock.Baghdad)
}

func TestInWindow(t *testing.T) {
	mon := time.Date(2026, 11, 30, 0, 0, 0, 0, clock.Baghdad) // اثنين
	if mon.Weekday() != time.Monday {
		t.Fatal("التاريخ مو اثنين")
	}
	h := func(hh, mm int) time.Time {
		return mon.Add(time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute)
	}
	const monOnly, sunOnly = 1 << 1, 1 << 0
	for _, c := range []struct {
		why            string
		t              time.Time
		from, to, days int
		want           bool
	}{
		{"بالنص", h(10, 0), 8 * 60, 16 * 60, 0, true},
		{"البداية داخلة", h(8, 0), 8 * 60, 16 * 60, 0, true},
		{"النهاية مو داخلة", h(16, 0), 8 * 60, 16 * 60, 0, false},
		{"قبل", h(7, 59), 8 * 60, 16 * 60, 0, false},
		{"لحد نص الليل", h(23, 59), 16 * 60, 1440, 0, true},
		{"تعبر نص الليل — قبله", h(23, 0), 22 * 60, 6 * 60, 0, true},
		{"تعبر نص الليل — بعده", h(5, 0), 22 * 60, 6 * 60, 0, true},
		{"تعبر نص الليل — برّا", h(12, 0), 22 * 60, 6 * 60, 0, false},
		{"اليوم مسموح", h(10, 0), 8 * 60, 16 * 60, monOnly, true},
		{"اليوم مو مسموح", h(10, 0), 8 * 60, 16 * 60, sunOnly, false},
		// فجر الاثنين ضمن نوبة بدت ليلة الأحد = تحسب على الأحد
		{"بعد نص الليل يتبع يوم البداية", h(2, 0), 22 * 60, 6 * 60, sunOnly, true},
		{"بعد نص الليل مو يوم البداية", h(2, 0), 22 * 60, 6 * 60, monOnly, false},
		{"توقيت ثاني يتحول لبغداد", h(10, 0).UTC(), 8 * 60, 16 * 60, 0, true},
	} {
		if got := authz.InWindow(c.t, c.from, c.to, c.days); got != c.want {
			t.Errorf("%s: %v (المتوقع %v)", c.why, got, c.want)
		}
	}
}

func TestRoleTimeWindow(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	now := at(10, 0)
	e.Eng.Now = func() time.Time { return now }

	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "evening_hr", "nameAr": "موارد مسائي", "actions": []string{"accounts.list"}})["id"].(string)
	nour, tok := e.Staff("nour", "نور")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": role, "scope": "global", "startDate": apptest.Day(0), "reason": "تغطية المسائي"})
	list := func(want int, why string) {
		t.Helper()
		e.Expect(tok, want, "GET", "/api/v1/accounts", nil, why)
	}
	win := func(want int, w any, why string) {
		t.Helper()
		e.Expect(O, want, "POST", "/api/v1/authz/roles/"+role+"/window", map[string]any{"window": w}, why)
	}
	list(200, "بلا نافذة = طول الوقت")

	win(400, map[string]any{"from": "8:00", "to": "16:00"}, "صيغة غلط")
	win(400, map[string]any{"from": "08:00", "to": "08:00"}, "نفس الوقت")
	win(400, map[string]any{"from": "08:00", "to": "00:00"}, "نهاية صفر")
	win(400, map[string]any{"from": "24:00", "to": "02:00"}, "بداية 24")
	win(400, map[string]any{"from": "08:60", "to": "10:00"}, "دقيقة 60")
	win(400, map[string]any{"from": "08:00", "to": "16:00", "days": []int{7}}, "يوم 7")
	e.Expect(tok, 404, "POST", "/api/v1/authz/roles/"+role+"/window", map[string]any{"window": nil}, "موظف يغيّر النافذة")

	win(200, map[string]any{"from": "16:00", "to": "24:00"}, "نافذة مسائية")
	list(404, "الساعة 10 الصبح برّا النافذة")
	now = at(17, 30)
	list(200, "الساعة 5:30 العصر داخل النافذة")
	caps := e.Must(tok, 200, "GET", "/api/v1/me/capabilities", nil)["list"].([]any)
	found := false
	for _, c := range caps {
		found = found || c.(map[string]any)["action"] == "accounts.list"
	}
	if !found {
		t.Error("داخل النافذة: الصلاحية لازم تطلع بصلاحياتي")
	}

	// الأيام: كل الأيام عدا اليوم = مرفوض
	others := []int{}
	for d := 0; d < 7; d++ {
		if d != int(now.Weekday()) {
			others = append(others, d)
		}
	}
	win(200, map[string]any{"from": "16:00", "to": "24:00", "days": others}, "كل الأيام عدا اليوم")
	list(404, "اليوم مو من أيام الدور")

	win(200, map[string]any{"from": "22:00", "to": "06:00"}, "نوبة ليلية")
	list(404, "العصر برّا النوبة الليلية")
	now = at(23, 0)
	list(200, "الساعة 11 بالليل داخل النوبة")

	roles := e.Must(O, 200, "GET", "/api/v1/authz/roles", nil)["list"].([]any)
	w := roles[0].(map[string]any)["window"].(map[string]any)
	if w["from"] != "22:00" || w["to"] != "06:00" || len(w["days"].([]any)) != 0 {
		t.Errorf("النافذة بالقائمة: %v", w)
	}
	win(200, nil, "شيل النافذة")
	now = at(10, 0)
	list(200, "بعد ما انشالت: طول الوقت")

	if _, err := e.DB.Exec(`UPDATE authz_roles SET window_from = 60 WHERE id = $1`, role); err == nil {
		t.Error("القاعدة قبلت بداية بلا نهاية")
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_id = $1 AND changes ? 'window'`, role).Scan(&n)
	if n != 4 { // مسائية، الأيام، الليلية، الشيل
		t.Errorf("تغييرات النافذة بالسجل %d (المتوقع 4)", n)
	}
}
