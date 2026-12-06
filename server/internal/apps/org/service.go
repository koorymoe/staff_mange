package org

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// Service الطريق الوحيد للكتابة على الهيكل والمناصب والتعيينات.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
	// Guard يقرر منو يگدر يعيّن بمنصب (المحرك: النطاق والرتبة). nil = المالك بس.
	Guard AssignGuard
}

// AssignGuard ينكتب بتطبيق authz — هنا واجهة حتى ما يصير استيراد دائري.
type AssignGuard interface {
	CanAssign(ctx context.Context, by core.Actor, unitID string, rank int) (bool, error)
}

// Hooks تطبيقات ثانية تتعلق بالنسخ (authz ينقل أدوار المناصب والمنح بالوحدات).
// تشتغل جوّا نفس المعاملة — فشلها يرجع كلشي.
type VersionHook func(ctx context.Context, tx *sql.Tx, from, to string, today time.Time) error

var (
	CloneHooks    []VersionHook // بعد نسخ الوحدات والمناصب لمسودة
	ActivateHooks []VersionHook // وقت التفعيل، قبل أرشفة القديمة
)

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var (
	codeRe        = regexp.MustCompile(`^[a-z0-9_]{2,40}$`)
	posCodeRe     = regexp.MustCompile(`^[a-z0-9_]{2,60}$`)
	kindCodeRe    = regexp.MustCompile(`^[a-z_]{2,40}$`)
	errNoVersion  = httpx.NotFound{Msg: "نسخة الهيكل مو موجودة"}
	errNoUnit     = httpx.NotFound{Msg: "الوحدة مو موجودة"}
	errNoPosition = httpx.NotFound{Msg: "المنصب مو موجود"}
	errNoAssign   = httpx.NotFound{Msg: "التعيين مو موجود"}
)

func (s *Service) today() time.Time { return clock.Day(s.Now()) }

func cleanName(n string) string { return strings.Join(strings.Fields(n), " ") }

func checkName(n string, max int) error {
	if l := utf8.RuneCountInString(n); l < 2 || l > max {
		return uerr{Msg: "الاسم لازم من 2 إلى " + itoa(max) + " حرف"}
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// translate قيود القاعدة ← رسائل مفهومة.
func translate(err error) error {
	if err == nil {
		return nil
	}
	m := err.Error()
	switch {
	case strings.Contains(m, "org_units_version_id_code_key"):
		return uerr{Msg: "رمز الوحدة مستعمل بنفس الهيكل"}
	case strings.Contains(m, "org_positions_version_id_code_key"):
		return uerr{Msg: "رمز المنصب مستعمل بنفس الهيكل"}
	case strings.Contains(m, "org_position_kinds_pkey"):
		return uerr{Msg: "رمز نوع المنصب مستعمل"}
	case strings.Contains(m, "org_assign_single_holder"):
		return uerr{Msg: "المنصب بيه شاغل بنفس الفترة — هذا المنصب لشخص واحد"}
	case strings.Contains(m, "org_assign_single_acting"):
		return uerr{Msg: "المنصب بيه وكيل بنفس الفترة"}
	case strings.Contains(m, "org_assign_no_duplicate"):
		return uerr{Msg: "الموظف معيّن بهذا المنصب بنفس الفترة"}
	case strings.Contains(m, "دائرة بالشجرة"):
		return uerr{Msg: "ما تگدر تحط الوحدة تحت وحدة من وحداتها"}
	case strings.Contains(m, "للموظفين بس"):
		return uerr{Msg: "التعيين بالمناصب للموظفين بس"}
	}
	return err
}

func record(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, tid string, changes any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: act, TargetType: ttype, TargetID: tid, Changes: changes, Reason: reason}))
}

func (s *Service) begin(ctx context.Context) (*sql.Tx, error) { return s.DB.BeginTx(ctx, nil) }

// ═══ النسخ ═══

func (s *Service) Versions(ctx context.Context) ([]Version, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, status, effective_from::text, effective_to::text, cloned_from, created_at, activated_at
		FROM org_structure_versions ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.ID, &v.Name, &v.Status, &v.EffectiveFrom, &v.EffectiveTo, &v.ClonedFrom, &v.CreatedAt, &v.ActivatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type NewVersion struct {
	Name      string `json:"name"`
	CloneFrom string `json:"cloneFrom"` // فاضي = هيكل جديد بجذر بس
	RootName  string `json:"rootName"`  // اسم الشركة للهيكل الجديد
}

// CreateVersion يفتح مسودة. المنسوخة تاخذ الوحدات والمناصب الفعالة (بلا التعيينات —
// تنتقل وقت التفعيل)، وكل وحدة ومنصب يتذكر أصله (predecessor).
func (s *Service) CreateVersion(ctx context.Context, by core.Actor, in NewVersion) (Version, error) {
	in.Name = cleanName(in.Name)
	if err := checkName(in.Name, 120); err != nil {
		return Version{}, err
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return Version{}, err
	}
	defer tx.Rollback()
	var drafts int
	tx.QueryRowContext(ctx, `SELECT count(*) FROM org_structure_versions WHERE status = 'draft'`).Scan(&drafts)
	if drafts > 0 {
		return Version{}, uerr{Msg: "أكو مسودة هيكل مفتوحة — كمّلها أو فعّلها قبل وحدة جديدة"}
	}
	var id string
	var cloned any
	if in.CloneFrom != "" {
		cloned = in.CloneFrom
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO org_structure_versions (name, cloned_from, created_by) VALUES ($1, $2, $3) RETURNING id`,
		in.Name, cloned, by.ID).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "cloned_from_fkey") {
			return Version{}, errNoVersion
		}
		return Version{}, err
	}
	if in.CloneFrom == "" {
		root := cleanName(in.RootName)
		if root == "" {
			root = "شركة الأماني"
		}
		if err := checkName(root, 120); err != nil {
			return Version{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO org_units (version_id, type_code, code, name_ar) VALUES ($1, 'company', 'company', $2)`, id, root); err != nil {
			return Version{}, translate(err)
		}
	} else {
		if err := cloneInto(ctx, tx, in.CloneFrom, id); err != nil {
			return Version{}, err
		}
		for _, h := range CloneHooks {
			if err := h(ctx, tx, in.CloneFrom, id, s.today()); err != nil {
				return Version{}, err
			}
		}
	}
	if err := record(ctx, tx, by, ActManage, "org_version", id, map[string]any{"name": in.Name, "cloneFrom": in.CloneFrom}, ""); err != nil {
		return Version{}, err
	}
	if err := tx.Commit(); err != nil {
		return Version{}, err
	}
	return s.version(ctx, id)
}

// Discard يطرح مسودة (ما تنحذف — تبقى بالسجل، وما تتفعل).
func (s *Service) Discard(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب طرح المسودة"}
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE org_structure_versions SET status = 'discarded', discarded_at = now(), discarded_by = $2, discard_reason = $3
		WHERE id = $1 AND status = 'draft'`, id, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return uerr{Msg: "بس المسودة تنطرح"}
	}
	if err := record(ctx, tx, by, ActManage, "org_version", id, map[string]string{"status": "discarded"}, reason); err != nil {
		return err
	}
	return tx.Commit()
}

func cloneInto(ctx context.Context, tx *sql.Tx, from, to string) error {
	// الوحدات الفعالة من الجذر نزولاً، وكل وحدة تاخذ id جديد وأبوها الجديد بنفس الأمر
	_, err := tx.ExecContext(ctx, `
		WITH RECURSIVE tree AS (
			SELECT u.id, 0 AS depth FROM org_units u WHERE u.version_id = $1 AND u.parent_id IS NULL
			UNION ALL
			SELECT c.id, t.depth + 1 FROM org_units c JOIN tree t ON c.parent_id = t.id WHERE c.active
		), m AS MATERIALIZED (SELECT id AS old_id, gen_random_uuid() AS new_id, depth FROM tree)
		INSERT INTO org_units (id, version_id, parent_id, type_code, code, name_ar, sort_order, predecessor_id)
		SELECT m.new_id, $2, pm.new_id, u.type_code, u.code, u.name_ar, u.sort_order, u.id
		FROM m JOIN org_units u ON u.id = m.old_id LEFT JOIN m pm ON pm.old_id = u.parent_id
		ORDER BY m.depth`, from, to)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO org_positions (version_id, unit_id, kind_code, code, name_ar, authority_rank, allows_multiple, sort_order, predecessor_id)
		SELECT $2, nu.id, p.kind_code, p.code, p.name_ar, p.authority_rank, p.allows_multiple, p.sort_order, p.id
		FROM org_positions p JOIN org_units nu ON nu.predecessor_id = p.unit_id AND nu.version_id = $2
		WHERE p.version_id = $1 AND p.active`, from, to); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE org_positions n SET reports_to = nr.id
		FROM org_positions o JOIN org_positions nr ON nr.predecessor_id = o.reports_to AND nr.version_id = $2
		WHERE n.version_id = $2 AND n.predecessor_id = o.id AND o.version_id = $1`, from, to)
	return err
}

func (s *Service) version(ctx context.Context, id string) (Version, error) {
	var v Version
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, status, effective_from::text, effective_to::text, cloned_from, created_at, activated_at
		FROM org_structure_versions WHERE id = $1`, id).Scan(&v.ID, &v.Name, &v.Status, &v.EffectiveFrom, &v.EffectiveTo, &v.ClonedFrom, &v.CreatedAt, &v.ActivatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, errNoVersion
	}
	return v, err
}

type ActivateResult struct {
	Version Version `json:"version"`
	Moved   int     `json:"moved"`   // تعيينات انتقلت لنفس المنصب بالهيكل الجديد
	Ended   int     `json:"ended"`   // تعيينات انتهت لأن منصبها انشال — تحتاج تعيين جديد
	Removed int     `json:"removed"` // تعيينات مستقبلية انلغت لأن منصبها انشال
	Synced  int     `json:"synced"`  // وحدات ومناصب انضافت للحالي بعد النسخ وانسحبت للمسودة وقت التفعيل
}

// Activate يفعّل مسودة اليوم: القديمة تتأرشف (تنتهي أمس)، وكل تعيين مفتوح
// ينتقل لمنصبه بالهيكل الجديد. منصب انشال = التعيين ينتهي وينعد بالنتيجة.
func (s *Service) Activate(ctx context.Context, by core.Actor, id string) (ActivateResult, error) {
	var res ActivateResult
	tx, err := s.begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM org_structure_versions WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return res, errNoVersion
		}
		return res, err
	}
	if status != "draft" {
		return res, uerr{Msg: "بس المسودة تتفعل"}
	}
	today := s.today()
	yesterday := today.AddDate(0, 0, -1)
	var old sql.NullString
	tx.QueryRowContext(ctx, `SELECT id FROM org_structure_versions WHERE status = 'active' FOR UPDATE`).Scan(&old)
	if old.Valid {
		var from time.Time
		tx.QueryRowContext(ctx, `SELECT effective_from FROM org_structure_versions WHERE id = $1`, old.String).Scan(&from)
		if !from.Before(today) {
			return res, uerr{Msg: "الهيكل الحالي انفعّل اليوم — التفعيل الجاي من باچر"}
		}
		synced, err := syncDraft(ctx, tx, old.String, id)
		if err != nil {
			return res, translate(err)
		}
		if res, err = transfer(ctx, tx, by, old.String, id, today, yesterday); err != nil {
			return res, err
		}
		res.Synced = synced
		for _, h := range ActivateHooks {
			if err := h(ctx, tx, old.String, id, today); err != nil {
				return res, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE org_structure_versions SET status = 'archived', effective_to = $2 WHERE id = $1`, old.String, yesterday); err != nil {
			return res, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_structure_versions SET status = 'active', effective_from = $2, activated_by = $3, activated_at = now() WHERE id = $1`,
		id, today, by.ID); err != nil {
		return res, err
	}
	if err := record(ctx, tx, by, ActActivate, "org_version", id, map[string]any{"archived": old.String, "moved": res.Moved, "ended": res.Ended, "removed": res.Removed}, ""); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	res.Version, err = s.version(ctx, id)
	return res, err
}

// syncDraft مراجعة الهجوم C41: المسودة نسخة من لحظة النسخ — الوحدات والمناصب اللي انضافت للهيكل الفعال
// بعدها (ماإلها نسخة بالمسودة أبداً) چانت تختفي وقت التفعيل وتعييناتها تنتهي بصمت. هسه تنسحب للمسودة قبل النقل:
// نفس الرمز بالمسودة = نفس الوحدة/المنصب (ينربط)، وإلا تنضاف تحت نسخة أبوها. اللي انوقف بالمسودة يبقى موقوف.
// بس للمسودة المنسوخة من الفعال (مسودة «الهيكل الجديد» بناء من الصفر — ما تنمس).
func syncDraft(ctx context.Context, tx *sql.Tx, oldV, draft string) (int, error) {
	var cloned sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT cloned_from FROM org_structure_versions WHERE id = $1`, draft).Scan(&cloned); err != nil {
		return 0, err
	}
	if !cloned.Valid || cloned.String != oldV {
		return 0, nil
	}
	n := 0
	// نفس الرمز بالمسودة (انضاف بالاثنين) = ينربط بدل ما يتكرر
	if _, err := tx.ExecContext(ctx, `UPDATE org_units d SET predecessor_id = o.id FROM org_units o
		WHERE d.version_id = $2 AND d.predecessor_id IS NULL AND o.version_id = $1 AND o.code = d.code AND o.active
		  AND NOT EXISTS (SELECT 1 FROM org_units x WHERE x.version_id = $2 AND x.predecessor_id = o.id)`, oldV, draft); err != nil {
		return 0, err
	}
	// الوحدات طبقة طبقة: كل مرة اللي أبوها صار إله نسخة فعالة بالمسودة
	for {
		res, err := tx.ExecContext(ctx, `INSERT INTO org_units (version_id, parent_id, type_code, code, name_ar, sort_order, predecessor_id)
			SELECT $2, np.id, o.type_code, o.code, o.name_ar, o.sort_order, o.id
			FROM org_units o JOIN org_units np ON np.predecessor_id = o.parent_id AND np.version_id = $2 AND np.active
			WHERE o.version_id = $1 AND o.active
			  AND NOT EXISTS (SELECT 1 FROM org_units x WHERE x.version_id = $2 AND x.predecessor_id = o.id)
			  AND NOT EXISTS (SELECT 1 FROM org_units x WHERE x.version_id = $2 AND x.code = o.code)`, oldV, draft)
		if err != nil {
			return 0, err
		}
		k, _ := res.RowsAffected()
		if k == 0 {
			break
		}
		n += int(k)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_positions d SET predecessor_id = o.id FROM org_positions o
		WHERE d.version_id = $2 AND d.predecessor_id IS NULL AND o.version_id = $1 AND o.code = d.code AND o.active
		  AND NOT EXISTS (SELECT 1 FROM org_positions x WHERE x.version_id = $2 AND x.predecessor_id = o.id)`, oldV, draft); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO org_positions (version_id, unit_id, kind_code, code, name_ar, authority_rank, allows_multiple, sort_order, predecessor_id)
		SELECT $2, nu.id, o.kind_code, o.code, o.name_ar, o.authority_rank, o.allows_multiple, o.sort_order, o.id
		FROM org_positions o JOIN org_units nu ON nu.predecessor_id = o.unit_id AND nu.version_id = $2 AND nu.active
		WHERE o.version_id = $1 AND o.active
		  AND NOT EXISTS (SELECT 1 FROM org_positions x WHERE x.version_id = $2 AND x.predecessor_id = o.id)
		  AND NOT EXISTS (SELECT 1 FROM org_positions x WHERE x.version_id = $2 AND x.code = o.code)`, oldV, draft)
	if err != nil {
		return 0, err
	}
	k, _ := res.RowsAffected()
	n += int(k)
	// المسؤول المباشر للمنسوخ هسه (اللي مسؤوله إله نسخة بالمسودة)
	_, err = tx.ExecContext(ctx, `UPDATE org_positions n SET reports_to = nr.id
		FROM org_positions o JOIN org_positions nr ON nr.predecessor_id = o.reports_to AND nr.version_id = $2
		WHERE n.version_id = $2 AND n.predecessor_id = o.id AND o.version_id = $1 AND n.reports_to IS NULL AND n.created_at >= now()`, oldV, draft)
	return n, err
}

func transfer(ctx context.Context, tx *sql.Tx, by core.Actor, oldV, newV string, today, yesterday time.Time) (ActivateResult, error) {
	var res ActivateResult
	rows, err := tx.QueryContext(ctx, `SELECT a.id, a.start_date, a.end_date, np.id, np.allows_multiple
		FROM org_position_assignments a
		JOIN org_positions p ON p.id = a.position_id AND p.version_id = $1
		LEFT JOIN org_positions np ON np.predecessor_id = p.id AND np.version_id = $2 AND np.active
		WHERE a.active AND (a.end_date IS NULL OR a.end_date >= $3)
		ORDER BY a.start_date`, oldV, newV, today)
	if err != nil {
		return res, err
	}
	type row struct {
		id    string
		start time.Time
		end   sql.NullTime
		succ  sql.NullString
		multi sql.NullBool
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.start, &r.end, &r.succ, &r.multi); err != nil {
			rows.Close()
			return res, err
		}
		list = append(list, r)
	}
	rows.Close()
	for _, r := range list {
		future := !r.start.Before(today)
		switch {
		case r.succ.Valid && future:
			_, err = tx.ExecContext(ctx, `UPDATE org_position_assignments SET position_id = $2, single_holder = $3 WHERE id = $1`, r.id, r.succ.String, !r.multi.Bool)
			res.Moved++
		case r.succ.Valid:
			var end any
			if r.end.Valid {
				end = r.end.Time
			}
			if _, err = tx.ExecContext(ctx, `UPDATE org_position_assignments SET end_date = $2 WHERE id = $1`, r.id, yesterday); err == nil {
				_, err = tx.ExecContext(ctx, `INSERT INTO org_position_assignments (account_id, position_id, type, start_date, end_date, single_holder, note, moved_from, created_by)
					SELECT account_id, $2, type, $3, $4, $5, note, id, $6 FROM org_position_assignments WHERE id = $1`,
					r.id, r.succ.String, today, end, !r.multi.Bool, by.ID)
			}
			res.Moved++
		case future:
			_, err = tx.ExecContext(ctx, `UPDATE org_position_assignments SET active = false, cancelled_at = now(), cancelled_by = $2,
				cancel_reason = 'انشال المنصب بالهيكل الجديد' WHERE id = $1`, r.id, by.ID)
			res.Removed++
		default:
			_, err = tx.ExecContext(ctx, `UPDATE org_position_assignments SET end_date = $2 WHERE id = $1`, r.id, yesterday)
			res.Ended++
		}
		if err != nil {
			return res, translate(err)
		}
	}
	return res, nil
}

// ═══ الوحدات ═══

// editable يقفل النسخة ويرجع حالتها. المؤرشفة ما تتعدل.
func editable(ctx context.Context, tx *sql.Tx, versionID string) (string, error) {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM org_structure_versions WHERE id = $1 FOR SHARE`, versionID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNoVersion
	}
	if err != nil {
		return "", err
	}
	if status == "archived" || status == "discarded" {
		return "", uerr{Msg: "النسخة المؤرشفة أو المطروحة ما تتعدل"}
	}
	return status, nil
}

type NewUnit struct {
	ParentID  string `json:"parentId"`
	TypeCode  string `json:"typeCode"`
	Code      string `json:"code"`
	NameAr    string `json:"nameAr"`
	SortOrder int    `json:"sortOrder"`
}

func (s *Service) CreateUnit(ctx context.Context, by core.Actor, in NewUnit) (string, error) {
	in.NameAr, in.Code = cleanName(in.NameAr), strings.TrimSpace(in.Code)
	if err := checkName(in.NameAr, 120); err != nil {
		return "", err
	}
	if !codeRe.MatchString(in.Code) {
		return "", uerr{Msg: "رمز الوحدة: 2–40 حرف إنكليزي صغير أو رقم أو _"}
	}
	if in.TypeCode == "company" {
		return "", uerr{Msg: "الشركة هي الجذر — وحدة وحدة بس"}
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var versionID string
	var parentActive bool
	if err := tx.QueryRowContext(ctx, `SELECT version_id, active FROM org_units WHERE id = $1`, in.ParentID).Scan(&versionID, &parentActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", uerr{Msg: "اختار الوحدة الأم"}
		}
		return "", err
	}
	if !parentActive {
		return "", uerr{Msg: "الوحدة الأم موقوفة"}
	}
	if _, err := editable(ctx, tx, versionID); err != nil {
		return "", err
	}
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO org_units (version_id, parent_id, type_code, code, name_ar, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, versionID, in.ParentID, in.TypeCode, in.Code, in.NameAr, in.SortOrder).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "type_code_fkey") {
			return "", uerr{Msg: "نوع الوحدة غلط"}
		}
		return "", translate(err)
	}
	return id, s.finish(ctx, tx, by, ActManage, "org_unit", id, in)
}

func (s *Service) finish(ctx context.Context, tx *sql.Tx, by core.Actor, act core.Action, ttype, id string, changes any) error {
	if err := record(ctx, tx, by, act, ttype, id, changes, ""); err != nil {
		return err
	}
	return tx.Commit()
}

type UnitUpdate struct {
	NameAr    *string `json:"nameAr"`
	SortOrder *int    `json:"sortOrder"`
	ParentID  *string `json:"parentId"` // النقل بالمسودة بس
}

func (s *Service) UpdateUnit(ctx context.Context, by core.Actor, id string, in UnitUpdate) error {
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var versionID, name string
	var parent sql.NullString
	var sort int
	// مراجعة 12-04: نقل وحدتين بنفس اللحظة (أ تحت ب وب تحت أ) چان يعبر فحص الدورة — نقفل النسخة أول
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM org_structure_versions WHERE id = (SELECT version_id FROM org_units WHERE id = $1) FOR UPDATE`, id); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT version_id, name_ar, parent_id, sort_order FROM org_units WHERE id = $1 FOR UPDATE`, id).
		Scan(&versionID, &name, &parent, &sort); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errNoUnit
		}
		return err
	}
	status, err := editable(ctx, tx, versionID)
	if err != nil {
		return err
	}
	changes := map[string]any{}
	if in.NameAr != nil {
		n := cleanName(*in.NameAr)
		if err := checkName(n, 120); err != nil {
			return err
		}
		if n != name {
			changes["nameAr"] = map[string]string{"old": name, "new": n}
			name = n
		}
	}
	if in.SortOrder != nil && *in.SortOrder != sort {
		changes["sortOrder"] = map[string]int{"old": sort, "new": *in.SortOrder}
		sort = *in.SortOrder
	}
	if in.ParentID != nil && (!parent.Valid || *in.ParentID != parent.String) {
		if !parent.Valid {
			return uerr{Msg: "الشركة ما تنتقل"}
		}
		if status != "draft" {
			return uerr{Msg: "نقل الوحدات بالمسودة بس — افتح نسخة هيكل جديدة"}
		}
		changes["parentId"] = map[string]string{"old": parent.String, "new": *in.ParentID}
		parent.String = *in.ParentID
	}
	if len(changes) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_units SET name_ar = $2, sort_order = $3, parent_id = $4 WHERE id = $1`, id, name, sort, nullStr(parent)); err != nil {
		return translate(err)
	}
	return s.finish(ctx, tx, by, ActManage, "org_unit", id, changes)
}

func nullStr(n sql.NullString) any {
	if !n.Valid {
		return nil
	}
	return n.String
}

func (s *Service) SetUnitActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var versionID string
	var cur bool
	var parent sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT version_id, active, parent_id FROM org_units WHERE id = $1 FOR UPDATE`, id).Scan(&versionID, &cur, &parent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errNoUnit
		}
		return err
	}
	if _, err := editable(ctx, tx, versionID); err != nil {
		return err
	}
	if cur == active {
		return nil
	}
	if active {
		var pa bool
		tx.QueryRowContext(ctx, `SELECT active FROM org_units WHERE id = $1`, parent.String).Scan(&pa)
		if parent.Valid && !pa {
			return uerr{Msg: "رجّع الوحدة الأم أول"}
		}
		_, err = tx.ExecContext(ctx, `UPDATE org_units SET active = true, deactivated_at = NULL, deactivated_by = NULL, deactivation_reason = NULL WHERE id = $1`, id)
	} else {
		if !parent.Valid {
			return uerr{Msg: "الشركة ما تنوقف"}
		}
		if utf8.RuneCountInString(reason) < 3 {
			return uerr{Msg: "اكتب سبب الإيقاف"}
		}
		var kids, pos int
		tx.QueryRowContext(ctx, `SELECT count(*) FROM org_units WHERE parent_id = $1 AND active`, id).Scan(&kids)
		tx.QueryRowContext(ctx, `SELECT count(*) FROM org_positions WHERE unit_id = $1 AND active`, id).Scan(&pos)
		if kids > 0 || pos > 0 {
			return uerr{Msg: "أوقف الوحدات والمناصب اللي جوّاها أول"}
		}
		_, err = tx.ExecContext(ctx, `UPDATE org_units SET active = false, deactivated_at = now(), deactivated_by = $2, deactivation_reason = $3 WHERE id = $1`, id, by.ID, reason)
	}
	if err != nil {
		return translate(err)
	}
	if err := record(ctx, tx, by, ActManage, "org_unit", id, map[string]bool{"active": active}, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ أنواع المناصب ═══

func (s *Service) Kinds(ctx context.Context) ([]Kind, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT code, name_ar, is_leadership, active FROM org_position_kinds ORDER BY is_leadership DESC, name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Kind{}
	for rows.Next() {
		var k Kind
		if err := rows.Scan(&k.Code, &k.NameAr, &k.IsLeadership, &k.Active); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Service) CreateKind(ctx context.Context, by core.Actor, k Kind) error {
	k.NameAr, k.Code = cleanName(k.NameAr), strings.TrimSpace(k.Code)
	if !kindCodeRe.MatchString(k.Code) {
		return uerr{Msg: "رمز النوع: 2–40 حرف إنكليزي صغير أو _"}
	}
	if err := checkName(k.NameAr, 80); err != nil {
		return err
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO org_position_kinds (code, name_ar, is_leadership) VALUES ($1, $2, $3)`, k.Code, k.NameAr, k.IsLeadership); err != nil {
		return translate(err)
	}
	return s.finish(ctx, tx, by, ActManage, "org_position_kind", k.Code, k)
}

// ═══ المناصب ═══

type NewPosition struct {
	UnitID         string `json:"unitId"`
	KindCode       string `json:"kindCode"`
	Code           string `json:"code"`
	NameAr         string `json:"nameAr"`
	AuthorityRank  int    `json:"authorityRank"`
	AllowsMultiple bool   `json:"allowsMultiple"`
	ReportsTo      string `json:"reportsTo"`
	SortOrder      int    `json:"sortOrder"`
}

func checkRank(r int) error {
	if r < 1 || r > 100 {
		return uerr{Msg: "رتبة السلطة من 1 إلى 100 (الأعلى أقوى)"}
	}
	return nil
}

func (s *Service) CreatePosition(ctx context.Context, by core.Actor, in NewPosition) (string, error) {
	in.NameAr, in.Code = cleanName(in.NameAr), strings.TrimSpace(in.Code)
	if err := checkName(in.NameAr, 120); err != nil {
		return "", err
	}
	if !posCodeRe.MatchString(in.Code) {
		return "", uerr{Msg: "رمز المنصب: 2–60 حرف إنكليزي صغير أو رقم أو _"}
	}
	if err := checkRank(in.AuthorityRank); err != nil {
		return "", err
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var versionID string
	var unitActive bool
	if err := tx.QueryRowContext(ctx, `SELECT version_id, active FROM org_units WHERE id = $1`, in.UnitID).Scan(&versionID, &unitActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", uerr{Msg: "اختار الوحدة"}
		}
		return "", err
	}
	if !unitActive {
		return "", uerr{Msg: "الوحدة موقوفة"}
	}
	if _, err := editable(ctx, tx, versionID); err != nil {
		return "", err
	}
	var kindActive bool
	if err := tx.QueryRowContext(ctx, `SELECT active FROM org_position_kinds WHERE code = $1`, in.KindCode).Scan(&kindActive); err != nil || !kindActive {
		return "", uerr{Msg: "نوع المنصب غلط أو موقوف"}
	}
	var reports any
	if in.ReportsTo != "" {
		var ok bool
		tx.QueryRowContext(ctx, `SELECT active FROM org_positions WHERE id = $1 AND version_id = $2`, in.ReportsTo, versionID).Scan(&ok)
		if !ok {
			return "", uerr{Msg: "المنصب المسؤول لازم بنفس الهيكل وفعال"}
		}
		reports = in.ReportsTo
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO org_positions (version_id, unit_id, kind_code, code, name_ar, authority_rank, allows_multiple, reports_to, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, versionID, in.UnitID, in.KindCode, in.Code, in.NameAr, in.AuthorityRank, in.AllowsMultiple, reports, in.SortOrder).Scan(&id); err != nil {
		return "", translate(err)
	}
	return id, s.finish(ctx, tx, by, ActManage, "org_position", id, in)
}

type PositionUpdate struct {
	NameAr        *string `json:"nameAr"`
	AuthorityRank *int    `json:"authorityRank"`
	ReportsTo     *string `json:"reportsTo"` // "" = يشيل المسؤول
	SortOrder     *int    `json:"sortOrder"`
}

func (s *Service) UpdatePosition(ctx context.Context, by core.Actor, id string, in PositionUpdate) error {
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var versionID, name string
	var rank, sort int
	var reports sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT version_id, name_ar, authority_rank, reports_to, sort_order FROM org_positions WHERE id = $1 FOR UPDATE`, id).
		Scan(&versionID, &name, &rank, &reports, &sort); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errNoPosition
		}
		return err
	}
	if _, err := editable(ctx, tx, versionID); err != nil {
		return err
	}
	changes := map[string]any{}
	if in.NameAr != nil {
		n := cleanName(*in.NameAr)
		if err := checkName(n, 120); err != nil {
			return err
		}
		if n != name {
			changes["nameAr"] = map[string]string{"old": name, "new": n}
			name = n
		}
	}
	if in.AuthorityRank != nil && *in.AuthorityRank != rank {
		if err := checkRank(*in.AuthorityRank); err != nil {
			return err
		}
		changes["authorityRank"] = map[string]int{"old": rank, "new": *in.AuthorityRank}
		rank = *in.AuthorityRank
	}
	if in.SortOrder != nil && *in.SortOrder != sort {
		changes["sortOrder"] = map[string]int{"old": sort, "new": *in.SortOrder}
		sort = *in.SortOrder
	}
	if in.ReportsTo != nil && *in.ReportsTo != reports.String {
		if *in.ReportsTo != "" {
			var ok bool
			tx.QueryRowContext(ctx, `SELECT active FROM org_positions WHERE id = $1 AND version_id = $2`, *in.ReportsTo, versionID).Scan(&ok)
			if !ok || *in.ReportsTo == id {
				return uerr{Msg: "المنصب المسؤول لازم بنفس الهيكل وفعال ومو نفسه"}
			}
		}
		changes["reportsTo"] = map[string]string{"old": reports.String, "new": *in.ReportsTo}
		reports = sql.NullString{String: *in.ReportsTo, Valid: *in.ReportsTo != ""}
	}
	if len(changes) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_positions SET name_ar = $2, authority_rank = $3, reports_to = $4, sort_order = $5 WHERE id = $1`,
		id, name, rank, nullStr(reports), sort); err != nil {
		return translate(err)
	}
	return s.finish(ctx, tx, by, ActManage, "org_position", id, changes)
}

func (s *Service) SetPositionActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var versionID, unitID string
	var cur bool
	if err := tx.QueryRowContext(ctx, `SELECT version_id, unit_id, active FROM org_positions WHERE id = $1 FOR UPDATE`, id).Scan(&versionID, &unitID, &cur); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errNoPosition
		}
		return err
	}
	if _, err := editable(ctx, tx, versionID); err != nil {
		return err
	}
	if cur == active {
		return nil
	}
	if active {
		var ua bool
		tx.QueryRowContext(ctx, `SELECT active FROM org_units WHERE id = $1`, unitID).Scan(&ua)
		if !ua {
			return uerr{Msg: "رجّع الوحدة أول"}
		}
		_, err = tx.ExecContext(ctx, `UPDATE org_positions SET active = true, deactivated_at = NULL, deactivated_by = NULL, deactivation_reason = NULL WHERE id = $1`, id)
	} else {
		if utf8.RuneCountInString(reason) < 3 {
			return uerr{Msg: "اكتب سبب الإيقاف"}
		}
		var open, subs int
		tx.QueryRowContext(ctx, `SELECT count(*) FROM org_position_assignments WHERE position_id = $1 AND active AND (end_date IS NULL OR end_date >= $2)`, id, s.today()).Scan(&open)
		tx.QueryRowContext(ctx, `SELECT count(*) FROM org_positions WHERE reports_to = $1 AND active`, id).Scan(&subs)
		if open > 0 {
			return uerr{Msg: "المنصب بيه تعيينات مفتوحة — أنهيها أول"}
		}
		if subs > 0 {
			return uerr{Msg: "أكو مناصب ترجعله — غيّر مسؤولها أول"}
		}
		_, err = tx.ExecContext(ctx, `UPDATE org_positions SET active = false, deactivated_at = now(), deactivated_by = $2, deactivation_reason = $3 WHERE id = $1`, id, by.ID, reason)
	}
	if err != nil {
		return translate(err)
	}
	if err := record(ctx, tx, by, ActManage, "org_position", id, map[string]bool{"active": active}, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ التعيينات ═══

type NewAssignment struct {
	AccountID  string `json:"accountId"`
	PositionID string `json:"positionId"`
	Type       string `json:"type"` // regular · acting
	StartDate  string `json:"startDate"`
	EndDate    string `json:"endDate"` // فاضي = مفتوح
	Note       string `json:"note"`
}

func (s *Service) Assign(ctx context.Context, by core.Actor, in NewAssignment) (string, error) {
	if in.Type == "" {
		in.Type = "regular"
	}
	if in.Type != "regular" && in.Type != "acting" {
		return "", uerr{Msg: "نوع التعيين: أصلي أو وكالة"}
	}
	if in.AccountID == by.ID {
		return "", uerr{Msg: "ماحد يعيّن نفسه"}
	}
	start, err := clock.ParseDay(in.StartDate)
	if err != nil {
		return "", uerr{Msg: "تاريخ البداية غلط (YYYY-MM-DD)"}
	}
	var end any
	if in.EndDate != "" {
		e, err := clock.ParseDay(in.EndDate)
		if err != nil {
			return "", uerr{Msg: "تاريخ النهاية غلط (YYYY-MM-DD)"}
		}
		if e.Before(start) {
			return "", uerr{Msg: "النهاية قبل البداية"}
		}
		end = e
	}
	if in.Type == "acting" && in.EndDate == "" {
		return "", uerr{Msg: "الوكالة لازم إلها تاريخ نهاية"}
	}
	in.Note = strings.TrimSpace(in.Note)
	tx, err := s.begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var kind string
	var accActive bool
	if err := tx.QueryRowContext(ctx, `SELECT kind, active FROM accounts WHERE id = $1 FOR SHARE`, in.AccountID).Scan(&kind, &accActive); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", httpx.NotFound{Msg: "الموظف مو موجود"}
		}
		return "", err
	}
	if kind != "staff" {
		return "", uerr{Msg: "التعيين بالمناصب للموظفين بس"}
	}
	if !accActive {
		return "", uerr{Msg: "حساب الموظف موقوف"}
	}
	var posActive, unitActive, multi bool
	var status, unitID string
	var rank int
	var from sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT p.active, u.active, p.allows_multiple, v.status, v.effective_from, p.unit_id, p.authority_rank
		FROM org_positions p JOIN org_units u ON u.id = p.unit_id JOIN org_structure_versions v ON v.id = p.version_id
		WHERE p.id = $1 FOR SHARE OF p`, in.PositionID).Scan(&posActive, &unitActive, &multi, &status, &from, &unitID, &rank); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errNoPosition
		}
		return "", err
	}
	// مراجعة الهجوم C24: النطاق والرتبة قبل أي فحص ثاني — برّا نطاقه = «مو موجود» (ما نكشف المنصب ولا حالته)
	if err := s.mayAssign(ctx, by, unitID, rank, errNoPosition, in.PositionID); err != nil {
		return "", err
	}
	switch {
	case status != "active":
		return "", uerr{Msg: "التعيين بالهيكل الفعال بس"}
	case !posActive || !unitActive:
		return "", uerr{Msg: "المنصب أو وحدته موقوفة"}
	case in.Type == "acting" && multi:
		return "", uerr{Msg: "الوكالة للمنصب اللي إله شاغل واحد بس"}
	case from.Valid && start.Before(from.Time):
		return "", uerr{Msg: "البداية قبل تفعيل الهيكل الحالي (" + clock.Format(from.Time) + ")"}
	}
	var id string
	var note any
	if in.Note != "" {
		note = in.Note
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO org_position_assignments (account_id, position_id, type, start_date, end_date, single_holder, note, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, in.AccountID, in.PositionID, in.Type, start, end, !multi, note, by.ID).Scan(&id); err != nil {
		return "", translate(err)
	}
	return id, s.finish(ctx, tx, by, ActAssign, "org_assignment", id, in)
}

// mayAssign المالك يعيّن بأي منصب. غيره: المحرك يقرر (نطاقه يغطي وحدة المنصب،
// ورتبته ≥ رتبة المنصب). بلا محرك = المالك بس.
// مراجعة الهجوم C24: الرفض = notFound نفسه اللي يطلع للي مو موجود (404 بنفس الرسالة)، وينسجل رفض بالتدقيق مثل الراوتر.
func (s *Service) mayAssign(ctx context.Context, by core.Actor, unitID string, rank int, notFound error, target string) error {
	if by.IsOwner {
		return nil
	}
	ok := false
	if s.Guard != nil {
		var err error
		if ok, err = s.Guard.CanAssign(ctx, by, unitID, rank); err != nil {
			return err
		}
	}
	if ok {
		return nil
	}
	ttype := "org_position"
	if notFound == errNoAssign {
		ttype = "org_assignment"
	}
	if err := audit.Record(ctx, s.DB, audit.FromActor(by, audit.Entry{Action: ActAssign, TargetType: ttype, TargetID: target,
		Outcome: "denied", Reason: "out_of_scope_or_rank"})); err != nil {
		return err
	}
	return notFound
}

func (s *Service) lockAssignment(ctx context.Context, tx *sql.Tx, by core.Actor, id string) (accountID string, start time.Time, end sql.NullTime, active bool, err error) {
	var unitID string
	var rank int
	err = tx.QueryRowContext(ctx, `SELECT a.account_id, a.start_date, a.end_date, a.active, p.unit_id, p.authority_rank
		FROM org_position_assignments a JOIN org_positions p ON p.id = a.position_id WHERE a.id = $1 FOR UPDATE OF a`, id).
		Scan(&accountID, &start, &end, &active, &unitID, &rank)
	if errors.Is(err, sql.ErrNoRows) {
		err = errNoAssign
		return
	}
	if err != nil {
		return
	}
	if accountID == by.ID {
		err = uerr{Msg: "ماحد يغيّر تعيينه هو"}
		return
	}
	err = s.mayAssign(ctx, by, unitID, rank, errNoAssign, id)
	return
}

// End ينهي التعيين بتاريخ (داخل). مثلاً ترك المنصب.
func (s *Service) End(ctx context.Context, by core.Actor, id, endDate string) error {
	e, err := clock.ParseDay(endDate)
	if err != nil {
		return uerr{Msg: "تاريخ النهاية غلط (YYYY-MM-DD)"}
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, start, end, active, err := s.lockAssignment(ctx, tx, by, id)
	if err != nil {
		return err
	}
	if !active {
		return uerr{Msg: "التعيين ملغى"}
	}
	if e.Before(start) {
		return uerr{Msg: "النهاية قبل البداية — إذا انسجل بالغلط ألغيه"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_position_assignments SET end_date = $2 WHERE id = $1`, id, e); err != nil {
		return translate(err)
	}
	old := ""
	if end.Valid {
		old = clock.Format(end.Time)
	}
	if err := record(ctx, tx, by, ActAssign, "org_assignment", id, map[string]any{"endDate": map[string]string{"old": old, "new": clock.Format(e)}}, ""); err != nil {
		return err
	}
	return tx.Commit()
}

// Cancel = التعيين انسجل بالغلط. يبقى بالسجل، بس ما يعطي شي.
func (s *Service) Cancel(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإلغاء"}
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, _, _, active, err := s.lockAssignment(ctx, tx, by, id)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE org_position_assignments SET active = false, cancelled_at = now(), cancelled_by = $2, cancel_reason = $3 WHERE id = $1`, id, by.ID, reason); err != nil {
		return err
	}
	if err := record(ctx, tx, by, ActAssign, "org_assignment", id, map[string]bool{"active": false}, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ القراءة ═══

const assignmentSelect = `SELECT a.id, a.account_id, ac.display_name, a.position_id, p.name_ar, u.name_ar, a.type,
	a.start_date::text, a.end_date::text, a.note, a.active, a.cancel_reason, a.created_at, a.cancelled_at
	FROM org_position_assignments a JOIN accounts ac ON ac.id = a.account_id
	JOIN org_positions p ON p.id = a.position_id JOIN org_units u ON u.id = p.unit_id `

func (s *Service) assignments(ctx context.Context, where string, args ...any) ([]Assignment, error) {
	rows, err := s.DB.QueryContext(ctx, assignmentSelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Assignment{}
	for rows.Next() {
		var a Assignment
		if err := rows.Scan(&a.ID, &a.AccountID, &a.DisplayName, &a.PositionID, &a.PositionName, &a.UnitName, &a.Type,
			&a.StartDate, &a.EndDate, &a.Note, &a.Active, &a.CancelReason, &a.CreatedAt, &a.CancelledAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// PositionHistory كل تعيينات المنصب (والمنصب الأصل بالنسخ القديمة)، الأحدث أول.
func (s *Service) PositionHistory(ctx context.Context, sc core.Scope, actorID, positionID string) ([]Assignment, error) {
	// المنصب لازم بوحدة يغطيها نطاقه (وإلا «مو موجود»)
	var unit sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT unit_id FROM org_positions WHERE id = $1`, positionID).Scan(&unit)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !sc.Covers(actorID, unit.String, "")) {
		return nil, httpx.NotFound{Msg: "المنصب مو موجود"}
	}
	if err != nil {
		return nil, err
	}
	return s.assignments(ctx, `WHERE a.position_id IN (
		WITH RECURSIVE chain AS (SELECT id, predecessor_id FROM org_positions WHERE id = $1
			UNION ALL SELECT p.id, p.predecessor_id FROM org_positions p JOIN chain c ON p.id = c.predecessor_id)
		SELECT id FROM chain) ORDER BY a.start_date DESC, a.created_at DESC`, positionID)
}

// Mine تعيينات الموظف الحالية والجاية.
func (s *Service) Mine(ctx context.Context, accountID string) ([]Assignment, error) {
	return s.assignments(ctx, `WHERE a.account_id = $1 AND a.active AND (a.end_date IS NULL OR a.end_date >= $2) ORDER BY a.start_date`, accountID, s.today())
}

// Tree الهيكل كشجرة، ويا الماسكين اليوم (للنسخة الفعالة). versionID فاضي = الفعالة.
func (s *Service) Tree(ctx context.Context, versionID string) (*Unit, Version, error) {
	if versionID == "" {
		if err := s.DB.QueryRowContext(ctx, `SELECT id FROM org_structure_versions WHERE status = 'active'`).Scan(&versionID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, Version{}, httpx.NotFound{Msg: "ماكو هيكل فعال بعد"}
			}
			return nil, Version{}, err
		}
	}
	v, err := s.version(ctx, versionID)
	if err != nil {
		return nil, v, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.version_id, u.parent_id, u.type_code, t.name_ar, u.code, u.name_ar, u.sort_order, u.active
		FROM org_units u JOIN org_unit_types t ON t.code = u.type_code WHERE u.version_id = $1 ORDER BY u.sort_order, u.name_ar`, versionID)
	if err != nil {
		return nil, v, err
	}
	units := map[string]*Unit{}
	var order []*Unit
	for rows.Next() {
		u := &Unit{Positions: []Position{}, Children: []*Unit{}}
		if err := rows.Scan(&u.ID, &u.VersionID, &u.ParentID, &u.TypeCode, &u.TypeName, &u.Code, &u.NameAr, &u.SortOrder, &u.Active); err != nil {
			rows.Close()
			return nil, v, err
		}
		units[u.ID] = u
		order = append(order, u)
	}
	rows.Close()

	holders := map[string][]Holder{}
	if v.Status == "active" {
		hr, err := s.DB.QueryContext(ctx, `SELECT e.assignment_id, e.account_id, ac.display_name, e.type, e.position_id
			FROM org_effective_assignments($1) e JOIN accounts ac ON ac.id = e.account_id ORDER BY ac.display_name`, s.today())
		if err != nil {
			return nil, v, err
		}
		for hr.Next() {
			var h Holder
			var pid string
			if err := hr.Scan(&h.AssignmentID, &h.AccountID, &h.DisplayName, &h.Type, &pid); err != nil {
				hr.Close()
				return nil, v, err
			}
			holders[pid] = append(holders[pid], h)
		}
		hr.Close()
		// مراجعة الهجوم C40: تعيين مفتوح لحساب موقوف ما يعطي شي (org_effective_assignments تشيله)، بس الكرسي مو شاغر —
		// يطلع بعلامة «موقوف» حتى ينتهي أو ينلغى من الشاشة (چان الكرسي يبين شاغر والتعيين الجديد ينرفض)
		ir, err := s.DB.QueryContext(ctx, `SELECT a.id, a.account_id, ac.display_name, a.type, a.position_id
			FROM org_position_assignments a JOIN accounts ac ON ac.id = a.account_id AND NOT ac.active
			JOIN org_positions p ON p.id = a.position_id AND p.version_id = $1
			WHERE a.active AND a.start_date <= $2 AND (a.end_date IS NULL OR a.end_date >= $2) ORDER BY ac.display_name`, versionID, s.today())
		if err != nil {
			return nil, v, err
		}
		for ir.Next() {
			h := Holder{Inactive: true}
			var pid string
			if err := ir.Scan(&h.AssignmentID, &h.AccountID, &h.DisplayName, &h.Type, &pid); err != nil {
				ir.Close()
				return nil, v, err
			}
			holders[pid] = append(holders[pid], h)
		}
		ir.Close()
	}
	pr, err := s.DB.QueryContext(ctx, `SELECT p.id, p.unit_id, p.kind_code, k.name_ar, k.is_leadership, p.code, p.name_ar, p.authority_rank,
		p.allows_multiple, p.reports_to, p.sort_order, p.active
		FROM org_positions p JOIN org_position_kinds k ON k.code = p.kind_code WHERE p.version_id = $1
		ORDER BY p.authority_rank DESC, p.sort_order, p.name_ar`, versionID)
	if err != nil {
		return nil, v, err
	}
	for pr.Next() {
		var p Position
		if err := pr.Scan(&p.ID, &p.UnitID, &p.KindCode, &p.KindName, &p.IsLeadership, &p.Code, &p.NameAr, &p.AuthorityRank,
			&p.AllowsMultiple, &p.ReportsTo, &p.SortOrder, &p.Active); err != nil {
			pr.Close()
			return nil, v, err
		}
		p.Holders = holders[p.ID]
		if p.Holders == nil {
			p.Holders = []Holder{}
		}
		if u := units[p.UnitID]; u != nil {
			u.Positions = append(u.Positions, p)
		}
	}
	pr.Close()
	var root *Unit
	for _, u := range order {
		if u.ParentID == nil {
			root = u
		} else if p := units[*u.ParentID]; p != nil {
			p.Children = append(p.Children, u)
		}
	}
	return root, v, nil
}
