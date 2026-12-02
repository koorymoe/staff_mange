package settings_test

import (
	"context"
	"testing"

	"alamani/internal/apps/settings"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func init() {
	settings.RegisterList(settings.List{Kind: "test_reasons", App: "test", LabelAr: "أسباب للاختبار"})
}

func TestListsFlow(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { settings.Mount(rt, &settings.Service{DB: e.DB}) })
	O := e.Owner
	_, aliTok := e.Staff("ali", "علي")
	base := "/api/v1/settings/manage/test_reasons"

	e.Expect(O, 404, "POST", "/api/v1/settings/manage/no_such_list", map[string]any{"code": "x", "nameAr": "سبب"}, "قائمة مو مسجلة")
	e.Expect(O, 400, "POST", base, map[string]any{"code": "Bad Code", "nameAr": "سبب"}, "رمز غلط")
	e.Expect(O, 400, "POST", base, map[string]any{"code": "late", "nameAr": "x"}, "اسم قصير")
	late := e.Must(O, 201, "POST", base, map[string]any{"code": "late", "nameAr": "تأخر الزبون", "sortOrder": 1})["id"].(string)
	rain := e.Must(O, 201, "POST", base, map[string]any{"code": "rain", "nameAr": "مطر", "sortOrder": 2})["id"].(string)
	e.Expect(O, 400, "POST", base, map[string]any{"code": "late", "nameAr": "ثاني"}, "رمز مكرر")
	e.Expect(O, 400, "POST", base, map[string]any{"code": "late2", "nameAr": "تأخر الزبون"}, "اسم مكرر")

	// الموظف يشوف الفعالة (بيانات مرجعية)، بس ما يدير
	if l := e.Must(aliTok, 200, "GET", "/api/v1/settings/lists/test_reasons", nil)["list"].([]any); len(l) != 2 {
		t.Errorf("قائمة علي: %v", l)
	}
	e.Expect(aliTok, 404, "GET", base, nil, "علي يدير")
	e.Expect(aliTok, 404, "POST", base, map[string]any{"code": "x1", "nameAr": "سبب"}, "علي يضيف")
	e.Expect("", 401, "GET", "/api/v1/settings/lists/test_reasons", nil, "بلا دخول")

	// تعديل الاسم والإيقاف بسبب
	e.Must(O, 200, "PUT", base+"/"+late, map[string]any{"nameAr": "تأخر الزبون عن الموعد", "sortOrder": 3})
	e.Expect(O, 400, "POST", base+"/"+rain+"/active", map[string]any{"active": false}, "إيقاف بلا سبب")
	e.Must(O, 200, "POST", base+"/"+rain+"/active", map[string]any{"active": false, "reason": "ما يصير سبب تأجيل"})
	if l := e.Must(aliTok, 200, "GET", "/api/v1/settings/lists/test_reasons", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("الموقوف يطلع بالاختيار: %v", l)
	}
	if l := e.Must(O, 200, "GET", base, nil)["list"].([]any); len(l) != 2 {
		t.Errorf("الإدارة لازم تشوف الموقوف: %v", l)
	}
	e.Expect(O, 404, "PUT", base+"/not-an-id", map[string]any{"nameAr": "سبب", "sortOrder": 1}, "عنصر مو موجود")

	// Check للتطبيقات
	ctx := context.Background()
	if err := settings.Check(ctx, e.DB, "test_reasons", late); err != nil {
		t.Errorf("Check رفض عنصر فعال: %v", err)
	}
	if settings.Check(ctx, e.DB, "test_reasons", rain) == nil || settings.Check(ctx, e.DB, "other_list", late) == nil {
		t.Error("Check قبل موقوف أو من قائمة ثانية")
	}

	// التدقيق ويا القيم القديمة والجديدة
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'settings.manage' AND target_type = 'settings_item'`).Scan(&n)
	if n != 4 {
		t.Errorf("التدقيق: %d", n)
	}

	// القاعدة: ماكو حذف، والرمز ما يتغير
	if _, err := e.DB.Exec(`DELETE FROM settings_items WHERE id = $1`, late); err == nil {
		t.Error("حذف عبر")
	}
	if _, err := e.DB.Exec(`UPDATE settings_items SET code = 'other' WHERE id = $1`, late); err == nil {
		t.Error("تغيير الرمز عبر")
	}
}
