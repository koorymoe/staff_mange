package oldui

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"alamani/internal/apps/orgdesk"
	"alamani/internal/platform/httpx"
)

// مكتب الإدارة بالقديم (/org/desk/{id}) ← مكتب الوحدة بـv2 (orgdesk). المعرّف رمز القديم (admin · admin.accounts) أو رقم الوحدة.
// المنقول: المشاكل والتعليقات والحالة وجدول الصلاحيات والفريق. خطط الشهر بالمكتب تبقى من صفحة «بنودي»/تطوير الوحدة (devplans).

var (
	deskStatusOld = map[string]string{"open": "OPEN", "in_progress": "IN_PROGRESS", "resolved": "RESOLVED"}
	deskStatusNew = map[string]string{"OPEN": "open", "IN_PROGRESS": "in_progress", "RESOLVED": "resolved"}
)

// unitOf يلگي وحدة الهيكل الفعال من معرّف القديم. الصلاحية والنطاق يتفحصن بمسار v2 بعدين.
func (s *Service) unitOf(r *http.Request, id string) (string, error) {
	var u string
	err := s.DB.QueryRowContext(r.Context(), `SELECT u.id::text FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		WHERE u.id::text = $1 OR u.code = replace($1, '.', '_') LIMIT 1`, id).Scan(&u)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound{Msg: "مو موجود"}
	}
	return u, err
}

func (s *Service) mountOrgDesk() {
	s.handle("GET /api/v1/old/org/desk/{id}", orgdesk.ActView, func(w http.ResponseWriter, r *http.Request) {
		uid, err := s.unitOf(r, r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		period := r.URL.Query().Get("period")
		var d struct {
			Unit struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"unit"`
			Children []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"children"`
			Month        string `json:"month"`
			CanManage    bool   `json:"canManage"`
			CanAuthority bool   `json:"canAuthority"`
			Issues       []struct {
				ID           string    `json:"id"`
				UnitID       string    `json:"unitId"`
				Title        string    `json:"title"`
				Problem      string    `json:"problem"`
				Impact       string    `json:"impact"`
				Scope        string    `json:"scope"`
				Severity     string    `json:"severity"`
				Status       string    `json:"status"`
				Resolution   *string   `json:"resolution"`
				SolutionPlan *string   `json:"solutionPlan"`
				AuthorID     string    `json:"authorId"`
				AuthorName   string    `json:"authorName"`
				CreatedAt    time.Time `json:"createdAt"`
			} `json:"issues"`
			Comments []struct {
				ID         int64     `json:"id"`
				IssueID    string    `json:"issueId"`
				AuthorName string    `json:"authorName"`
				Text       string    `json:"text"`
				CreatedAt  time.Time `json:"createdAt"`
			} `json:"comments"`
			Authority []struct {
				Decision string `json:"decision"`
				Mode     string `json:"mode"`
				LimitIQD *int64 `json:"limitIQD"`
			} `json:"authority"`
			Team []struct {
				UnitID     string `json:"unitId"`
				UnitName   string `json:"unitName"`
				Position   string `json:"position"`
				Leadership bool   `json:"leadership"`
				Acting     bool   `json:"acting"`
				Name       string `json:"name"`
			} `json:"team"`
		}
		if !s.get(w, r, "GET", "/api/v1/orgdesk/units/"+url.PathEscape(uid)+"?month="+url.QueryEscape(period), nil, &d) {
			return
		}
		// رموز الوحدات لمعرّفات القديم
		codes := map[string]string{}
		rows, err := s.DB.QueryContext(r.Context(), `SELECT u.id::text, u.code FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'`)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		for rows.Next() {
			var id, c string
			if err := rows.Scan(&id, &c); err != nil {
				rows.Close()
				httpx.Fail(w, err)
				return
			}
			codes[id] = oldUnitID(c)
		}
		rows.Close()
		divID := codes[d.Unit.ID]
		people := func(unit string) []map[string]any {
			out := []map[string]any{}
			for i, m := range d.Team {
				if m.UnitID != unit {
					continue
				}
				pos := "MEMBER"
				if m.Leadership {
					pos = "DIRECTOR"
				}
				var unitID, unitName any
				if unit != d.Unit.ID {
					unitID, unitName = codes[unit], m.UnitName
				}
				out = append(out, map[string]any{"id": fmt.Sprintf("%s-%d", unit, i), "employeeId": "", "employeeName": m.Name, "divisionId": divID, "unitId": unitID,
					"position": pos, "positionName": m.Position, "allowanceIQD": nil, "acting": m.Acting, "startedAt": "", "note": nil, "divisionName": d.Unit.Name, "unitName": unitName})
			}
			return out
		}
		units := []map[string]any{}
		for _, c := range d.Children {
			units = append(units, map[string]any{"id": codes[c.ID], "divisionId": divID, "name": c.Name, "permissions": []string{}, "headPermissions": []string{}, "people": people(c.ID)})
		}
		division := map[string]any{"id": divID, "name": d.Unit.Name, "parentId": nil, "summary": "", "permissions": []string{}, "headPermissions": []string{}, "people": people(d.Unit.ID), "units": units}
		issues := []map[string]any{}
		for _, i := range d.Issues {
			var unit any
			if i.UnitID != d.Unit.ID {
				unit = codes[i.UnitID]
			}
			issues = append(issues, map[string]any{"id": i.ID, "source": nil, "title": i.Title, "problem": i.Problem, "impact": i.Impact, "scope": strings.ToUpper(i.Scope),
				"principle": nil, "severity": strings.ToUpper(i.Severity), "status": deskStatusOld[i.Status], "resolution": i.Resolution, "authorName": i.AuthorName,
				"authorId": i.AuthorID, "solutionPlan": i.SolutionPlan, "unitId": unit, "createdAt": i.CreatedAt})
		}
		comments := []map[string]any{}
		for _, c := range d.Comments {
			comments = append(comments, map[string]any{"targetType": "ISSUE", "targetId": c.IssueID, "authorName": c.AuthorName, "text": c.Text, "createdAt": c.CreatedAt})
		}
		auth := []map[string]any{}
		for _, a := range d.Authority {
			auth = append(auth, map[string]any{"decision": a.Decision, "mode": strings.ToUpper(a.Mode), "limitIQD": a.LimitIQD})
		}
		editable := []string{}
		if d.CanManage {
			for _, c := range d.Children {
				editable = append(editable, codes[c.ID])
			}
		}
		httpx.JSON(w, 200, map[string]any{"division": division, "period": d.Month, "canEdit": d.CanManage, "issues": issues, "plan": nil, "unitPlans": []any{},
			"editableUnits": editable, "canReview": false, "comments": comments, "authority": auth, "metrics": []any{}})
	})
	s.handle("GET /api/v1/old/org/regulations", orgdesk.ActView, func(w http.ResponseWriter, r *http.Request) {
		// فقرات اللائحة الفعالة (بيانات مرجعية للمكتب) — نفس اللي يرجعها مكتب v2 بـclauses
		rows, err := s.DB.QueryContext(r.Context(), clausesSQL)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var no, art int
			var at, t, id string
			if err := rows.Scan(&no, &art, &at, &t, &id); err != nil {
				httpx.Fail(w, err)
				return
			}
			out = append(out, map[string]any{"no": no, "article": art, "articleTitle": at, "title": t, "code": id})
		}
		if err := rows.Err(); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/org/issues", orgdesk.ActView, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		target := str(in, "unitId")
		if target == "" {
			target = str(in, "divisionId")
		}
		uid, err := s.unitOf(r, target)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		body := map[string]any{"unitId": uid, "title": str(in, "title"), "problem": str(in, "problem"), "impact": str(in, "impact"),
			"scope": strings.ToLower(str(in, "scope")), "severity": strings.ToLower(str(in, "severity")), "solutionPlan": str(in, "solutionPlan")}
		if p, ok := num(in, "principle"); ok && p > 0 {
			var cid string
			var a, b int
			var x, y string
			if s.DB.QueryRowContext(r.Context(), `SELECT * FROM (`+clausesSQL+`) q WHERE q.n = $1`, int(p)).Scan(&a, &b, &x, &y, &cid) == nil {
				body["clauseId"] = cid
			}
		}
		s.pass(w, r, "POST", "/api/v1/orgdesk/issues", body)
	})
	s.handle("PATCH /api/v1/old/org/issues/{id}", orgdesk.ActView, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		id := url.PathEscape(r.PathValue("id"))
		if st := deskStatusNew[str(in, "status")]; st != "" {
			s.pass(w, r, "POST", "/api/v1/orgdesk/issues/"+id+"/status", map[string]any{"status": st, "resolution": str(in, "resolution")})
			return
		}
		if p := str(in, "solutionPlan"); p != "" {
			s.pass(w, r, "PUT", "/api/v1/orgdesk/issues/"+id+"/solution", map[string]any{"plan": p})
			return
		}
		httpx.Error(w, 400, "شنو تغيّر؟")
	})
	s.handle("POST /api/v1/old/org/comments", orgdesk.ActView, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		if str(in, "targetType") != "ISSUE" {
			httpx.Error(w, 400, "التعليق على بنود الخطة صار من صفحة بنود الوحدة")
			return
		}
		s.pass(w, r, "POST", "/api/v1/orgdesk/issues/"+url.PathEscape(str(in, "targetId"))+"/comments", map[string]any{"text": str(in, "text")})
	})
	s.handle("PUT /api/v1/old/org/authority/{id}", orgdesk.ActView, func(w http.ResponseWriter, r *http.Request) {
		uid, err := s.unitOf(r, r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		var rows []map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&rows); err != nil {
			httpx.Error(w, 400, "جدول الصلاحيات مو مفهوم")
			return
		}
		for _, x := range rows {
			x["mode"] = strings.ToLower(str(x, "mode"))
		}
		s.pass(w, r, "PUT", "/api/v1/orgdesk/units/"+url.PathEscape(uid)+"/authority", map[string]any{"rows": rows})
	})
}

// فقرات اللائحة الفعالة مرقّمة بالتسلسل (رقم «المبدأ» بالقديم = تسلسل الفقرة)
const clausesSQL = `SELECT (row_number() OVER (ORDER BY a.no, c.clause_no))::int AS n, a.no::int, a.title, c.title, c.id::text
	FROM regulation_clauses c JOIN regulation_articles a ON a.no = c.article_no WHERE c.active AND a.active ORDER BY a.no, c.clause_no`
