package authz

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// Engine المحرك. **يرفض بالافتراض:** فعل مو معروف، أو ماكو منحة حية، أو أي خطأ = رفض.
// مصادر الصلاحية اثنين بس: دور المنصب اللي ماسكه اليوم، والمنحة المباشرة السارية.
type Engine struct {
	DB  *sql.DB
	Now func() time.Time
}

func NewEngine(db *sql.DB) *Engine { return &Engine{DB: db, Now: time.Now} }

type Grant struct {
	Action     string  `json:"action"`
	Scope      string  `json:"scope"` // global · unit · subtree · self
	UnitID     *string `json:"unitId,omitempty"`
	Source     string  `json:"source"` // position · direct
	PositionID *string `json:"positionId,omitempty"`
	Rank       *int    `json:"rank,omitempty"`
}

func (e *Engine) today() time.Time { return clock.Day(e.Now()) }

// InWindow الوقت t (بتوقيت بغداد) داخل النافذة؟ from/to دقائق من نص الليل (to حصري)،
// from > to = تعبر نص الليل (والجزء بعد نص الليل يتبع يوم البداية). days bitmask (0 = كل الأيام).
func InWindow(t time.Time, from, to, days int) bool {
	l := t.In(clock.Baghdad)
	m := l.Hour()*60 + l.Minute()
	day := l.Weekday()
	in := false
	switch {
	case from < to:
		in = m >= from && m < to
	case m >= from:
		in = true
	case m < to:
		in, day = true, (day+6)%7 // بعد نص الليل: يحسب على يوم البداية
	}
	return in && (days == 0 || days&(1<<uint(day)) != 0)
}

// CompanyWide فعل «بلا وحدة» يفتح الشركة كلها مهما كان نطاق المنحة (الراوتر يسلّمه الكل).
// «بمنحة مباشرة بس» مستثنى: معالجه على سجلات الشخص نفسه (مثل عدّاد ساعات البيت).
func CompanyWide(d core.ActionDef) bool { return d.Unscoped != "" && d.DirectOnly == "" }

// Usable (مراجعة الهجوم C23/C39) المنحة بهذا النطاق تعطي الفعل فعلاً؟ — القاعدة وحدة للمحرك والقدرات والشاشات:
// «الشركة كلها بس» يحتاج منحة عامة، و«شغله هو» ما يعطي فعل للشركة كلها (چان يعطي الشركة كلها بصمت).
func Usable(d core.ActionDef, scope string) bool {
	switch {
	case d.GlobalOnly:
		return scope == "global"
	case CompanyWide(d):
		return scope != "self"
	}
	return true
}

// SyncRules (مراجعة الهجوم C23/C39) يكتب قواعد الكتالوج بـauthz_action_rules حتى authz_live_grants
// (اللي تقراه استعلامات المستلمين والمكلّفين بالتطبيقات) يطبق نفس Usable و«بمنحة مباشرة بس».
func (e *Engine) SyncRules(ctx context.Context) error {
	type rule struct {
		A          string `json:"a"`
		Global     bool   `json:"g"`
		Wide       bool   `json:"w"`
		DirectOnly bool   `json:"d"`
	}
	var rules []rule
	for _, d := range core.Catalog() {
		rules = append(rules, rule{string(d.Code), d.GlobalOnly, CompanyWide(d), d.DirectOnly != ""})
	}
	b, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	_, err = e.DB.ExecContext(ctx, `INSERT INTO authz_action_rules (action, global_only, company_wide, direct_only)
		SELECT x->>'a', (x->>'g')::boolean, (x->>'w')::boolean, (x->>'d')::boolean FROM jsonb_array_elements($1::jsonb) x
		ON CONFLICT (action) DO UPDATE SET global_only = EXCLUDED.global_only, company_wide = EXCLUDED.company_wide,
			direct_only = EXCLUDED.direct_only, synced_at = now()`, string(b))
	return err
}

// Grants كل المنح الحية **اللي تشتغل** لحساب (أو لفعل واحد لو code مو فاضي).
func (e *Engine) Grants(ctx context.Context, accountID string, code core.Action) ([]Grant, error) {
	all, err := e.liveGrants(ctx, accountID, code)
	out := all[:0]
	for _, g := range all {
		if d, _ := core.Lookup(core.Action(g.Action)); Usable(d, g.Scope) {
			out = append(out, g)
		}
	}
	return out, err
}

// liveGrants المنح الحية كلها، حتى اللي نطاقها ما يعطي الفعل (لسبب الرفض بالسجل).
func (e *Engine) liveGrants(ctx context.Context, accountID string, code core.Action) ([]Grant, error) {
	q := `SELECT action, scope_type, unit_id, source, position_id, rank, window_from, window_to, window_days FROM authz_all_grants($1, $2)`
	args := []any{accountID, e.today()}
	if code != "" {
		q += ` WHERE action = $3`
		args = append(args, string(code))
	}
	rows, err := e.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Grant
	now := e.Now()
	for rows.Next() {
		var g Grant
		var from, to, days sql.NullInt16
		if err := rows.Scan(&g.Action, &g.Scope, &g.UnitID, &g.Source, &g.PositionID, &g.Rank, &from, &to, &days); err != nil {
			return nil, err
		}
		// دور بنافذة وقت: برّا النافذة = كأنه ما موجود
		if from.Valid && !InWindow(now, int(from.Int16), int(to.Int16), int(days.Int16)) {
			continue
		}
		// رمز ما موجود بالكتالوج (انشال من الكود) = ما يعطي شي
		d, ok := core.Lookup(core.Action(g.Action))
		if !ok {
			continue
		}
		// DirectOnly: دور المنصب ما يفتحه — منحة مباشرة بس
		if d.DirectOnly != "" && g.Source == "position" {
			continue
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Authorize قرار الراوتر: عنده منحة حية للفعل بأي نطاق؟ (الفعل GlobalOnly يحتاج الشركة كلها).
// النطاق نفسه يتطبق بالمعالج عن طريق Scope/Covers.
func (e *Engine) Authorize(ctx context.Context, a core.Actor, code core.Action, _ *http.Request) core.Decision {
	def, ok := core.Lookup(code)
	if !ok {
		return core.Deny("unknown_action")
	}
	if (a.Kind != core.Staff && a.Kind != core.Agent) || !kindAllowed(def, a.Kind) {
		return core.Deny("kind")
	}
	// AI-PORT ٤.٢: الوكيل ممنوع من الفلوس والصلاحيات والعقوبات والحذف — حتى لو منحة غلط انكتبت
	if a.Kind == core.Agent && core.AgentForbidden(def) != "" {
		return core.Deny("agent_forbidden")
	}
	grants, err := e.liveGrants(ctx, a.ID, code)
	if err != nil {
		log.Printf("authz: %v", err)
		return core.Deny("error")
	}
	for _, g := range grants {
		if Usable(def, g.Scope) {
			return core.Permit(g.Source + ":" + g.Scope)
		}
	}
	switch {
	case len(grants) == 0:
		return core.Deny("no_grant")
	case def.GlobalOnly:
		return core.Deny("needs_global")
	}
	return core.Deny("self_company_wide")
}

// ScopeSet = core.Scope (انتقل للنواة: الراوتر يحسبه ويسلّمه للمعالج — لوفي 12-02).
type ScopeSet = core.Scope

// ScopeFor (core.Scoper) الراوتر يناديه للأفعال المربوطة بوحدة.
func (e *Engine) ScopeFor(ctx context.Context, a core.Actor, code core.Action) (core.Scope, error) {
	return e.Scope(ctx, a, code)
}

// Scope نطاق الشخص لفعل. المالك = الكل. أي خطأ = فاضي (رفض).
func (e *Engine) Scope(ctx context.Context, a core.Actor, code core.Action) (ScopeSet, error) {
	set := ScopeSet{Units: map[string]bool{}}
	if a.Kind == core.Staff && a.IsOwner {
		set.All = true
		return set, nil
	}
	if a.Kind != core.Staff && a.Kind != core.Agent {
		return set, nil
	}
	if def, ok := core.Lookup(code); a.Kind == core.Agent && (!ok || core.AgentForbidden(def) != "") {
		return set, nil
	}
	grants, err := e.Grants(ctx, a.ID, code)
	if err != nil {
		return ScopeSet{Units: map[string]bool{}}, err
	}
	for _, g := range grants {
		switch g.Scope {
		case "global":
			set.All = true
		case "self":
			set.Self = true
		case "unit":
			set.Units[*g.UnitID] = true
		case "subtree":
			rows, err := e.DB.QueryContext(ctx, `SELECT id FROM org_subtree($1)`, *g.UnitID)
			if err != nil {
				return ScopeSet{Units: map[string]bool{}}, err
			}
			for rows.Next() {
				var id string
				rows.Scan(&id)
				set.Units[id] = true
			}
			rows.Close()
		}
	}
	return set, nil
}

// CanAssign (org.AssignGuard): منحة org.assign_position تغطي وحدة المنصب، واللي جاية من
// منصب لازم رتبته ≥ رتبة المنصب المطلوب. المنحة المباشرة ما تحتاج رتبة.
func (e *Engine) CanAssign(ctx context.Context, by core.Actor, unitID string, rank int) (bool, error) {
	if by.Kind == core.Staff && by.IsOwner {
		return true, nil
	}
	grants, err := e.Grants(ctx, by.ID, "org.assign_position")
	if err != nil {
		return false, err
	}
	for _, g := range grants {
		covers := g.Scope == "global"
		switch g.Scope {
		case "unit":
			covers = *g.UnitID == unitID
		case "subtree":
			var in bool
			if err := e.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_subtree($1) WHERE id = $2)`, *g.UnitID, unitID).Scan(&in); err != nil {
				return false, err
			}
			covers = in
		}
		if !covers {
			continue
		}
		if g.Source == "direct" || (g.Rank != nil && *g.Rank >= rank) {
			return true, nil
		}
	}
	return false, nil
}

// Capability فعل ويا نطاقاته — للواجهة (تبني القائمة والأزرار منها).
type Capability struct {
	Action string   `json:"action"`
	Label  string   `json:"label"`
	Scopes []string `json:"scopes"`
}

func (e *Engine) Capabilities(ctx context.Context, a core.Actor) ([]Capability, error) {
	if a.Kind == core.Staff && a.IsOwner {
		out := []Capability{}
		for _, d := range core.Catalog() {
			if !d.Public {
				out = append(out, Capability{Action: string(d.Code), Label: d.LabelAr, Scopes: []string{"global"}})
			}
		}
		return out, nil
	}
	grants, err := e.Grants(ctx, a.ID, "")
	if err != nil {
		return nil, err
	}
	// مراجعة الهجوم C39/C23: القدرات = اللي الراوتر يقبله فعلاً. المنحة اللي نطاقها ما يعطي (Grants شالها)،
	// أو نوعه ما مسموح، ما تطلع — وإلا الواجهة تبين صفحة كل طلباتها 404.
	// والفعل اللي يفتح الشركة كلها ينعرض «الشركة كلها» مو النطاق المكتوب بالمنحة.
	by := map[string]map[string]bool{}
	for _, g := range grants {
		d, _ := core.Lookup(core.Action(g.Action))
		if !kindAllowed(d, a.Kind) {
			continue
		}
		if by[g.Action] == nil {
			by[g.Action] = map[string]bool{}
		}
		sc := g.Scope
		if CompanyWide(d) {
			sc = "global"
		}
		by[g.Action][sc] = true
	}
	// أفعال «سجلاته هو» المسموحة لنوعه تنضاف دائماً
	for _, d := range core.Catalog() {
		if d.SelfOnly && kindAllowed(d, a.Kind) {
			if by[string(d.Code)] == nil {
				by[string(d.Code)] = map[string]bool{}
			}
			by[string(d.Code)]["self"] = true
		}
	}
	out := make([]Capability, 0, len(by))
	for act, scopes := range by {
		c := Capability{Action: act}
		if d, ok := core.Lookup(core.Action(act)); ok {
			c.Label = d.LabelAr
		}
		for s := range scopes {
			c.Scopes = append(c.Scopes, s)
		}
		sort.Strings(c.Scopes)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Action < out[j].Action })
	return out, nil
}

func kindAllowed(d core.ActionDef, k core.Kind) bool {
	for _, x := range d.Kinds {
		if x == k {
			return true
		}
	}
	return false
}
