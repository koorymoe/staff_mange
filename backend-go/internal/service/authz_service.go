package service

import (
	"sort"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ═══ المرحلة ١أ (12-10): صلاحيات v2 على النظام الحالي — «وضع الظل» ═══
//
// قرار (ع) 12-10: نبني النظام الحالي من الداخل على بناء v2 بلا نقل بيانات، وأخطر شي
// إن موظف يخسر صلاحية. فبـv2 الصلاحية تجي من مصدرين بس:
//   ١) المنصب — هنا: OrgAssignment + OrgBundle (نفس orgDesired) ناقص الي شالها المدير بيده
//      (PermissionRevoke) حتى يبقى نفس سلوك اليوم.
//   ٢) المنحة المباشرة — "AuthzGrant": لشخص، بسبب وتاريخ ونطاق، وما تنحذف.
//
// هسه الوصول الفعلي بعده من "EmployeePermission" (ما تغيّر شي). الجدول الجديد يتعبّى من
// صلاحيات اليوم (BASELINE) ويتبع كل تغيير بالشاشات الحالية (MIRROR بـtrigger)، والتقرير يگول
// للمالك: لو انقلب المصدر هسه، منو يخسر شنو. القلب نفسه (١ب) خطوة ثانية بموافقة المالك.

type AuthzService struct {
	db  *sqlx.DB
	org *OrgService // لإعادة حساب صلاحيات المناصب بعد تغيير الأدوار
}

func NewAuthzService(db *sqlx.DB, org *OrgService) *AuthzService {
	return &AuthzService{db: db, org: org}
}

const baselineReason = "صلاحيات قائمة قبل اعتماد المناصب (المرحلة الأولى)"

// ReconcileResult شكد منحة انضافت (صلاحية موجودة بلا مصدر بالنموذج الجديد) وشكد انسحبت
// (منحة مرآة لصلاحية ما عادت موجودة).
type ReconcileResult struct {
	Added   int `json:"added"`
	Revoked int `json:"revoked"`
}

// Reconcile يخلّي النموذج الجديد يغطي كل صلاحية حالية. آمن للتكرار (عند التشغيل وبطلب
// المالك): يضيف منحة BASELINE لكل صلاحية بـ"EmployeePermission" ما يغطيها المنصب ولا منحة
// حية، ويسحب منح المرآة الي صلاحيتها انشالت. ما يمس المنح اليدوية (MANUAL).
func (s *AuthzService) Reconcile(actorID string) (ReconcileResult, error) {
	res := ReconcileResult{}
	tx, err := s.db.Beginx()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	rows := []struct {
		Emp  string `db:"employeeId"`
		Perm string `db:"name"`
	}{}
	if err := tx.Select(&rows, `
		SELECT ep."employeeId", p.name FROM "EmployeePermission" ep
		JOIN "Permission" p ON p.id = ep."permissionId"
		WHERE NOT EXISTS (SELECT 1 FROM "AuthzGrant" a WHERE a."employeeId" = ep."employeeId"
			AND a.permission = p.name AND a."revokedAt" IS NULL
			AND a."validFrom" <= now() AND (a."validUntil" IS NULL OR a."validUntil" > now()))
		ORDER BY ep."employeeId", p.name`); err != nil {
		return res, err
	}
	desired := map[string]map[string]bool{}
	for _, r := range rows {
		d, ok := desired[r.Emp]
		if !ok {
			if d, err = orgDesired(tx, r.Emp); err != nil {
				return res, err
			}
			desired[r.Emp] = d
		}
		if d[r.Perm] {
			continue // المنصب يغطيها
		}
		out, err := tx.Exec(`INSERT INTO "AuthzGrant" ("employeeId", permission, source, reason, "createdById")
			VALUES ($1, $2, 'BASELINE', $3, (SELECT id FROM "Employee" WHERE id = NULLIF($4, '')))
			ON CONFLICT DO NOTHING`, r.Emp, r.Perm, baselineReason, actorID)
		if err != nil {
			return res, err
		}
		n, _ := out.RowsAffected()
		res.Added += int(n)
	}
	out, err := tx.Exec(`
		UPDATE "AuthzGrant" a SET "revokedAt" = now(), "revokedById" = (SELECT id FROM "Employee" WHERE id = NULLIF($1, '')),
			"revokeReason" = 'الصلاحية ما عادت موجودة بالشاشات الحالية'
		WHERE a."revokedAt" IS NULL
		  AND NOT EXISTS (SELECT 1 FROM "EmployeePermission" ep JOIN "Permission" p ON p.id = ep."permissionId"
			WHERE ep."employeeId" = a."employeeId" AND p.name = a.permission)`, actorID)
	if err != nil {
		return res, err
	}
	n, _ := out.RowsAffected()
	res.Revoked = int(n)
	return res, tx.Commit()
}

// ShadowPerm صلاحية بالتقرير ويا تسميتها.
type ShadowPerm struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// ShadowEmployee مقارنة موظف واحد: اليوم مقابل النموذج الجديد.
type ShadowEmployee struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Role         string       `json:"role"`
	Positions    []string     `json:"positions"`
	Current      int          `json:"current"`
	FromPosition []ShadowPerm `json:"fromPosition"`
	FromGrant    []ShadowPerm `json:"fromGrant"`
	Missing      []ShadowPerm `json:"missing"` // عنده اليوم وما يغطيها النموذج الجديد — لازم تكون صفر
	Extra        []ShadowPerm `json:"extra"`   // النموذج الجديد يعطيها وهو اليوم ما عنده
}

type ShadowSummary struct {
	Employees        int `json:"employees"`
	WithMissing      int `json:"withMissing"`
	Missing          int `json:"missing"`
	Extra            int `json:"extra"`
	Current          int `json:"current"`
	CoveredByPos     int `json:"coveredByPosition"`
	CoveredByGrant   int `json:"coveredByGrant"`
	WithPosition     int `json:"withPosition"`
	GrantsBaseline   int `json:"grantsBaseline"`
	GrantsMirror     int `json:"grantsMirror"`
	GrantsManual     int `json:"grantsManual"`
	GrantsRevokedAll int `json:"grantsRevoked"`
}

type ShadowReport struct {
	GeneratedAt time.Time        `json:"generatedAt"`
	Summary     ShadowSummary    `json:"summary"`
	Employees   []ShadowEmployee `json:"employees"`
}

// Report قراءة بس: لكل موظف شغّال (غير المالك) صلاحياته اليوم، ومن وين تجيه بالنموذج الجديد،
// والفرق. Missing لازم يكون صفر قبل أي قلب للمصدر.
func (s *AuthzService) Report() (*ShadowReport, error) {
	labels := map[string]string{}
	lr := []struct {
		Name  string `db:"name"`
		Label string `db:"label"`
	}{}
	if err := s.db.Select(&lr, `SELECT name, label FROM "Permission"`); err != nil {
		return nil, err
	}
	for _, l := range lr {
		labels[l.Name] = l.Label
	}
	perm := func(n string) ShadowPerm {
		l := labels[n]
		if l == "" {
			l = n
		}
		return ShadowPerm{Name: n, Label: l}
	}
	emps := []struct {
		ID        string         `db:"id"`
		Name      string         `db:"name"`
		Role      string         `db:"role"`
		Positions pq.StringArray `db:"positions"`
	}{}
	if err := s.db.Select(&emps, `
		SELECT e.id, e.name, e.role::text AS role,
			COALESCE(ARRAY(
				SELECT CASE a.position WHEN 'DIRECTOR' THEN 'مدير' WHEN 'DEPUTY' THEN 'نائب' ELSE 'عضو' END
					|| ' ' || COALESCE(u.name, d.name)
				FROM "OrgAssignment" a JOIN "OrgDivision" d ON d.id = a."divisionId"
				LEFT JOIN "OrgUnit" u ON u.id = a."unitId"
				WHERE a."employeeId" = e.id AND a."endedAt" IS NULL ORDER BY d.sort, u.sort), '{}') AS positions
		FROM "Employee" e WHERE e.status = 'ACTIVE' AND e.role::text <> 'OWNER' ORDER BY e.name`); err != nil {
		return nil, err
	}
	type pair struct {
		Emp  string `db:"employeeId"`
		Perm string `db:"permission"`
	}
	load := func(q string) (map[string]map[string]bool, error) {
		rows := []pair{}
		if err := s.db.Select(&rows, q); err != nil {
			return nil, err
		}
		m := map[string]map[string]bool{}
		for _, r := range rows {
			if m[r.Emp] == nil {
				m[r.Emp] = map[string]bool{}
			}
			m[r.Emp][r.Perm] = true
		}
		return m, nil
	}
	current, err := load(`SELECT ep."employeeId", p.name AS permission FROM "EmployeePermission" ep JOIN "Permission" p ON p.id = ep."permissionId"`)
	if err != nil {
		return nil, err
	}
	grants, err := load(`SELECT "employeeId", permission FROM "AuthzGrant" WHERE "revokedAt" IS NULL
		AND "validFrom" <= now() AND ("validUntil" IS NULL OR "validUntil" > now())`)
	if err != nil {
		return nil, err
	}
	revoked, err := load(`SELECT "employeeId", permission FROM "PermissionRevoke"`)
	if err != nil {
		return nil, err
	}
	rep := &ShadowReport{GeneratedAt: time.Now().UTC(), Employees: []ShadowEmployee{}}
	sum := &rep.Summary
	for _, e := range emps {
		pos, err := orgDesired(s.db, e.ID)
		if err != nil {
			return nil, err
		}
		for p := range revoked[e.ID] {
			delete(pos, p) // شالها المدير بيده: اليوم ما ترجع، وبالنموذج الجديد هم
		}
		cur := current[e.ID]
		row := ShadowEmployee{ID: e.ID, Name: e.Name, Role: e.Role, Positions: e.Positions, Current: len(cur),
			FromPosition: []ShadowPerm{}, FromGrant: []ShadowPerm{}, Missing: []ShadowPerm{}, Extra: []ShadowPerm{}}
		if row.Positions == nil {
			row.Positions = []string{}
		}
		all := map[string]bool{}
		for p := range cur {
			all[p] = true
		}
		for p := range pos {
			all[p] = true
		}
		for p := range grants[e.ID] {
			all[p] = true
		}
		names := make([]string, 0, len(all))
		for p := range all {
			names = append(names, p)
		}
		sort.Strings(names)
		for _, p := range names {
			inPos, inGrant, has := pos[p], grants[e.ID][p], cur[p]
			if inPos {
				row.FromPosition = append(row.FromPosition, perm(p))
			} else if inGrant {
				row.FromGrant = append(row.FromGrant, perm(p))
			}
			switch {
			case has && !inPos && !inGrant:
				row.Missing = append(row.Missing, perm(p))
			case !has && (inPos || inGrant):
				row.Extra = append(row.Extra, perm(p))
			}
			if has && inPos {
				sum.CoveredByPos++
			} else if has && inGrant {
				sum.CoveredByGrant++
			}
		}
		sum.Employees++
		sum.Current += len(cur)
		sum.Missing += len(row.Missing)
		sum.Extra += len(row.Extra)
		if len(row.Missing) > 0 {
			sum.WithMissing++
		}
		if len(e.Positions) > 0 {
			sum.WithPosition++
		}
		rep.Employees = append(rep.Employees, row)
	}
	counts := []struct {
		Source  string `db:"source"`
		Live    int    `db:"live"`
		Revoked int    `db:"revoked"`
	}{}
	if err := s.db.Select(&counts, `SELECT source, count(*) FILTER (WHERE "revokedAt" IS NULL) AS live,
		count(*) FILTER (WHERE "revokedAt" IS NOT NULL) AS revoked FROM "AuthzGrant" GROUP BY source`); err != nil {
		return nil, err
	}
	for _, c := range counts {
		switch c.Source {
		case "BASELINE":
			sum.GrantsBaseline = c.Live
		case "MIRROR":
			sum.GrantsMirror = c.Live
		case "MANUAL":
			sum.GrantsManual = c.Live
		}
		sum.GrantsRevokedAll += c.Revoked
	}
	return rep, nil
}
