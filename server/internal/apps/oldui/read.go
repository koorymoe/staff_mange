package oldui

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/lib/pq"
	"sort"
	"time"

	"alamani/internal/apps/authz"
	"alamani/internal/core"
)

// Service طبقة التوافق تقرا بس — كل كتابة تمر بخدمة التطبيق الأصلي بـv2 (القاعدة ٤).
type Service struct {
	DB     *sql.DB
	Engine *authz.Engine
	rt     *core.Router // للنداء الداخلي على مسارات v2 الأصلية (fwd.go)
}

func New(db *sql.DB, e *authz.Engine) *Service { return &Service{DB: db, Engine: e} }

// Employee شكل الموظف اللي تنتظره الواجهة القديمة (apiTypes.ts Employee) — الحقول اللي ما إلها مصدر بـv2 هسه فاضية.
type Employee struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Username             string   `json:"username"`
	Phone                *string  `json:"phone"`
	Email                *string  `json:"email"`
	Status               string   `json:"status"`
	Role                 string   `json:"role"`
	ActualRole           string   `json:"actualRole"`
	SecondaryRoles       []string `json:"secondaryRoles"`
	OrgRoles             []string `json:"orgRoles"`
	IsLeader             bool     `json:"isLeader"`
	IsTrainee            bool     `json:"isTrainee"`
	OnDuty               bool     `json:"onDuty"`
	HasDrivingLicense    bool     `json:"hasDrivingLicense"`
	HasSafetyCertificate bool     `json:"hasSafetyCertificate"`
	Certificate          *string  `json:"certificate"`
	PhotoURL             *string  `json:"photoUrl"`
	Position             *string  `json:"position"`
	JobTitle             *string  `json:"jobTitle"`
	Department           *string  `json:"department"`
	Division             string   `json:"division"`
	HireDate             *string  `json:"hireDate"`
	Salary               *int64   `json:"salary"`
	Shift                *string  `json:"shift"`
	ShiftStart           *string  `json:"shiftStart"`
	ShiftEnd             *string  `json:"shiftEnd"`
	MonthlyLeaves        int      `json:"monthlyLeaves"`
	ExperienceYears      *int     `json:"experienceYears"`
	LastReview           *string  `json:"lastReview"`
	CareerStatus         string   `json:"careerStatus"`
	JobLevel             int      `json:"jobLevel"`
	NextRole             *string  `json:"nextRole"`
	TrainingNeeds        *string  `json:"trainingNeeds"`
	Skills               []any    `json:"skills"`
	Language             string   `json:"language"`
	// Permissions صلاحيات القديم المترجمة (مو بالقديم /auth/me — نرجعها هنا حتى /permissions/employee يستعملها)
	Permissions []string `json:"-"`
	// V2Owner المالك بـv2 (الإضافات الجديدة تطلعله هو بس)
	V2Owner bool `json:"v2Owner"`
}

// legacyData بيانات الموظف من الاستيراد (legacy_map.data) — الدور القديم واللقب حتى الواجهة تبقى مثل ما يعرفها.
type legacyData struct {
	OldRole       string `json:"old_role"`
	OldJobTitle   string `json:"old_job_title"`
	OldDepartment string `json:"old_department"`
	OldDivision   string `json:"old_division"`
	IsLeader      any    `json:"is_leader"`
	DrivingLic    any    `json:"has_driving_license"`
	MonthlyLeaves any    `json:"monthly_leaves"`
	HireDate      string `json:"hire_date"`
	IsTrainee     any    `json:"is_trainee"`
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true" || x == "t" || x == "1"
	case float64:
		return x != 0
	}
	return false
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Me يبني الموظف بشكل القديم: الهوية من accounts، والدور واللقب من الاستيراد، والصلاحيات من المحرك (منصب + يدوي).
func (s *Service) Me(ctx context.Context, a core.Actor) (*Employee, error) {
	e := &Employee{ID: a.ID, Status: "ACTIVE", SecondaryRoles: []string{}, OrgRoles: []string{}, Skills: []any{},
		Division: "ENGINEERING", Language: "ar", MonthlyLeaves: 0}
	var raw []byte
	var pos string
	var units []string
	err := s.DB.QueryRowContext(ctx, `SELECT a.display_name, a.username, a.phone, a.email,
			COALESCE((SELECT m.data FROM legacy_map m WHERE m.entity = 'employees' AND m.new_id = a.id::text ORDER BY m.updated_at DESC LIMIT 1), '{}'::jsonb),
			COALESCE((SELECT string_agg(DISTINCT p.name_ar, '، ') FROM org_effective_assignments((now() AT TIME ZONE 'Asia/Baghdad')::date) ea JOIN org_positions p ON p.id = ea.position_id WHERE ea.account_id = a.id), ''),
			COALESCE((SELECT array_agg(DISTINCT u.code) FROM org_effective_assignments((now() AT TIME ZONE 'Asia/Baghdad')::date) ea JOIN org_positions p ON p.id = ea.position_id JOIN org_units u ON u.id = p.unit_id WHERE ea.account_id = a.id), '{}')
		FROM accounts a WHERE a.id = $1 AND a.kind = 'staff' AND a.active`, a.ID).
		Scan(&e.Name, &e.Username, &e.Phone, &e.Email, &raw, &pos, pq.Array(&units))
	if err != nil {
		return nil, err
	}
	e.Position = strPtr(pos)
	var ld legacyData
	_ = json.Unmarshal(raw, &ld)
	e.IsLeader, e.HasDrivingLicense, e.IsTrainee = truthy(ld.IsLeader), truthy(ld.DrivingLic), truthy(ld.IsTrainee)
	if f, ok := ld.MonthlyLeaves.(float64); ok {
		e.MonthlyLeaves = int(f)
	}
	e.JobTitle, e.Department, e.HireDate = strPtr(ld.OldJobTitle), strPtr(ld.OldDepartment), strPtr(dayOnly(ld.HireDate))
	if ld.OldDivision == "DECOR" {
		e.Division = "DECOR"
	}

	caps, err := s.Engine.Capabilities(ctx, a)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, c := range caps {
		have[c.Action] = true
	}
	e.Role = RoleFor(ld.OldRole, have, a.IsOwner)
	e.ActualRole = e.Role
	if a.IsOwner {
		e.ActualRole, e.V2Owner = "OWNER", true
	}
	e.Permissions = translate(have, e.Role, a.IsOwner)
	if !a.IsOwner {
		e.Permissions = append(e.Permissions, unitDoors(units)...)
	}
	sort.Strings(e.Permissions)
	return e, nil
}

// RoleFor الدور اللي تشوفه الواجهة القديمة. الدور يبقى مثل القديم (القائمة والشاشات نفسها)،
// بس الأدوار اللي تفتح كلشي بالواجهة (ADMIN، MONITOR) لازم يسندها منصبه بـv2 — وإلا تنزل لدور مكتبي عادي
// والصلاحيات المترجمة تفتحله شغله (طلب دازاي 12-10: «الصلاحيات ع المناصب»).
func RoleFor(old string, have map[string]bool, owner bool) string {
	if owner {
		return "ADMIN"
	}
	switch old {
	case "ADMIN", "OWNER":
		if have["authz.manage"] {
			return "ADMIN"
		}
		return "SALES"
	case "MONITOR":
		for _, act := range oldPerms["monitoring"] {
			if have[act] {
				return "MONITOR"
			}
		}
		return "SALES"
	case "":
		return "SALES"
	}
	return old
}

// dayOnly التاريخ بلا وقت (بتوقيت بغداد) — الاستيراد ممكن يجيب طابع وقت كامل.
func dayOnly(v string) string {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.In(baghdad).Format("2006-01-02")
	}
	return v
}
