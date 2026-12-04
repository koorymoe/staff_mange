package customers_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestCustomers(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		customers.Mount(rt, customers.New(e.DB, wf))
	})
	O := e.Owner
	ctx := context.Background()

	// ── الهيكل حسب STRUCTURE: الحجوزات والتنسيق (الزبائن)، الإعلام والعلاقات (VIP) ──
	u := e.Unit("bookings", "media")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	bHead := pos(u["bookings"], "unit_manager", "b_head", 60, false)
	bMember := pos(u["bookings"], "coordinator", "b_member", 10, true)
	mHead := pos(u["media"], "unit_manager", "m_head", 60, false)
	mMember := pos(u["media"], "employee", "m_member", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	member := role("cust_member", "customers.view", "customers.manage", "customers.request_merge")
	head := role("cust_head", "customers.undo_merge")
	media := role("cust_vip", "customers.view", "customers.request_vip")
	for p, r := range map[string]string{bHead: member, bMember: member, mMember: media, mHead: media} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": bHead, "roleId": head, "scope": "unit"})

	ali, aliTok := e.Staff("ali", "علي")
	omar, omarTok := e.Staff("omar", "عمر")
	mona, monaTok := e.Staff("mona", "منى")
	layla, laylaTok := e.Staff("layla", "ليلى")
	for acc, p := range map[string]string{ali: bHead, omar: bMember, mona: mHead, layla: mMember} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}

	create := func(tok string, want int, body map[string]any, why string) map[string]any {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/customers", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		return out
	}

	// ── ٢.١ الاسم رباعي للشخص، والشركة + المسؤول ──
	create(omarTok, 400, map[string]any{"kind": "person", "name": "أحمد علي حسين", "phone": "07701234567"}, "اسم ثلاثي")
	create(omarTok, 400, map[string]any{"kind": "org", "name": "شركة النور", "phone": "07701234567"}, "شركة بلا مسؤول")
	create(omarTok, 400, map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "123"}, "هاتف غلط")
	create(laylaTok, 404, map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567"}, "الإعلام ما يضيف زبائن")
	c1 := create(omarTok, 201, map[string]any{"kind": "person", "name": "  أحمد  علي حسين كاظم ", "phone": "+964 770 123 4567",
		"address": map[string]string{"text": "قرب الجامع"}}, "زبون صحيح")
	if c1["code"] != "CUST-00001" || c1["phone"] != "07701234567" || c1["name"] != "أحمد علي حسين كاظم" {
		t.Errorf("٢.٢/٢.٣ الكود والهاتف الموحد والاسم المنظف: %v", c1)
	}
	org := create(omarTok, 201, map[string]any{"kind": "org", "name": "شركة النور", "contactName": "سعد", "phone": "07801112233"}, "شركة")
	if org["code"] != "CUST-00002" {
		t.Errorf("الكود الثاني: %v", org["code"])
	}

	// ── ٢.٢ الرقم ما يتكرر، والرسالة باسم صاحبه ──
	_, out := e.Call(omarTok, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "حسن علي حسين كاظم", "phone": "0770-123-4567"})
	if msg, _ := out["error"].(string); !strings.Contains(msg, "أحمد علي حسين كاظم") || !strings.Contains(msg, "CUST-00001") {
		t.Errorf("رسالة الرقم المكرر لازم باسم الزبون وكوده: %v", out)
	}
	create(omarTok, 400, map[string]any{"kind": "person", "name": "حسن علي حسين كاظم", "phone": "07901112222", "phone2": "07801112233"}, "الرقم الثاني لزبون ثاني")

	// ── البحث ──
	search := func(q string) []any {
		return e.Must(laylaTok, 200, "GET", "/api/v1/customers?q="+q, nil)["list"].([]any)
	}
	if len(search("1234567")) != 1 || len(search("أحمد")) != 1 || len(search("CUST-00002")) != 1 || len(search("")) != 2 {
		t.Error("البحث بالهاتف والاسم والكود")
	}
	// مراجعة 12-04 (ثانية): الرقم بالأرقام العربية أو بـ00964 مثل المحفوظ
	if len(search(url.QueryEscape("١٢٣٤٥٦٧"))) != 1 || len(search("009647701234567")) != 1 {
		t.Error("TestRule_Search_ArabicDigitsAnd00964")
	}

	// ── التعديل بالسجل ──
	id1 := c1["id"].(string)
	e.Must(omarTok, 200, "PUT", "/api/v1/customers/"+id1, map[string]any{"name": "أحمد علي حسين كاظم", "phone": "07701234567", "notes": "يفضّل المسا"})
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_id = $1 AND changes ? 'notes'`, id1).Scan(&n)
	if n != 1 {
		t.Error("التعديل ما انسجل ويا القديم والجديد")
	}

	// ── ٣ الدمج: طلب + موافقة رئيس الوحدة، المدموج ما ينحذف، ويرجع ──
	dup := create(omarTok, 201, map[string]any{"kind": "person", "name": "احمد علي حسين كاظم الربيعي", "phone": "07711111111"}, "مكرر")["id"].(string)
	e.Expect(laylaTok, 404, "POST", "/api/v1/customers/"+dup+"/merge", map[string]string{"into": id1, "reason": "نفس الشخص"}, "الإعلام يدمج")
	e.Expect(omarTok, 400, "POST", "/api/v1/customers/"+dup+"/merge", map[string]string{"into": dup, "reason": "نفسه"}, "دمج بنفسه")
	e.Must(omarTok, 201, "POST", "/api/v1/customers/"+dup+"/merge", map[string]string{"into": id1, "reason": "نفس الشخص بإملاء ثاني"})
	e.Expect(omarTok, 400, "POST", "/api/v1/customers/"+dup+"/merge", map[string]string{"into": id1, "reason": "مرة ثانية"}, "طلبين مفتوحين")
	decideFirst := func(tok, d, note string) {
		t.Helper()
		ts := e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
		if len(ts) == 0 {
			t.Fatal("ماكو طلب بانتظار القرار")
		}
		e.Must(tok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": d, "note": note})
	}
	decideFirst(aliTok, "approve", "")
	d := e.Must(omarTok, 200, "GET", "/api/v1/customers/"+dup, nil)
	if d["mergedInto"] != id1 || d["target"].(map[string]any)["code"] != "CUST-00001" {
		t.Fatalf("المكرر لازم يتأشر مدموج بالأصلي: %v", d["mergedInto"])
	}
	if len(search("07711111111")) != 0 || len(e.Must(omarTok, 200, "GET", "/api/v1/customers?q=07711111111&merged=1", nil)["list"].([]any)) != 1 {
		t.Error("المدموج ما يطلع بالبحث العادي، ويطلع إذا طلبته")
	}
	if fam, _ := customers.Family(ctx, e.DB, id1); len(fam) != 2 {
		t.Errorf("٣.٢ سجلات المكرر تنعرض للأصلي: %v", fam)
	}
	if customers.Check(ctx, e.DB, dup) == nil {
		t.Error("السجلات الجديدة ما تنكتب على المدموج")
	}
	var notes int
	e.DB.QueryRow(`SELECT count(*) FROM notifications n JOIN accounts a ON a.id = n.account_id WHERE a.is_owner AND n.category = 'customers'`).Scan(&notes)
	if notes != 1 {
		t.Error("المالك ما تبلّغ بالدمج")
	}
	other := create(omarTok, 201, map[string]any{"kind": "person", "name": "زيد علي حسين كاظم", "phone": "07722222222"}, "زبون ثالث")["id"].(string)
	e.Expect(omarTok, 400, "POST", "/api/v1/customers/"+other+"/merge", map[string]string{"into": dup, "reason": "بالمدموج"}, "دمج بمدموج")
	e.Expect(omarTok, 400, "POST", "/api/v1/customers/"+id1+"/merge", map[string]string{"into": other, "reason": "الأصلي بيه مدموجين"}, "دمج أصلي بيه مكررات")

	mid := d["merges"].([]any)[0].(map[string]any)["id"].(string)
	e.Expect(omarTok, 404, "POST", "/api/v1/customers/merges/"+mid+"/undo", map[string]string{"reason": "غلط"}, "العضو يفك الدمج")
	e.Expect(aliTok, 400, "POST", "/api/v1/customers/merges/"+mid+"/undo", map[string]string{}, "فك بلا سبب")
	e.Must(aliTok, 200, "POST", "/api/v1/customers/merges/"+mid+"/undo", map[string]string{"reason": "طلعوا شخصين"})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/customers/"+dup, nil); d["mergedInto"] != nil {
		t.Error("٣.٣ فك الدمج ما رجّعه")
	}
	if fam, _ := customers.Family(ctx, e.DB, id1); len(fam) != 1 {
		t.Error("بعد الفك سجلاته رجعتله")
	}
	e.Expect(aliTok, 404, "POST", "/api/v1/customers/merges/"+mid+"/undo", map[string]string{"reason": "مرة ثانية"}, "فك مرتين")

	// رفض الدمج ما يغيّر شي
	e.Must(omarTok, 201, "POST", "/api/v1/customers/"+dup+"/merge", map[string]string{"into": id1, "reason": "مرة ثانية"})
	decideFirst(aliTok, "reject", "مو نفس الشخص")
	if d := e.Must(omarTok, 200, "GET", "/api/v1/customers/"+dup, nil); d["mergedInto"] != nil {
		t.Error("الرفض دمج!")
	}

	// ── ٤ VIP: عضو الإعلام يقترح، رئيس الإعلام يوافق ──
	e.Expect(omarTok, 404, "POST", "/api/v1/customers/"+id1+"/vip", map[string]any{"add": true, "title": "محافظ", "reason": "مهم"}, "الحجوزات تقترح VIP")
	e.Expect(laylaTok, 400, "POST", "/api/v1/customers/"+id1+"/vip", map[string]any{"add": true, "reason": "مهم"}, "VIP بلا صفة")
	e.Expect(laylaTok, 400, "POST", "/api/v1/customers/"+id1+"/vip", map[string]any{"add": false, "reason": "شيل"}, "شيل VIP من مو VIP")
	e.Must(laylaTok, 201, "POST", "/api/v1/customers/"+id1+"/vip", map[string]any{"add": true, "title": "مدير عام بالمحافظة", "reason": "زبون مهم"})
	e.Expect(laylaTok, 400, "POST", "/api/v1/customers/"+id1+"/vip", map[string]any{"add": true, "title": "ثاني", "reason": "مرة ثانية"}, "طلبين")
	if c := e.Must(omarTok, 200, "GET", "/api/v1/customers/"+id1, nil); c["vip"] != false {
		t.Error("VIP قبل الموافقة")
	}
	decideFirst(monaTok, "approve", "")
	if vip, title, _ := customers.IsVIP(ctx, e.DB, id1); !vip || title != "مدير عام بالمحافظة" {
		t.Errorf("بعد الموافقة: %v %q", vip, title)
	}
	e.Must(laylaTok, 201, "POST", "/api/v1/customers/"+id1+"/vip", map[string]any{"add": false, "reason": "ترك المنصب"})
	decideFirst(monaTok, "approve", "")
	if vip, _, _ := customers.IsVIP(ctx, e.DB, id1); vip {
		t.Error("الشيل ما صار")
	}

	// ── الإيقاف والقاعدة ──
	e.Expect(omarTok, 400, "POST", "/api/v1/customers/"+other+"/active", map[string]any{"active": false}, "إيقاف بلا سبب")
	e.Must(omarTok, 200, "POST", "/api/v1/customers/"+other+"/active", map[string]any{"active": false, "reason": "تسجيل غلط"})
	if customers.Check(ctx, e.DB, other) == nil {
		t.Error("الموقوف لازم ما ينقبل بسجل جديد")
	}
	for _, q := range []string{
		`DELETE FROM customers`,
		`UPDATE customers SET code = 'X' WHERE id = '` + id1 + `'`,
		`UPDATE customers SET merged_into = '` + id1 + `' WHERE id = '` + dup + `'; UPDATE customers SET merged_into = '` + dup + `' WHERE id = '` + other + `'`,
		`INSERT INTO customers (kind, name, phone) VALUES ('person', 'اسم ثنائي', '07733333333')`,
		`DELETE FROM customer_merges`,
		`UPDATE customer_vip_requests SET reason = 'تغيير'`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
}
