package core

import (
	"context"
	"log"
	"net/http"
	"sort"
	"sync/atomic"
)

// Scope شنو يغطي الشخص لفعل معين: الشركة كلها، أو وحدات (موسعة بالشجرة)، و/أو سجلاته هو.
//
// (لوفي 12-02 — درس الجامعة: 24 مكان فحص «عنده الصلاحية» ونسى النطاق، فصلاحية على وحدة
// فتحت الشي للشركة كلها.) هنا النطاق **ينحسب بالراوتر وينسلّم للمعالج**، والمعالج اللي
// ما يستعمله يطيّح الاختبارات (StrictScope) وينسجل بالتشغيل. فما يگدر أحد ينساه.
type Scope struct {
	All   bool
	Units map[string]bool
	Self  bool
}

func (s Scope) Empty() bool { return !s.All && !s.Self && len(s.Units) == 0 }

// Covers هل يغطي سجل بوحدة unitID وصاحبه ownerID (أي واحد منهم ممكن فاضي)؟
func (s Scope) Covers(actorID, unitID, ownerID string) bool {
	return s.All || (unitID != "" && s.Units[unitID]) || (s.Self && ownerID != "" && ownerID == actorID)
}

// UnitIDs الوحدات المغطاة (للفلترة بالـSQL: unit_id = ANY(...)).
func (s Scope) UnitIDs() []string {
	out := make([]string, 0, len(s.Units))
	for id := range s.Units {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Scoper يحسب النطاق (التطبيق authz). الراوتر يناديه للأفعال المربوطة بوحدة.
type Scoper interface {
	ScopeFor(ctx context.Context, a Actor, code Action) (Scope, error)
}

type scopeKey struct{}

type scopeBox struct {
	s    Scope
	used atomic.Bool
}

// ScopeOf نطاق الطلب الحالي — المعالج **لازم** يناديه لأي فعل مربوط بوحدة ويفلتر بيه.
// للأفعال الثانية: المالك وGlobalOnly = الكل، وSelfOnly = سجلاته هو بس.
func ScopeOf(r *http.Request) Scope {
	if b, ok := r.Context().Value(scopeKey{}).(*scopeBox); ok {
		b.used.Store(true)
		return b.s
	}
	return Scope{Units: map[string]bool{}}
}

// StrictScope بالاختبارات true: معالج فعل مربوط بوحدة ما استعمل ScopeOf = panic (الاختبار يطيح).
// بالتشغيل false: ينسجل بالـlog والسجل، والرد يكمل.
var StrictScope = false

func withScope(r *http.Request, s Scope) (*http.Request, *scopeBox) {
	b := &scopeBox{s: s}
	return r.WithContext(context.WithValue(r.Context(), scopeKey{}, b)), b
}

func scopeUnused(code Action, pattern string) {
	msg := "core: المعالج " + pattern + " (" + string(code) + ") ما فلتر بالنطاق — لازم ScopeOf(r)"
	if StrictScope {
		panic(msg)
	}
	log.Print("⚠️ ", msg)
}
