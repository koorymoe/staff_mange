package oldui

import (
	"encoding/json"
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// /employees و /employees/supervisors ← الحسابات الفعالة (موظفين) ويا بيانات الاستيراد.
// الدور = دور الاستيراد (القوائم القديمة تفلتر بيه — مثلاً الفنيين للتكليف). الصلاحية الحقيقية تبقى بالمحرك.

var opsRoles = map[string]bool{"ADMIN": true, "HR_COORDINATOR": true, "MONITOR": true, "PROJECT_MANAGER": true, "SERVICE_MANAGER": true}

func (s *Service) people(r *http.Request, supervisors bool) ([]map[string]any, error) {
	viewer, err := s.Me(r.Context(), core.ActorFrom(r.Context()))
	if err != nil {
		return nil, err
	}
	ops := opsRoles[viewer.Role]
	rows, err := s.DB.QueryContext(r.Context(), `SELECT a.id, a.display_name, a.phone, a.created_at,
			COALESCE((SELECT m.data FROM legacy_map m WHERE m.entity = 'employees' AND m.new_id = a.id::text ORDER BY m.updated_at DESC LIMIT 1), '{}'::jsonb),
			COALESCE((SELECT string_agg(DISTINCT p.name_ar, '، ') FROM org_effective_assignments((now() AT TIME ZONE 'Asia/Baghdad')::date) ea JOIN org_positions p ON p.id = ea.position_id WHERE ea.account_id = a.id), '')
		FROM accounts a WHERE a.kind = 'staff' AND a.active ORDER BY a.display_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, pos string
		var phone *string
		var created any
		var raw []byte
		if err := rows.Scan(&id, &name, &phone, &created, &raw, &pos); err != nil {
			return nil, err
		}
		var ld legacyData
		_ = json.Unmarshal(raw, &ld)
		role := ld.OldRole
		if role == "" || role == "OWNER" {
			role = map[bool]string{true: "ADMIN", false: "SALES"}[role == "OWNER"]
		}
		leader := truthy(ld.IsLeader)
		if supervisors && role != "PROJECT_MANAGER" && !leader {
			continue
		}
		div := "ENGINEERING"
		if ld.OldDivision == "DECOR" {
			div = "DECOR"
		}
		v := map[string]any{"id": id, "name": name, "role": role, "status": "ACTIVE", "onDuty": false, "division": div, "isLeader": leader,
			"isTrainee": truthy(ld.IsTrainee), "createdAt": created, "language": "ar", "secondaryRoles": []string{}, "skills": []any{}}
		if ld.OldJobTitle != "" {
			v["jobTitle"] = ld.OldJobTitle
		}
		if pos != "" {
			v["position"] = pos
		}
		if ops || id == viewer.ID {
			v["hasDrivingLicense"] = truthy(ld.DrivingLic)
			if phone != nil && *phone != "" {
				v["phone"] = *phone
			}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) mountPeople() {
	list := func(sup bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			l, err := s.people(r, sup)
			if err != nil {
				httpx.Fail(w, err)
				return
			}
			httpx.JSON(w, 200, l)
		}
	}
	s.handle("GET /api/v1/old/employees", ActPeople, list(false))
	s.handle("GET /api/v1/old/employees/supervisors", ActPeople, list(true))
}
