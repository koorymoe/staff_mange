package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"staffmange-api/internal/middleware"
)

// المرحلة ١د: النطاق ينحسب مرة وحدة بالطلب، والمدير والمالك = الكل، والخطأ يضيّق.
func TestActorScope(t *testing.T) {
	req := func(role string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		ctx := context.WithValue(r.Context(), middleware.ContextEmployeeID, "e1")
		ctx = context.WithValue(ctx, middleware.ContextRole, role)
		return r.WithContext(ctx)
	}
	calls := 0
	scoper := func(id, perm string) (Scope, error) {
		calls++
		switch perm {
		case "bookings":
			return Scope{Units: map[string]bool{"ops.bookings": true}}, nil
		case "broken":
			return AllScope(), errors.New("x")
		}
		return AllScope(), nil
	}
	tech := resolveActor(req("TECHNICIAN"), fixedPerms{"bookings"}, nil, nil, scoper)
	s := tech.Scope("bookings")
	if s.All || !s.Units["ops.bookings"] || !s.Covers("e1", "ops.bookings", "") || s.Covers("e1", "sales", "e2") {
		t.Fatalf("نطاق الوحدة غلط: %+v", s)
	}
	tech.Scope("bookings")
	if calls != 1 {
		t.Fatalf("النطاق لازم ينحسب مرة وحدة بالطلب، انحسب %d", calls)
	}
	if b := tech.Scope("broken"); !b.Empty() {
		t.Fatal("خطأ بالحساب لازم يرجّع نطاقاً فاضياً")
	}
	admin := resolveActor(req("ADMIN"), fixedPerms{}, nil, nil, scoper)
	if !admin.Scope("bookings").All {
		t.Fatal("مدير النظام نطاقه الكل")
	}
	plain := resolveActor(req("TECHNICIAN"), fixedPerms{}, nil, nil, nil)
	if !plain.Scope("bookings").All {
		t.Fatal("بلا حاسبة نطاق = الكل (ما ينقص وصول أحد)")
	}
	var none *Actor
	if !none.Scope("bookings").Empty() {
		t.Fatal("بلا دخول = فاضي")
	}
	self := Scope{Self: true, Units: map[string]bool{}}
	if !self.Covers("e1", "", "e1") || self.Covers("e1", "", "e2") {
		t.Fatal("نطاق السجلات الشخصية غلط")
	}
	if got := (Scope{Units: map[string]bool{"b": true, "a": true}}).UnitIDs(); len(got) != 2 || got[0] != "a" {
		t.Fatalf("UnitIDs: %v", got)
	}
}
