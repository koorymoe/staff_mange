package service

import (
	"sort"
	"time"

	"staffmange-api/internal/model"
)

// ═══ المرحلة ١د (12-10): نطاق البيانات على طريقة v2 — وضع الظل ═══
//
// لكل صلاحية عند الموظف: شنو نطاقها لو طبّقنا قاعدة v2؟
//   - منحة مباشرة: حسب نطاقها (الشركة كلها، وحدة، إدارة وما تحتها، أو سجلاته).
//   - المنصب: وحدة المنصب. ومدير الإدارة أو نائبها: الإدارة وكل وحداتها.
//   - صلاحية قديمة ما إلها مصدر بالنموذج الجديد: الشركة كلها (مثل اليوم).
// المالك ومدير النظام = الكل دائماً. **ولا قائمة تتفلتر بهذا بعد**؛ التفعيل قرار المالك.

// ScopeInfo نطاق صلاحية واحدة (للنواة وللتقرير).
type ScopeInfo struct {
	All   bool
	Self  bool
	Units []string
}

type scopeGrant struct {
	Emp   string  `db:"employeeId"`
	Perm  string  `db:"permission"`
	Scope string  `db:"scope"`
	Unit  *string `db:"unitId"`
}

type scopePos struct {
	Emp      string  `db:"employeeId"`
	Perm     string  `db:"permission"`
	Unit     *string `db:"unitId"`
	Division string  `db:"divisionId"`
	Position string  `db:"position"`
}

type scopeData struct {
	grants map[string]map[string][]scopeGrant
	pos    map[string]map[string][]scopePos
	held   map[string]map[string]bool
	units  map[string][]string // الإدارة ← وحداتها
	divOf  map[string]string   // الوحدة ← إدارتها
	names  map[string]string   // وحدة أو إدارة ← اسمها
}

// positionSourcesSQL نفس مصادر orgDesired، بس ترجّع المنصب الي أعطى الصلاحية (حتى ينعرف نطاقه).
const positionSourcesSQL = `
	SELECT a."employeeId", b.permission, a."unitId", a."divisionId", a.position FROM "OrgAssignment" a
	JOIN "OrgBundle" b ON b.scope = a."unitId"
	WHERE a."endedAt" IS NULL AND a."unitId" IS NOT NULL AND (NOT b."headOnly" OR a.position = 'DIRECTOR')
	  AND ($1 = '' OR a."employeeId" = $1) AND ($2 = '' OR b.permission = $2)
	UNION
	SELECT a."employeeId", b.permission, a."unitId", a."divisionId", a.position FROM "OrgAssignment" a
	JOIN "OrgBundle" b ON b.scope = a."divisionId"
	WHERE a."endedAt" IS NULL AND a."unitId" IS NULL AND (NOT b."headOnly" OR a.position = 'DIRECTOR')
	  AND ($1 = '' OR a."employeeId" = $1) AND ($2 = '' OR b.permission = $2)
	UNION
	SELECT a."employeeId", b.permission, a."unitId", a."divisionId", a.position FROM "OrgAssignment" a
	JOIN "OrgUnit" u ON u."divisionId" = a."divisionId"
	JOIN "OrgBundle" b ON b.scope = u.id
	WHERE a."endedAt" IS NULL AND a."unitId" IS NULL AND a.position IN ('DIRECTOR', 'DEPUTY')
	  AND (NOT b."headOnly" OR a.position = 'DIRECTOR')
	  AND ($1 = '' OR a."employeeId" = $1) AND ($2 = '' OR b.permission = $2)
	UNION
	SELECT a."employeeId", rp.permission, a."unitId", a."divisionId", a.position FROM "OrgAssignment" a
	JOIN "AuthzPositionRole" pr ON pr."endedAt" IS NULL
	  AND (pr.position IS NULL OR pr.position = a.position)
	  AND (pr."unitId" = a."unitId"
	    OR (pr."unitId" IS NULL AND pr."divisionId" = a."divisionId" AND (a."unitId" IS NULL OR pr."includeUnits"))
	    OR (pr."unitId" IS NULL AND pr."divisionId" IS NULL))
	JOIN "AuthzRole" r ON r.id = pr."roleId" AND r."retiredAt" IS NULL
	JOIN "AuthzRolePermission" rp ON rp."roleId" = r.id AND rp."removedAt" IS NULL
	WHERE a."endedAt" IS NULL
	  AND ($1 = '' OR a."employeeId" = $1) AND ($2 = '' OR rp.permission = $2)`

// loadScopeData يقرا كل الي يحتاجه حساب النطاق بخمس استعلامات (لموظف واحد أو للكل).
func (s *AuthzService) loadScopeData(empID, perm string) (*scopeData, error) {
	d := &scopeData{
		grants: map[string]map[string][]scopeGrant{},
		pos:    map[string]map[string][]scopePos{},
		held:   map[string]map[string]bool{},
		units:  map[string][]string{},
		divOf:  map[string]string{},
		names:  map[string]string{},
	}
	gs := []scopeGrant{}
	if err := s.db.Select(&gs, `SELECT "employeeId", permission, scope, "unitId" FROM "AuthzGrant"
		WHERE "revokedAt" IS NULL AND "validFrom" <= now() AND ("validUntil" IS NULL OR "validUntil" > now())
		  AND ($1 = '' OR "employeeId" = $1) AND ($2 = '' OR permission = $2)`, empID, perm); err != nil {
		return nil, err
	}
	for _, g := range gs {
		if d.grants[g.Emp] == nil {
			d.grants[g.Emp] = map[string][]scopeGrant{}
		}
		d.grants[g.Emp][g.Perm] = append(d.grants[g.Emp][g.Perm], g)
	}
	ps := []scopePos{}
	if err := s.db.Select(&ps, positionSourcesSQL, empID, perm); err != nil {
		return nil, err
	}
	for _, p := range ps {
		if _, ownerOnly := model.PermissionOwnerOnly[p.Perm]; ownerOnly {
			continue // مثل orgDesired: صلاحيات المالك ما تجي من منصب
		}
		if d.pos[p.Emp] == nil {
			d.pos[p.Emp] = map[string][]scopePos{}
		}
		d.pos[p.Emp][p.Perm] = append(d.pos[p.Emp][p.Perm], p)
	}
	hs := []struct {
		Emp  string `db:"employeeId"`
		Perm string `db:"name"`
	}{}
	if err := s.db.Select(&hs, `SELECT ep."employeeId", p.name FROM "EmployeePermission" ep
		JOIN "Permission" p ON p.id = ep."permissionId"
		WHERE ($1 = '' OR ep."employeeId" = $1) AND ($2 = '' OR p.name = $2)`, empID, perm); err != nil {
		return nil, err
	}
	for _, h := range hs {
		if d.held[h.Emp] == nil {
			d.held[h.Emp] = map[string]bool{}
		}
		d.held[h.Emp][h.Perm] = true
	}
	us := []struct {
		ID       string `db:"id"`
		Division string `db:"divisionId"`
		Name     string `db:"name"`
	}{}
	if err := s.db.Select(&us, `SELECT id, "divisionId", name FROM "OrgUnit" ORDER BY sort, name`); err != nil {
		return nil, err
	}
	for _, u := range us {
		d.units[u.Division] = append(d.units[u.Division], u.ID)
		d.divOf[u.ID] = u.Division
		d.names[u.ID] = u.Name
	}
	ds := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	if err := s.db.Select(&ds, `SELECT id, name FROM "OrgDivision"`); err != nil {
		return nil, err
	}
	for _, dv := range ds {
		d.names[dv.ID] = dv.Name
	}
	return d, nil
}

// scopeOf نطاق موظف لصلاحية من البيانات المقروءة. src يقول منين جاء: grant / position / legacy.
func (d *scopeData) scopeOf(emp, perm string) (ScopeInfo, string) {
	all, self := false, false
	set := map[string]bool{}
	addSubtree := func(id string) {
		set[id] = true
		for _, u := range d.units[id] {
			set[u] = true
		}
	}
	src := ""
	for _, g := range d.grants[emp][perm] {
		src = "grant"
		switch g.Scope {
		case "global":
			all = true
		case "self":
			self = true
		case "unit":
			if g.Unit != nil {
				set[*g.Unit] = true
			}
		case "subtree":
			if g.Unit != nil {
				addSubtree(*g.Unit)
			}
		}
	}
	for _, p := range d.pos[emp][perm] {
		if src == "" {
			src = "position"
		}
		switch {
		case p.Unit != nil:
			set[*p.Unit] = true
		case p.Position == "DIRECTOR" || p.Position == "DEPUTY":
			addSubtree(p.Division)
		default:
			set[p.Division] = true
		}
	}
	if !all && !self && len(set) == 0 && d.held[emp][perm] {
		all, src = true, "legacy" // عنده اليوم بلا مصدر بالنموذج الجديد: تبقى مثل اليوم
	}
	if all {
		return ScopeInfo{All: true, Units: []string{}}, src
	}
	units := make([]string, 0, len(set))
	for id := range set {
		units = append(units, id)
	}
	sort.Strings(units)
	return ScopeInfo{Self: self, Units: units}, src
}

// ScopeFor نطاق موظف لصلاحية (للنواة: core.ScopeOf). المالك ومدير النظام تحسمهم النواة قبل.
func (s *AuthzService) ScopeFor(empID, perm string) (ScopeInfo, error) {
	d, err := s.loadScopeData(empID, perm)
	if err != nil {
		return ScopeInfo{}, err
	}
	sc, _ := d.scopeOf(empID, perm)
	return sc, nil
}

// ScopeRow صلاحية واحدة لموظف راح تنحصر لو تفعّل النطاق.
type ScopeRow struct {
	EmployeeID string   `json:"employeeId"`
	Name       string   `json:"name"`
	Permission string   `json:"permission"`
	Label      string   `json:"label"`
	Units      []string `json:"units"` // أسماء الوحدات
	Self       bool     `json:"self"`
	Source     string   `json:"source"` // grant / position
}

// ScopePerm خلاصة صلاحية: كم واحد عنده إياها بكل الشركة، وكم راح ينحصر.
type ScopePerm struct {
	Permission string `json:"permission"`
	Label      string `json:"label"`
	Holders    int    `json:"holders"`
	Narrowed   int    `json:"narrowed"`
}

type ScopeReport struct {
	GeneratedAt time.Time   `json:"generatedAt"`
	Employees   int         `json:"employees"`
	Holdings    int         `json:"holdings"`
	Narrowed    int         `json:"narrowed"`
	Legacy      int         `json:"legacy"`
	Perms       []ScopePerm `json:"perms"`
	Rows        []ScopeRow  `json:"rows"`
}

// ScopeReport قراءة بس: لكل موظف شغّال (غير المالك ومدير النظام) وكل صلاحية عنده، هل راح
// ينحصر بوحدته لو تفعّل النطاق؟ التقرير يرجّع المنحصرة بس، ويا خلاصة لكل صلاحية.
func (s *AuthzService) ScopeReport() (*ScopeReport, error) {
	labels, err := s.labels()
	if err != nil {
		return nil, err
	}
	d, err := s.loadScopeData("", "")
	if err != nil {
		return nil, err
	}
	emps := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	if err := s.db.Select(&emps, `SELECT id, name FROM "Employee"
		WHERE status = 'ACTIVE' AND role::text NOT IN ('OWNER', 'ADMIN') ORDER BY name`); err != nil {
		return nil, err
	}
	label := func(p string) string {
		if l := labels[p]; l != "" {
			return l
		}
		return p
	}
	rep := &ScopeReport{GeneratedAt: time.Now(), Employees: len(emps), Rows: []ScopeRow{}, Perms: []ScopePerm{}}
	perms := map[string]*ScopePerm{}
	for _, e := range emps {
		held := make([]string, 0, len(d.held[e.ID]))
		for p := range d.held[e.ID] {
			held = append(held, p)
		}
		sort.Strings(held)
		for _, p := range held {
			rep.Holdings++
			sp := perms[p]
			if sp == nil {
				sp = &ScopePerm{Permission: p, Label: label(p)}
				perms[p] = sp
			}
			sp.Holders++
			sc, src := d.scopeOf(e.ID, p)
			if src == "legacy" {
				rep.Legacy++
			}
			if sc.All {
				continue
			}
			rep.Narrowed++
			sp.Narrowed++
			names := make([]string, 0, len(sc.Units))
			for _, u := range sc.Units {
				n := d.names[u]
				if n == "" {
					n = u
				}
				names = append(names, n)
			}
			rep.Rows = append(rep.Rows, ScopeRow{EmployeeID: e.ID, Name: e.Name, Permission: p, Label: label(p),
				Units: names, Self: sc.Self, Source: src})
		}
	}
	for _, sp := range perms {
		rep.Perms = append(rep.Perms, *sp)
	}
	sort.Slice(rep.Perms, func(i, j int) bool {
		if rep.Perms[i].Narrowed != rep.Perms[j].Narrowed {
			return rep.Perms[i].Narrowed > rep.Perms[j].Narrowed
		}
		return rep.Perms[i].Label < rep.Perms[j].Label
	})
	return rep, nil
}
