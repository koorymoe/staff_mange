// Package leaves — الإجازات: الأنواع وقواعدها والرصيد والطلبات. الموافقة من محرك الموافقات (مسار كل نوع)،
// والنتيجة ترجع هنا بنفس المعاملة. تطبيق الدوام يقرا الأيام المعتمدة من LeaveDays.
package leaves

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// Flow مسار الموافقة. الكمية = أيام (الزمنية = 0 يوم) — حتى سقف «حدود القرار» يكون بالأيام (٦.٤).
const Flow = "leaves.request"

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: Flow, App: "leaves", LabelAr: "إجازة", AmountLabel: "يوم", OnClose: onClose})
	workflow.RegisterAway(awayToday) // ٦.٣ النائب وقت إجازة المدير
}

// awayToday (workflow.AwayFunc) منو بإجازة معتمدة **يوم كامل** بهاليوم (الزمنية بالساعات ما تنحسب).
func awayToday(ctx context.Context, x workflow.Querier, ids []string, day time.Time) (map[string]bool, error) {
	rows, err := x.QueryContext(ctx, `SELECT DISTINCT account_id::text FROM leave_requests
		WHERE status = 'approved' AND from_min IS NULL AND account_id::text = ANY($1) AND $2::date BETWEEN start_date AND end_date`, pq.Array(ids), day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

type Service struct {
	DB  *sql.DB
	WF  *workflow.Service
	Now func() time.Time
}

func New(db *sql.DB, wf *workflow.Service) *Service { return &Service{DB: db, WF: wf, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) today() time.Time {
	if s.Now == nil {
		return clock.Day(time.Now())
	}
	return clock.Day(s.Now())
}

// ═══ الأنواع ═══

type Type struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	NameAr     string  `json:"nameAr"`
	Unit       string  `json:"unit"` // day · hour
	HasBalance bool    `json:"hasBalance"`
	Unpaid     bool    `json:"unpaid"`
	AllowsPast bool    `json:"allowsPast"`
	PathCode   *string `json:"pathCode"`
	SortOrder  int     `json:"sortOrder"`
	Active     bool    `json:"active"`
	Reason     *string `json:"reason,omitempty"`
}

const typeCols = `id, code, name_ar, unit, has_balance, unpaid, allows_past, path_code, sort_order, active, reason`

func scanType(sc interface{ Scan(...any) error }) (Type, error) {
	var t Type
	err := sc.Scan(&t.ID, &t.Code, &t.NameAr, &t.Unit, &t.HasBalance, &t.Unpaid, &t.AllowsPast, &t.PathCode, &t.SortOrder, &t.Active, &t.Reason)
	return t, err
}

func (s *Service) Types(ctx context.Context, all bool) ([]Type, error) {
	q := `SELECT ` + typeCols + ` FROM leave_types`
	if !all {
		q += ` WHERE active`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY active DESC, sort_order, name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Type{}
	for rows.Next() {
		t, err := scanType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type TypeIn struct {
	Code       string `json:"code"` // للجديد بس
	NameAr     string `json:"nameAr"`
	Unit       string `json:"unit"` // للجديد بس
	HasBalance bool   `json:"hasBalance"`
	Unpaid     bool   `json:"unpaid"`
	AllowsPast bool   `json:"allowsPast"`
	PathCode   string `json:"pathCode"` // فاضي = السلسلة التلقائية
	SortOrder  int    `json:"sortOrder"`
}

var codeRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

func (s *Service) checkType(ctx context.Context, in *TypeIn) error {
	in.NameAr = strings.Join(strings.Fields(in.NameAr), " ")
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 80 {
		return uerr{Msg: "اسم النوع من 2 لـ80 حرف"}
	}
	if in.SortOrder < 0 || in.SortOrder > 10000 {
		return uerr{Msg: "الترتيب من 0 لـ10000"}
	}
	if in.PathCode != "" {
		paths, err := s.WF.PathsFor(ctx, Flow)
		if err != nil {
			return err
		}
		found := false
		for _, p := range paths {
			found = found || p.Code == in.PathCode
		}
		if !found {
			return uerr{Msg: "مسار الموافقة لازم منشور للإجازات (من «مسارات الموافقة»)"}
		}
	}
	return nil
}

func nz(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *Service) CreateType(ctx context.Context, by core.Actor, in TypeIn) (string, error) {
	if !codeRe.MatchString(in.Code) {
		return "", uerr{Msg: "الرمز: حروف إنكليزية صغيرة وأرقام و_ (مثل marriage)"}
	}
	if in.Unit != "day" && in.Unit != "hour" {
		return "", uerr{Msg: "الوحدة: أيام أو ساعات"}
	}
	if err := s.checkType(ctx, &in); err != nil {
		return "", err
	}
	return s.write(ctx, by, "leave_type", func(tx *sql.Tx) (string, any, error) {
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO leave_types (code, name_ar, unit, has_balance, unpaid, allows_past, path_code, sort_order, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			in.Code, in.NameAr, in.Unit, in.HasBalance, in.Unpaid, in.AllowsPast, nz(in.PathCode), in.SortOrder, by.ID).Scan(&id)
		if err != nil && strings.Contains(err.Error(), "duplicate key") {
			return "", nil, uerr{Msg: "الرمز أو الاسم مستعمل"}
		}
		return id, in, err
	})
}

func (s *Service) UpdateType(ctx context.Context, by core.Actor, id string, in TypeIn) error {
	if err := s.checkType(ctx, &in); err != nil {
		return err
	}
	_, err := s.write(ctx, by, "leave_type", func(tx *sql.Tx) (string, any, error) {
		res, err := tx.ExecContext(ctx, `UPDATE leave_types SET name_ar = $2, has_balance = $3, unpaid = $4, allows_past = $5, path_code = $6, sort_order = $7 WHERE id::text = $1`,
			id, in.NameAr, in.HasBalance, in.Unpaid, in.AllowsPast, nz(in.PathCode), in.SortOrder)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") {
				return "", nil, uerr{Msg: "الاسم مستعمل"}
			}
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, httpx.NotFound{Msg: "النوع مو موجود"}
		}
		return id, in, nil
	})
	return err
}

func (s *Service) SetTypeActive(ctx context.Context, by core.Actor, id string, active bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if !active && utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	_, err := s.write(ctx, by, "leave_type", func(tx *sql.Tx) (string, any, error) {
		q := `UPDATE leave_types SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id::text = $1 AND active`
		args := []any{id, by.ID, reason}
		if active {
			q, args = `UPDATE leave_types SET active = true, deactivated_at = NULL, deactivated_by = NULL, reason = NULL WHERE id::text = $1 AND NOT active`, []any{id}
		}
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") {
				return "", nil, uerr{Msg: "اكو نوع فعال بنفس الاسم"}
			}
			return "", nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "", nil, httpx.NotFound{Msg: "النوع مو موجود أو بنفس الحالة"}
		}
		return id, map[string]any{"active": active, "reason": reason}, nil
	})
	return err
}

// write معاملة + تدقيق بفعل الإدارة.
func (s *Service) write(ctx context.Context, by core.Actor, ttype string, do func(*sql.Tx) (string, any, error)) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	id, ch, err := do(tx)
	if err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: ttype, TargetID: id, Changes: ch})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// ═══ القواعد ═══

var RuleKeys = map[string]string{
	"min_per_request":   "أقل مدة للطلب",
	"max_per_request":   "أكثر مدة للطلب",
	"max_per_year":      "أكثر مجموع بالسنة (المعلق والمعتمد)",
	"notice_days":       "إشعار مسبق (أيام قبل البداية)",
	"max_backdate_days": "أكثر أثر رجعي (أيام) — للنوع اللي يقبله",
}

type Rule struct {
	ID     string  `json:"id"`
	TypeID string  `json:"typeId"`
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	From   string  `json:"from"`
	To     *string `json:"to"`
	Reason string  `json:"reason"`
}

func (s *Service) Rules(ctx context.Context, typeID string) ([]Rule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, type_id, key, value, valid_from, valid_to, reason FROM leave_rules WHERE type_id::text = $1 ORDER BY key, valid_from DESC`, typeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var r Rule
		var f time.Time
		var t sql.NullTime
		if err := rows.Scan(&r.ID, &r.TypeID, &r.Key, &r.Value, &f, &t, &r.Reason); err != nil {
			return nil, err
		}
		r.Label, r.From = RuleKeys[r.Key], clock.Format(f)
		if t.Valid {
			v := clock.Format(t.Time)
			r.To = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type RuleIn struct {
	Key    string  `json:"key"`
	Value  float64 `json:"value"`
	From   string  `json:"from"`
	Reason string  `json:"reason"`
}

// AddRule قاعدة من تاريخ: اللي قبلها لنفس البند تتسكّر باليوم اللي قبله. ما ترجع للماضي.
func (s *Service) AddRule(ctx context.Context, by core.Actor, typeID string, in RuleIn) (string, error) {
	if RuleKeys[in.Key] == "" {
		return "", uerr{Msg: "البند مو معروف"}
	}
	if in.Value < 0 || in.Value > 9999 || math.IsNaN(in.Value) {
		return "", uerr{Msg: "القيمة من 0 لـ9999"}
	}
	from, err := clock.ParseDay(in.From)
	if err != nil {
		return "", uerr{Msg: "تاريخ السريان بصيغة 2026-12-01"}
	}
	if from.Before(s.today()) {
		return "", uerr{Msg: "القاعدة ما ترجع للماضي"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) < 3 {
		return "", uerr{Msg: "اكتب السبب أو السند (قرار، تعليمات)"}
	}
	return s.write(ctx, by, "leave_rule", func(tx *sql.Tx) (string, any, error) {
		var exists, later bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM leave_types WHERE id::text = $1 FOR UPDATE),
			EXISTS (SELECT 1 FROM leave_rules WHERE type_id::text = $1 AND key = $2 AND valid_from >= $3)`, typeID, in.Key, from).Scan(&exists, &later); err != nil {
			return "", nil, err
		}
		if !exists {
			return "", nil, httpx.NotFound{Msg: "النوع مو موجود"}
		}
		if later {
			return "", nil, uerr{Msg: "اكو قاعدة لنفس البند تسري من هالتاريخ أو بعده"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE leave_rules SET valid_to = $3 WHERE type_id::text = $1 AND key = $2 AND (valid_to IS NULL OR valid_to >= $4)`,
			typeID, in.Key, from.AddDate(0, 0, -1), from); err != nil {
			return "", nil, err
		}
		var id string
		err := tx.QueryRowContext(ctx, `INSERT INTO leave_rules (type_id, key, value, valid_from, reason, created_by) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			typeID, in.Key, in.Value, from, in.Reason, by.ID).Scan(&id)
		return id, in, err
	})
}

// StopRule يسكّر قاعدة: آخر يوم تنطبق بيه = اليوم (والقاعدة اللي بعدها ما بدت: يومها الأول بس).
func (s *Service) StopRule(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	_, err := s.write(ctx, by, "leave_rule", func(tx *sql.Tx) (string, any, error) {
		var from time.Time
		var to sql.NullTime
		err := tx.QueryRowContext(ctx, `SELECT valid_from, valid_to FROM leave_rules WHERE id::text = $1 FOR UPDATE`, id).Scan(&from, &to)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, httpx.NotFound{Msg: "القاعدة مو موجودة"}
		}
		if err != nil {
			return "", nil, err
		}
		end := s.today()
		if end.Before(from) {
			end = from
		}
		if to.Valid && !to.Time.After(end) {
			return "", nil, uerr{Msg: "القاعدة مسكّرة أصلاً"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE leave_rules SET valid_to = $2 WHERE id = $1`, id, end); err != nil {
			return "", nil, err
		}
		return id, map[string]any{"lastDay": clock.Format(end), "reason": reason}, nil
	})
	return err
}

func rule(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, typeID, key string, day time.Time) (float64, bool, error) {
	var v float64
	err := x.QueryRowContext(ctx, `SELECT value FROM leave_rules WHERE type_id = $1 AND key = $2 AND valid_from <= $3 AND (valid_to IS NULL OR valid_to >= $3)`,
		typeID, key, day).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return v, err == nil, err
}

// ═══ الرصيد ═══

type Balance struct {
	AccountID   string  `json:"accountId"`
	Name        string  `json:"name,omitempty"`
	TypeID      string  `json:"typeId"`
	TypeName    string  `json:"typeName"`
	Year        int     `json:"year"`
	Entitlement float64 `json:"entitlement"` // الرصيد المدخل + التعديلات
	Used        float64 `json:"used"`        // المعتمد
	Pending     float64 `json:"pending"`     // المحجوز للطلبات المعلقة
	Available   float64 `json:"available"`
}

const balanceQ = `SELECT e.account_id, a.display_name, t.id, t.name_ar, e.year,
	COALESCE(sum(e.amount) FILTER (WHERE e.kind IN ('opening','adjust')), 0),
	COALESCE(-sum(e.amount) FILTER (WHERE e.kind IN ('reserve','release') AND r.status = 'approved'), 0),
	COALESCE(-sum(e.amount) FILTER (WHERE e.kind IN ('reserve','release') AND r.status = 'pending'), 0),
	COALESCE(sum(e.amount), 0)
	FROM leave_balance_entries e JOIN leave_types t ON t.id = e.type_id JOIN accounts a ON a.id = e.account_id
	LEFT JOIN leave_requests r ON r.id = e.request_id`

func (s *Service) balances(ctx context.Context, where string, args ...any) ([]Balance, error) {
	rows, err := s.DB.QueryContext(ctx, balanceQ+` WHERE t.has_balance AND `+where+` GROUP BY e.account_id, a.display_name, t.id, t.name_ar, e.year ORDER BY a.display_name, e.year, t.name_ar`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Balance{}
	for rows.Next() {
		var b Balance
		if err := rows.Scan(&b.AccountID, &b.Name, &b.TypeID, &b.TypeName, &b.Year, &b.Entitlement, &b.Used, &b.Pending, &b.Available); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func available(ctx context.Context, tx *sql.Tx, account, typeID string, year int) (float64, error) {
	var v float64
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM leave_balance_entries WHERE account_id = $1 AND type_id = $2 AND year = $3`, account, typeID, year).Scan(&v)
	return v, err
}

// Balances (للإدارة) أرصدة سنة.
func (s *Service) Balances(ctx context.Context, year int) ([]Balance, error) {
	return s.balances(ctx, `e.year = $1`, year)
}

type BalanceIn struct {
	Accounts []string `json:"accounts"` // فاضي + All = كل الموظفين الفعالين
	All      bool     `json:"all"`
	TypeID   string   `json:"typeId"`
	Year     int      `json:"year"`
	Kind     string   `json:"kind"` // opening · adjust
	Amount   float64  `json:"amount"`
	Note     string   `json:"note"`
}

// AddBalance (٦.٧) إدخال يدوي: رصيد السنة (مرة وحدة لكل موظف) أو تعديل (+/−) — لموظف أو لعدة أو للكل بضغطة.
func (s *Service) AddBalance(ctx context.Context, by core.Actor, in BalanceIn) (int, error) {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) < 3 {
		return 0, uerr{Msg: "اكتب السبب أو المرجع"}
	}
	if in.Kind != "opening" && in.Kind != "adjust" {
		return 0, uerr{Msg: "النوع: رصيد السنة أو تعديل"}
	}
	if in.Amount == 0 || math.Abs(in.Amount) > 9999 || (in.Kind == "opening" && in.Amount < 0) || math.IsNaN(in.Amount) {
		return 0, uerr{Msg: "الكمية غلط (رصيد السنة موجب، والتعديل +/−)"}
	}
	if in.Year < 2000 || in.Year > 2100 {
		return 0, uerr{Msg: "السنة غلط"}
	}
	if !in.All && len(in.Accounts) == 0 {
		return 0, uerr{Msg: "اختار موظفين أو «الكل»"}
	}
	// مراجعة الهجوم C50: رصيدك يحطه غيرك (مثل «جدوله يحطه مسؤوله») — و«الكل» ما يشملك
	for _, a := range in.Accounts {
		if !in.All && a == by.ID {
			return 0, uerr{Msg: "رصيدك يحطه غيرك"}
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var hasBal bool
	err = tx.QueryRowContext(ctx, `SELECT has_balance FROM leave_types WHERE id::text = $1 AND active`, in.TypeID).Scan(&hasBal)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, uerr{Msg: "النوع مو موجود أو موقوف"}
	}
	if err != nil {
		return 0, err
	}
	if !hasBal {
		return 0, uerr{Msg: "هالنوع ما إله رصيد — فعّل «إله رصيد» بالنوع أول"}
	}
	q := `INSERT INTO leave_balance_entries (account_id, type_id, year, kind, amount, note, created_by)
		SELECT id, $1, $2, $3, $4, $5, $6 FROM accounts WHERE kind = 'staff' AND active AND NOT is_owner AND id <> $6::uuid`
	args := []any{in.TypeID, in.Year, in.Kind, in.Amount, in.Note, by.ID}
	if !in.All {
		q += ` AND id = ANY($7::uuid[])`
		args = append(args, pq.Array(in.Accounts))
	}
	if in.Kind == "opening" {
		q += ` ON CONFLICT (account_id, type_id, year) WHERE kind = 'opening' DO NOTHING`
	}
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "leave_type", TargetID: in.TypeID,
		Changes: map[string]any{"balance": in.Kind, "year": in.Year, "amount": in.Amount, "all": in.All, "accounts": in.Accounts, "rows": n}, Reason: in.Note})); err != nil {
		return 0, err
	}
	return int(n), tx.Commit()
}

// ═══ الطلب ═══

type RequestIn struct {
	TypeID string `json:"typeId"`
	Start  string `json:"start"`
	End    string `json:"end"`  // الزمنية = نفس اليوم
	From   string `json:"from"` // الزمنية: "08:00"
	To     string `json:"to"`
	Reason string `json:"reason"`
}

func hhmm(v string, max int) (int, bool) {
	if v == "24:00" {
		return 1440, max >= 1440
	}
	t, err := time.Parse("15:04", v)
	if err != nil {
		return 0, false
	}
	m := t.Hour()*60 + t.Minute()
	return m, m <= max
}

func fmtNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Request يقدّم إجازة لـaccountID (هو نفسه، أو بالنيابة — ٦.٢). يفحص قواعد النوع والرصيد ويحجزه، ويفتح طلب الموافقة بمسار النوع.
func (s *Service) Request(ctx context.Context, by core.Actor, accountID string, in RequestIn) (string, string, error) {
	start, err1 := clock.ParseDay(in.Start)
	end := start
	var err2 error
	if in.End != "" {
		end, err2 = clock.ParseDay(in.End)
	}
	if err1 != nil || err2 != nil {
		return "", "", uerr{Msg: "التاريخ بصيغة 2026-12-01"}
	}
	if end.Before(start) {
		return "", "", uerr{Msg: "النهاية قبل البداية"}
	}
	if end.Sub(start) > 366*24*time.Hour {
		return "", "", uerr{Msg: "الإجازة أطول من سنة"}
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) > 500 {
		return "", "", uerr{Msg: "السبب أطول من 500 حرف"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	// مراجعة 12-04 (٦.٧): طلبين سوة لنفس الشخص ما يعبرون الرصيد أو مجموع السنة
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM accounts WHERE id::text = $1 FOR UPDATE`, accountID); err != nil {
		return "", "", err
	}
	t, err := scanType(tx.QueryRowContext(ctx, `SELECT `+typeCols+` FROM leave_types WHERE id::text = $1 AND active`, in.TypeID))
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", uerr{Msg: "نوع الإجازة مو موجود أو موقوف"}
	}
	if err != nil {
		return "", "", err
	}
	// الكمية: أيام (كل الأيام — ماكو عطلة أسبوعية) أو ساعات
	var amount float64
	var fromMin, toMin any
	if t.Unit == "hour" {
		f, ok1 := hhmm(in.From, 1439)
		e, ok2 := hhmm(in.To, 1440)
		if !ok1 || !ok2 || e <= f || !end.Equal(start) {
			return "", "", uerr{Msg: "الزمنية بيوم واحد: من ساعة لساعة (08:00 – 10:00)"}
		}
		amount, fromMin, toMin = float64(e-f)/60, f, e
	} else {
		amount = end.Sub(start).Hours()/24 + 1
	}
	// القواعد بتاريخ بداية الإجازة — إلا الأثر الرجعي والتقديم المسبق: بقاعدة اليوم (مراجعة 12-04: البداية الماضية چانت تلگى «ماكو قاعدة»)
	today := s.today()
	check := func(key string, bad func(v float64) bool, msg func(v float64) string) error {
		at := start
		if key == "max_backdate_days" || key == "notice_days" {
			at = today
		}
		v, ok, err := rule(ctx, tx, t.ID, key, at)
		if err != nil {
			return err
		}
		if ok && bad(v) {
			return uerr{Msg: msg(v)}
		}
		return nil
	}
	unit := map[string]string{"day": "يوم", "hour": "ساعة"}[t.Unit]
	if start.Before(today) {
		if !t.AllowsPast {
			return "", "", uerr{Msg: "هالنوع ما يقبل أثر رجعي — البداية من اليوم وطالع"}
		}
		if err := check("max_backdate_days", func(v float64) bool { return today.Sub(start).Hours()/24 > v },
			func(v float64) string { return "أكثر أثر رجعي " + fmtNum(v) + " يوم" }); err != nil {
			return "", "", err
		}
	}
	for _, c := range []struct {
		key string
		bad func(v float64) bool
		msg func(v float64) string
	}{
		// مراجعة 12-04 (ثانية): «إشعار مسبق» للطلب الجاي بس — الرجعي يحكمه max_backdate_days
		{"notice_days", func(v float64) bool { return !start.Before(today) && start.Sub(today).Hours()/24 < v }, func(v float64) string {
			return "لازم تقدّم قبل " + fmtNum(v) + " يوم من البداية"
		}},
		{"min_per_request", func(v float64) bool { return amount < v }, func(v float64) string { return "أقل مدة " + fmtNum(v) + " " + unit }},
		{"max_per_request", func(v float64) bool { return amount > v }, func(v float64) string { return "أكثر مدة للطلب " + fmtNum(v) + " " + unit }},
	} {
		if err := check(c.key, c.bad, c.msg); err != nil {
			return "", "", err
		}
	}
	var yearSum float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM leave_requests WHERE account_id = $1 AND type_id = $2 AND status IN ('pending','approved')
		AND extract(year FROM start_date) = $3`, accountID, t.ID, start.Year()).Scan(&yearSum); err != nil {
		return "", "", err
	}
	if err := check("max_per_year", func(v float64) bool { return yearSum+amount > v },
		func(v float64) string {
			return "أكثر مجموع بالسنة " + fmtNum(v) + " " + unit + " (عندك " + fmtNum(yearSum) + ")"
		}); err != nil {
		return "", "", err
	}
	// وحدة الطلب = وحدة أعلى كرسي يمسكه اليوم (منها يبدي المسار)
	var unitID string
	err = tx.QueryRowContext(ctx, `SELECT e.unit_id FROM org_effective_assignments($1) e JOIN org_positions p ON p.id = e.position_id
		WHERE e.account_id = $2 ORDER BY p.authority_rank DESC LIMIT 1`, today, accountID).Scan(&unitID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", uerr{Msg: "الموظف ما ماسك كرسي بالهيكل — الإجازة تمشي بمسار وحدته"}
	}
	if err != nil {
		return "", "", err
	}
	var id string
	err = tx.QueryRowContext(ctx, `INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, from_min, to_min, amount, reason, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		accountID, t.ID, unitID, start, end, fromMin, toMin, amount, nz(in.Reason), by.ID).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "leave_no_overlap") {
			return "", "", uerr{Msg: "عندك إجازة (معلقة أو معتمدة) بنفس الأيام"}
		}
		return "", "", err
	}
	left := ""
	if t.HasBalance {
		avail, err := available(ctx, tx, accountID, t.ID, start.Year())
		if err != nil {
			return "", "", err
		}
		left = fmtNum(avail-amount) + " " + unit
		if avail < amount {
			return "", "", uerr{Msg: "الرصيد ما يكفي: المتاح " + fmtNum(avail) + " " + unit + " والطلب " + fmtNum(amount)}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO leave_balance_entries (account_id, type_id, year, kind, amount, request_id, created_by) VALUES ($1, $2, $3, 'reserve', $4, $5, $6)`,
			accountID, t.ID, start.Year(), -amount, id, by.ID); err != nil {
			return "", "", err
		}
	}
	days := int64(0)
	if t.Unit == "day" {
		days = int64(amount)
	}
	title := t.NameAr + ": " + clock.Format(start)
	if !end.Equal(start) {
		title += " ← " + clock.Format(end)
	}
	if t.Unit == "hour" {
		title += fmt.Sprintf(" (%s – %s)", in.From, in.To)
	}
	// ATTENDANCE ٦.٧ «الموافق يشوف شكد اخذ الموظف هالسنة» — الموافق عليه من نفس النوع بسنة البداية
	var taken float64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM leave_requests WHERE account_id = $1 AND type_id = $2 AND status = 'approved'
		AND extract(year FROM start_date) = $3`, accountID, t.ID, start.Year()).Scan(&taken); err != nil {
		return "", "", err
	}
	title += " · أخذ هالسنة " + fmtNum(taken) + " " + unit
	// قبول 12-08: الموافق يشوف الرصيد الباقي بعد هالطلب وسبب الموظف (العنوان لحد 160 حرف — السبب يتقص إذا طويل)
	if left != "" {
		title += " · يبقى برصيده " + left
	}
	if in.Reason != "" {
		room := 160 - utf8.RuneCountInString(title) - len([]rune(" · السبب: "))
		if r := []rune(in.Reason); room >= 8 {
			if len(r) > room {
				r = append(r[:room-1], '…')
			}
			title += " · السبب: " + string(r)
		}
	}
	start2 := workflow.Start{Flow: Flow, SubjectType: "leave_request", SubjectID: id, UnitID: unitID, Title: title, Link: "/me/attendance", Amount: &days}
	if t.PathCode != nil {
		start2.Path = *t.PathCode
	}
	if accountID != by.ID {
		start2.For = accountID
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: map[bool]core.Action{true: ActMine, false: ActRequestFor}[accountID == by.ID],
		TargetType: "leave_request", TargetID: id, Changes: map[string]any{"account": accountID, "type": t.Code, "start": in.Start, "end": clock.Format(end), "amount": amount}})); err != nil {
		return "", "", err
	}
	wfID, status, err := s.WF.Open(ctx, tx, by, start2)
	if err != nil {
		return "", "", err
	}
	// المالك ينحسم بنفس اللحظة (onClose يكتب المسار) — هنا بس إذا بعده فارغ (مراجعة 12-04: چان 500)
	if _, err := tx.ExecContext(ctx, `UPDATE leave_requests SET workflow_id = $2 WHERE id = $1 AND workflow_id IS NULL`, id, wfID); err != nil {
		return "", "", err
	}
	return id, status, tx.Commit()
}

// onClose نتيجة المسار ترجع هنا بنفس المعاملة: الحالة، ورجوع الرصيد المحجوز إذا انرفض أو انسحب.
func onClose(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
	if r.SubjectType != "leave_request" {
		return errors.New("leaves: طلب موافقة مو إجازة")
	}
	res, err := tx.ExecContext(ctx, `UPDATE leave_requests SET status = $2, decided_at = now(), workflow_id = COALESCE(workflow_id, $3::uuid) WHERE id::text = $1 AND status = 'pending'`, r.SubjectID, string(o), r.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("leaves: طلب الإجازة مو معلق: " + r.SubjectID)
	}
	if o == workflow.Approved {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO leave_balance_entries (account_id, type_id, year, kind, amount, request_id)
		SELECT account_id, type_id, year, 'release', -amount, request_id FROM leave_balance_entries WHERE request_id::text = $1 AND kind = 'reserve'`, r.SubjectID)
	return err
}

// Withdraw الموظف يسحب طلبه المعلق (عن طريق المحرك، فالرصيد يرجع بـonClose).
func (s *Service) Withdraw(ctx context.Context, by core.Actor, id, note string) error {
	var wf sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT workflow_id FROM leave_requests WHERE id::text = $1 AND account_id = $2 AND status = 'pending'`, id, by.ID).Scan(&wf)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !wf.Valid) {
		return httpx.NotFound{Msg: "الطلب مو موجود أو مسكّر"}
	}
	if err != nil {
		return err
	}
	return s.WF.Withdraw(ctx, by, wf.String, note)
}

// ═══ القراءة ═══

type Leave struct {
	ID        string     `json:"id"`
	AccountID string     `json:"accountId"`
	Name      string     `json:"name"`
	TypeName  string     `json:"typeName"`
	Unit      string     `json:"unit"`
	Start     string     `json:"start"`
	End       string     `json:"end"`
	From      *string    `json:"from,omitempty"`
	To        *string    `json:"to,omitempty"`
	Amount    float64    `json:"amount"`
	Reason    *string    `json:"reason"`
	Status    string     `json:"status"`
	ByOther   bool       `json:"byOther"` // انقدّم بالنيابة
	CreatedAt time.Time  `json:"createdAt"`
	DecidedAt *time.Time `json:"decidedAt"`
}

func clockMin(m sql.NullInt64) *string {
	if !m.Valid {
		return nil
	}
	v := fmt.Sprintf("%02d:%02d", m.Int64/60, m.Int64%60)
	return &v
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Leave, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.account_id, a.display_name, t.name_ar, t.unit, r.start_date, r.end_date, r.from_min, r.to_min,
		r.amount, r.reason, r.status, r.created_by <> r.account_id, r.created_at, r.decided_at
		FROM leave_requests r JOIN leave_types t ON t.id = r.type_id JOIN accounts a ON a.id = r.account_id
		WHERE `+where+` ORDER BY r.start_date DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Leave{}
	for rows.Next() {
		var l Leave
		var st, en time.Time
		var f, t sql.NullInt64
		if err := rows.Scan(&l.ID, &l.AccountID, &l.Name, &l.TypeName, &l.Unit, &st, &en, &f, &t, &l.Amount, &l.Reason, &l.Status, &l.ByOther, &l.CreatedAt, &l.DecidedAt); err != nil {
			return nil, err
		}
		l.Start, l.End, l.From, l.To = clock.Format(st), clock.Format(en), clockMin(f), clockMin(t)
		out = append(out, l)
	}
	return out, rows.Err()
}

type Mine struct {
	Requests []Leave   `json:"requests"`
	Balances []Balance `json:"balances"`
	Types    []Type    `json:"types"`
}

func (s *Service) Mine(ctx context.Context, accountID string) (Mine, error) {
	var m Mine
	var err error
	if m.Requests, err = s.list(ctx, `r.account_id = $1`, accountID); err != nil {
		return m, err
	}
	// قبول 12-08: هالسنة والجاية (إجازة كانون الثاني تنطلب بكانون الأول)
	if m.Balances, err = s.balances(ctx, `e.account_id = $1 AND e.year >= $2`, accountID, s.today().Year()); err != nil {
		return m, err
	}
	m.Types, err = s.Types(ctx, false)
	return m, err
}

// Team إجازات الموظفين بنطاقه (بوحدة الطلب). status فاضي = الكل.
func (s *Service) Team(ctx context.Context, sc core.Scope, actorID, status string) ([]Leave, error) {
	if sc.Empty() {
		return []Leave{}, nil
	}
	where, args := `true`, []any{}
	if !sc.All {
		where, args = `(r.unit_id = ANY($1::uuid[]) OR ($2 AND r.account_id = $3))`, []any{pq.Array(sc.UnitIDs()), sc.Self, actorID}
	}
	if status != "" {
		if status != "pending" && status != "approved" && status != "rejected" && status != "withdrawn" {
			return nil, uerr{Msg: "الحالة مو معروفة"}
		}
		args = append(args, status)
		where += ` AND r.status = $` + strconv.Itoa(len(args))
	}
	return s.list(ctx, where, args...)
}

// CoversEmployee (للتقديم بالنيابة) الموظف ماسك كرسي بوحدة يغطيها النطاق.
func (s *Service) CoversEmployee(ctx context.Context, sc core.Scope, accountID string) error {
	if sc.All {
		return nil
	}
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_effective_assignments($1) WHERE account_id::text = $2 AND unit_id = ANY($3::uuid[]))`,
		s.today(), accountID, pq.Array(sc.UnitIDs())).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الموظف مو موجود"}
	}
	return nil
}

// LeaveDays (attendance.LeaveSource) الإجازات المعتمدة بفترة: الأيام الكاملة والزمنية.
func (s *Service) LeaveDays(ctx context.Context, accountID string, from, to time.Time) (map[string]string, map[string]attendance.LeaveHours, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.name_ar, r.start_date, r.end_date, r.from_min, r.to_min FROM leave_requests r JOIN leave_types t ON t.id = r.type_id
		WHERE r.account_id = $1 AND r.status = 'approved' AND r.start_date <= $3 AND r.end_date >= $2`, accountID, from, to)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	full, hours := map[string]string{}, map[string]attendance.LeaveHours{}
	for rows.Next() {
		var name string
		var st, en time.Time
		var f, t sql.NullInt64
		if err := rows.Scan(&name, &st, &en, &f, &t); err != nil {
			return nil, nil, err
		}
		if f.Valid {
			hours[clock.Format(st)] = attendance.LeaveHours{Name: name, From: int(f.Int64), To: int(t.Int64)}
			continue
		}
		for d := st; !d.After(en); d = d.AddDate(0, 0, 1) {
			full[clock.Format(d)] = name
		}
	}
	return full, hours, rows.Err()
}
