package core

import (
	"context"
	"net/http"
)

// Decision نتيجة المحرك. Reason رمز قصير للسجل والاختبارات، مو رسالة للمستخدم.
type Decision struct {
	Allow  bool
	Reason string
}

func Deny(reason string) Decision { return Decision{Reason: reason} }
func Permit(reason string) Decision {
	return Decision{Allow: true, Reason: reason}
}

// Authorizer المحرك. التطبيق authz يكتبه (المنصب ← الدور ← الصلاحية بنطاق).
// لحد ما ينكتب، DenyAll هو الافتراضي: كلشي مرفوض إلا العام والمالك.
type Authorizer interface {
	Authorize(ctx context.Context, a Actor, code Action, r *http.Request) Decision
}

type DenyAll struct{}

func (DenyAll) Authorize(context.Context, Actor, Action, *http.Request) Decision {
	return Deny("no_engine")
}

// Recorder يسجل الرفض (التطبيق audit). nil = ما يسجل.
type Recorder interface {
	Denied(ctx context.Context, a Actor, code Action, reason string, r *http.Request)
}
