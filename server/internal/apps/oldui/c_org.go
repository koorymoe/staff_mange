package oldui

import (
	"net/http"
	"sort"
	"strings"

	"alamani/internal/apps/authz"
	"alamani/internal/apps/org"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// /org/chart (شاشة الهيكل بالقديم) ← شجرة الهيكل الفعال بـv2.
// المعرّفات = رمز الوحدة بشكل القديم (admin · admin.accounts) حتى روابط القديم (/org/desk/admin?unit=admin.accounts) تبقى تشتغل.
// الإدارة = وحدة تحت الجذر، والوحدات = كل اللي تحتها (مسطّحة). المنصب: القيادي الأعلى رتبة = مدير، القيادي الثاني = نائب، الباقي = عضو.
// المخصص ما موجود بـv2 (null)، والصلاحيات صارت على المنصب بالمحرك — مو حزمة بالإدارة.

type v2OrgUnit struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	NameAr    string `json:"nameAr"`
	Active    bool   `json:"active"`
	Positions []struct {
		ID            string `json:"id"`
		NameAr        string `json:"nameAr"`
		IsLeadership  bool   `json:"isLeadership"`
		AuthorityRank int    `json:"authorityRank"`
		Active        bool   `json:"active"`
		Holders       []struct {
			AssignmentID string `json:"assignmentId"`
			AccountID    string `json:"accountId"`
			DisplayName  string `json:"displayName"`
			Type         string `json:"type"`
			Inactive     bool   `json:"inactive"`
		} `json:"holders"`
	} `json:"positions"`
	Children []*v2OrgUnit `json:"children"`
}

func orgPeopleOf(u *v2OrgUnit, divID string, unitID any, divName string, unitName any) []map[string]any {
	top := 0
	for _, p := range u.Positions {
		if p.Active && p.IsLeadership && p.AuthorityRank > top {
			top = p.AuthorityRank
		}
	}
	out := []map[string]any{}
	for _, p := range u.Positions {
		if !p.Active {
			continue
		}
		pos := "MEMBER"
		if p.IsLeadership {
			pos = "DEPUTY"
			if p.AuthorityRank == top {
				pos = "DIRECTOR"
			}
		}
		for _, h := range p.Holders {
			if h.Inactive {
				continue
			}
			out = append(out, map[string]any{"id": h.AssignmentID, "employeeId": h.AccountID, "employeeName": h.DisplayName, "divisionId": divID, "unitId": unitID,
				"position": pos, "positionName": p.NameAr, "allowanceIQD": nil, "acting": h.Type == "acting", "startedAt": "", "note": nil,
				"divisionName": divName, "unitName": unitName})
		}
	}
	return out
}

func (s *Service) mountOrgChart() {
	s.handle("GET /api/v1/old/org/chart", org.ActView, func(w http.ResponseWriter, r *http.Request) {
		var t struct {
			Root *v2OrgUnit `json:"root"`
		}
		if !s.get(w, r, "GET", "/api/v1/org/tree", nil, &t) {
			return
		}
		out := []map[string]any{}
		if t.Root == nil {
			httpx.JSON(w, 200, out)
			return
		}
		div := func(d *v2OrgUnit, people []map[string]any) map[string]any {
			units := []map[string]any{}
			var walk func(u *v2OrgUnit)
			walk = func(u *v2OrgUnit) {
				for _, c := range u.Children {
					if !c.Active {
						continue
					}
					units = append(units, map[string]any{"id": oldUnitID(c.Code), "divisionId": d.Code, "name": c.NameAr, "permissions": []string{}, "headPermissions": []string{},
						"people": orgPeopleOf(c, d.Code, oldUnitID(c.Code), d.NameAr, c.NameAr)})
					walk(c)
				}
			}
			walk(d)
			return map[string]any{"id": d.Code, "name": d.NameAr, "parentId": nil, "summary": "", "permissions": []string{}, "headPermissions": []string{},
				"people": people, "units": units}
		}
		// الجذر (الإدارة العليا) إذا بيه مناصب يطلع أول إدارة، بلا وحداته (هي الإدارات)
		if rp := orgPeopleOf(t.Root, t.Root.Code, nil, t.Root.NameAr, nil); len(rp) > 0 {
			out = append(out, map[string]any{"id": t.Root.Code, "name": t.Root.NameAr, "parentId": nil, "summary": "", "permissions": []string{}, "headPermissions": []string{},
				"people": rp, "units": []any{}})
		}
		for _, d := range t.Root.Children {
			if d.Active {
				out = append(out, div(d, orgPeopleOf(d, d.Code, nil, d.NameAr, nil)))
			}
		}
		httpx.JSON(w, 200, out)
	})
}

// oldUnitID رمز v2 (admin_accounts) ← معرّف القديم (admin.accounts).
func oldUnitID(code string) string { return strings.Replace(code, "_", ".", 1) }

// /permissions/catalog: أسماء صلاحيات القديم ويا أفعال v2 اللي تفتحها (للعرض بشاشة الهيكل والصلاحيات — المالك).
// ما تنعطى من هنا: الصلاحية صارت من المنصب ومنح المحرك.
func (s *Service) mountPermCatalog() {
	s.handle("GET /api/v1/old/permissions/catalog", authz.ActInspect, func(w http.ResponseWriter, r *http.Request) {
		names := make([]string, 0, len(oldPerms))
		for k := range oldPerms {
			names = append(names, k)
		}
		sort.Strings(names)
		perms := []map[string]any{}
		for _, n := range names {
			labels := []string{}
			for _, a := range oldPerms[n] {
				if d, ok := core.Lookup(core.Action(a)); ok {
					labels = append(labels, d.LabelAr)
				}
			}
			label := n
			if len(labels) > 0 {
				label = strings.Join(labels, " · ")
			} else {
				label += " (للمالك بس — ما إلها مقابل بـv2 بعد)"
			}
			perms = append(perms, map[string]any{"name": n, "label": label, "grantable": false, "lockReason": "الصلاحية صارت من المنصب ومنح المحرك"})
		}
		httpx.JSON(w, 200, []map[string]any{{"key": "v2", "title": "صلاحيات القديم مترجمة لأفعال v2", "perms": perms}})
	})
}
