package oldui_test

import (
	"testing"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// المشتريات من الشاشة القديمة: الطلب ينكتب بـv2، و«تم التوفير» = تسعير ← موافقة ← «تم» ويا تقييم المورد.
func TestOldUIProcurement(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		purchasing.Mount(rt, purchasing.New(e.DB, wf))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, r string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	}
	buyer, buyerTok := e.Staff("buyer", "مشتريات")
	_, techTok := e.Staff("tech", "فني")
	_, otherTok := e.Staff("other", "موظف ثاني")
	grant(buyer, role("buy", "purchasing.handle", "purchasing.suppliers_company"))
	u := e.Unit("supply")
	pos := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["supply"], "kindCode": "technician", "code": "buyer", "nameAr": "مشتريات", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": buyer, "positionId": pos, "startDate": apptest.Day(0)})
	sup := e.Must(buyerTok, 201, "POST", "/api/v1/old/suppliers", map[string]any{"companyName": "مخزن (تجربة)", "phone": "07700000001"})["id"].(string)
	e.DB.Exec(`UPDATE suppliers SET status = 'active' WHERE id = $1`, sup) // كأن موافقة المورد الجديد مشت

	req := e.Must(techTok, 200, "POST", "/api/v1/old/procurement", map[string]any{"requestedById": "x", "requestType": "PERSONAL_SUPPLY",
		"items": []any{map[string]any{"productName": "كيبل شبكة", "quantity": 3, "model": "Cat6", "unitPrice": nil}}})
	id := req["id"].(string)
	if req["status"] != "PENDING" || len(req["items"].([]any)) != 1 {
		t.Fatalf("create: %v", req)
	}
	if l := e.Must(otherTok, 200, "GET", "/api/v1/old/procurement", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_OldUI_ProcurementOwnOnly: %v", l)
	}
	if l := e.Must(techTok, 200, "GET", "/api/v1/old/procurement", nil)["list"].([]any); len(l) != 1 {
		t.Fatalf("mine: %v", l)
	}
	e.Expect(techTok, 404, "PUT", "/api/v1/old/procurement/"+id+"/fulfill", map[string]any{"supplierId": sup}, "TestRule_OldUI_ProcurementNeedsV2")
	line := req["items"].([]any)[0].(map[string]any)["id"].(string)
	// الجديد: «تم التوفير» يسعّر ويروح للموافقة
	f := e.Must(buyerTok, 200, "PUT", "/api/v1/old/procurement/"+id+"/fulfill", map[string]any{"supplierId": sup, "items": []any{map[string]any{"id": line, "unitPrice": 1500, "fulfilled": true}}})
	if f["v2Status"] != "approval" || f["v2NeedsReview"] != false {
		t.Fatalf("TestRule_OldUI_FulfillPricesFirst: %v", f)
	}
	e.DB.Exec(`UPDATE material_requests SET status = 'buying' WHERE id = $1`, id) // كأن الموافقة مشت (المحرك متفحص بتطبيقه)
	e.Expect(buyerTok, 400, "POST", "/api/v1/old/procurement/"+id+"/review", map[string]any{"price": 5, "quality": 5, "speed": 5, "punctuality": 5, "dealing": 5}, "")
	f = e.Must(buyerTok, 200, "PUT", "/api/v1/old/procurement/"+id+"/fulfill", map[string]any{"supplierId": sup, "items": []any{map[string]any{"id": line, "unitPrice": 1400, "fulfilled": true}}})
	if f["v2NeedsReview"] != true {
		t.Fatalf("buying: %v", f)
	}
	e.Must(buyerTok, 200, "POST", "/api/v1/old/procurement/"+id+"/review", map[string]any{"price": 4, "quality": 5, "speed": 5, "punctuality": 4, "dealing": 5})
	var st string
	e.DB.QueryRow(`SELECT status FROM material_requests WHERE id = $1`, id).Scan(&st)
	if st != "done" {
		t.Fatalf("TestRule_OldUI_ReviewMarksDone: %s", st)
	}
	s := e.Must(buyerTok, 200, "GET", "/api/v1/old/procurement/stats", nil)
	if s["totalSpent"].(float64) != 4200 || s["fulfilledCount"].(float64) != 1 {
		t.Errorf("TestRule_OldUI_SpentIsActual: %v", s)
	}
}
