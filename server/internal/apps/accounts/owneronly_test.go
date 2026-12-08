package accounts_test

import (
	"context"
	"net/http"
	"testing"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/dbtest"
)

// allowAll محرك يقبل كلشي — يمثّل «منحة عامة» أعطاها المالك لموظف بالغلط.
type allowAll struct{}

func (allowAll) Authorize(context.Context, core.Actor, core.Action, *http.Request) core.Decision {
	return core.Permit("grant")
}

// قبول النظام 12-08 (STRUCTURE): «إضافة موظف، إيقاف موظف: للمالك بس — ما تدخل بأي منصب».
// قبل الإصلاح الفعلين GlobalOnly: منحة عامة أو دور منصب يفتحهن لرئيس الكوادر (201).
func TestAccept_People_AddStopStaffOwnerOnly(t *testing.T) {
	for _, c := range []core.Action{accounts.ActCreate, accounts.ActSetActive} {
		d, ok := core.Lookup(c)
		if !ok || !d.OwnerOnly {
			t.Errorf("%s لازم يكون للمالك بس (OwnerOnly)", c)
		}
	}
	conn := dbtest.Open(t)
	svc := accounts.New(conn)
	rt := core.NewRouter(allowAll{}, audit.Recorder{DB: conn})
	accounts.Mount(rt, svc)
	ctx := context.Background()
	if _, err := svc.EnsureOwner(ctx, "owner", "المالك", "Boss-pass-12345"); err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, srv: svc.Authenticate(rt), svc: svc}
	ot := e.login("owner", "Boss-pass-12345")
	code, out := e.do("POST", "/api/v1/accounts", ot, map[string]string{"username": "head.k", "displayName": "رئيس الكوادر", "password": "Head-pass-12345"})
	if code != 201 {
		t.Fatalf("المالك يفتح حساب: %d %v", code, out)
	}
	ht := e.login("head.k", "Head-pass-12345")
	if code, out := e.do("POST", "/api/v1/accounts", ht, map[string]string{"username": "by.head", "displayName": "حساب فتحه غير المالك", "password": "Some-pass-12345"}); code != 404 {
		t.Errorf("موظف بمنحة يفتح حساب: %d %v — لازم 404", code, out)
	}
	code, other := e.do("POST", "/api/v1/accounts", ot, map[string]string{"username": "emp.k", "displayName": "موظف", "password": "Emp-pass-123456"})
	if code != 201 {
		t.Fatalf("المالك يفتح حساب ثاني: %d %v", code, other)
	}
	id, _ := other["id"].(string)
	if code, out := e.do("POST", "/api/v1/accounts/"+id+"/active", ht, map[string]any{"active": false, "reason": "تجربة"}); code != 404 {
		t.Errorf("موظف بمنحة يوقف حساب: %d %v — لازم 404", code, out)
	}
}
