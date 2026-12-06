package authz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/org"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// Service إدارة الأدوار والمنح — للمالك بس (الأفعال OwnerOnly)، وكل شي بالتدقيق.
type Service struct {
	DB     *sql.DB
	Engine *Engine
	Now    func() time.Time
}

func New(db *sql.DB, e *Engine) *Service { return &Service{DB: db, Engine: e, Now: time.Now} }

type uerr = httpx.UserError

var (
	roleCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,59}$`)
	errNoRole  = httpx.NotFound{Msg: "الدور مو موجود"}
)

func (s *Service) today() time.Time { return clock.Day(s.Now()) }

func rec(ctx context.Context, tx *sql.Tx, by core.Actor, ttype, id string, changes any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: ttype, TargetID: id, Changes: changes, Reason: reason}))
}

func translate(err error) error {
	m := err.Error()
	switch {
	case strings.Contains(m, "authz_roles_code_key"):
		return uerr{Msg: "رمز الدور مستعمل"}
	case strings.Contains(m, "authz_position_role_once"), strings.Contains(m, "authz_kind_role_once"):
		return uerr{Msg: "الدور ممنوح لهذا المنصب أصلاً"}
	case strings.Contains(m, "authz_grant_no_overlap"):
		return uerr{Msg: "نفس المنحة موجودة بنفس الفترة"}
	case strings.Contains(m, "للموظفين والوكلاء"):
		return uerr{Msg: "المنح للموظفين والوكلاء بس"}
	}
	return err
}

// Grantable الأفعال اللي تنحط بدور: مو العامة، ولا اللي للمالك بس، ولا «سجلاته هو».
func Grantable(code string) bool {
	d, ok := core.Lookup(core.Action(code))
	return ok && !d.Public && !d.OwnerOnly && !d.SelfOnly
}

// ═══ الأدوار ═══

type Role struct {
	ID          string   `json:"id"`
	Code        string   `json:"code"`
	NameAr      string   `json:"nameAr"`
	Description *string  `json:"description"`
	Active      bool     `json:"active"`
	Actions     []string `json:"actions"`
	Window      *Window  `json:"window"` // null = طول الوقت
	// مراجعة الهجوم C23/C39: شاشات المنح تنبّه قبل الحفظ — شنو بالدور ما يشتغل أو يفتح الشركة كلها
	GlobalOnly  []string `json:"globalOnly"`  // تشتغل بمنحة «الشركة كلها» بس
	CompanyWide []string `json:"companyWide"` // تفتح الشركة كلها مهما كان النطاق (و«شغله هو» ما يعطيها)
	DirectOnly  []string `json:"directOnly"`  // بمنحة مباشرة بس — دور المنصب ما يعطيها
}

// classify يقسم أفعال الدور حسب النطاق.
func (r *Role) classify() {
	r.GlobalOnly, r.CompanyWide, r.DirectOnly = []string{}, []string{}, []string{}
	for _, a := range r.Actions {
		d, ok := core.Lookup(core.Action(a))
		if !ok {
			continue
		}
		if d.GlobalOnly {
			r.GlobalOnly = append(r.GlobalOnly, a)
		}
		if CompanyWide(d) {
			r.CompanyWide = append(r.CompanyWide, a)
		}
		if d.DirectOnly != "" {
			r.DirectOnly = append(r.DirectOnly, a)
		}
	}
}

// Window نافذة وقت الدور بتوقيت بغداد. To قبل From = تعبر نص الليل. Days: 0=الأحد … 6=السبت، فاضي = كل الأيام.
type Window struct {
	From string `json:"from"` // "08:00"
	To   string `json:"to"`   // "16:00" — "24:00" = نص الليل
	Days []int  `json:"days"`
}

func hhmm(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

func parseHHMM(v string, max int) (int, bool) {
	var h, m int
	if n, err := fmt.Sscanf(v, "%d:%d", &h, &m); err != nil || n != 2 || len(v) != 5 || m < 0 || m > 59 || h < 0 {
		return 0, false
	}
	t := h*60 + m
	return t, t <= max
}

func windowOf(from, to, days sql.NullInt16) *Window {
	if !from.Valid {
		return nil
	}
	w := &Window{From: hhmm(int(from.Int16)), To: hhmm(int(to.Int16)), Days: []int{}}
	for d := 0; d < 7; d++ {
		if days.Valid && days.Int16&(1<<d) != 0 {
			w.Days = append(w.Days, d)
		}
	}
	return w
}

func (s *Service) Roles(ctx context.Context) ([]Role, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.code, r.name_ar, r.description, r.active, r.window_from, r.window_to, r.window_days,
		COALESCE(array_to_string(array_agg(rp.action ORDER BY rp.action) FILTER (WHERE rp.active), ','), '')
		FROM authz_roles r LEFT JOIN authz_role_permissions rp ON rp.role_id = r.id
		GROUP BY r.id ORDER BY r.active DESC, r.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		var acts string
		var from, to, days sql.NullInt16
		if err := rows.Scan(&r.ID, &r.Code, &r.NameAr, &r.Description, &r.Active, &from, &to, &days, &acts); err != nil {
			return nil, err
		}
		r.Window = windowOf(from, to, days)
		r.Actions = []string{}
		if acts != "" {
			r.Actions = strings.Split(acts, ",")
		}
		r.classify()
		out = append(out, r)
	}
	return out, rows.Err()
}

type NewRole struct {
	Code        string   `json:"code"`
	NameAr      string   `json:"nameAr"`
	Description string   `json:"description"`
	Actions     []string `json:"actions"`
}

func (s *Service) CreateRole(ctx context.Context, by core.Actor, in NewRole) (string, error) {
	in.Code, in.NameAr = strings.TrimSpace(in.Code), strings.Join(strings.Fields(in.NameAr), " ")
	if !roleCodeRe.MatchString(in.Code) {
		return "", uerr{Msg: "رمز الدور: حرف إنكليزي صغير أول، وبعده أحرف أو أرقام أو _ (2–60)"}
	}
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 80 {
		return "", uerr{Msg: "اسم الدور من 2 إلى 80 حرف"}
	}
	for _, a := range in.Actions {
		if !Grantable(a) {
			return "", uerr{Msg: "صلاحية ما تنمنح بدور: " + a}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	var desc any
	if d := strings.TrimSpace(in.Description); d != "" {
		desc = d
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO authz_roles (code, name_ar, description, created_by) VALUES ($1,$2,$3,$4) RETURNING id`,
		in.Code, in.NameAr, desc, by.ID).Scan(&id); err != nil {
		return "", translate(err)
	}
	for _, a := range in.Actions {
		if _, err := tx.ExecContext(ctx, `INSERT INTO authz_role_permissions (role_id, action, changed_by) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, id, a, by.ID); err != nil {
			return "", err
		}
	}
	if err := rec(ctx, tx, by, "authz_role", id, in, ""); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// SetPermission يمنح الدور صلاحية أو يسحبها منه.
func (s *Service) SetPermission(ctx context.Context, by core.Actor, roleID, action string, grant bool) error {
	// مراجعة الهجوم L33: السحب هم يفحص الرمز — چان أي رمز ينكتب سطر بالجدول (إلا سطر موجود بالدور: ينسحب للتنظيف)
	if !Grantable(action) && (grant || !s.roleHas(ctx, roleID, action)) {
		return uerr{Msg: "صلاحية ما تنمنح بدور: " + action}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var active bool
	if err := tx.QueryRowContext(ctx, `SELECT active FROM authz_roles WHERE id = $1 FOR UPDATE`, roleID).Scan(&active); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errNoRole
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO authz_role_permissions (role_id, action, active, changed_by) VALUES ($1,$2,$3,$4)
		ON CONFLICT (role_id, action) DO UPDATE SET active = EXCLUDED.active, changed_by = EXCLUDED.changed_by, changed_at = now()`,
		roleID, action, grant, by.ID); err != nil {
		return err
	}
	if err := rec(ctx, tx, by, "authz_role", roleID, map[string]any{"action": action, "granted": grant}, ""); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) roleHas(ctx context.Context, roleID, action string) bool {
	var ok bool
	s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM authz_role_permissions WHERE role_id::text = $1 AND action = $2 AND active)`, roleID, action).Scan(&ok)
	return ok
}

// SetRoleWindow يحط نافذة وقت على الدور (أو يشيلها لو w = nil). يمس كل اللي عدهم الدور فوراً.
func (s *Service) SetRoleWindow(ctx context.Context, by core.Actor, roleID string, w *Window) error {
	var from, to, days any
	if w != nil {
		f, ok1 := parseHHMM(w.From, 1439)
		t, ok2 := parseHHMM(w.To, 1440)
		if !ok1 || !ok2 || t == 0 {
			return uerr{Msg: "الوقت بصيغة 08:00 (النهاية لحد 24:00)"}
		}
		if f == t {
			return uerr{Msg: "البداية والنهاية نفس الوقت — شيل النافذة إذا تريده طول الوقت"}
		}
		mask := 0
		for _, d := range w.Days {
			if d < 0 || d > 6 {
				return uerr{Msg: "الأيام من 0 (الأحد) لـ6 (السبت)"}
			}
			mask |= 1 << d
		}
		from, to = f, t
		if mask != 0 && mask != 127 {
			days = mask
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var of, ot, od sql.NullInt16
	err = tx.QueryRowContext(ctx, `SELECT window_from, window_to, window_days FROM authz_roles WHERE id::text = $1 FOR UPDATE`, roleID).Scan(&of, &ot, &od)
	if errors.Is(err, sql.ErrNoRows) {
		return errNoRole
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE authz_roles SET window_from = $2, window_to = $3, window_days = $4 WHERE id = $1`, roleID, from, to, days); err != nil {
		return err
	}
	if err := rec(ctx, tx, by, "authz_role", roleID, map[string]any{"window": []any{windowOf(of, ot, od), w}}, ""); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) SetRoleActive(ctx context.Context, by core.Actor, roleID string, active bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE authz_roles SET active = $2 WHERE id = $1`, roleID, active)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNoRole
	}
	if err := rec(ctx, tx, by, "authz_role", roleID, map[string]bool{"active": active}, ""); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ أدوار المناصب ═══

type PositionRole struct {
	ID           string  `json:"id"`
	PositionID   *string `json:"positionId"`
	PositionName *string `json:"positionName"`
	KindCode     *string `json:"kindCode"`
	KindName     *string `json:"kindName"`
	RoleID       string  `json:"roleId"`
	RoleName     string  `json:"roleName"`
	Scope        string  `json:"scope"`
}

func (s *Service) PositionRoles(ctx context.Context) ([]PositionRole, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT pr.id, pr.position_id, p.name_ar, pr.kind_code, k.name_ar, pr.role_id, r.name_ar, pr.scope_type
		FROM authz_position_roles pr JOIN authz_roles r ON r.id = pr.role_id
		LEFT JOIN org_positions p ON p.id = pr.position_id
		LEFT JOIN org_structure_versions v ON v.id = p.version_id
		LEFT JOIN org_position_kinds k ON k.code = pr.kind_code
		WHERE pr.active AND (pr.position_id IS NULL OR v.status NOT IN ('archived','discarded'))
		ORDER BY k.name_ar NULLS LAST, p.name_ar, r.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PositionRole{}
	for rows.Next() {
		var p PositionRole
		if err := rows.Scan(&p.ID, &p.PositionID, &p.PositionName, &p.KindCode, &p.KindName, &p.RoleID, &p.RoleName, &p.Scope); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type NewPositionRole struct {
	PositionID string `json:"positionId"`
	KindCode   string `json:"kindCode"`
	RoleID     string `json:"roleId"`
	Scope      string `json:"scope"` // unit · subtree · self
}

func (s *Service) AddPositionRole(ctx context.Context, by core.Actor, in NewPositionRole) (string, error) {
	if (in.PositionID == "") == (in.KindCode == "") {
		return "", uerr{Msg: "اختار منصب محدد أو نوع مناصب — واحد منهم"}
	}
	switch in.Scope {
	case "unit", "subtree", "self":
	case "global":
		return "", uerr{Msg: "المنصب ما ياخذ نطاق الشركة كلها — هذا للمنح المباشرة بس"}
	default:
		return "", uerr{Msg: "النطاق: وحدته، أو وحدته وما تحتها، أو شغله هو"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var roleActive bool
	if err := tx.QueryRowContext(ctx, `SELECT active FROM authz_roles WHERE id = $1`, in.RoleID).Scan(&roleActive); err != nil || !roleActive {
		return "", uerr{Msg: "الدور مو موجود أو موقوف"}
	}
	var pos, kind any
	if in.PositionID != "" {
		var st string
		var pa bool
		if err := tx.QueryRowContext(ctx, `SELECT p.active, v.status FROM org_positions p JOIN org_structure_versions v ON v.id = p.version_id WHERE p.id = $1`,
			in.PositionID).Scan(&pa, &st); err != nil || !pa || st == "archived" || st == "discarded" {
			return "", uerr{Msg: "المنصب مو موجود أو موقوف أو بهيكل مؤرشف"}
		}
		pos = in.PositionID
	} else {
		var ka bool
		if err := tx.QueryRowContext(ctx, `SELECT active FROM org_position_kinds WHERE code = $1`, in.KindCode).Scan(&ka); err != nil || !ka {
			return "", uerr{Msg: "نوع المنصب مو موجود أو موقوف"}
		}
		kind = in.KindCode
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO authz_position_roles (position_id, kind_code, role_id, scope_type, created_by) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		pos, kind, in.RoleID, in.Scope, by.ID).Scan(&id); err != nil {
		return "", translate(err)
	}
	if err := rec(ctx, tx, by, "authz_position_role", id, in, ""); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Service) WithdrawPositionRole(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب السحب"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE authz_position_roles SET active = false, withdrawn_at = now(), withdrawn_by = $2, withdraw_reason = $3 WHERE id = $1 AND active`, id, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "دور المنصب مو موجود أو مسحوب"}
	}
	if err := rec(ctx, tx, by, "authz_position_role", id, map[string]bool{"active": false}, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ المنح المباشرة (استثناءات) ═══

type DirectGrant struct {
	ID          string  `json:"id"`
	AccountID   string  `json:"accountId"`
	DisplayName string  `json:"displayName"`
	RoleID      string  `json:"roleId"`
	RoleName    string  `json:"roleName"`
	Scope       string  `json:"scope"`
	UnitID      *string `json:"unitId"`
	UnitName    *string `json:"unitName"`
	StartDate   string  `json:"startDate"`
	EndDate     *string `json:"endDate"`
	Reason      string  `json:"reason"`
	Active      bool    `json:"active"`
}

// Grants كل المنح المباشرة السارية والجاية — تقرير الاستثناءات حتى ما تتراكم.
func (s *Service) Grants(ctx context.Context) ([]DirectGrant, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.account_id, a.display_name, g.role_id, r.name_ar, g.scope_type, g.unit_id, u.name_ar,
		g.start_date::text, g.end_date::text, g.reason, g.active
		FROM authz_role_grants g JOIN accounts a ON a.id = g.account_id JOIN authz_roles r ON r.id = g.role_id
		LEFT JOIN org_units u ON u.id = g.unit_id
		WHERE g.active AND (g.end_date IS NULL OR g.end_date >= $1) ORDER BY a.display_name, g.start_date`, s.today())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DirectGrant{}
	for rows.Next() {
		var g DirectGrant
		if err := rows.Scan(&g.ID, &g.AccountID, &g.DisplayName, &g.RoleID, &g.RoleName, &g.Scope, &g.UnitID, &g.UnitName,
			&g.StartDate, &g.EndDate, &g.Reason, &g.Active); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

type NewGrant struct {
	AccountID string `json:"accountId"`
	RoleID    string `json:"roleId"`
	Scope     string `json:"scope"`
	UnitID    string `json:"unitId"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	Reason    string `json:"reason"`
}

func (s *Service) Grant(ctx context.Context, by core.Actor, in NewGrant) (string, error) {
	if in.AccountID == by.ID {
		return "", uerr{Msg: "ماحد يمنح نفسه"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) < 3 {
		return "", uerr{Msg: "المنحة المباشرة استثناء — اكتب سببها"}
	}
	start, err := clock.ParseDay(in.StartDate)
	if err != nil {
		return "", uerr{Msg: "تاريخ البداية غلط (YYYY-MM-DD)"}
	}
	var end any
	if in.EndDate != "" {
		e, err := clock.ParseDay(in.EndDate)
		if err != nil || e.Before(start) {
			return "", uerr{Msg: "تاريخ النهاية غلط أو قبل البداية"}
		}
		end = e
	}
	var unit any
	switch in.Scope {
	case "global", "self":
		if in.UnitID != "" {
			return "", uerr{Msg: "هذا النطاق بلا وحدة"}
		}
	case "unit", "subtree":
		if in.UnitID == "" {
			return "", uerr{Msg: "اختار الوحدة"}
		}
		unit = in.UnitID
	default:
		return "", uerr{Msg: "النطاق: الشركة كلها، أو وحدة، أو وحدة وما تحتها، أو شغله هو"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var roleActive bool
	if err := tx.QueryRowContext(ctx, `SELECT active FROM authz_roles WHERE id = $1`, in.RoleID).Scan(&roleActive); err != nil || !roleActive {
		return "", uerr{Msg: "الدور مو موجود أو موقوف"}
	}
	if unit != nil {
		var ok bool
		tx.QueryRowContext(ctx, `SELECT u.active AND v.status = 'active' FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id WHERE u.id = $1`, in.UnitID).Scan(&ok)
		if !ok {
			return "", uerr{Msg: "الوحدة لازم فعالة وبالهيكل الفعال"}
		}
	}
	var accOK bool
	tx.QueryRowContext(ctx, `SELECT active FROM accounts WHERE id = $1`, in.AccountID).Scan(&accOK)
	if !accOK {
		return "", uerr{Msg: "الحساب مو موجود أو موقوف"}
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO authz_role_grants (account_id, role_id, scope_type, unit_id, start_date, end_date, reason, granted_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, in.AccountID, in.RoleID, in.Scope, unit, start, end, in.Reason, by.ID).Scan(&id); err != nil {
		return "", translate(err)
	}
	if err := rec(ctx, tx, by, "authz_grant", id, in, in.Reason); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

func (s *Service) Revoke(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب السحب"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE authz_role_grants SET active = false, revoked_at = now(), revoked_by = $2, revoke_reason = $3 WHERE id = $1 AND active`, id, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "المنحة مو موجودة أو مسحوبة"}
	}
	if err := rec(ctx, tx, by, "authz_grant", id, map[string]bool{"active": false}, reason); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ الربط ويا الهيكل ═══

func init() {
	// النسخ: أدوار المناصب المحددة تنتقل للمناصب المنسوخة (أدوار الأنواع ما تحتاج — مو مربوطة بنسخة)
	org.CloneHooks = append(org.CloneHooks, func(ctx context.Context, tx *sql.Tx, from, to string, _ time.Time) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO authz_position_roles (position_id, role_id, scope_type, predecessor_id, created_by)
			SELECT np.id, pr.role_id, pr.scope_type, pr.id, pr.created_by
			FROM authz_position_roles pr
			JOIN org_positions op ON op.id = pr.position_id AND op.version_id = $1
			JOIN org_positions np ON np.predecessor_id = op.id AND np.version_id = $2
			WHERE pr.active`, from, to)
		return err
	})
	// التفعيل: المنح المباشرة على وحدات الهيكل القديم تنتقل لنفس الوحدة بالجديد.
	// وحدة انشالت = المنحة تنتهي أمس (أو تنسحب لو مستقبلية).
	// مراجعة 12-04: أدوار المناصب تتزامن وقت التفعيل — المسحوب بعد النسخ ينسحب من المسودة (چان يرجع)، والمضاف بعد النسخ ينضاف
	org.ActivateHooks = append(org.ActivateHooks, func(ctx context.Context, tx *sql.Tx, from, to string, _ time.Time) error {
		if _, err := tx.ExecContext(ctx, `UPDATE authz_position_roles npr SET active = false, withdrawn_at = now(), withdrawn_by = opr.withdrawn_by,
				withdraw_reason = 'انسحب من الهيكل القديم قبل التفعيل: ' || COALESCE(opr.withdraw_reason, '')
			FROM authz_position_roles opr, org_positions np
			WHERE npr.predecessor_id = opr.id AND NOT opr.active AND npr.active AND np.id = npr.position_id AND np.version_id = $1`, to); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO authz_position_roles (position_id, role_id, scope_type, predecessor_id, created_by)
			SELECT np.id, pr.role_id, pr.scope_type, pr.id, pr.created_by
			FROM authz_position_roles pr
			JOIN org_positions op ON op.id = pr.position_id AND op.version_id = $1
			JOIN org_positions np ON np.predecessor_id = op.id AND np.version_id = $2
			WHERE pr.active AND NOT EXISTS (SELECT 1 FROM authz_position_roles x WHERE x.predecessor_id = pr.id)`, from, to)
		return err
	})
	org.ActivateHooks = append(org.ActivateHooks, func(ctx context.Context, tx *sql.Tx, from, to string, today time.Time) error {
		yesterday := today.AddDate(0, 0, -1)
		rows, err := tx.QueryContext(ctx, `SELECT g.id, g.start_date, nu.id FROM authz_role_grants g
			JOIN org_units u ON u.id = g.unit_id AND u.version_id = $1
			LEFT JOIN org_units nu ON nu.predecessor_id = u.id AND nu.version_id = $2 AND nu.active
			WHERE g.active AND (g.end_date IS NULL OR g.end_date >= $3)`, from, to, today)
		if err != nil {
			return err
		}
		type row struct {
			id    string
			start time.Time
			succ  sql.NullString
		}
		var list []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.start, &r.succ); err != nil {
				rows.Close()
				return err
			}
			list = append(list, r)
		}
		rows.Close()
		for _, r := range list {
			future := !r.start.Before(today)
			switch {
			case r.succ.Valid && future:
				_, err = tx.ExecContext(ctx, `UPDATE authz_role_grants SET unit_id = $2 WHERE id = $1`, r.id, r.succ.String)
			case r.succ.Valid:
				if _, err = tx.ExecContext(ctx, `INSERT INTO authz_role_grants (account_id, role_id, scope_type, unit_id, start_date, end_date, reason, moved_from, granted_by)
					SELECT account_id, role_id, scope_type, $2, $3, end_date, reason, id, granted_by FROM authz_role_grants WHERE id = $1`,
					r.id, r.succ.String, today); err == nil {
					_, err = tx.ExecContext(ctx, `UPDATE authz_role_grants SET end_date = $2 WHERE id = $1`, r.id, yesterday)
				}
			case future:
				_, err = tx.ExecContext(ctx, `UPDATE authz_role_grants SET active = false, revoked_at = now(), revoke_reason = 'انشالت الوحدة بالهيكل الجديد' WHERE id = $1`, r.id)
			default:
				_, err = tx.ExecContext(ctx, `UPDATE authz_role_grants SET end_date = $2 WHERE id = $1`, r.id, yesterday)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}
