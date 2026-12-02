package authz

import (
	"context"
	"database/sql"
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

// Grants كل المنح الحية لحساب (أو لفعل واحد لو code مو فاضي).
func (e *Engine) Grants(ctx context.Context, accountID string, code core.Action) ([]Grant, error) {
	q := `SELECT action, scope_type, unit_id, source, position_id, rank FROM authz_live_grants($1, $2)`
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
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.Action, &g.Scope, &g.UnitID, &g.Source, &g.PositionID, &g.Rank); err != nil {
			return nil, err
		}
		// رمز ما موجود بالكتالوج (انشال من الكود) = ما يعطي شي
		if _, ok := core.Lookup(core.Action(g.Action)); ok {
			out = append(out, g)
		}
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
	if a.Kind != core.Staff && a.Kind != core.Agent {
		return core.Deny("kind")
	}
	grants, err := e.Grants(ctx, a.ID, code)
	if err != nil {
		log.Printf("authz: %v", err)
		return core.Deny("error")
	}
	for _, g := range grants {
		if !def.GlobalOnly || g.Scope == "global" {
			return core.Permit(g.Source + ":" + g.Scope)
		}
	}
	if len(grants) > 0 {
		return core.Deny("needs_global")
	}
	return core.Deny("no_grant")
}

// ScopeSet شنو يغطي الشخص لفعل معين: الكل، أو وحدات معينة (موسعة بالشجرة)، و/أو سجلاته هو.
type ScopeSet struct {
	All   bool
	Units map[string]bool
	Self  bool
}

func (s ScopeSet) Empty() bool { return !s.All && !s.Self && len(s.Units) == 0 }

// Covers هل يغطي سجل بوحدة unitID وصاحبه ownerID (أي واحد منهم ممكن فاضي)؟
func (s ScopeSet) Covers(actorID, unitID, ownerID string) bool {
	return s.All || (unitID != "" && s.Units[unitID]) || (s.Self && ownerID != "" && ownerID == actorID)
}

// UnitIDs الوحدات المغطاة (للفلترة بالـSQL: unit_id = ANY(...)).
func (s ScopeSet) UnitIDs() []string {
	out := make([]string, 0, len(s.Units))
	for id := range s.Units {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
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
	by := map[string]map[string]bool{}
	for _, g := range grants {
		if by[g.Action] == nil {
			by[g.Action] = map[string]bool{}
		}
		by[g.Action][g.Scope] = true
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
