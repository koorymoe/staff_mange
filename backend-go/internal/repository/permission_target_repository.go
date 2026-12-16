package repository

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ═══ نطاق صاحب صلاحية التوجيه — (ع 12-16) ═══
//
// «اريد انطي صلاحية لموظف ينطي مهام … وايضا اريد احدد الموظفين الي ينطيهم».
// الصلاحية تقول «يكدر يوجّه»، والنطاق يقول «لمنو». النطاق من أربع أنواع، وتنخلط:
//   - DIVISION إدارة بكل وحداتها · UNIT وحدة · ROLE دور وظيفي: **ديناميكية** —
//     الي ينضم يدخل وحده والي يطلع يطلع، بلا ما أحد يرجع يعدّل.
//   - EMPLOYEE موظف بالاسم.
//
// ⚠️ ماكو نطاق محفوظ = الشركة كلها. هذا مقصود: الي عنده الصلاحية قبل الميزة
// ما ينقص شغله بالتحديث، والتضييق قرار المالك لكل شخص.

const (
	TargetDivision = "DIVISION"
	TargetUnit     = "UNIT"
	TargetRole     = "ROLE"
	TargetEmployee = "EMPLOYEE"
)

// PermissionTargetsMax سقف بنود النطاق لشخص واحد — أكثر من هيج يعني «الشركة كلها» عملياً.
const PermissionTargetsMax = 300

// PermissionTarget بند نطاق واحد، مع اسمه للعرض.
type PermissionTarget struct {
	Kind     string `db:"kind" json:"kind"`
	TargetID string `db:"targetId" json:"targetId"`
	Label    string `db:"label" json:"label"`
}

type PermissionTargetRepository struct {
	db *sqlx.DB
}

func NewPermissionTargetRepository(db *sqlx.DB) *PermissionTargetRepository {
	return &PermissionTargetRepository{db: db}
}

// targetLabelSQL اسم البند: الإدارة/الوحدة/الموظف من جداولها، والدور يبقى رمزه (الواجهة تترجمه).
const targetLabelSQL = `COALESCE(CASE t.kind
		WHEN 'DIVISION' THEN (SELECT d.name FROM "OrgDivision" d WHERE d.id = t."targetId")
		WHEN 'UNIT' THEN (SELECT d.name || ' / ' || u.name FROM "OrgUnit" u JOIN "OrgDivision" d ON d.id = u."divisionId" WHERE u.id = t."targetId")
		WHEN 'EMPLOYEE' THEN (SELECT e.name FROM "Employee" e WHERE e.id = t."targetId")
	END, t."targetId")`

// OrgOption إدارة (unitId فاضي) أو وحدة بالهيكل — خيارات شاشة النطاق.
type OrgOption struct {
	DivisionID string  `db:"divisionId" json:"divisionId"`
	Division   string  `db:"division" json:"division"`
	UnitID     *string `db:"unitId" json:"unitId"`
	Unit       *string `db:"unit" json:"unit"`
}

// OrgOptions كل الإدارات ووحداتها بترتيب الهيكل: الإدارة أول وبعدها وحداتها.
func (r *PermissionTargetRepository) OrgOptions() ([]OrgOption, error) {
	rows := []OrgOption{}
	err := r.db.Select(&rows, `
		SELECT "divisionId", division, "unitId", unit FROM (
			SELECT d.id AS "divisionId", d.name AS division, NULL::text AS "unitId", NULL::text AS unit, d.sort AS ds, -1 AS us
			FROM "OrgDivision" d
			UNION ALL
			SELECT d.id, d.name, u.id, u.name, d.sort, u.sort
			FROM "OrgUnit" u JOIN "OrgDivision" d ON d.id = u."divisionId"
		) x ORDER BY ds, "divisionId", us, unit`)
	return rows, err
}

// List بنود نطاق الشخص لصلاحية. فاضية = الشركة كلها.
func (r *PermissionTargetRepository) List(employeeID, permission string) ([]PermissionTarget, error) {
	rows := []PermissionTarget{}
	err := r.db.Select(&rows, `
		SELECT t.kind, t."targetId", `+targetLabelSQL+` AS label
		FROM "PermissionTarget" t
		WHERE t."employeeId" = $1 AND t.permission = $2
		ORDER BY array_position(ARRAY['DIVISION','UNIT','ROLE','EMPLOYEE'], t.kind), label`, employeeID, permission)
	return rows, err
}

// coversSQL شرط «الموظف e داخل نطاق $1 لصلاحية $2» — مكان واحد يخدم الفحص والقائمة.
const coversSQL = `EXISTS (
		SELECT 1 FROM "PermissionTarget" t
		WHERE t."employeeId" = $1 AND t.permission = $2 AND (
			(t.kind = 'EMPLOYEE' AND t."targetId" = e.id)
			OR (t.kind = 'ROLE' AND (t."targetId" = e.role::text OR t."targetId" = ANY(COALESCE(e."secondaryRoles", '{}'::text[]))))
			OR (t.kind IN ('UNIT', 'DIVISION') AND EXISTS (
				SELECT 1 FROM "OrgAssignment" a
				WHERE a."employeeId" = e.id AND a."endedAt" IS NULL
				  AND ((t.kind = 'UNIT' AND a."unitId" = t."targetId")
				    OR (t.kind = 'DIVISION' AND a."divisionId" = t."targetId"))))
		))`

// Restricted هل للشخص نطاق محدد لهالصلاحية؟ لا = الشركة كلها.
func (r *PermissionTargetRepository) Restricted(employeeID, permission string) (bool, error) {
	var n int
	err := r.db.Get(&n, `SELECT count(*) FROM "PermissionTarget" WHERE "employeeId" = $1 AND permission = $2`, employeeID, permission)
	return n > 0, err
}

// Allows يكدر يوجّه للموظف targetID؟ خطأ بالقراءة = لا (يضيّق ما يوسّع).
func (r *PermissionTargetRepository) Allows(employeeID, permission, targetID string) (bool, error) {
	restricted, err := r.Restricted(employeeID, permission)
	if err != nil {
		return false, err
	}
	if !restricted {
		return true, nil
	}
	var ok bool
	err = r.db.Get(&ok, `SELECT `+coversSQL+` FROM "Employee" e WHERE e.id = $3`, employeeID, permission, targetID)
	if err != nil {
		return false, err
	}
	return ok, nil
}

// AllowedEmployeeIDs الموظفين الفعّالين بنطاقه. all=true = الشركة كلها (ids فاضية).
func (r *PermissionTargetRepository) AllowedEmployeeIDs(employeeID, permission string) (all bool, ids []string, err error) {
	restricted, err := r.Restricted(employeeID, permission)
	if err != nil {
		return false, nil, err
	}
	if !restricted {
		return true, nil, nil
	}
	ids = []string{}
	err = r.db.Select(&ids, `SELECT e.id FROM "Employee" e WHERE e.status = 'ACTIVE' AND `+coversSQL+` ORDER BY e.name`, employeeID, permission)
	return false, ids, err
}

// Replace يبدّل نطاق الشخص كامل ويسجّل التغيير بـ"PermissionAuditLog" (action = SCOPE).
// targets فاضية = يرجع للشركة كلها. البنود تنفحص: الإدارة/الوحدة/الموظف لازم موجودين.
func (r *PermissionTargetRepository) Replace(employeeID, permission string, targets []PermissionTarget, actorID, reason string) error {
	clean, err := r.validate(targets)
	if err != nil {
		return err
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM "PermissionTarget" WHERE "employeeId" = $1 AND permission = $2`, employeeID, permission); err != nil {
		return err
	}
	for _, t := range clean {
		if _, err := tx.Exec(`INSERT INTO "PermissionTarget" ("employeeId", permission, kind, "targetId", "createdById")
			VALUES ($1, $2, $3, $4, NULLIF($5, ''))`, employeeID, permission, t.Kind, t.TargetID, actorID); err != nil {
			return err
		}
	}
	summary := "النطاق: الشركة كلها"
	if len(clean) > 0 {
		summary = fmt.Sprintf("النطاق: %d بند محدد", len(clean))
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		summary += " — " + reason
	}
	if _, err := tx.Exec(`INSERT INTO "PermissionAuditLog" ("employeeId", "actorId", action, permission, reason)
		VALUES ($1, NULLIF($2, ''), 'SCOPE', $3, $4)`, employeeID, actorID, permission, summary); err != nil {
		return err
	}
	return tx.Commit()
}

// validate يشيل المكرر ويرفض البند المجهول — بند غلط يعني نطاق ما يغطي أحد بالسكوت.
func (r *PermissionTargetRepository) validate(in []PermissionTarget) ([]PermissionTarget, error) {
	if len(in) > PermissionTargetsMax {
		return nil, fmt.Errorf("النطاق أكبر من %d بند — اختر «الشركة كلها» بدلاً منه", PermissionTargetsMax)
	}
	seen := map[string]bool{}
	byKind := map[string][]string{}
	out := []PermissionTarget{}
	for _, t := range in {
		t.Kind = strings.ToUpper(strings.TrimSpace(t.Kind))
		t.TargetID = strings.TrimSpace(t.TargetID)
		switch t.Kind {
		case TargetDivision, TargetUnit, TargetRole, TargetEmployee:
		default:
			return nil, errors.New("نوع بند النطاق غير معروف")
		}
		if t.TargetID == "" {
			return nil, errors.New("بند نطاق فارغ")
		}
		key := t.Kind + "|" + t.TargetID
		if seen[key] {
			continue
		}
		seen[key] = true
		byKind[t.Kind] = append(byKind[t.Kind], t.TargetID)
		out = append(out, PermissionTarget{Kind: t.Kind, TargetID: t.TargetID})
	}
	checks := map[string]struct{ sql, msg string }{
		TargetDivision: {`SELECT count(*) FROM "OrgDivision" WHERE id = ANY($1)`, "إدارة غير موجودة بالهيكل"},
		TargetUnit:     {`SELECT count(*) FROM "OrgUnit" WHERE id = ANY($1)`, "وحدة غير موجودة بالهيكل"},
		TargetEmployee: {`SELECT count(*) FROM "Employee" WHERE id = ANY($1) AND status = 'ACTIVE'`, "موظف غير موجود أو غير فعّال"},
		TargetRole:     {`SELECT count(*) FROM unnest(enum_range(NULL::"EmployeeRole")) r WHERE r::text = ANY($1)`, "دور غير معروف"},
	}
	for kind, ids := range byKind {
		c := checks[kind]
		var n int
		if err := r.db.Get(&n, c.sql, pq.Array(ids)); err != nil {
			return nil, err
		}
		if n != len(ids) {
			return nil, errors.New(c.msg)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out, nil
}
