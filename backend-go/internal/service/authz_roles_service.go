package service

import (
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"staffmange-api/internal/model"
)

// ═══ المرحلة ١ج (12-10): الأدوار وأدوار المناصب والمنح المباشرة — نفس شاشات v2 ═══
//
// - الدور = صلاحيات باسم. ينربط بمنصب (وحدة، أو إدارة، أو نوع منصب بكل الشركة).
//   صلاحيات الدور تدخل بحساب المنصب نفسه (orgDesired)، فتنطبق بنفس آلية الهيكل الحالية
//   (EmployeePermission + OrgPermissionGrant) وكل الشاشات والمسارات تشوفها بلا تغيير.
// - المنحة المباشرة (MANUAL) = استثناء لشخص بسبب، ويا مدة اختيارية. تنكتب بـ"EmployeePermission"
//   بنفس اللحظة، وتنشال لما تنسحب أو تخلص مدتها — إلا إذا المنصب أو منحة ثانية يغطيها.
// - كلشي ما ينحذف: الدور يتقاعد، والصلاحية تنشال بتاريخ، والربط ينتهي بسبب.

var (
	ErrAuthzInvalid  = errors.New("البيانات غير صحيحة")
	ErrAuthzNotFound = errors.New("العنصر غير موجود")
)

type authzErr struct{ msg string }

func (e authzErr) Error() string { return e.msg }
func (e authzErr) Unwrap() error { return ErrAuthzInvalid }

func invalid(msg string) error { return authzErr{msg} }

// AuthzPositionLink ربط دور بمنصب.
type AuthzPositionLink struct {
	ID           string   `json:"id" db:"id"`
	RoleID       string   `json:"roleId" db:"roleId"`
	DivisionID   *string  `json:"divisionId" db:"divisionId"`
	UnitID       *string  `json:"unitId" db:"unitId"`
	Position     *string  `json:"position" db:"position"`
	IncludeUnits bool     `json:"includeUnits" db:"includeUnits"`
	Label        string   `json:"label" db:"label"`
	Holders      []string `json:"holders" db:"-"`
}

// AuthzRoleView الدور ويا صلاحياته ومناصبه ومنو ماسكه هسه.
type AuthzRoleView struct {
	ID          string              `json:"id" db:"id"`
	Name        string              `json:"name" db:"name"`
	Description string              `json:"description" db:"description"`
	CreatedAt   time.Time           `json:"createdAt" db:"createdAt"`
	Permissions []ShadowPerm        `json:"permissions" db:"-"`
	Positions   []AuthzPositionLink `json:"positions" db:"-"`
}

const positionLabelSQL = `
	CASE pr.position WHEN 'DIRECTOR' THEN 'المدير' WHEN 'DEPUTY' THEN 'النائب' WHEN 'MEMBER' THEN 'الأعضاء' ELSE 'كل المناصب' END
	|| ' — ' || COALESCE(u.name, d.name || CASE WHEN pr."includeUnits" THEN ' ووحداتها' ELSE '' END, 'الشركة كلها')`

func (s *AuthzService) labels() (map[string]string, error) {
	rows := []ShadowPerm{}
	if err := s.db.Select(&rows, `SELECT name, label FROM "Permission"`); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Name] = r.Label
	}
	return out, nil
}

// Roles كل الأدوار السارية.
func (s *AuthzService) Roles() ([]AuthzRoleView, error) {
	roles := []AuthzRoleView{}
	if err := s.db.Select(&roles, `SELECT id, name, description, "createdAt" FROM "AuthzRole" WHERE "retiredAt" IS NULL ORDER BY name`); err != nil {
		return nil, err
	}
	labels, err := s.labels()
	if err != nil {
		return nil, err
	}
	perms := []struct {
		Role string `db:"roleId"`
		Perm string `db:"permission"`
	}{}
	if err := s.db.Select(&perms, `SELECT "roleId", permission FROM "AuthzRolePermission" WHERE "removedAt" IS NULL ORDER BY permission`); err != nil {
		return nil, err
	}
	links := []AuthzPositionLink{}
	if err := s.db.Select(&links, `
		SELECT pr.id, pr."roleId", pr."divisionId", pr."unitId", pr.position, pr."includeUnits", `+positionLabelSQL+` AS label
		FROM "AuthzPositionRole" pr
		LEFT JOIN "OrgUnit" u ON u.id = pr."unitId"
		LEFT JOIN "OrgDivision" d ON d.id = pr."divisionId"
		WHERE pr."endedAt" IS NULL ORDER BY pr."createdAt"`); err != nil {
		return nil, err
	}
	holders := []struct {
		Link string `db:"linkId"`
		Name string `db:"name"`
	}{}
	if err := s.db.Select(&holders, `
		SELECT DISTINCT pr.id AS "linkId", e.name FROM "AuthzPositionRole" pr
		JOIN "OrgAssignment" a ON a."endedAt" IS NULL
		  AND (pr.position IS NULL OR pr.position = a.position)
		  AND (pr."unitId" = a."unitId"
		    OR (pr."unitId" IS NULL AND pr."divisionId" = a."divisionId" AND (a."unitId" IS NULL OR pr."includeUnits"))
		    OR (pr."unitId" IS NULL AND pr."divisionId" IS NULL))
		JOIN "Employee" e ON e.id = a."employeeId" AND e.status = 'ACTIVE'
		WHERE pr."endedAt" IS NULL ORDER BY e.name`); err != nil {
		return nil, err
	}
	byLink := map[string][]string{}
	for _, h := range holders {
		byLink[h.Link] = append(byLink[h.Link], h.Name)
	}
	idx := map[string]int{}
	for i := range roles {
		idx[roles[i].ID] = i
		roles[i].Permissions = []ShadowPerm{}
		roles[i].Positions = []AuthzPositionLink{}
	}
	for _, p := range perms {
		if i, ok := idx[p.Role]; ok {
			l := labels[p.Perm]
			if l == "" {
				l = p.Perm
			}
			roles[i].Permissions = append(roles[i].Permissions, ShadowPerm{Name: p.Perm, Label: l})
		}
	}
	for _, l := range links {
		if i, ok := idx[l.RoleID]; ok {
			l.Holders = byLink[l.ID]
			if l.Holders == nil {
				l.Holders = []string{}
			}
			roles[i].Positions = append(roles[i].Positions, l)
		}
	}
	return roles, nil
}

func cleanName(name string, min, max int) (string, bool) {
	name = strings.Join(strings.Fields(name), " ")
	n := utf8.RuneCountInString(name)
	return name, n >= min && n <= max
}

// SaveRole ينشئ دور (id فاضي) أو يعدّل اسمه ووصفه وصلاحياته. الصلاحيات المشالة تبقى بالسجل.
func (s *AuthzService) SaveRole(actorID, id, name, description string, permissions []string) (string, error) {
	name, ok := cleanName(name, 2, 60)
	if !ok {
		return "", invalid("اسم الدور من حرفين إلى ٦٠ حرفاً")
	}
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > 300 {
		return "", invalid("الوصف لا يتجاوز ٣٠٠ حرف")
	}
	want := map[string]bool{}
	for _, p := range permissions {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ownerOnly := model.PermissionOwnerOnly[p]; ownerOnly {
			return "", invalid("صلاحيات المالك لا توضع في دور، تُمنح للشخص مباشرة")
		}
		want[p] = true
	}
	if len(want) == 0 {
		return "", invalid("اختر صلاحية واحدة على الأقل")
	}
	names := make([]string, 0, len(want))
	for p := range want {
		names = append(names, p)
	}
	var known int
	if err := s.db.Get(&known, `SELECT count(*) FROM "Permission" WHERE name = ANY($1)`, pq.Array(names)); err != nil {
		return "", err
	}
	if known != len(names) {
		return "", invalid("صلاحية غير معروفة")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var dup int
	if err := tx.Get(&dup, `SELECT count(*) FROM "AuthzRole" WHERE "retiredAt" IS NULL AND name = $1 AND id <> $2`, name, id); err != nil {
		return "", err
	}
	if dup > 0 {
		return "", invalid("يوجد دور بهذا الاسم")
	}
	if id == "" {
		if err := tx.Get(&id, `INSERT INTO "AuthzRole" (name, description, "createdById")
			VALUES ($1, $2, (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, ''))) RETURNING id`, name, description, actorID); err != nil {
			return "", err
		}
	} else {
		res, err := tx.Exec(`UPDATE "AuthzRole" SET name = $2, description = $3 WHERE id = $1 AND "retiredAt" IS NULL`, id, name, description)
		if err != nil {
			return "", err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", ErrAuthzNotFound
		}
	}
	cur := []string{}
	if err := tx.Select(&cur, `SELECT permission FROM "AuthzRolePermission" WHERE "roleId" = $1 AND "removedAt" IS NULL`, id); err != nil {
		return "", err
	}
	changed := false
	have := map[string]bool{}
	for _, p := range cur {
		have[p] = true
		if !want[p] {
			if _, err := tx.Exec(`UPDATE "AuthzRolePermission" SET "removedAt" = now(),
				"removedById" = (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, ''))
				WHERE "roleId" = $1 AND permission = $2 AND "removedAt" IS NULL`, id, p, actorID); err != nil {
				return "", err
			}
			changed = true
		}
	}
	for _, p := range names {
		if !have[p] {
			if _, err := tx.Exec(`INSERT INTO "AuthzRolePermission" ("roleId", permission, "addedById")
				VALUES ($1, $2, (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, '')))`, id, p, actorID); err != nil {
				return "", err
			}
			changed = true
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	if changed {
		return id, s.org.resyncAll("تعديل الدور: " + name)
	}
	return id, nil
}

// RetireRole يوقف الدور (ما ينحذف)، وأصحاب مناصبه يفقدون صلاحياته إلا إذا جاتهم من مصدر ثاني.
func (s *AuthzService) RetireRole(actorID, id string) error {
	var name string
	err := s.db.Get(&name, `UPDATE "AuthzRole" SET "retiredAt" = now(),
		"retiredById" = (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($2, ''))
		WHERE id = $1 AND "retiredAt" IS NULL RETURNING name`, id, actorID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAuthzNotFound
	}
	if err != nil {
		return err
	}
	return s.org.resyncAll("إيقاف الدور: " + name)
}

// AttachInput ربط دور بمنصب.
type AttachInput struct {
	RoleID       string `json:"roleId"`
	DivisionID   string `json:"divisionId"`
	UnitID       string `json:"unitId"`
	Position     string `json:"position"`
	IncludeUnits bool   `json:"includeUnits"`
}

// Attach يربط الدور بمنصب. الوحدة تحدد إدارتها، والإدارة بلا وحدة = مناصب الإدارة نفسها.
func (s *AuthzService) Attach(actorID string, in AttachInput) (string, error) {
	switch in.Position {
	case "", "DIRECTOR", "DEPUTY", "MEMBER":
	default:
		return "", invalid("نوع المنصب غير صحيح")
	}
	var role string
	if err := s.db.Get(&role, `SELECT name FROM "AuthzRole" WHERE id = $1 AND "retiredAt" IS NULL`, in.RoleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrAuthzNotFound
		}
		return "", err
	}
	if in.UnitID != "" {
		if err := s.db.Get(&in.DivisionID, `SELECT "divisionId" FROM "OrgUnit" WHERE id = $1`, in.UnitID); err != nil {
			return "", invalid("الوحدة غير موجودة")
		}
		in.IncludeUnits = false
	} else if in.DivisionID != "" {
		var n int
		if err := s.db.Get(&n, `SELECT count(*) FROM "OrgDivision" WHERE id = $1`, in.DivisionID); err != nil || n == 0 {
			return "", invalid("الإدارة غير موجودة")
		}
	} else {
		in.IncludeUnits = false
		if in.Position == "" {
			return "", invalid("لربط الدور بكل الشركة اختر نوع المنصب (المدراء أو النواب أو الأعضاء)")
		}
	}
	var dup int
	if err := s.db.Get(&dup, `SELECT count(*) FROM "AuthzPositionRole" WHERE "endedAt" IS NULL AND "roleId" = $1
		AND "divisionId" IS NOT DISTINCT FROM NULLIF($2, '') AND "unitId" IS NOT DISTINCT FROM NULLIF($3, '')
		AND position IS NOT DISTINCT FROM NULLIF($4, '') AND "includeUnits" = $5`,
		in.RoleID, in.DivisionID, in.UnitID, in.Position, in.IncludeUnits); err != nil {
		return "", err
	}
	if dup > 0 {
		return "", invalid("الدور مربوط بهذا المنصب مسبقاً")
	}
	var id string
	if err := s.db.Get(&id, `INSERT INTO "AuthzPositionRole" ("roleId", "divisionId", "unitId", position, "includeUnits", "createdById")
		VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), $5, (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($6, '')))
		RETURNING id`, in.RoleID, in.DivisionID, in.UnitID, in.Position, in.IncludeUnits, actorID); err != nil {
		return "", err
	}
	return id, s.org.resyncAll("ربط الدور بمنصب: " + role)
}

// Detach ينهي ربط دور بمنصب بسبب.
func (s *AuthzService) Detach(actorID, id, reason string) error {
	reason, ok := cleanName(reason, 3, 300)
	if !ok {
		return invalid("اكتب سبباً من ثلاثة أحرف على الأقل")
	}
	res, err := s.db.Exec(`UPDATE "AuthzPositionRole" SET "endedAt" = now(), "endReason" = $2,
		"endedById" = (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, ''))
		WHERE id = $1 AND "endedAt" IS NULL`, id, reason, actorID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAuthzNotFound
	}
	return s.org.resyncAll("فك دور عن منصب: " + reason)
}

// AuthzGrantView منحة مباشرة بالقائمة.
type AuthzGrantView struct {
	ID           string     `json:"id" db:"id"`
	EmployeeID   string     `json:"employeeId" db:"employeeId"`
	EmployeeName string     `json:"employeeName" db:"employeeName"`
	Permission   string     `json:"permission" db:"permission"`
	Label        string     `json:"label" db:"label"`
	Source       string     `json:"source" db:"source"`
	Reason       string     `json:"reason" db:"reason"`
	ValidUntil   *time.Time `json:"validUntil" db:"validUntil"`
	CreatedAt    time.Time  `json:"createdAt" db:"createdAt"`
	CreatedBy    *string    `json:"createdBy" db:"createdBy"`
	CoveredByPos bool       `json:"coveredByPosition" db:"-"`
}

// Grants المنح المباشرة السارية — «تقرير الاستثناءات» حتى ما تتراكم.
func (s *AuthzService) Grants() ([]AuthzGrantView, error) {
	rows := []AuthzGrantView{}
	if err := s.db.Select(&rows, `
		SELECT g.id, g."employeeId", e.name AS "employeeName", g.permission, COALESCE(p.label, g.permission) AS label,
			g.source, g.reason, g."validUntil", g."createdAt", c.name AS "createdBy"
		FROM "AuthzGrant" g JOIN "Employee" e ON e.id = g."employeeId"
		LEFT JOIN "Permission" p ON p.name = g.permission
		LEFT JOIN "Employee" c ON c.id = g."createdById"
		WHERE g."revokedAt" IS NULL AND e.status = 'ACTIVE' AND e.role <> 'OWNER'
		ORDER BY e.name, label`); err != nil {
		return nil, err
	}
	cache := map[string]map[string]bool{}
	for i := range rows {
		d, ok := cache[rows[i].EmployeeID]
		if !ok {
			var err error
			if d, err = orgDesired(s.db, rows[i].EmployeeID); err != nil {
				return nil, err
			}
			cache[rows[i].EmployeeID] = d
		}
		rows[i].CoveredByPos = d[rows[i].Permission]
	}
	return rows, nil
}

// GrantInput منحة مباشرة جديدة.
type GrantInput struct {
	EmployeeID string     `json:"employeeId"`
	Permission string     `json:"permission"`
	Reason     string     `json:"reason"`
	ValidUntil *time.Time `json:"validUntil"`
}

// Grant يمنح صلاحية لشخص بسبب (ومدة اختيارية)، وتشتغل فوراً.
func (s *AuthzService) Grant(actorID string, in GrantInput) (string, error) {
	reason, ok := cleanName(in.Reason, 3, 300)
	if !ok {
		return "", invalid("اكتب سبب المنحة (ثلاثة أحرف على الأقل)")
	}
	if in.ValidUntil != nil && !in.ValidUntil.After(time.Now().Add(time.Minute)) {
		return "", invalid("تاريخ الانتهاء يجب أن يكون في المستقبل")
	}
	if in.EmployeeID != "" && in.EmployeeID == actorID {
		return "", invalid("لا يمنح أحدٌ نفسه صلاحية")
	}
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var role string
	if err := tx.Get(&role, `SELECT role::text FROM "Employee" WHERE id = $1 AND status = 'ACTIVE' FOR UPDATE`, in.EmployeeID); err != nil {
		return "", invalid("الموظف غير موجود أو موقوف")
	}
	if role == "OWNER" {
		return "", invalid("المالك يملك كل الصلاحيات")
	}
	var pid string
	if err := tx.Get(&pid, `SELECT id FROM "Permission" WHERE name = $1`, in.Permission); err != nil {
		return "", invalid("صلاحية غير معروفة")
	}
	var live int
	if err := tx.Get(&live, `SELECT count(*) FROM "AuthzGrant" WHERE "employeeId" = $1 AND permission = $2 AND "revokedAt" IS NULL`,
		in.EmployeeID, in.Permission); err != nil {
		return "", err
	}
	if live > 0 {
		return "", invalid("لديه منحة سارية لهذه الصلاحية")
	}
	var id string
	if err := tx.Get(&id, `INSERT INTO "AuthzGrant" ("employeeId", permission, source, reason, "validUntil", "createdById")
		VALUES ($1, $2, 'MANUAL', $3, $4, (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($5, ''))) RETURNING id`,
		in.EmployeeID, in.Permission, reason, in.ValidUntil, actorID); err != nil {
		return "", err
	}
	// تنكتب بالجدول الي يقراه النظام كله، والمنع اليدوي القديم ينمسح (نفس شاشة الصلاحيات الحالية)
	if _, err := tx.Exec(`INSERT INTO "EmployeePermission" (id, "employeeId", "permissionId")
		VALUES (gen_random_uuid()::text, $1, $2) ON CONFLICT ("employeeId", "permissionId") DO NOTHING`, in.EmployeeID, pid); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`DELETE FROM "PermissionRevoke" WHERE "employeeId" = $1 AND permission = $2`, in.EmployeeID, in.Permission); err != nil {
		return "", err
	}
	if err := grantAudit(tx, in.EmployeeID, actorID, "ADD", in.Permission, "منحة مباشرة: "+reason); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

type execer interface {
	Exec(q string, args ...any) (sql.Result, error)
}

func grantAudit(tx execer, empID, actorID, action, perm, reason string) error {
	if _, err := tx.Exec(`INSERT INTO "PermissionAuditLog" ("employeeId", "actorId", action, permission, reason)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5)`, empID, actorID, action, perm, reason); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE "Employee" SET "accessVersion" = "accessVersion" + 1 WHERE id = $1`, empID)
	return err
}

// RevokeGrant يسحب منحة بسبب. الصلاحية تنشال من الموظف إلا إذا منصبه أو منحة ثانية تغطيها.
func (s *AuthzService) RevokeGrant(actorID, id, reason string) error {
	reason, ok := cleanName(reason, 3, 300)
	if !ok {
		return invalid("اكتب سبب السحب (ثلاثة أحرف على الأقل)")
	}
	return s.revoke(actorID, id, reason, "REMOVE")
}

func (s *AuthzService) revoke(actorID, id, reason, action string) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var g struct {
		Emp  string `db:"employeeId"`
		Perm string `db:"permission"`
	}
	if err := tx.Get(&g, `UPDATE "AuthzGrant" SET "revokedAt" = now(), "revokeReason" = $2,
		"revokedById" = (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, ''))
		WHERE id = $1 AND "revokedAt" IS NULL RETURNING "employeeId", permission`, id, reason, actorID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAuthzNotFound
		}
		return err
	}
	var other int
	if err := tx.Get(&other, `SELECT count(*) FROM "AuthzGrant" WHERE "employeeId" = $1 AND permission = $2 AND "revokedAt" IS NULL`,
		g.Emp, g.Perm); err != nil {
		return err
	}
	desired, err := orgDesired(tx, g.Emp)
	if err != nil {
		return err
	}
	if other == 0 && !desired[g.Perm] {
		if _, err := tx.Exec(`DELETE FROM "EmployeePermission" WHERE "employeeId" = $1
			AND "permissionId" = (SELECT id FROM "Permission" WHERE name = $2)`, g.Emp, g.Perm); err != nil {
			return err
		}
		// «انشالت بقصد»: قوالب الأدوار القديمة ما ترجّعها (نفس شاشة الصلاحيات الحالية)
		if _, err := tx.Exec(`INSERT INTO "PermissionRevoke" ("employeeId", permission, "revokedById")
			VALUES ($1, $2, (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, ''))) ON CONFLICT DO NOTHING`,
			g.Emp, g.Perm, actorID); err != nil {
			return err
		}
		if err := grantAudit(tx, g.Emp, actorID, action, g.Perm, "سحب منحة مباشرة: "+reason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AdoptCovered (المرحلة ١ج+ — 12-10) المنح الي يغطيها المنصب أصلاً تنسحب، والمنصب يصير مصدرها
// (علامة OrgPermissionGrant). الوصول ما يتغيّر هسه؛ بس لو ترك المنصب تنشال وياه — مثل v2:
// المنصب هو الأساس والمنحة استثناء. يرجّع عدد المنح المسحوبة.
func (s *AuthzService) AdoptCovered(actorID, reason string) (int, error) {
	reason, ok := cleanName(reason, 3, 300)
	if !ok {
		return 0, invalid("اكتب سبب الاعتماد (ثلاثة أحرف على الأقل)")
	}
	grants, err := s.Grants()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, g := range grants {
		if !g.CoveredByPos {
			continue
		}
		done, err := s.adoptOne(actorID, g.ID, reason)
		if err != nil {
			return n, err
		}
		if done {
			n++
		}
	}
	return n, nil
}

func (s *AuthzService) adoptOne(actorID, id, reason string) (bool, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var g struct {
		Emp  string `db:"employeeId"`
		Perm string `db:"permission"`
	}
	if err := tx.Get(&g, `SELECT "employeeId", permission FROM "AuthzGrant" WHERE id = $1 AND "revokedAt" IS NULL FOR UPDATE`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	// نعيد الفحص داخل المعاملة: لو تغيّر المنصب بالأثناء ما نلمسها
	desired, err := orgDesired(tx, g.Emp)
	if err != nil {
		return false, err
	}
	if !desired[g.Perm] {
		return false, nil
	}
	if _, err := tx.Exec(`UPDATE "AuthzGrant" SET "revokedAt" = now(), "revokeReason" = $2,
		"revokedById" = (SELECT e.id FROM "Employee" e WHERE e.id = NULLIF($3, '')) WHERE id = $1`,
		id, "المنصب صار مصدرها: "+reason, actorID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`INSERT INTO "OrgPermissionGrant" ("employeeId", permission) VALUES ($1, $2) ON CONFLICT DO NOTHING`, g.Emp, g.Perm); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM "PermissionRevoke" WHERE "employeeId" = $1 AND permission = $2`, g.Emp, g.Perm); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`INSERT INTO "PermissionAuditLog" ("employeeId", "actorId", action, permission, reason)
		VALUES ($1, NULLIF($2, ''), 'ORG_ADOPT', $3, $4)`, g.Emp, actorID, g.Perm, "المنصب صار مصدر الصلاحية: "+reason); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// ExpireDue يسحب المنح الي خلصت مدتها (مهمة دورية). يرجّع عددها.
func (s *AuthzService) ExpireDue() (int, error) {
	ids := []string{}
	if err := s.db.Select(&ids, `SELECT id FROM "AuthzGrant" WHERE "revokedAt" IS NULL AND "validUntil" IS NOT NULL AND "validUntil" <= now()`); err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		err := s.revoke("", id, "انتهت مدة المنحة", "EXPIRE")
		if errors.Is(err, ErrAuthzNotFound) {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// OrgOption الإدارات والوحدات لاختيار المنصب بشاشة الأدوار.
type OrgOption struct {
	DivisionID string  `json:"divisionId" db:"divisionId"`
	Division   string  `json:"division" db:"division"`
	UnitID     *string `json:"unitId" db:"unitId"`
	Unit       *string `json:"unit" db:"unit"`
}

func (s *AuthzService) OrgOptions() ([]OrgOption, error) {
	rows := []OrgOption{}
	err := s.db.Select(&rows, `
		SELECT "divisionId", division, "unitId", unit FROM (
			SELECT d.id AS "divisionId", d.name AS division, NULL::text AS "unitId", NULL::text AS unit, d.sort AS ds, -1 AS us
			FROM "OrgDivision" d
			UNION ALL
			SELECT d.id, d.name, u.id, u.name, d.sort, u.sort FROM "OrgUnit" u JOIN "OrgDivision" d ON d.id = u."divisionId"
		) x ORDER BY ds, division, us`)
	return rows, err
}
