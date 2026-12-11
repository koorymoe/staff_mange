package core

import (
	"net/http"
	"sort"
)

// ═══ المرحلة ١د (12-10): نطاق البيانات على طريقة v2 — وضع الظل ═══
//
// بـv2 كل صلاحية إلها **نطاق**: الشركة كلها، أو وحدات معيّنة (وحدة المنصب وما تحتها)،
// أو سجلات الشخص نفسه. هنا البنية نفسها (Scope وScopeOf) جاهزة للمعالجات، لكن
// **ما يتطبق بعد على أي قائمة**: الوصول اليوم يبقى نفسه. تفعيل التفلتر قائمة قائمة
// قرار المالك (أي قائمة تنحصر بالوحدة)، والتقرير يبيّن له منو راح يتأثر قبل القرار.

// Scope شنو يغطي الشخص لصلاحية: الشركة كلها، أو وحدات (معرّفات وحدات أو إدارات)، و/أو سجلاته هو.
type Scope struct {
	All   bool
	Units map[string]bool
	Self  bool
}

// AllScope نطاق الشركة كلها.
func AllScope() Scope { return Scope{All: true, Units: map[string]bool{}} }

// Empty ما يغطي شي.
func (s Scope) Empty() bool { return !s.All && !s.Self && len(s.Units) == 0 }

// Covers هل يغطي سجلاً بوحدة unitID وصاحبه ownerID (أي واحد منهم ممكن فاضي)؟
func (s Scope) Covers(actorID, unitID, ownerID string) bool {
	return s.All || (unitID != "" && s.Units[unitID]) || (s.Self && ownerID != "" && ownerID == actorID)
}

// UnitIDs الوحدات المغطاة مرتّبة (للفلترة بالـSQL: unit = ANY(...)).
func (s Scope) UnitIDs() []string {
	out := make([]string, 0, len(s.Units))
	for id := range s.Units {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Scoper يحسب نطاق موظف لصلاحية (خدمة الصلاحيات). خطأ = نطاق فاضي (يضيّق ما يوسّع).
type Scoper func(employeeID, permission string) (Scope, error)

// SetScoper يربط حساب النطاق.
func (rt *Router) SetScoper(f Scoper) { rt.scoper = f }

// Scope نطاق الشخص لصلاحية — ينحسب مرة وحدة لكل صلاحية بالطلب. المالك ومدير النظام = الكل.
// بلا حاسبة نطاق (اختبارات، تشغيل قديم) = الكل، حتى ما ينقص وصول أحد بالغلط.
func (a *Actor) Scope(permission string) Scope {
	if a == nil {
		return Scope{Units: map[string]bool{}}
	}
	if a.Admin() || a.scoperFn == nil {
		return AllScope()
	}
	if s, ok := a.scopes[permission]; ok {
		return s
	}
	s, err := a.scoperFn(permission)
	if err != nil {
		s = Scope{Units: map[string]bool{}}
	}
	if s.Units == nil {
		s.Units = map[string]bool{}
	}
	if a.scopes == nil {
		a.scopes = map[string]Scope{}
	}
	a.scopes[permission] = s
	return s
}

// ScopeOf نطاق صاحب الطلب لصلاحية — للمعالج الي يريد يفلتر قائمته بالوحدة.
// طلب بلا دخول = نطاق فاضي.
func ScopeOf(r *http.Request, permission string) Scope {
	return ActorOf(r).Scope(permission)
}
