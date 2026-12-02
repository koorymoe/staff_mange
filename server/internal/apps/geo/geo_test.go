package geo_test

import (
	"context"
	"strings"
	"testing"

	"alamani/internal/apps/geo"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestDivisionsAndLocalities(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { geo.Mount(rt, &geo.Service{DB: e.DB}) })
	O := e.Owner
	ctx := context.Background()

	// ── البيانات الرسمية انزرعت كاملة وبتسلسل صحيح ──
	var gov, dist, sub, orphan int
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE level = 0), count(*) FILTER (WHERE level = 1), count(*) FILTER (WHERE level = 2) FROM geo_divisions`).Scan(&gov, &dist, &sub)
	if gov != 18 || dist != 101 || sub != 294 {
		t.Errorf("المحافظات/الأقضية/النواحي = %d/%d/%d (المتوقع 18/101/294 من data/)", gov, dist, sub)
	}
	e.DB.QueryRow(`SELECT count(*) FROM geo_divisions c JOIN geo_divisions p ON p.code = c.parent_code WHERE p.level <> c.level - 1`).Scan(&orphan)
	if orphan != 0 {
		t.Errorf("%d تقسيم أبوه مو بالمستوى اللي فوگه", orphan)
	}

	_, tok := e.Staff("ali", "علي")
	e.Expect("", 401, "GET", "/api/v1/geo/divisions", nil, "بلا دخول")
	if n := len(e.Must(tok, 200, "GET", "/api/v1/geo/divisions", nil)["list"].([]any)); n != 18 {
		t.Errorf("المحافظات بالـAPI %d", n)
	}
	var bgd, karkh, other string
	e.DB.QueryRow(`SELECT code FROM geo_divisions WHERE level = 0 AND name_en ILIKE '%baghdad%'`).Scan(&bgd)
	e.DB.QueryRow(`SELECT code FROM geo_divisions WHERE parent_code = $1 ORDER BY code LIMIT 1`, bgd).Scan(&karkh)
	e.DB.QueryRow(`SELECT code FROM geo_divisions WHERE level = 1 AND parent_code <> $1 LIMIT 1`, bgd).Scan(&other)
	if bgd == "" || karkh == "" {
		t.Fatal("بغداد أو أقضيتها مو موجودة")
	}
	for _, d := range e.Must(tok, 200, "GET", "/api/v1/geo/divisions?parent="+bgd, nil)["list"].([]any) {
		if d.(map[string]any)["parentCode"] != bgd {
			t.Error("أقضية بغداد بيها قضاء مو من بغداد")
		}
	}

	// ── المناطق: تحت قضاء أو ناحية بس، وبصلاحية الشركة كلها ──
	e.Expect(tok, 404, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": karkh, "nameAr": "حي"}, "موظف بلا صلاحية")
	e.Expect(O, 400, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": bgd, "nameAr": "تحت محافظة"}, "منطقة تحت محافظة")
	e.Expect(O, 400, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": "IQG99Q01", "nameAr": "قضاء وهمي"}, "قضاء مو موجود")
	e.Expect(O, 400, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": karkh, "nameAr": "ح"}, "اسم قصير")
	loc := e.Must(O, 201, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": karkh, "nameAr": "  حي   الجامعة "})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": karkh, "nameAr": "حي الجامعة"}, "منطقة مكررة")
	if l := e.Must(tok, 200, "GET", "/api/v1/geo/localities?division="+karkh, nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["nameAr"] != "حي الجامعة" {
		t.Errorf("المناطق (والمسافات لازم تنظف): %v", l)
	}

	// ── فحص العنوان ──
	check := func(a geo.Address) error { return geo.CheckAddress(ctx, e.DB, a) }
	if err := check(geo.Address{GovernorateCode: bgd, DistrictCode: karkh, LocalityID: loc}); err != nil {
		t.Errorf("عنوان صحيح انرفض: %v", err)
	}
	for why, a := range map[string]geo.Address{
		"قضاء من محافظة ثانية": {GovernorateCode: bgd, DistrictCode: other},
		"قضاء بلا محافظة":      {DistrictCode: karkh},
		"منطقة من قضاء ثاني":   {GovernorateCode: bgd, DistrictCode: other, LocalityID: loc},
		"محافظة مو موجودة":     {GovernorateCode: "IQG99"},
	} {
		if check(a) == nil {
			t.Errorf("عنوان غلط انقبل: %s", why)
		}
	}

	// ── الإيقاف بسبب: تختفي من الاختيار وما تنقبل بعنوان، بس الإدارة تشوفها وترجعها ──
	stop := func(want int, id string, body map[string]any, why string) {
		t.Helper()
		e.Expect(O, want, "POST", "/api/v1/geo/localities/"+id+"/active", body, why)
	}
	stop(404, "not-a-uuid", map[string]any{"active": false, "reason": "تجربة"}, "رقم غلط")
	stop(400, loc, map[string]any{"active": false}, "إيقاف بلا سبب")
	stop(400, loc, map[string]any{"active": true}, "ترجيع منطقة فعالة")
	stop(200, loc, map[string]any{"active": false, "reason": "انضمت لحي ثاني"}, "إيقاف بسبب")
	stop(400, loc, map[string]any{"active": false, "reason": "مرة ثانية"}, "إيقاف الموقوفة")
	if l := e.Must(tok, 200, "GET", "/api/v1/geo/localities?division="+karkh, nil)["list"].([]any); len(l) != 0 {
		t.Error("الموقوفة بعدها تطلع بالاختيار")
	}
	if check(geo.Address{GovernorateCode: bgd, DistrictCode: karkh, LocalityID: loc}) == nil {
		t.Error("منطقة موقوفة انقبلت بعنوان")
	}
	e.Expect(tok, 404, "GET", "/api/v1/geo/localities/manage?division="+karkh, nil, "موظف بلا صلاحية يشوف الموقوفة")
	ml := e.Must(O, 200, "GET", "/api/v1/geo/localities/manage?division="+karkh, nil)["list"].([]any)
	if len(ml) != 1 || ml[0].(map[string]any)["active"] != false || ml[0].(map[string]any)["reason"] != "انضمت لحي ثاني" {
		t.Errorf("الإدارة لازم تشوف الموقوفة ويا سببها: %v", ml)
	}
	_, out := e.Call(O, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": karkh, "nameAr": "حي الجامعة"})
	if msg, _ := out["error"].(string); msg == "" || !strings.Contains(msg, "رجّعها") {
		t.Errorf("إضافة اسم موقوف لازم تگول رجّعها: %v", out)
	}
	stop(200, loc, map[string]any{"active": true}, "ترجيع")
	if l := e.Must(tok, 200, "GET", "/api/v1/geo/localities?division="+karkh, nil)["list"].([]any); len(l) != 1 {
		t.Error("بعد الترجيع ما رجعت")
	}
	if _, err := e.DB.Exec(`UPDATE geo_localities SET active = false WHERE id = $1`, loc); err == nil {
		t.Error("القاعدة قبلت إيقاف بلا سبب")
	}
	for _, bad := range []string{`DELETE FROM geo_localities`, `DELETE FROM geo_divisions WHERE code = '` + karkh + `'`} {
		if _, err := e.DB.Exec(bad); err == nil {
			t.Errorf("القاعدة قبلت: %s", bad)
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'geo.manage_localities' AND outcome = 'ok'`).Scan(&n)
	if n != 3 {
		t.Errorf("سجل المناطق %d (المتوقع 3: إضافة وإيقاف وترجيع)", n)
	}
}
